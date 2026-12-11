package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
)

type sshCred struct {
	User string `json:"user"`
	Pass string `json:"pass,omitempty"` // cifrada y en base64
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	When string `json:"when,omitempty"`
}

var credMu sync.Mutex

func sshDir() string { return filepath.Join(appDir(), "ssh") }

func credFile() string { return filepath.Join(sshDir(), "credenciales.json") }

func loadCreds() map[string]sshCred {
	m := map[string]sshCred{}
	if b, err := os.ReadFile(credFile()); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	return m
}

func saveCreds(m map[string]sshCred) error {
	if err := os.MkdirAll(sshDir(), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(m, "", "  ")
	return os.WriteFile(credFile(), b, 0o600)
}

func sealString(s string) (string, error) {
	b, err := protect([]byte(s))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

func openString(s string) (string, error) {
	b, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", err
	}
	p, err := unprotect(b)
	return string(p), err
}

// askpassMain se ejecuta cuando ssh llama a MapaVBox.exe como SSH_ASKPASS.
func askpassMain(token string) {
	prompt := strings.ToLower(strings.Join(os.Args[1:], " "))
	if strings.Contains(prompt, "yes/no") || strings.Contains(prompt, "fingerprint") {
		fmt.Println("no")
		return
	}
	b, err := os.ReadFile(token)
	if err != nil {
		return
	}
	p, err := unprotect(b)
	if err != nil {
		return
	}
	fmt.Println(string(p))
}

func findSSH() string {
	if p, err := exec.LookPath("ssh"); err == nil {
		return p
	}
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
		if fileExists(p) {
			return p
		}
	}
	return ""
}

var reSSHVer = regexp.MustCompile(`OpenSSH_(?:for_Windows_)?(\d+)\.(\d+)`)

// sshSupportsAskpassForce: SSH_ASKPASS_REQUIRE existe desde OpenSSH 8.4.
func sshSupportsAskpassForce(ssh string) (bool, string) {
	cmd := exec.Command(ssh, "-V")
	hideWindow(cmd)
	out, _ := cmd.CombinedOutput()
	v := strings.TrimSpace(toUTF8(out))
	m := reSSHVer.FindStringSubmatch(v)
	if m == nil {
		return false, v
	}
	maj, _ := strconv.Atoi(m[1])
	min, _ := strconv.Atoi(m[2])
	return maj > 8 || (maj == 8 && min >= 4), v
}

func psq(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func encodePS(script string) string {
	u := utf16.Encode([]rune(script))
	b := make([]byte, len(u)*2)
	for i, c := range u {
		b[i*2] = byte(c)
		b[i*2+1] = byte(c >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

var reSSHUser = regexp.MustCompile(`^[A-Za-z0-9._@\\-]{1,64}$`)

func handleSSH(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		id, ok := vmID(r.URL.Query().Get("uuid"))
		if !ok {
			errJSON(w, errors.New("VM no válida"), nil)
			return
		}
		credMu.Lock()
		c := loadCreds()[id]
		credMu.Unlock()
		ssh := findSSH()
		port, _ := strconv.Atoi(r.URL.Query().Get("port"))
		host := r.URL.Query().Get("host")
		if host == "" || host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		var known map[string]any
		if port > 0 && port < 65536 && net.ParseIP(host) != nil {
			a, u := knownHostState(id, host, port)
			known = map[string]any{"app": a, "user": u, "name": khName(host, port), "userFile": userKnownHosts()}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "user": c.User, "hasPassword": c.Pass != "", "when": c.When,
			"ssh": ssh != "", "terminal": terminalName(), "known": known})
		return
	}
	var c struct {
		UUID      string `json:"uuid"`
		Host      string `json:"host"`
		Port      int    `json:"port"`
		User      string `json:"user"`
		Password  string `json:"password"`
		GuestPort int    `json:"guestPort"`
		Remember  bool   `json:"remember"`
		Forget    bool   `json:"forget"`
		ForgetKey bool   `json:"forgetHostKey"`
		DryRun    bool   `json:"dryRun"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	id, ok := vmID(c.UUID)
	if !ok {
		errJSON(w, errBadRequest, nil)
		return
	}
	credMu.Lock()
	defer credMu.Unlock()
	creds := loadCreds()
	if c.Forget {
		delete(creds, id)
		_ = saveCreds(creds)
		writeJSON(w, 200, map[string]any{"ok": true})
		return
	}
	if c.ForgetKey {
		host := strings.TrimSpace(c.Host)
		if host == "" || host == "0.0.0.0" {
			host = "127.0.0.1"
		}
		if net.ParseIP(host) == nil || c.Port < 1 || c.Port > 65535 {
			errJSON(w, errBadRequest, nil)
			return
		}
		a, u, err := forgetHostKey(id, host, c.Port)
		if err != nil {
			errJSON(w, fmt.Errorf("no se pudo borrar la huella guardada: %w", err), nil)
			return
		}
		name := khName(host, c.Port)
		writeJSON(w, 200, map[string]any{"ok": true, "app": a, "user": u,
			"cmd": fmt.Sprintf("ssh-keygen -R \"%s\"", name)})
		return
	}
	user := strings.TrimSpace(c.User)
	if !reSSHUser.MatchString(user) {
		errJSON(w, errors.New("usuario no válido (solo letras, números y . _ - @ \\)"), nil)
		return
	}
	if c.Port < 1 || c.Port > 65535 {
		errJSON(w, errors.New("puerto no válido"), nil)
		return
	}
	host := strings.TrimSpace(c.Host)
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	if net.ParseIP(host) == nil {
		errJSON(w, errors.New("dirección IP no válida"), nil)
		return
	}
	pass := c.Password
	if pass == "" && creds[id].Pass != "" {
		if p, err := openString(creds[id].Pass); err == nil {
			pass = p
		}
	}
	if len(pass) > 256 || strings.ContainsAny(pass, "\r\n\x00") {
		errJSON(w, errors.New("contraseña no válida"), nil)
		return
	}
	vm, err := vmInfo(id)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	ssh := findSSH()
	if ssh == "" && !c.DryRun {
		errJSON(w, errors.New("no se encuentra el cliente SSH de Windows (ssh.exe). Se instala en Configuración → Aplicaciones → Características opcionales → «Cliente OpenSSH»"), nil)
		return
	}
	// recordar
	entry := sshCred{User: user, Host: host, Port: c.Port, When: time.Now().Format(time.RFC3339)}
	if c.Remember && pass != "" {
		if s, err := sealString(pass); err == nil {
			entry.Pass = s
		}
	}
	if !c.DryRun {
		creds[id] = entry
		if err := saveCreds(creds); err != nil {
			fmt.Println("AVISO: no se pudieron guardar las credenciales SSH:", err)
		}
	}

	// token de un solo uso con la contraseña cifrada
	askpass, sshVer := false, ""
	if ssh != "" {
		askpass, sshVer = sshSupportsAskpassForce(ssh)
	}
	token := ""
	if pass != "" && askpass && c.DryRun {
		token = filepath.Join(sshDir(), "tmp", "askpass-XXXX.bin")
	} else if pass != "" && askpass {
		_ = os.MkdirAll(filepath.Join(sshDir(), "tmp"), 0o700)
		rb := make([]byte, 12)
		_, _ = rand.Read(rb)
		token = filepath.Join(sshDir(), "tmp", "askpass-"+hex.EncodeToString(rb)+".bin")
		enc, err := protect([]byte(pass))
		if err == nil {
			err = os.WriteFile(token, enc, 0o600)
		}
		if err != nil {
			token = ""
		}
	}
	clip := pass != "" && token == ""
	exe, _ := os.Executable()
	kh := appKnownHosts(id)
	title := "SSH · " + vm.Name
	var sb strings.Builder
	fmt.Fprintf(&sb, "$Host.UI.RawUI.WindowTitle = %s\n", psq(title))
	fmt.Fprintf(&sb, "Write-Host %s -ForegroundColor Cyan\n", psq(fmt.Sprintf("MapaVBox · SSH a «%s» (%s:%d → puerto %d de la máquina) como %s", vm.Name, host, c.Port, max(c.GuestPort, 22), user)))
	if token != "" {
		fmt.Fprintf(&sb, "$env:SSH_ASKPASS = %s; $env:SSH_ASKPASS_REQUIRE = 'force'; $env:DISPLAY = 'mapavbox'; $env:MAPAVBOX_ASKPASS = %s\n", psq(exe), psq(token))
	}
	if clip {
		sb.WriteString("Write-Host 'La contraseña está copiada en el portapapeles: cuando la pida, pégala con clic derecho (o Ctrl+V) y pulsa Intro.' -ForegroundColor Yellow\n")
	}
	if pass == "" {
		sb.WriteString("Write-Host 'Escribe la contraseña cuando te la pida.' -ForegroundColor Yellow\n")
	}
	sshLine := fmt.Sprintf("& %s -p %d -o %s -o 'StrictHostKeyChecking=accept-new' -o 'ConnectTimeout=10' %s\n",
		psq(ssh), c.Port, psq("UserKnownHostsFile="+kh), psq(user+"@"+host))
	sb.WriteString(sshLine)
	// Si la máquina ha cambiado de claves, ssh se niega a conectar (código 255). Se ofrece
	// borrar la huella guardada y volver a intentarlo sin salir de la terminal.
	fmt.Fprintf(&sb, "if ($LASTEXITCODE -eq 255 -and (Test-Path -LiteralPath %s)) {\n", psq(kh))
	sb.WriteString("  Write-Host ''\n")
	sb.WriteString("  Write-Host 'Si arriba pone «REMOTE HOST IDENTIFICATION HAS CHANGED», la huella del servidor no coincide con la guardada.' -ForegroundColor Yellow\n")
	sb.WriteString("  Write-Host 'Es normal si has reinstalado o clonado la máquina o le has regenerado las claves SSH. Si no sabes por qué ha cambiado, no la borres.' -ForegroundColor Yellow\n")
	sb.WriteString("  $r = Read-Host '¿Borrar la huella guardada y volver a conectar? (s/N)'\n")
	sb.WriteString("  if ($r -match '^[sS]') {\n")
	fmt.Fprintf(&sb, "    Move-Item -Force -LiteralPath %s -Destination %s\n", psq(kh), psq(kh+".old"))
	sb.WriteString("    Write-Host 'Huella borrada. La nueva se guardará al conectar.' -ForegroundColor Cyan\n")
	sb.WriteString("    " + sshLine)
	sb.WriteString("  }\n}\n")
	if token != "" {
		fmt.Fprintf(&sb, "Remove-Item -ErrorAction SilentlyContinue %s\n", psq(token))
		sb.WriteString("Remove-Item Env:SSH_ASKPASS, Env:SSH_ASKPASS_REQUIRE, Env:DISPLAY, Env:MAPAVBOX_ASKPASS -ErrorAction SilentlyContinue\n")
	}
	sb.WriteString("Write-Host ''; Write-Host 'Sesión SSH terminada. Puedes cerrar esta pestaña o seguir usando PowerShell.' -ForegroundColor DarkGray\n")
	script := sb.String()

	if c.DryRun {
		writeJSON(w, 200, map[string]any{"ok": true, "script": script, "askpass": askpass, "sshVersion": sshVer, "terminal": terminalName()})
		return
	}
	if clip {
		if err := setClipboard(pass); err != nil {
			clip = false
		} else {
			go func() { time.Sleep(90 * time.Second); _ = setClipboard("") }()
		}
	}
	how, err := openTerminal(title, encodePS(script))
	if err != nil {
		if token != "" {
			_ = os.Remove(token)
		}
		errJSON(w, err, nil)
		return
	}
	if token != "" { // por si la sesión no llega a usarlo
		go func(t string) { time.Sleep(10 * time.Minute); _ = os.Remove(t) }(token)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "how": how, "clipboard": clip, "askpass": token != "", "cmd": fmt.Sprintf("ssh -p %d %s@%s", c.Port, user, host)})
}

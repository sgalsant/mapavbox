package main

// Reenvío de puertos y apertura de sesiones SSH hacia las máquinas.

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

type PortFwd struct {
	Name      string `json:"name"`
	Proto     string `json:"proto"`
	HostIP    string `json:"hostIP"`
	HostPort  int    `json:"hostPort"`
	GuestIP   string `json:"guestIP"`
	GuestPort int    `json:"guestPort"`
	Slot      int    `json:"slot"`
	Via       string `json:"via"` // nat | natnetwork
	Network   string `json:"network,omitempty"`
}

var (
	reNicLine = regexp.MustCompile(`^nic(\d+)=`)
	reFwdLine = regexp.MustCompile(`^Forwarding\(\d+\)="(.*)"\s*$`)
	reNatRule = regexp.MustCompile(`^\s+([^:\s]+):(tcp|udp):\[([^\]]*)\]:(\d+):\[([^\]]*)\]:(\d+)\s*$`)
)

// parseNatForwards lee las reglas NAT de showvminfo --machinereadable (van tras su nicN).
func parseNatForwards(out string) []PortFwd {
	var res []PortFwd
	cur := 0
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r")
		if m := reNicLine.FindStringSubmatch(l); m != nil {
			cur, _ = strconv.Atoi(m[1])
			continue
		}
		m := reFwdLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		f := strings.Split(m[1], ",")
		if len(f) < 6 {
			continue
		}
		hp, _ := strconv.Atoi(f[3])
		gp, _ := strconv.Atoi(f[5])
		res = append(res, PortFwd{Name: f[0], Proto: f[1], HostIP: f[2], HostPort: hp, GuestIP: f[4], GuestPort: gp, Slot: cur, Via: "nat"})
	}
	return res
}

// parseNatNetRules lee las reglas de "list natnetworks".
func parseNatNetRules(out string) map[string][]PortFwd {
	res := map[string][]PortFwd{}
	cur := ""
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r")
		t := strings.TrimSpace(l)
		for _, k := range []string{"Name:", "NetworkName:"} {
			if strings.HasPrefix(t, k) {
				cur = strings.TrimSpace(t[len(k):])
			}
		}
		if m := reNatRule.FindStringSubmatch(l); m != nil && cur != "" {
			hp, _ := strconv.Atoi(m[4])
			gp, _ := strconv.Atoi(m[6])
			res[cur] = append(res[cur], PortFwd{Name: m[1], Proto: m[2], HostIP: m[3], HostPort: hp, GuestIP: m[5], GuestPort: gp, Via: "natnetwork", Network: cur})
		}
	}
	return res
}

func isSSH(f PortFwd) bool {
	return f.Proto == "tcp" && (f.GuestPort == 22 || strings.Contains(strings.ToLower(f.Name), "ssh"))
}

// ---------- Credenciales recordadas (cifradas con DPAPI en Windows) ----------

type sshCred struct {
	User string `json:"user"`
	Pass string `json:"pass,omitempty"` // cifrada y en base64
	Host string `json:"host,omitempty"`
	Port int    `json:"port,omitempty"`
	When string `json:"when,omitempty"`
}

var credMu sync.Mutex

func sshDir() string   { return filepath.Join(filepath.Dir(mapsFile()), "ssh") }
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

// ---------- SSH_ASKPASS: MapaVBox.exe responde a ssh con la contraseña ----------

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
		id := strings.ToLower(r.URL.Query().Get("uuid"))
		if !reUUID.MatchString(id) {
			errJSON(w, errors.New("VM no válida"), nil)
			return
		}
		credMu.Lock()
		c := loadCreds()[id]
		credMu.Unlock()
		ssh := findSSH()
		writeJSON(w, 200, map[string]any{"ok": true, "user": c.User, "hasPassword": c.Pass != "", "when": c.When,
			"ssh": ssh != "", "terminal": terminalName()})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "método", 405)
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
		DryRun    bool   `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil || !reUUID.MatchString(c.UUID) {
		errJSON(w, errors.New("petición no válida"), nil)
		return
	}
	id := strings.ToLower(c.UUID)
	credMu.Lock()
	defer credMu.Unlock()
	creds := loadCreds()
	if c.Forget {
		delete(creds, id)
		_ = saveCreds(creds)
		writeJSON(w, 200, map[string]any{"ok": true})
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
	kh := filepath.Join(sshDir(), "known_hosts_"+id[:8])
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
	fmt.Fprintf(&sb, "& %s -p %d -o %s -o 'StrictHostKeyChecking=accept-new' -o 'ConnectTimeout=10' %s\n",
		psq(ssh), c.Port, psq("UserKnownHostsFile="+kh), psq(user+"@"+host))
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

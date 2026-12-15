package main

// Ruta de VBoxManage configurable desde la interfaz y guardada en config.json.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

type Config struct {
	VBoxManage string `json:"vboxmanage,omitempty"`
	MCP        string `json:"mcp,omitempty"`      // asistentes de IA: "" | read | write
	MCPToken   string `json:"mcpToken,omitempty"` // clave que exige /mcp
	Addr       string `json:"addr,omitempty"`     // dirección del último MapaVBox abierto (la usa «-mcp»)
	// Actualizaciones: "" = comprobar al arrancar, "off" = no comprobar; versión que no se quiere.
	UpdateCheck string `json:"updateCheck,omitempty"`
	SkipVersion string `json:"skipVersion,omitempty"`
}

var (
	vboxMu     sync.RWMutex
	vboxSource string // env | config | auto | none
	cfgMu      sync.Mutex
)

func getVBox() string {
	vboxMu.RLock()
	defer vboxMu.RUnlock()
	return vboxPath
}

func setVBox(p, src string) {
	vboxMu.Lock()
	vboxPath, vboxSource = p, src
	vboxMu.Unlock()
	invalidateHostCache()
	clearPermCache()
}

func configFile() string { return filepath.Join(appDir(), "config.json") }

func loadConfig() Config {
	var c Config
	if b, err := os.ReadFile(configFile()); err == nil {
		_ = json.Unmarshal(b, &c)
	}
	return c
}

func saveConfig(c Config) error {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if err := os.MkdirAll(filepath.Dir(configFile()), 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return os.WriteFile(configFile(), b, 0o644)
}

// resolveVBox decide la ruta al arrancar: variable de entorno > config.json > detección automática.
func resolveVBox() {
	if p := os.Getenv("MAPAVBOX_VBOXMANAGE"); p != "" {
		setVBox(p, "env")
		return
	}
	if c := loadConfig(); c.VBoxManage != "" {
		if fileExists(c.VBoxManage) {
			setVBox(c.VBoxManage, "config")
			return
		}
		fmt.Println("AVISO: la ruta guardada de VBoxManage ya no existe:", c.VBoxManage)
	}
	if p := findVBoxManage(); p != "" {
		setVBox(p, "auto")
		return
	}
	setVBox("", "none")
}

func exeName() string {
	if runtime.GOOS == "windows" {
		return "VBoxManage.exe"
	}
	return "VBoxManage"
}

// candidates busca VBoxManage en todos los sitios habituales.
func candidates() []string {
	seen := map[string]bool{}
	var res []string
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		k := strings.ToLower(p)
		if !seen[k] && fileExists(p) {
			seen[k] = true
			res = append(res, p)
		}
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"VBOX_MSI_INSTALL_PATH", "VBOX_INSTALL_PATH"} {
			for _, d := range strings.Split(os.Getenv(env), ";") {
				if d = strings.TrimSpace(d); d != "" {
					add(filepath.Join(d, "VBoxManage.exe"))
				}
			}
		}
		if d := registryInstallDir(); d != "" {
			add(filepath.Join(d, "VBoxManage.exe"))
		}
		for _, d := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles(x86)")} {
			if d != "" {
				add(filepath.Join(d, "Oracle", "VirtualBox", "VBoxManage.exe"))
			}
		}
		for _, drv := range "CDEFGH" {
			for _, pf := range []string{"Program Files", "Program Files (x86)", "VirtualBox", "Oracle\\VirtualBox"} {
				base := string(drv) + `:\` + pf
				add(filepath.Join(base, "Oracle", "VirtualBox", "VBoxManage.exe"))
				add(filepath.Join(base, "VBoxManage.exe"))
			}
		}
	}
	for _, n := range []string{"VBoxManage", "vboxmanage"} {
		if p, err := exec.LookPath(n); err == nil {
			add(p)
		}
	}
	for _, p := range []string{"/usr/bin/VBoxManage", "/usr/local/bin/VBoxManage", "/usr/lib/virtualbox/VBoxManage",
		"/Applications/VirtualBox.app/Contents/MacOS/VBoxManage"} {
		add(p)
	}
	return res
}

// registryInstallDir lee la carpeta de instalación de VirtualBox del registro de Windows.
func registryInstallDir() string {
	if runtime.GOOS != "windows" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for _, key := range []string{`HKLM\SOFTWARE\Oracle\VirtualBox`, `HKLM\SOFTWARE\WOW6432Node\Oracle\VirtualBox`} {
		cmd := exec.CommandContext(ctx, "reg", "query", key, "/v", "InstallDir")
		hideWindow(cmd)
		out, err := cmd.Output()
		if err != nil {
			continue
		}
		for _, l := range strings.Split(toUTF8(out), "\n") {
			if i := strings.Index(l, "REG_SZ"); i >= 0 && strings.Contains(l, "InstallDir") {
				return strings.TrimSpace(l[i+len("REG_SZ"):])
			}
		}
	}
	return ""
}

var reVersion = regexp.MustCompile(`^\d+\.\d+\.\d+`)

// normalizeVBoxPath admite la ruta del ejecutable o de su carpeta, con o sin comillas.
func normalizeVBoxPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	p = strings.Trim(p, `"'`)
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("escribe la ruta de VBoxManage")
	}
	if strings.ContainsAny(p, "\r\n\x00") {
		return "", errors.New("ruta no válida")
	}
	if strings.HasPrefix(p, "~") {
		if h, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(h, p[1:])
		}
	}
	p = os.ExpandEnv(p)
	if runtime.GOOS == "windows" {
		p = expandWinVars(p)
	}
	st, err := os.Stat(p)
	if err != nil {
		if os.IsPermission(err) {
			return "", fmt.Errorf("tu usuario no tiene permiso para acceder a %s", p)
		}
		return "", fmt.Errorf("no existe: %s", p)
	}
	if st.IsDir() {
		q := filepath.Join(p, exeName())
		if !fileExists(q) {
			return "", fmt.Errorf("en la carpeta %s no hay ningún %s", p, exeName())
		}
		p = q
	}
	base := strings.ToLower(filepath.Base(p))
	if !strings.HasPrefix(base, "vboxmanage") {
		return "", fmt.Errorf("el archivo debe ser %s (has indicado %s)", exeName(), filepath.Base(p))
	}
	return p, nil
}

// expandWinVars expande %VARIABLE% al estilo de Windows.
func expandWinVars(p string) string {
	return regexp.MustCompile(`%([^%]+)%`).ReplaceAllStringFunc(p, func(m string) string {
		if v := os.Getenv(m[1 : len(m)-1]); v != "" {
			return v
		}
		return m
	})
}

// testVBox ejecuta "VBoxManage --version" con esa ruta.
func testVBox(p string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "--version")
	hideWindow(cmd)
	out, err := cmd.CombinedOutput()
	v := strings.TrimSpace(toUTF8(out))
	if ctx.Err() != nil {
		return "", errors.New("no responde (más de 30 s)")
	}
	if err != nil {
		if v == "" {
			v = err.Error()
		}
		return "", fmt.Errorf("no se pudo ejecutar: %s", v)
	}
	if line := strings.SplitN(v, "\n", 2)[0]; reVersion.MatchString(strings.TrimSpace(line)) {
		return strings.TrimSpace(line), nil
	}
	return "", fmt.Errorf("no parece VBoxManage (respondió: %.80s)", v)
}

func handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		p := getVBox()
		vboxMu.RLock()
		src := vboxSource
		vboxMu.RUnlock()
		ver, verr := "", ""
		if p != "" {
			if v, err := testVBox(p); err == nil {
				ver = v
			} else {
				verr = err.Error()
			}
		}
		c := candidates()
		if c == nil {
			c = []string{}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "path": p, "source": src, "version": ver, "error": verr,
			"candidates": c, "configFile": configFile(), "exe": exeName(), "os": runtime.GOOS})
		return
	}
	var c struct {
		Path string `json:"path"`
		Save bool   `json:"save"`
		Auto bool   `json:"auto"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	if c.Auto { // volver a la detección automática
		cfg := loadConfig()
		cfg.VBoxManage = ""
		if err := saveConfig(cfg); err != nil {
			errJSON(w, fmt.Errorf("no se pudo guardar la configuración: %v", err), nil)
			return
		}
		if os.Getenv("MAPAVBOX_VBOXMANAGE") == "" {
			p := findVBoxManage()
			src := "auto"
			if p == "" {
				src = "none"
			}
			setVBox(p, src)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "path": getVBox()})
		return
	}
	p, err := normalizeVBoxPath(c.Path)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	ver, err := testVBox(p)
	if err != nil {
		errJSON(w, fmt.Errorf("%s: %v", p, err), nil)
		return
	}
	if c.Save {
		cfg := loadConfig()
		cfg.VBoxManage = p
		if err := saveConfig(cfg); err != nil {
			errJSON(w, fmt.Errorf("funciona, pero no se pudo guardar la configuración en %s: %v", configFile(), err), nil)
			return
		}
		setVBox(p, "config")
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": p, "version": ver, "saved": c.Save})
}

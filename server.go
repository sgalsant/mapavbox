// Servidor HTTP local: utilidades de respuesta y protección de las rutas.
package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strings"
)

type cmdResult struct {
	Cmd    string `json:"cmd"`
	OK     bool   `json:"ok"`
	Output string `json:"output"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, err error, cmds []cmdResult) {
	writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error(), "commands": cmds})
}

var token string // se genera al arrancar; la página lo usa en cada llamada a /api/

// Interfaz web embebida en el ejecutable: index.html, app.css y js/*.js.
//
//go:embed web
var webFS embed.FS

const maxBody = 1 << 16

var errBadRequest = errors.New("petición no válida")

// routes registra todas las rutas de la aplicación.
func routes() *http.ServeMux {
	page, _ := webFS.ReadFile("web/index.html")
	page = bytes.Replace(page, []byte("__TOKEN__"), []byte(token), 1)
	page = bytes.ReplaceAll(page, []byte("__VERSION__"), []byte(version))

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		clearPermCache()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	assets, _ := fs.Sub(webFS, "web")
	static := http.FileServer(http.FS(assets))
	noCache := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store") // siempre la versión del ejecutable en marcha
			h.ServeHTTP(w, r)
		})
	}
	mux.Handle("/app.css", noCache(static))
	mux.Handle("/js/", noCache(static))
	mux.HandleFunc("/favicon.ico", handleFavicon)
	mux.HandleFunc("/mcp", handleMCP) // asistentes de IA: con su propia clave (no el token de la página)
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("MapaVBox")) })

	api := map[string]http.HandlerFunc{
		// máquinas y red
		"/api/vms":        handleVMs,
		"/api/details":    handleDetails,
		"/api/nic":        handleNic,
		"/api/natnetwork": handleNatNetwork,
		"/api/info":       handleInfo,
		"/api/hw":         handleHW,
		"/api/power":      handlePower,
		"/api/focus":      handleFocus,
		"/api/ssh":        handleSSH,
		"/api/fwd":        handleFwd,
		"/api/forward":    handleForward,
		"/api/files":      handleFiles,
		"/api/update":     handleUpdate,
		"/api/snapshot":   handleSnapshot,
		"/api/dhcp":       handleDHCP,
		"/api/clone":      handleClone,
		"/api/ova":        handleOVA,
		"/api/vmreg":      handleVMReg,
		"/api/pick":       handlePick,
		"/api/browse":     handleBrowse,
		// copias de seguridad
		"/api/backups":     handleBackups,
		"/api/restore":     handleRestore,
		"/api/openbackups": handleOpenBackups,
		// aplicación
		"/api/maps":     handleMaps,
		"/api/host":     handleHost,
		"/api/settings": handleSettings,
		"/api/search":   handleSearch,
		"/api/events":   handleEvents,
		"/api/mcp":      handleMCPConfig,
		"/api/capture":  handleCapture,
	}
	for path, h := range api {
		mux.HandleFunc(path, h)
	}
	return mux
}

func handleFavicon(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "image/svg+xml")
	_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><rect width="28" height="28" rx="7" fill="#2563EB"/><circle cx="8" cy="9" r="3" fill="#fff"/><circle cx="20" cy="9" r="3" fill="#fff"/><rect x="9" y="17" width="10" height="5" rx="2.5" fill="#fff"/></svg>`))
}

// readJSON exige POST y decodifica el cuerpo. Si falla, ya ha respondido.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", http.StatusMethodNotAllowed)
		return false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(v); err != nil {
		errJSON(w, errBadRequest, nil)
		return false
	}
	return true
}

// vmID valida un UUID de máquina y lo devuelve en minúsculas.
func vmID(s string) (string, bool) {
	if !reUUID.MatchString(s) {
		return "", false
	}
	return strings.ToLower(s), true
}

// guard solo acepta peticiones dirigidas a 127.0.0.1 (evita «DNS rebinding»)
// y exige el token en las rutas /api/.
func guard(addr string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		if h != addr && h != strings.Replace(addr, "127.0.0.1", "localhost", 1) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		tk := r.Header.Get("X-Token")
		if r.URL.Path == "/api/events" && tk == "" {
			tk = r.URL.Query().Get("t") // EventSource no permite cabeceras
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && tk != token {
			http.Error(w, "token no válido", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

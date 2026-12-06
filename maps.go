// Mapas con nombre guardados en la carpeta del usuario.
package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

var mapsMu sync.Mutex

// appDir es la carpeta de datos de MapaVBox del usuario (%AppData%\MapaVBox):
// mapas, ajustes, copias de seguridad y credenciales SSH.
func appDir() string { return filepath.Dir(mapsFile()) }

func mapsFile() string {
	if p := os.Getenv("MAPAVBOX_MAPAS"); p != "" {
		return p
	}
	d, err := os.UserConfigDir()
	if err != nil || d == "" {
		d, _ = os.UserHomeDir()
	}
	return filepath.Join(d, "MapaVBox", "mapas.json")
}

func handleMaps(w http.ResponseWriter, r *http.Request) {
	mapsMu.Lock()
	defer mapsMu.Unlock()
	p := mapsFile()
	if r.Method == http.MethodGet {
		b, err := os.ReadFile(p)
		var doc json.RawMessage
		if err == nil && json.Valid(b) {
			doc = b
		} else {
			doc = json.RawMessage("null")
		}
		writeJSON(w, 200, map[string]any{"ok": true, "doc": doc, "file": p})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "método", 405)
		return
	}
	var body struct {
		Doc json.RawMessage `json:"doc"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil || len(body.Doc) == 0 || body.Doc[0] != '{' {
		errJSON(w, errors.New("mapas no válidos"), nil)
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		errJSON(w, err, nil)
		return
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, body.Doc, 0o644); err != nil {
		errJSON(w, err, nil)
		return
	}
	if err := os.Rename(tmp, p); err != nil {
		_ = os.Remove(p)
		if err := os.Rename(tmp, p); err != nil {
			errJSON(w, err, nil)
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

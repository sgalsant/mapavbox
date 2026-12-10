// Elegir archivos y carpetas: ventana nativa de Windows y, como alternativa, un explorador propio.
package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// pickExts: extensiones (o nombres exactos) que se muestran según lo que se elige.
func pickExts(what string) []string {
	switch what {
	case "ova":
		return []string{".ova", ".ovf"}
	case "vboxmanage":
		return []string{"vboxmanage.exe", "vboxmanage"}
	}
	return nil
}

func matchPick(name string, exts []string) bool {
	if len(exts) == 0 {
		return true
	}
	n := strings.ToLower(name)
	for _, e := range exts {
		if strings.HasPrefix(e, ".") && strings.HasSuffix(n, e) || n == e {
			return true
		}
	}
	return false
}

type pickPlace struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

func pickPlaces() []pickPlace {
	var res []pickPlace
	home, _ := os.UserHomeDir()
	if home != "" {
		res = append(res, pickPlace{"Mi carpeta", home})
		for _, p := range [][2]string{{"Escritorio", "Desktop"}, {"Escritorio", "Escritorio"}, {"Descargas", "Downloads"}, {"Descargas", "Descargas"}, {"Documentos", "Documents"}, {"Documentos", "Documentos"}, {"VirtualBox VMs", "VirtualBox VMs"}} {
			d := filepath.Join(home, p[1])
			if st, err := os.Stat(d); err == nil && st.IsDir() {
				res = append(res, pickPlace{p[0], d})
			}
		}
	}
	for _, d := range fixedDrives() {
		res = append(res, pickPlace{"Unidad " + strings.TrimSuffix(d, `\`), d})
	}
	return res
}

func handlePick(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Kind    string `json:"kind"` // file | folder
		What    string `json:"what"`
		Title   string `json:"title"`
		Initial string `json:"initial"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	if !nativePicker {
		writeJSON(w, 200, map[string]any{"ok": true, "native": false})
		return
	}
	title := strings.TrimSpace(c.Title)
	if title == "" || len(title) > 120 {
		title = map[bool]string{true: "Elegir carpeta", false: "Elegir archivo"}[c.Kind == "folder"]
	}
	p, ok, err := pickNative(c.Kind == "folder", title, startDir(c.Initial), pickExts(c.What), c.What)
	if err != nil { // si la ventana de Windows falla, la interfaz usa su propio explorador
		writeJSON(w, 200, map[string]any{"ok": true, "native": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "native": true, "path": p, "cancelled": !ok})
}

// startDir: la carpeta desde la que empezar (la indicada, la de su archivo o la de usuario).
func startDir(p string) string {
	p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
	for p != "" && filepath.IsAbs(p) {
		if st, err := os.Stat(p); err == nil {
			if st.IsDir() {
				return p
			}
			return filepath.Dir(p)
		}
		parent := filepath.Dir(p)
		if parent == p {
			break
		}
		p = parent
	}
	if h, _ := os.UserHomeDir(); h != "" {
		return h
	}
	if d := fixedDrives(); len(d) > 0 {
		return d[0]
	}
	return ""
}

type browseEntry struct {
	Name string `json:"name"`
	Size int64  `json:"size,omitempty"`
}

// handleBrowse lista una carpeta para el explorador propio de la interfaz.
func handleBrowse(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Path string `json:"path"`
		What string `json:"what"`
		Kind string `json:"kind"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	dir := startDir(c.Path)
	if dir == "" {
		errJSON(w, errors.New("no encuentro tu carpeta de usuario"), nil)
		return
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		errJSON(w, errors.New("no puedo abrir esa carpeta: "+friendly(err).Error()), nil)
		return
	}
	dirs, files := []browseEntry{}, []browseEntry{}
	exts := pickExts(c.What)
	for _, e := range ents {
		n := e.Name()
		if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "$") || n == "desktop.ini" {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, browseEntry{Name: n})
		} else if c.Kind != "folder" && matchPick(n, exts) {
			var size int64
			if info, err := e.Info(); err == nil {
				size = info.Size()
			}
			files = append(files, browseEntry{Name: n, Size: size})
		}
	}
	less := func(l []browseEntry) func(i, j int) bool {
		return func(i, j int) bool { return strings.ToLower(l[i].Name) < strings.ToLower(l[j].Name) }
	}
	sort.Slice(dirs, less(dirs))
	sort.Slice(files, less(files))
	parent := filepath.Dir(dir)
	if parent == dir {
		parent = ""
	}
	writeJSON(w, 200, map[string]any{"ok": true, "path": dir, "parent": parent, "dirs": dirs, "files": files,
		"places": pickPlaces(), "sep": string(os.PathSeparator), "windows": runtime.GOOS == "windows"})
}

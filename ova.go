// Importar máquinas desde archivos OVA/OVF (los que suele repartir el profesor).
package main

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

type ovaFile struct {
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
}

// ovaRoots: carpetas habituales donde el alumno deja lo que descarga o le pasan.
func ovaRoots() []string {
	home, _ := os.UserHomeDir()
	var roots []string
	if d := os.Getenv("MAPAVBOX_OVA_DIRS"); d != "" { // pruebas o carpetas del centro
		roots = append(roots, filepath.SplitList(d)...)
	}
	if home != "" {
		for _, s := range []string{"Downloads", "Descargas", "Desktop", "Escritorio", "Documents", "Documentos", filepath.Join("OneDrive", "Desktop"), filepath.Join("OneDrive", "Escritorio"), filepath.Join("OneDrive", "Documentos")} {
			roots = append(roots, filepath.Join(home, s))
		}
	}
	return roots
}

func isOVA(p string) bool {
	e := strings.ToLower(filepath.Ext(p))
	return e == ".ova" || e == ".ovf"
}

// findOVAs busca (sin bajar más de 3 niveles) los .ova/.ovf de esas carpetas.
func findOVAs(roots []string) []ovaFile {
	seen := map[string]bool{}
	res := []ovaFile{}
	deadline := time.Now().Add(3 * time.Second)
	for _, root := range roots {
		root = filepath.Clean(root)
		if st, err := os.Stat(root); err != nil || !st.IsDir() {
			continue
		}
		base := strings.Count(root, string(os.PathSeparator))
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil || time.Now().After(deadline) {
				return fs.SkipDir
			}
			if d.IsDir() {
				if strings.Count(p, string(os.PathSeparator))-base >= 3 || (p != root && strings.HasPrefix(d.Name(), ".")) {
					return fs.SkipDir
				}
				return nil
			}
			if !isOVA(p) || seen[strings.ToLower(p)] {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return nil
			}
			seen[strings.ToLower(p)] = true
			res = append(res, ovaFile{Path: p, Name: d.Name(), Size: info.Size(), ModTime: info.ModTime()})
			return nil
		})
	}
	sort.Slice(res, func(i, j int) bool { return res[i].ModTime.After(res[j].ModTime) })
	if len(res) > 40 {
		res = res[:40]
	}
	return res
}

var reSuggested = regexp.MustCompile(`Suggested VM name "([^"]+)"`)

func checkOVAPath(p string) (string, error) {
	p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
	switch {
	case p == "":
		return "", errors.New("elige un archivo .ova")
	case !filepath.IsAbs(p):
		return "", errors.New("indica la ruta completa del archivo (por ejemplo C:\\Users\\alumno\\Downloads\\practica.ova)")
	case !isOVA(p):
		return "", errors.New("el archivo debe ser .ova o .ovf")
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", errors.New("no encuentro ese archivo")
	}
	return p, nil
}

func handleOVA(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{"ok": true, "files": findOVAs(ovaRoots()), "roots": ovaRoots()})
		return
	}
	var c struct {
		Action string `json:"action"` // info | import
		Path   string `json:"path"`
		Name   string `json:"name"`
		Folder string `json:"folder"`
		DryRun bool   `json:"dryRun"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	p, err := checkOVAPath(c.Path)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	if c.Action == "info" {
		out, err := vbox("import", p, "--dry-run")
		if err != nil {
			errJSON(w, errors.New("VirtualBox no puede leer ese archivo: "+friendly(err).Error()), nil)
			return
		}
		name := ""
		if m := reSuggested.FindStringSubmatch(out); m != nil {
			name = m[1]
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name})
		return
	}
	name := strings.TrimSpace(c.Name)
	switch {
	case name == "":
		errJSON(w, errors.New("ponle un nombre a la máquina"), nil)
		return
	case len([]rune(name)) > 80 || strings.ContainsAny(name, badNameChars) || strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) || strings.HasSuffix(name, "."):
		errJSON(w, errors.New("el nombre no es válido (máx. 80 caracteres, sin \\ / : * ? \" < > |)"), nil)
		return
	}
	if list, err := listVMs(); err == nil {
		for _, v := range list {
			if strings.EqualFold(v.Name, name) {
				errJSON(w, errors.New("ya existe una máquina llamada «"+v.Name+"»: elige otro nombre"), nil)
				return
			}
		}
	}
	a := []string{"import", p, "--vsys", "0", "--vmname", name}
	if f := strings.TrimSpace(c.Folder); f != "" {
		if !filepath.IsAbs(f) {
			errJSON(w, errors.New("la carpeta de destino debe ser una ruta completa"), nil)
			return
		}
		if st, err := os.Stat(f); err != nil || !st.IsDir() {
			errJSON(w, errors.New("la carpeta de destino no existe"), nil)
			return
		}
		if dirWritable(f, false) == wNo {
			errJSON(w, errors.New("tu usuario no puede escribir en la carpeta de destino"), nil)
			return
		}
		a = append(a, "--basefolder", f)
	}
	modMu.Lock()
	defer modMu.Unlock()
	runPlan(w, [][]string{a}, "", c.DryRun)
}

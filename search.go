package main

// Búsqueda de VBoxManage por nombre de archivo en las unidades del equipo.

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

type searchHit struct {
	Path    string `json:"path"`
	Version string `json:"version,omitempty"`
	Valid   bool   `json:"valid"`
	Error   string `json:"error,omitempty"`
}

type searchState struct {
	Running  bool        `json:"running"`
	Done     bool        `json:"done"`
	Stopped  bool        `json:"stopped"`
	Dirs     int         `json:"dirs"`
	Current  string      `json:"current"`
	Roots    []string    `json:"roots"`
	Hits     []searchHit `json:"hits"`
	Started  time.Time   `json:"started"`
	Elapsed  float64     `json:"elapsed"`
	TimedOut bool        `json:"timedOut"`
}

var (
	srchMu     sync.Mutex
	srch       = searchState{Hits: []searchHit{}, Roots: []string{}}
	srchCancel context.CancelFunc
)

const searchTimeout = 4 * time.Minute

// Carpetas que no merece la pena recorrer (enormes y sin VirtualBox).
var skipDirs = map[string]bool{
	"$recycle.bin": true, "system volume information": true, "winsxs": true, "node_modules": true,
	".git": true, "$windows.~bt": true, "$windows.~ws": true, "windows.old": true, ".cache": true,
}

// En Linux/macOS, sistemas de archivos virtuales que cuelgan de la raíz.
var skipUnixRoot = map[string]bool{"/proc": true, "/sys": true, "/dev": true, "/run": true, "/snap": true, "/tmp": false}

func searchRoots(custom string) ([]string, error) {
	if strings.TrimSpace(custom) != "" {
		p := strings.Trim(strings.TrimSpace(custom), `"'`)
		if runtime.GOOS == "windows" {
			p = expandWinVars(p)
			if len(p) == 2 && p[1] == ':' {
				p += `\`
			}
		}
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			return nil, errors.New("esa carpeta no existe: " + p)
		}
		return []string{p}, nil
	}
	var roots []string
	seen := map[string]bool{}
	add := func(p string) {
		k := strings.ToLower(filepath.Clean(p))
		if p != "" && !seen[k] {
			if st, err := os.Stat(p); err == nil && st.IsDir() {
				seen[k] = true
				roots = append(roots, p)
			}
		}
	}
	// primero los sitios probables (rápido), luego las unidades completas
	for _, d := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramW6432"), os.Getenv("ProgramFiles(x86)"), "/usr", "/opt", "/Applications"} {
		add(d)
	}
	for _, d := range fixedDrives() {
		add(d)
	}
	return roots, nil
}

func startSearch(custom string) error {
	roots, err := searchRoots(custom)
	if err != nil {
		return err
	}
	srchMu.Lock()
	if srch.Running {
		srchMu.Unlock()
		return errors.New("ya hay una búsqueda en marcha")
	}
	ctx, cancel := context.WithTimeout(context.Background(), searchTimeout)
	srchCancel = cancel
	srch = searchState{Running: true, Roots: roots, Hits: []searchHit{}, Started: time.Now()}
	srchMu.Unlock()

	go func() {
		defer cancel()
		want := strings.ToLower(exeName())
		found := map[string]bool{}
		done := map[string]bool{} // raíces ya recorridas (para no repetirlas dentro de una unidad)
		for _, root := range roots {
			if ctx.Err() != nil {
				break
			}
			_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
				if ctx.Err() != nil {
					return filepath.SkipAll
				}
				if err != nil {
					if d != nil && d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
				if d.IsDir() {
					if p != root && done[strings.ToLower(filepath.Clean(p))] {
						return filepath.SkipDir
					}
					name := strings.ToLower(d.Name())
					if p != root && (skipDirs[name] || skipUnixRoot[p] ||
						(runtime.GOOS == "windows" && name == "windows" && filepath.Dir(p) == filepath.Clean(filepath.VolumeName(p)+`\`))) {
						return filepath.SkipDir
					}
					if d.Type()&fs.ModeSymlink != 0 {
						return filepath.SkipDir
					}
					srchMu.Lock()
					srch.Dirs++
					if srch.Dirs%50 == 0 {
						srch.Current = p
					}
					srchMu.Unlock()
					return nil
				}
				if strings.ToLower(d.Name()) == want && !found[strings.ToLower(p)] {
					found[strings.ToLower(p)] = true
					hit := searchHit{Path: p}
					if v, err := testVBox(p); err == nil {
						hit.Valid, hit.Version = true, v
					} else {
						hit.Error = err.Error()
					}
					srchMu.Lock()
					srch.Hits = append(srch.Hits, hit)
					srchMu.Unlock()
				}
				return nil
			})
			done[strings.ToLower(filepath.Clean(root))] = true
		}
		srchMu.Lock()
		srch.Running, srch.Done, srch.Current = false, true, ""
		srch.Elapsed = time.Since(srch.Started).Seconds()
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			srch.TimedOut = true
		}
		srchMu.Unlock()
	}()
	return nil
}

func handleSearch(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		srchMu.Lock()
		s := srch
		s.Hits = append([]searchHit{}, srch.Hits...)
		if s.Running {
			s.Elapsed = time.Since(s.Started).Seconds()
		}
		srchMu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true, "search": s})
	case http.MethodPost:
		var c struct {
			Action string `json:"action"`
			Folder string `json:"folder"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
			errJSON(w, errors.New("petición no válida"), nil)
			return
		}
		if c.Action == "stop" {
			srchMu.Lock()
			if srch.Running && srchCancel != nil {
				srch.Stopped = true
				srchCancel()
			}
			srchMu.Unlock()
			writeJSON(w, 200, map[string]any{"ok": true})
			return
		}
		if err := startSearch(c.Folder); err != nil {
			errJSON(w, err, nil)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		http.Error(w, "método", 405)
	}
}

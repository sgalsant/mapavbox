package main

// Actualizaciones: al arrancar, la página pregunta a /api/update si hay una release más
// nueva en GitHub. Si el usuario acepta, se descarga MapaVBox.exe, se comprueba (tamaño,
// cabecera de ejecutable de Windows y SHA-256 si la release publica MapaVBox.exe.sha256),
// se pone en el lugar del actual (el actual pasa a MapaVBox.exe.old) y se arranca. El
// proceso viejo suelta el puerto, espera a que el nuevo conteste y se cierra; si el nuevo
// no arranca, vuelve a poner el ejecutable de antes y sigue funcionando.
//
// Windows: un archivo descargado por el propio programa (no por el navegador) no lleva la
// «marca de la Web» (Zone.Identifier), así que SmartScreen no lo detiene, y se lanza con
// CreateProcess, no desde el Explorador. Se deja en la misma carpeta y con el mismo nombre
// que el actual, para que las reglas del centro que permiten esa ruta lo sigan permitiendo.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const updateRepo = "sgalsant/mapavbox"

func updateURL() string {
	if u := os.Getenv("MAPAVBOX_UPDATE_URL"); u != "" {
		return u
	}
	return "https://api.github.com/repos/" + updateRepo + "/releases/latest"
}

type relAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
	Size int64  `json:"size"`
}

type release struct {
	Tag       string     `json:"tag_name"`
	Name      string     `json:"name"`
	Body      string     `json:"body"`
	Page      string     `json:"html_url"`
	Published string     `json:"published_at"`
	Draft     bool       `json:"draft"`
	Pre       bool       `json:"prerelease"`
	Assets    []relAsset `json:"assets"`
}

func (r release) asset(name string) (relAsset, bool) {
	for _, a := range r.Assets {
		if strings.EqualFold(a.Name, name) {
			return a, true
		}
	}
	return relAsset{}, false
}

// newerVersion: ¿b es más nueva que a? Compara número a número («4.10» > «4.9»).
func newerVersion(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return y > x
		}
	}
	return false
}

var (
	updMu    sync.Mutex
	updCache *release
	updAt    time.Time
	updErr   error
)

func latestRelease(force bool) (*release, error) {
	updMu.Lock()
	defer updMu.Unlock()
	if !force && !updAt.IsZero() && time.Since(updAt) < time.Hour {
		return updCache, updErr
	}
	updCache, updErr = fetchRelease()
	updAt = time.Now()
	return updCache, updErr
}

func fetchRelease() (*release, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", updateURL(), nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MapaVBox/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, errors.New("no se pudo conectar con GitHub (¿hay Internet en este PC?)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub respondió %s", resp.Status)
	}
	var r release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&r); err != nil {
		return nil, errors.New("respuesta de GitHub no válida")
	}
	return &r, nil
}

// ---------- Descarga e instalación ----------

type updState struct {
	State string `json:"state"` // idle | downloading | verifying | restarting | error
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
	Error string `json:"error,omitempty"`
	Ver   string `json:"version,omitempty"`
}

var (
	updRun   sync.Mutex // una instalación a la vez
	updStMu  sync.Mutex
	updSt    = updState{State: "idle"}
	httpSrv  *http.Server
	listenOn int // puerto en el que escucha este MapaVBox
)

func setUpd(f func(s *updState)) {
	updStMu.Lock()
	f(&updSt)
	s := updSt
	updStMu.Unlock()
	b, _ := json.Marshal(map[string]any{"type": "update", "update": s})
	broadcast(string(b))
}

// exeWritable: ¿se puede escribir en la carpeta del ejecutable (sin administrador)?
func exeWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".mapavbox-prueba-*")
	if err != nil {
		return false
	}
	name := f.Name()
	f.Close()
	_ = os.Remove(name)
	return true
}

func currentExe() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return exe
}

// installUpdate descarga, comprueba, cambia el ejecutable y reinicia. Si algo falla antes
// del cambio, no toca nada; si el nuevo no arranca, vuelve a dejar el de antes.
func installUpdate(r *release) {
	if !updRun.TryLock() {
		return
	}
	defer updRun.Unlock()
	fail := func(err error) { setUpd(func(s *updState) { s.State, s.Error = "error", err.Error() }) }
	a, ok := r.asset("MapaVBox.exe")
	if !ok {
		fail(errors.New("esa versión no trae MapaVBox.exe"))
		return
	}
	ver := strings.TrimPrefix(r.Tag, "v")
	exe := currentExe()
	if exe == "" {
		fail(errors.New("no se sabe dónde está MapaVBox.exe"))
		return
	}
	dir := filepath.Dir(exe)
	target := exe
	if !exeWritable(dir) { // carpeta protegida: la versión nueva va a la carpeta de MapaVBox del usuario
		if err := os.MkdirAll(appDir(), 0o755); err != nil {
			fail(err)
			return
		}
		target = filepath.Join(appDir(), "MapaVBox.exe")
		dir = appDir()
	}
	setUpd(func(s *updState) { *s = updState{State: "downloading", Total: a.Size, Ver: ver} })

	tmp := filepath.Join(dir, "MapaVBox-"+ver+".descarga")
	sum, err := download(a.URL, tmp, a.Size)
	if err != nil {
		_ = os.Remove(tmp)
		fail(err)
		return
	}
	setUpd(func(s *updState) { s.State = "verifying" })
	if err := verifyDownload(r, tmp, sum, a.Size); err != nil {
		_ = os.Remove(tmp)
		fail(err)
		return
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(tmp, 0o755)
	}
	// cambiar: el que está en marcha se puede renombrar (no sobrescribir) en Windows
	old := target + ".old"
	hadOld := fileExists(target)
	if hadOld {
		_ = os.Remove(old)
		if err := os.Rename(target, old); err != nil {
			_ = os.Remove(tmp)
			fail(fmt.Errorf("no se pudo apartar la versión actual: %w", err))
			return
		}
	}
	if err := os.Rename(tmp, target); err != nil {
		if hadOld {
			_ = os.Rename(old, target)
		}
		_ = os.Remove(tmp)
		fail(fmt.Errorf("no se pudo poner la versión nueva: %w", err))
		return
	}
	setUpd(func(s *updState) { s.State = "restarting"; s.Done = s.Total })
	time.Sleep(600 * time.Millisecond) // que el aviso llegue a la página
	if err := restartInto(target); err != nil {
		// vuelta atrás: el ejecutable de antes a su sitio
		_ = os.Remove(target)
		if hadOld {
			_ = os.Rename(old, target)
		}
		fail(err)
	}
}

func download(url, dst string, size int64) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	req.Header.Set("User-Agent", "MapaVBox/"+version)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", errors.New("no se pudo descargar la versión nueva (¿hay Internet?)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return "", fmt.Errorf("la descarga falló: %s", resp.Status)
	}
	f, err := os.Create(dst)
	if err != nil {
		return "", fmt.Errorf("no se puede guardar la descarga: %w", err)
	}
	h := sha256.New()
	buf := make([]byte, 256<<10)
	var n int64
	last := time.Now()
	for {
		k, rerr := resp.Body.Read(buf)
		if k > 0 {
			if _, err := f.Write(buf[:k]); err != nil {
				f.Close()
				return "", err
			}
			h.Write(buf[:k])
			n += int64(k)
			if time.Since(last) > 300*time.Millisecond {
				last = time.Now()
				d := n
				setUpd(func(s *updState) { s.Done = d })
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			return "", errors.New("la descarga se cortó")
		}
		if n > 200<<20 {
			f.Close()
			return "", errors.New("la descarga es demasiado grande")
		}
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	setUpd(func(s *updState) { s.Done = n })
	return hex.EncodeToString(h.Sum(nil)), nil
}

// verifyDownload comprueba el tamaño, que sea un ejecutable y, si la release publica
// MapaVBox.exe.sha256, que la huella coincida.
func verifyDownload(r *release, p, sum string, size int64) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	if size > 0 && fi.Size() != size {
		return fmt.Errorf("la descarga está incompleta (%d de %d bytes)", fi.Size(), size)
	}
	if fi.Size() < 1<<20 {
		return errors.New("la descarga es demasiado pequeña para ser MapaVBox")
	}
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	head := make([]byte, 2)
	_, _ = io.ReadFull(f, head)
	f.Close()
	if runtime.GOOS == "windows" && !bytes.Equal(head, []byte("MZ")) {
		return errors.New("lo descargado no es un programa de Windows")
	}
	if a, ok := r.asset("MapaVBox.exe.sha256"); ok {
		want, err := fetchSmall(a.URL)
		if err != nil {
			return fmt.Errorf("no se pudo leer la huella SHA-256: %w", err)
		}
		w := strings.ToLower(strings.Fields(want + " x")[0])
		if w != sum {
			return errors.New("la huella SHA-256 no coincide: la descarga está dañada o no es la oficial")
		}
	}
	return nil
}

func fetchSmall(url string) (string, error) {
	c := http.Client{Timeout: 15 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return string(b), err
}

// restartInto suelta el puerto, arranca el ejecutable nuevo y espera a que conteste.
// Si contesta, este proceso termina. Si no, vuelve a escuchar y devuelve el error.
func restartInto(exe string) error {
	port := listenOn
	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = httpSrv.Shutdown(ctx)
		cancel()
		_ = httpSrv.Close()
	}
	cmd := exec.Command(exe, "-no-browser", "-updated-from", strconv.Itoa(os.Getpid()), "-port", strconv.Itoa(port))
	cmd.Dir = filepath.Dir(exe)
	hideConsoleOff(cmd) // con su propia consola, como al abrirlo a mano
	if err := cmd.Start(); err != nil {
		relisten(port)
		return fmt.Errorf("Windows no ha dejado arrancar la versión nueva (%v). Si el centro bloquea programas nuevos, pide al profesor que la permita", err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.After(25 * time.Second)
	t := time.NewTicker(400 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case err := <-exited:
			relisten(port)
			return fmt.Errorf("la versión nueva se cerró al arrancar (%v): sigues con la %s", err, version)
		case <-deadline:
			_ = cmd.Process.Kill()
			relisten(port)
			return fmt.Errorf("la versión nueva no ha contestado: sigues con la %s", version)
		case <-t.C:
			if alreadyRunning(port) {
				fmt.Println("Versión nueva en marcha. Esta ventana se cierra.")
				_ = cmd.Process.Release()
				time.Sleep(300 * time.Millisecond)
				os.Exit(0)
			}
		}
	}
}

// relisten vuelve a abrir el puerto tras un intento de actualización fallido.
func relisten(port int) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Println("No se puede volver a abrir el puerto:", err)
		return
	}
	addr := ln.Addr().String()
	httpSrv = &http.Server{Handler: guard(addr, routes()), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = httpSrv.Serve(ln) }()
}

// afterUpdate: arrancado por una actualización. Espera a que el proceso viejo suelte el
// puerto y luego borra el ejecutable de antes.
func listenAfterUpdate(port int) (net.Listener, error) {
	var last error
	for i := 0; i < 60; i++ {
		ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err == nil {
			return ln, nil
		}
		last = err
		time.Sleep(250 * time.Millisecond)
	}
	return nil, last
}

func cleanupOldExe() {
	exe := currentExe()
	if exe == "" {
		return
	}
	for i := 0; i < 20; i++ { // el viejo puede tardar un poco en cerrarse
		err := os.Remove(exe + ".old")
		if err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(time.Second)
	}
}

// ---------- /api/update ----------

func handleUpdate(w http.ResponseWriter, r *http.Request) {
	cfg := loadConfig()
	if r.Method == http.MethodGet {
		updStMu.Lock()
		st := updSt
		updStMu.Unlock()
		res := map[string]any{"ok": true, "current": version, "check": cfg.UpdateCheck != "off", "state": st, "exe": currentExe()}
		if cfg.UpdateCheck == "off" && r.URL.Query().Get("force") != "1" {
			writeJSON(w, 200, res)
			return
		}
		rel, err := latestRelease(r.URL.Query().Get("force") == "1")
		if err != nil {
			res["error"] = err.Error()
			writeJSON(w, 200, res)
			return
		}
		latest := strings.TrimPrefix(rel.Tag, "v")
		a, hasExe := rel.asset("MapaVBox.exe")
		_, hasSum := rel.asset("MapaVBox.exe.sha256")
		res["latest"] = latest
		res["newer"] = !rel.Draft && !rel.Pre && hasExe && newerVersion(version, latest)
		res["skipped"] = cfg.SkipVersion == latest
		res["notes"] = rel.Body
		res["page"] = rel.Page
		res["published"] = rel.Published
		res["size"] = a.Size
		res["sha256"] = hasSum
		res["inPlace"] = exeWritable(filepath.Dir(currentExe()))
		writeJSON(w, 200, res)
		return
	}
	var c struct {
		Action string `json:"action"` // install | skip | check
		On     bool   `json:"on"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	switch c.Action {
	case "install":
		rel, err := latestRelease(false)
		if err != nil {
			errJSON(w, err, nil)
			return
		}
		if !newerVersion(version, strings.TrimPrefix(rel.Tag, "v")) {
			errJSON(w, errors.New("ya tienes la última versión"), nil)
			return
		}
		go installUpdate(rel)
		writeJSON(w, 200, map[string]any{"ok": true})
	case "skip":
		rel, err := latestRelease(false)
		if err != nil {
			errJSON(w, err, nil)
			return
		}
		cfg.SkipVersion = strings.TrimPrefix(rel.Tag, "v")
		_ = saveConfig(cfg)
		writeJSON(w, 200, map[string]any{"ok": true})
	case "check":
		if c.On {
			cfg.UpdateCheck = ""
		} else {
			cfg.UpdateCheck = "off"
		}
		_ = saveConfig(cfg)
		writeJSON(w, 200, map[string]any{"ok": true})
	default:
		errJSON(w, errBadRequest, nil)
	}
}

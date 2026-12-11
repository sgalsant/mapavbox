// Capturar el tráfico de una tarjeta de red (nictrace de VirtualBox) en un .pcap
// con tamaño máximo, y verlo en vivo en Wireshark (leyendo el archivo mientras crece).
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	capDefaultMB = 50
	capMaxMB     = 1000
)

type capture struct {
	UUID     string    `json:"uuid"`
	VMName   string    `json:"vmName"`
	Slot     int       `json:"slot"`
	File     string    `json:"file"`
	MaxBytes int64     `json:"maxBytes"`
	Size     int64     `json:"size"`
	Started  time.Time `json:"started"`
	SeenLive bool      `json:"seenLive"`          // la máquina ha estado encendida durante la captura
	Restore  string    `json:"restore,omitempty"` // modo promiscuo al que volver al parar ("" = no tocar)
}

var promiscModes = map[string]bool{"deny": true, "allow-vms": true, "allow-all": true}

func promiscPlan(vm VM, slot int, mode string) []string {
	if isLive(vm.State) {
		return []string{"controlvm", vm.UUID, fmt.Sprintf("nicpromisc%d", slot), mode}
	}
	return []string{"modifyvm", vm.UUID, fmt.Sprintf("--nicpromisc%d", slot), mode}
}

var (
	capMu       sync.Mutex
	captures    = map[string]*capture{} // «uuid:adaptador»
	capMonitor  sync.Once
	reFileClean = regexp.MustCompile(`[^\p{L}\p{N}_.-]+`)
)

func captureDir() string {
	if d := os.Getenv("MAPAVBOX_CAPTURAS"); d != "" {
		return d
	}
	return filepath.Join(appDir(), "capturas")
}
func capKey(uuid string, slot int) string { return fmt.Sprintf("%s:%d", uuid, slot) }

// findWireshark busca Wireshark en las rutas habituales y en el PATH.
func findWireshark() string {
	if p := os.Getenv("MAPAVBOX_WIRESHARK"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		for _, env := range []string{"ProgramFiles", "ProgramW6432", "ProgramFiles(x86)"} {
			if d := os.Getenv(env); d != "" {
				p := filepath.Join(d, "Wireshark", "Wireshark.exe")
				if _, err := os.Stat(p); err == nil {
					return p
				}
			}
		}
	}
	for _, n := range []string{"Wireshark", "wireshark"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

type capFile struct {
	Name    string    `json:"name"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"modTime"`
	Active  bool      `json:"active"`
}

func captureStatus() map[string]any {
	capMu.Lock()
	act := []capture{}
	activeFiles := map[string]bool{}
	for _, c := range captures {
		act = append(act, *c)
		activeFiles[strings.ToLower(c.File)] = true
	}
	capMu.Unlock()
	sort.Slice(act, func(i, j int) bool { return act[i].Started.Before(act[j].Started) })
	files := []capFile{}
	if ents, err := os.ReadDir(captureDir()); err == nil {
		for _, e := range ents {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".pcap") {
				continue
			}
			info, err := e.Info()
			if err != nil {
				continue
			}
			p := filepath.Join(captureDir(), e.Name())
			files = append(files, capFile{e.Name(), p, info.Size(), info.ModTime(), activeFiles[strings.ToLower(p)]})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].ModTime.After(files[j].ModTime) })
	if len(files) > 40 {
		files = files[:40]
	}
	return map[string]any{"ok": true, "active": act, "files": files, "dir": captureDir(), "wireshark": findWireshark()}
}

func broadcastCaptures() {
	b, _ := json.Marshal(map[string]any{"type": "capture", "status": captureStatus()})
	broadcast(string(b))
}

// runPlanResult ejecuta un plan (con copia previa) y devuelve también si salió bien.
func runPlanResult(w http.ResponseWriter, plan [][]string, vm VM, label string, dry bool) bool {
	rec := httptest.NewRecorder()
	runPlanBackup(rec, plan, vm, label, dry)
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
	var out struct {
		OK bool `json:"ok"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return out.OK
}

func traceOffPlan(vm VM, slot int) [][]string {
	if isLive(vm.State) {
		return [][]string{{"controlvm", vm.UUID, fmt.Sprintf("nictrace%d", slot), "off"}}
	}
	return [][]string{{"modifyvm", vm.UUID, fmt.Sprintf("--nictrace%d", slot), "off"}}
}

func handleCapture(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, 200, captureStatus())
		return
	}
	var c struct {
		Action string `json:"action"` // start | stop | wireshark | folder
		UUID   string `json:"uuid"`
		Slot   int    `json:"slot"`
		MaxMB  int    `json:"maxMB"`
		// Modo promiscuo durante la captura ("" = no cambiarlo) y si se vuelve al anterior al parar
		Promisc        string `json:"promisc"`
		RestorePromisc bool   `json:"restorePromisc"`
		File           string `json:"file"`
		DryRun         bool   `json:"dryRun"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	switch c.Action {
	case "folder":
		dir := captureDir()
		_ = os.MkdirAll(dir, 0o755)
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			cmd = exec.Command("explorer.exe", dir)
		case "darwin":
			cmd = exec.Command("open", dir)
		default:
			cmd = exec.Command("xdg-open", dir)
		}
		if err := cmd.Start(); err != nil {
			errJSON(w, err, nil)
			return
		}
		go func() { _ = cmd.Wait() }()
		writeJSON(w, 200, map[string]any{"ok": true, "folder": dir})
		return
	case "wireshark":
		openWireshark(w, c.File)
		return
	}
	id, ok := vmID(c.UUID)
	if !ok || c.Slot < 1 || c.Slot > 36 {
		errJSON(w, errBadRequest, nil)
		return
	}
	vm, err := vmInfo(id)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	key := capKey(vm.UUID, c.Slot)
	switch c.Action {
	case "start":
		var nic *NIC
		for i := range vm.NICs {
			if vm.NICs[i].Slot == c.Slot {
				nic = &vm.NICs[i]
			}
		}
		switch {
		case nic == nil || nic.Type == "none":
			errJSON(w, errors.New("ese adaptador no existe"), nil)
			return
		case !vm.Writable:
			errJSON(w, errors.New("tu usuario no puede modificar esta máquina: "+vm.ReadOnlyWhy), nil)
			return
		case !(isOff(vm.State) || isLive(vm.State) || vm.State == "saved"):
			errJSON(w, errors.New("la máquina está cambiando de estado: espera un momento"), nil)
			return
		}
		capMu.Lock()
		_, busy := captures[key]
		capMu.Unlock()
		if busy {
			errJSON(w, errors.New("ya se está capturando el tráfico de ese adaptador"), nil)
			return
		}
		mb := c.MaxMB
		if mb == 0 {
			mb = capDefaultMB
		}
		if mb < 1 || mb > capMaxMB {
			errJSON(w, fmt.Errorf("el tamaño máximo debe estar entre 1 y %d MB", capMaxMB), nil)
			return
		}
		name := fmt.Sprintf("%s-adap%d-%s.pcap", strings.Trim(reFileClean.ReplaceAllString(vm.Name, "_"), "_."), c.Slot, time.Now().Format("20060102-150405"))
		file := filepath.Join(captureDir(), name)
		if !c.DryRun {
			if err := os.MkdirAll(captureDir(), 0o755); err != nil {
				errJSON(w, fmt.Errorf("no se puede crear la carpeta de capturas: %v", err), nil)
				return
			}
		}
		var plan [][]string
		restore := ""
		if c.Promisc != "" {
			if !promiscModes[c.Promisc] {
				errJSON(w, errors.New("modo promiscuo no válido"), nil)
				return
			}
			cur := nic.Promisc
			if cur == "" {
				cur = "deny"
			}
			if c.Promisc != cur {
				plan = append(plan, promiscPlan(vm, c.Slot, c.Promisc))
				if c.RestorePromisc {
					restore = cur
				}
			}
		}
		if isLive(vm.State) {
			plan = append(plan,
				[]string{"controlvm", vm.UUID, fmt.Sprintf("nictracefile%d", c.Slot), file},
				[]string{"controlvm", vm.UUID, fmt.Sprintf("nictrace%d", c.Slot), "on"})
		} else {
			plan = append(plan, []string{"modifyvm", vm.UUID, fmt.Sprintf("--nictrace%d", c.Slot), "on", fmt.Sprintf("--nictracefile%d", c.Slot), file})
		}
		modMu.Lock()
		okRun := runPlanResult(w, plan, vm, fmt.Sprintf("Captura de tráfico · adaptador %d", c.Slot), c.DryRun)
		modMu.Unlock()
		if okRun && !c.DryRun {
			capMu.Lock()
			captures[key] = &capture{UUID: vm.UUID, VMName: vm.Name, Slot: c.Slot, File: file, MaxBytes: int64(mb) << 20, Started: time.Now(), SeenLive: isLive(vm.State), Restore: restore}
			capMu.Unlock()
			startCaptureMonitor()
			broadcastCaptures()
		}
	case "stop":
		capMu.Lock()
		cur, active := captures[key]
		capMu.Unlock()
		if !active && !c.DryRun {
			// también sirve para apagar una captura que quedó activada en la configuración
			on := false
			for _, n := range vm.NICs {
				if n.Slot == c.Slot && n.Trace {
					on = true
				}
			}
			if !on {
				errJSON(w, errors.New("ese adaptador no está capturando"), nil)
				return
			}
		}
		modMu.Lock()
		plan := traceOffPlan(vm, c.Slot)
		if active && cur.Restore != "" {
			plan = append(plan, promiscPlan(vm, c.Slot, cur.Restore))
		}
		okRun := runPlanResult(w, plan, vm, fmt.Sprintf("Parar captura · adaptador %d", c.Slot), c.DryRun)
		modMu.Unlock()
		if okRun && !c.DryRun {
			capMu.Lock()
			delete(captures, key)
			capMu.Unlock()
			broadcastCaptures()
		}
	default:
		errJSON(w, errBadRequest, nil)
	}
}

// stopCapture la para desde el vigilante (límite alcanzado o máquina apagada).
func stopCapture(c *capture, reason string) {
	vm, err := vmInfo(c.UUID)
	if err == nil {
		plan := traceOffPlan(vm, c.Slot)
		if c.Restore != "" {
			plan = append(plan, promiscPlan(vm, c.Slot, c.Restore))
		}
		modMu.Lock()
		for _, a := range plan {
			_, _ = vbox(a...)
		}
		modMu.Unlock()
	}
	capMu.Lock()
	delete(captures, capKey(c.UUID, c.Slot))
	capMu.Unlock()
	b, _ := json.Marshal(map[string]any{"type": "capture", "stopped": map[string]any{"vmName": c.VMName, "slot": c.Slot, "reason": reason, "file": c.File}, "status": captureStatus()})
	broadcast(string(b))
}

// startCaptureMonitor vigila el tamaño de cada captura y si la máquina se apaga.
func startCaptureMonitor() {
	capMonitor.Do(func() {
		go func() {
			// El tamaño se mira 4 veces por segundo para no pasarse mucho del máximo;
			// si la máquina se ha apagado, cada 3 s; la página se actualiza cada 2 s.
			tick, pending := 0, false
			for {
				time.Sleep(250 * time.Millisecond)
				tick++
				capMu.Lock()
				list := make([]*capture, 0, len(captures))
				for _, c := range captures {
					list = append(list, c)
				}
				capMu.Unlock()
				changed := false
				for _, c := range list {
					if st, err := os.Stat(c.File); err == nil && st.Size() != c.Size {
						capMu.Lock()
						c.Size = st.Size()
						capMu.Unlock()
						changed = true
					}
					if c.Size >= c.MaxBytes {
						stopCapture(c, fmt.Sprintf("ha llegado al tamaño máximo (%d MB)", c.MaxBytes>>20))
						continue
					}
					if tick%12 == 0 {
						if vm, err := vmInfo(c.UUID); err == nil {
							if isLive(vm.State) {
								c.SeenLive = true
							} else if c.SeenLive {
								stopCapture(c, "la máquina se ha apagado")
							}
						}
					}
				}
				pending = pending || changed
				if pending && tick%8 == 0 {
					pending = false
					broadcastCaptures()
				}
			}
		}()
	})
}

// cleanupCaptures al arrancar: una captura que quedó activada (MapaVBox se cerró)
// se apaga si la máquina está apagada, o se vuelve a vigilar si está encendida.
func cleanupCaptures() {
	list, err := listVMs()
	if err != nil {
		return
	}
	dir := strings.ToLower(filepath.Clean(captureDir())) + string(os.PathSeparator)
	for _, b := range list {
		vm, err := vmInfo(b.UUID)
		if err != nil {
			continue
		}
		for _, n := range vm.NICs {
			if !n.Trace || !strings.HasPrefix(strings.ToLower(filepath.Clean(n.TraceFile)), dir) {
				continue
			}
			if isLive(vm.State) {
				capMu.Lock()
				captures[capKey(vm.UUID, n.Slot)] = &capture{UUID: vm.UUID, VMName: vm.Name, Slot: n.Slot, File: n.TraceFile, MaxBytes: capDefaultMB << 20, Started: time.Now(), SeenLive: true}
				capMu.Unlock()
				startCaptureMonitor()
			} else if vm.Writable {
				modMu.Lock()
				_, _ = vbox("modifyvm", vm.UUID, fmt.Sprintf("--nictrace%d", n.Slot), "off")
				modMu.Unlock()
			}
		}
	}
}

// openWireshark abre un .pcap de la carpeta de capturas. Si la captura sigue activa,
// Wireshark lo recibe en vivo por su entrada estándar mientras el archivo crece.
func openWireshark(w http.ResponseWriter, file string) {
	ws := findWireshark()
	if ws == "" {
		errJSON(w, errors.New("no encuentro Wireshark en este PC. Instálalo (wireshark.org) o abre el .pcap desde la carpeta de capturas"), nil)
		return
	}
	file = filepath.Clean(file)
	dir := strings.ToLower(filepath.Clean(captureDir())) + string(os.PathSeparator)
	if !strings.HasPrefix(strings.ToLower(file), dir) || !strings.HasSuffix(strings.ToLower(file), ".pcap") {
		errJSON(w, errBadRequest, nil)
		return
	}
	active := func() bool {
		capMu.Lock()
		defer capMu.Unlock()
		for _, c := range captures {
			if strings.EqualFold(c.File, file) {
				return true
			}
		}
		return false
	}
	if !active() {
		if _, err := os.Stat(file); err != nil {
			errJSON(w, errors.New("ese archivo ya no existe"), nil)
			return
		}
		cmd := exec.Command(ws, file)
		if err := cmd.Start(); err != nil {
			errJSON(w, fmt.Errorf("no se pudo abrir Wireshark: %v", err), nil)
			return
		}
		go func() { _ = cmd.Wait() }()
		writeJSON(w, 200, map[string]any{"ok": true, "live": false})
		return
	}
	cmd := exec.Command(ws, "-k", "-i", "-") // -k: empezar ya · -i -: leer de la entrada estándar
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		errJSON(w, fmt.Errorf("no se pudo abrir Wireshark: %v", err), nil)
		return
	}
	go tailTo(in, file, active)
	go func() { _ = cmd.Wait() }()
	writeJSON(w, 200, map[string]any{"ok": true, "live": true})
}

// tailTo copia el archivo a out desde el principio y sigue enviando lo que se
// añade mientras la captura esté activa (o hasta que el lector se cierre).
func tailTo(out io.WriteCloser, file string, active func() bool) {
	defer out.Close()
	var f *os.File
	for {
		var err error
		if f, err = os.Open(file); err == nil {
			break
		}
		if !active() { // la máquina no llegó a arrancar
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				return // Wireshark cerrado
			}
		}
		if err == io.EOF {
			if !active() {
				if n == 0 {
					return
				}
				continue // vaciar lo último
			}
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if err != nil {
			return
		}
	}
}

package main

// Mapas con nombre, control de encendido, CPU/RAM de las VMs y uso del anfitrión.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- Uso del anfitrión ----------

type hostSample struct {
	T   int64   `json:"t"`
	CPU float64 `json:"cpu"`
	Mem float64 `json:"mem"`
}

var (
	statMu   sync.Mutex
	statHist []hostSample
	memTotal uint64
	memAvail uint64
	statsOK  bool
)

func startSampler() {
	go func() {
		pi, pt, ok := cpuTimes()
		for {
			time.Sleep(time.Second)
			i, t, ok2 := cpuTimes()
			cpu := -1.0
			if ok && ok2 && t > pt {
				cpu = 100 * (1 - float64(i-pi)/float64(t-pt))
				if cpu < 0 {
					cpu = 0
				}
			}
			pi, pt, ok = i, t, ok2
			tot, av, mok := memInfo()
			statMu.Lock()
			statsOK = ok2 || mok
			if mok {
				memTotal, memAvail = tot, av
			}
			mem := -1.0
			if mok && tot > 0 {
				mem = 100 * float64(tot-av) / float64(tot)
			}
			statHist = append(statHist, hostSample{T: time.Now().Unix(), CPU: cpu, Mem: mem})
			if len(statHist) > 90 {
				statHist = statHist[len(statHist)-90:]
			}
			statMu.Unlock()
		}
	}()
}

func hostTotalMB() int {
	statMu.Lock()
	defer statMu.Unlock()
	return int(memTotal / (1024 * 1024))
}

type runningVM struct {
	UUID   string `json:"uuid"`
	Name   string `json:"name"`
	CPUs   int    `json:"cpus"`
	Memory int    `json:"memory"`
}

func handleHost(w http.ResponseWriter, r *http.Request) {
	statMu.Lock()
	hist := append([]hostSample{}, statHist...)
	res := map[string]any{
		"ok": true, "available": statsOK, "cores": runtime.NumCPU(),
		"memTotalMB": int(memTotal / (1024 * 1024)), "memAvailMB": int(memAvail / (1024 * 1024)),
		"history": hist,
	}
	statMu.Unlock()
	if r.URL.Query().Get("detail") == "1" {
		out, _ := vbox("list", "runningvms")
		list := parseListVMs(out)
		vms := make([]runningVM, len(list))
		var wg sync.WaitGroup
		for i, v := range list {
			wg.Add(1)
			go func(i int, name, id string) {
				defer wg.Done()
				vms[i] = runningVM{UUID: id, Name: name}
				if o, err := vbox("showvminfo", id, "--machinereadable"); err == nil {
					m := parseMachineReadable(o)
					vms[i].CPUs, _ = strconv.Atoi(m["cpus"])
					vms[i].Memory, _ = strconv.Atoi(m["memory"])
				}
			}(i, v[0], v[1])
		}
		wg.Wait()
		res["running"] = vms
	}
	writeJSON(w, 200, res)
}

// ---------- Mapas guardados ----------

var mapsMu sync.Mutex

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

// ---------- Ejecutar planes de comandos ----------

func runPlan(w http.ResponseWriter, plan [][]string, vmName string, dry bool) {
	var res []cmdResult
	for _, a := range plan {
		shown := append([]string{}, a...)
		for i, x := range shown {
			if reUUID.MatchString(x) && vmName != "" {
				shown[i] = vmName // más didáctico que el UUID
			}
		}
		cr := cmdResult{Cmd: cmdString(shown)}
		if !dry {
			out, err := vbox(a...)
			cr.Output = strings.TrimSpace(out)
			if err != nil {
				cr.Output = err.Error()
				res = append(res, cr)
				errJSON(w, friendly(err), res)
				return
			}
			cr.OK = true
		}
		res = append(res, cr)
	}
	if res == nil {
		res = []cmdResult{}
	}
	writeJSON(w, 200, map[string]any{"ok": true, "commands": res, "dryRun": dry})
}

var attachLabel = map[string]string{"nat": "NAT", "natnetwork": "Red NAT", "intnet": "Red interna", "bridged": "Puente", "hostonly": "Solo-anfitrión", "null": "No conectado", "none": "quitar tarjeta"}

// runPlanBackup guarda una copia del .vbox antes de ejecutar cambios reales.
func runPlanBackup(w http.ResponseWriter, plan [][]string, vm VM, action string, dry bool) {
	if !dry && len(plan) > 0 {
		if _, err := backupVM(vm, action); err != nil {
			errJSON(w, fmt.Errorf("%v. Por seguridad no se ha cambiado nada", err), nil)
			return
		}
	}
	runPlan(w, plan, vm.Name, dry)
}

// friendly traduce los errores más habituales de VBoxManage.
func friendly(err error) error {
	s := err.Error()
	switch {
	case isAccessError(s):
		return fmt.Errorf("permiso denegado: tu usuario «%s» no puede modificar los archivos necesarios (la máquina o sus discos están en una carpeta sin permiso de escritura, o la configuración la hizo otro usuario). Pide ayuda al profesor. Detalle: %s", currentUser().Name, s)
	case strings.Contains(s, "is already locked") || strings.Contains(s, "locked for a session"):
		return fmt.Errorf("la máquina está en uso (¿ventana de Configuración abierta en VirtualBox?). Ciérrala y vuelve a intentarlo. Detalle: %s", s)
	case strings.Contains(s, "not currently running"):
		return fmt.Errorf("la máquina no está encendida. Detalle: %s", s)
	case strings.Contains(s, "VERR_VMX") || strings.Contains(s, "VERR_SVM") || strings.Contains(s, "AMD-V") || strings.Contains(s, "VT-x"):
		return fmt.Errorf("no se puede usar la virtualización por hardware (VT-x/AMD-V): actívala en la BIOS o desactiva Hyper-V. Detalle: %s", s)
	case strings.Contains(s, "host networking interface") || strings.Contains(s, "VERR_INTNET_FLT_IF_NOT_FOUND"):
		return fmt.Errorf("no arranca porque una tarjeta en modo puente apunta a un adaptador que no existe en este PC: cámbiala en el mapa. Detalle: %s", s)
	case strings.Contains(s, "VERR_FILE_NOT_FOUND") || strings.Contains(s, "inaccessible"):
		return fmt.Errorf("falta algún archivo de la máquina (disco o ISO movido o borrado). Revísalo en VirtualBox. Detalle: %s", s)
	case strings.Contains(s, "NS_ERROR_FAILURE") && strings.Contains(s, "memory"):
		return fmt.Errorf("no hay memoria suficiente en el PC para arrancarla. Detalle: %s", s)
	}
	return err
}

// ---------- Encendido ----------

func handlePower(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	var c struct {
		UUID   string `json:"uuid"`
		Action string `json:"action"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil || !reUUID.MatchString(c.UUID) {
		errJSON(w, errors.New("petición no válida"), nil)
		return
	}
	id := strings.ToLower(c.UUID)
	var a []string
	switch c.Action {
	case "start":
		a = []string{"startvm", id, "--type", "gui"}
	case "headless":
		a = []string{"startvm", id, "--type", "headless"}
	case "acpi":
		a = []string{"controlvm", id, "acpipowerbutton"}
	case "poweroff", "pause", "resume", "savestate", "reset":
		a = []string{"controlvm", id, c.Action}
	case "discard":
		a = []string{"discardstate", id}
	default:
		errJSON(w, errors.New("acción no válida"), nil)
		return
	}
	vm, err := vmInfo(id)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	name, st := vm.Name, vm.State
	var pre string
	switch c.Action {
	case "start", "headless":
		if isLive(st) {
			pre = "la máquina ya está encendida"
		}
	case "acpi", "poweroff", "pause", "savestate", "reset":
		if !isLive(st) {
			pre = "la máquina no está encendida"
		}
	case "resume":
		if st != "paused" {
			pre = "la máquina no está en pausa"
		}
	case "discard":
		if st != "saved" {
			pre = "la máquina no tiene un estado guardado"
		}
	}
	if pre != "" {
		errJSON(w, errors.New(pre), nil)
		return
	}
	switch c.Action {
	case "start", "headless":
		if err := startBlocked(vm); err != nil {
			errJSON(w, err, nil)
			return
		}
	case "savestate", "discard":
		if !vm.Writable {
			errJSON(w, permError(vm, "guardar o descartar el estado de"), nil)
			return
		}
	}
	modMu.Lock()
	defer modMu.Unlock()
	runPlan(w, [][]string{a}, name, false)
}

// ---------- Traer la ventana de la VM al frente ----------

func handleFocus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	var c struct {
		UUID string `json:"uuid"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil || !reUUID.MatchString(c.UUID) {
		errJSON(w, errors.New("petición no válida"), nil)
		return
	}
	id := strings.ToLower(c.UUID)
	o, err := vbox("showvminfo", id, "--machinereadable")
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	m := parseMachineReadable(o)
	if !isLive(m["VMState"]) {
		errJSON(w, errors.New("la máquina no está encendida"), nil)
		return
	}
	how, err := focusVM(id, m["name"])
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "how": how})
}

// ---------- Nombre y descripción ----------

const badNameChars = `\\/:*?"<>|`

func handleInfo(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	var c struct {
		UUID   string `json:"uuid"`
		Name   string `json:"name"`
		Desc   string `json:"description"`
		DryRun bool   `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil || !reUUID.MatchString(c.UUID) {
		errJSON(w, errors.New("petición no válida"), nil)
		return
	}
	id := strings.ToLower(c.UUID)
	vm, err := vmInfo(id)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	name := strings.TrimSpace(c.Name)
	desc := strings.ReplaceAll(strings.TrimRight(c.Desc, " \t\r\n"), "\r\n", "\n")
	switch {
	case name == "":
		errJSON(w, errors.New("el nombre no puede estar vacío"), nil)
		return
	case len([]rune(name)) > 80:
		errJSON(w, errors.New("el nombre es demasiado largo (máximo 80 caracteres)"), nil)
		return
	case strings.ContainsAny(name, badNameChars) || strings.ContainsFunc(name, func(r rune) bool { return r < 32 }):
		errJSON(w, errors.New("el nombre no puede llevar ninguno de estos caracteres: \\ / : * ? \" < > |"), nil)
		return
	case strings.HasSuffix(name, "."):
		errJSON(w, errors.New("el nombre no puede terminar en punto"), nil)
		return
	case len([]rune(desc)) > 4000:
		errJSON(w, errors.New("la descripción es demasiado larga (máximo 4000 caracteres)"), nil)
		return
	case strings.ContainsRune(desc, 0):
		errJSON(w, errors.New("descripción no válida"), nil)
		return
	}
	renaming := name != vm.Name
	if renaming {
		if out, err := vbox("list", "vms"); err == nil {
			for _, v := range parseListVMs(out) {
				if v[1] != id && strings.EqualFold(v[0], name) {
					errJSON(w, fmt.Errorf("ya existe otra máquina llamada «%s»", v[0]), nil)
					return
				}
			}
		}
	}
	changed := renaming || desc != vm.Desc
	if changed && !isOff(vm.State) {
		errJSON(w, errors.New("el nombre y la descripción solo se pueden cambiar con la máquina apagada"), nil)
		return
	}
	if changed && !vm.Writable {
		errJSON(w, permError(vm, "renombrar o cambiar la descripción de"), nil)
		return
	}
	if renaming && vm.Folder != "" && dirWritable(filepath.Dir(vm.Folder), false) == wNo {
		errJSON(w, fmt.Errorf("tu usuario «%s» no puede renombrar «%s»: VirtualBox también renombra su carpeta y no tienes permiso de escritura en %s", currentUser().Name, vm.Name, filepath.Dir(vm.Folder)), nil)
		return
	}
	a := []string{"modifyvm", id}
	if renaming {
		a = append(a, "--name", name)
	}
	if desc != vm.Desc {
		a = append(a, "--description", desc)
	}
	var plan [][]string
	if len(a) > 2 {
		plan = append(plan, a)
	}
	modMu.Lock()
	defer modMu.Unlock()
	if !c.DryRun && renaming {
		clearPermCache()
	}
	act := "Descripción"
	if renaming {
		act = "Nombre «" + vm.Name + "» → «" + name + "»"
		if desc != vm.Desc {
			act += " y descripción"
		}
	}
	runPlanBackup(w, plan, vm, act, c.DryRun)
}

// ---------- CPU y RAM de la VM ----------

func handleHW(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	var c struct {
		UUID   string `json:"uuid"`
		CPUs   int    `json:"cpus"`
		Memory int    `json:"memory"`
		DryRun bool   `json:"dryRun"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil || !reUUID.MatchString(c.UUID) {
		errJSON(w, errors.New("petición no válida"), nil)
		return
	}
	id := strings.ToLower(c.UUID)
	vm, err := vmInfo(id)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	if !isOff(vm.State) {
		errJSON(w, errors.New("procesadores y memoria solo se pueden cambiar con la máquina apagada"), nil)
		return
	}
	if !vm.Writable {
		errJSON(w, permError(vm, "cambiar procesadores y memoria de"), nil)
		return
	}
	maxCPU := runtime.NumCPU()
	if c.CPUs < 1 || c.CPUs > maxCPU || c.CPUs > 64 {
		errJSON(w, fmt.Errorf("procesadores: entre 1 y %d (los que tiene este PC)", maxCPU), nil)
		return
	}
	maxMem := hostTotalMB()
	if maxMem <= 0 {
		maxMem = 1 << 20
	}
	if c.Memory < 4 || c.Memory > maxMem {
		errJSON(w, fmt.Errorf("memoria: entre 4 y %d MB (la RAM de este PC)", maxMem), nil)
		return
	}
	a := []string{"modifyvm", id}
	if c.CPUs != vm.CPUs {
		a = append(a, "--cpus", strconv.Itoa(c.CPUs))
		if c.CPUs > 1 {
			a = append(a, "--ioapic", "on") // obligatorio con más de un procesador
		}
	}
	if c.Memory != vm.Memory {
		a = append(a, "--memory", strconv.Itoa(c.Memory))
	}
	var plan [][]string
	if len(a) > 2 {
		plan = append(plan, a)
	}
	modMu.Lock()
	defer modMu.Unlock()
	runPlanBackup(w, plan, vm, fmt.Sprintf("Procesadores/RAM → %d vCPU, %d MB", c.CPUs, c.Memory), c.DryRun)
}

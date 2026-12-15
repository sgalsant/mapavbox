// Comprobar que el puerto del PC de un reenvío no lo use otra máquina ni otro
// programa (lo usan el editor de reenvíos y el arranque de una máquina).
package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// fwdUse: una regla que ya usa un puerto del PC (de qué máquina o Red NAT).
type fwdUse struct {
	UUID    string `json:"uuid,omitempty"`
	VMName  string `json:"vmName,omitempty"`
	Running bool   `json:"running,omitempty"`
	Rule    string `json:"rule"`
	Network string `json:"network,omitempty"`
}

var (
	usesMu    sync.Mutex
	usesCache map[int][]fwdUse
	usesAt    time.Time
)

// allForwardUses devuelve, por puerto TCP del PC, las reglas que lo usan en
// todas las máquinas registradas y en las Redes NAT. Se guarda 5 s para no
// lanzar un VBoxManage por máquina con cada tecla del formulario.
func allForwardUses() map[int][]fwdUse {
	usesMu.Lock()
	defer usesMu.Unlock()
	if usesCache != nil && time.Since(usesAt) < 5*time.Second {
		return usesCache
	}
	usesCache, usesAt = readForwardUses(), time.Now()
	return usesCache
}

func invalidateForwardUses() {
	usesMu.Lock()
	usesCache = nil
	usesMu.Unlock()
}

func readForwardUses() map[int][]fwdUse {
	res := map[int][]fwdUse{}
	out, err := vbox("list", "vms")
	if err != nil {
		return res
	}
	list := parseListVMs(out)
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for _, v := range list {
		wg.Add(1)
		go func(name, id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			o, err := vbox("showvminfo", id, "--machinereadable")
			if err != nil {
				return
			}
			m := parseMachineReadable(o)
			running := isLive(m["VMState"])
			mu.Lock()
			defer mu.Unlock()
			for _, f := range parseNatForwards(o) {
				if f.Proto == "tcp" {
					res[f.HostPort] = append(res[f.HostPort], fwdUse{UUID: strings.ToLower(id), VMName: name, Running: running, Rule: f.Name})
				}
			}
		}(v[0], v[1])
	}
	wg.Wait()
	for _, nn := range hostInfoCached().NatNets {
		for _, r := range nn.Rules {
			if r.Proto == "tcp" {
				res[r.HostPort] = append(res[r.HostPort], fwdUse{Rule: r.Name, Network: nn.Name})
			}
		}
	}
	return res
}

// hostPortFree prueba a ocupar el puerto un instante. Falla si lo usa otro
// programa (o una máquina encendida) y también si Windows lo tiene reservado
// (Hyper-V, WSL o Docker reservan rangos que netstat no muestra).
//
// Solo se prueba 127.0.0.1: escuchar en 0.0.0.0 haría saltar el aviso del
// Firewall de Windows, que un alumno sin administrador no puede contestar.
// Los programas que escuchan en todas las IP (0.0.0.0) se detectan
// intentando conectar: en local, un puerto cerrado responde al momento.
func hostPortFree(port int) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	_ = l.Close()
	if c, err := net.DialTimeout("tcp", addr, 300*time.Millisecond); err == nil {
		_ = c.Close()
		return errors.New("hay un programa escuchando en ese puerto")
	}
	return nil
}

// portProblem explica por qué no conviene usar el puerto del PC; "" si está libre.
// exceptUUID/exceptRule: la propia regla (para no avisar de sí misma).
func portProblem(port int, uses map[int][]fwdUse, exceptUUID, exceptRule string) string {
	return portProblemOpt(port, uses, exceptUUID, exceptRule, true)
}

// portProblemOpt: con checkFree=false no se prueba si el puerto está libre en el PC
// (al editar una regla sin cambiar su puerto, VirtualBox ya escucha en él).
func portProblemOpt(port int, uses map[int][]fwdUse, exceptUUID, exceptRule string, checkFree bool) string {
	for _, u := range uses[port] {
		if u.UUID != "" && u.UUID == exceptUUID && u.Rule == exceptRule {
			continue
		}
		switch {
		case u.Network != "":
			return fmt.Sprintf("el puerto %d ya lo usa la regla «%s» de la Red NAT «%s»", port, u.Rule, u.Network)
		case u.UUID == exceptUUID:
			return fmt.Sprintf("el puerto %d ya lo usa otra regla («%s») de esta misma máquina", port, u.Rule)
		default:
			est := "apagada"
			if u.Running {
				est = "encendida"
			}
			return fmt.Sprintf("el puerto %d ya lo usa la regla «%s» de la máquina «%s» (%s): si las dos están encendidas a la vez, solo una lo conseguirá", port, u.Rule, u.VMName, est)
		}
	}
	if !checkFree {
		return ""
	}
	if err := hostPortFree(port); err != nil {
		return fmt.Sprintf("el puerto %d del PC %s", port, busyWhy(port, uses))
	}
	return ""
}

// ---------- ¿Quién tiene el puerto? ----------

var (
	resMu    sync.Mutex
	resCache [][2]int
	resAt    time.Time
)

func reservedRanges() [][2]int {
	resMu.Lock()
	defer resMu.Unlock()
	if resAt.IsZero() || time.Since(resAt) > 30*time.Second {
		resCache, resAt = reservedTCPRanges(), time.Now()
	}
	return resCache
}

// portHolder dice qué tiene ocupado un puerto del PC: programas que escuchan en él
// (nombre y PID) o un rango que Windows reserva. vbox = lo tiene VirtualBox (una máquina).
type portHolder struct {
	Procs    []string `json:"procs,omitempty"` // «chrome.exe (PID 1234)»
	VBox     bool     `json:"vbox,omitempty"`
	Reserved string   `json:"reserved,omitempty"` // «50000-50059»
}

func isVBoxProc(n string) bool {
	n = strings.ToLower(n)
	return strings.HasPrefix(n, "virtualboxvm") || strings.HasPrefix(n, "vboxheadless") || strings.HasPrefix(n, "vboxsvc") || strings.HasPrefix(n, "virtualbox")
}

func holderOf(port int) portHolder {
	var h portHolder
	for _, pid := range tcpListeners(port) {
		n := processName(pid)
		switch {
		case n == "":
			h.Procs = append(h.Procs, fmt.Sprintf("un proceso del sistema o de otro usuario (PID %d)", pid))
		case isVBoxProc(n):
			h.VBox = true
			h.Procs = append(h.Procs, fmt.Sprintf("%s (PID %d)", n, pid))
		default:
			h.Procs = append(h.Procs, fmt.Sprintf("%s (PID %d)", n, pid))
		}
	}
	for _, r := range reservedRanges() {
		if port >= r[0] && port <= r[1] {
			h.Reserved = fmt.Sprintf("%d-%d", r[0], r[1])
			break
		}
	}
	return h
}

// busyWhy completa «el puerto N del PC …» explicando quién lo tiene.
func busyWhy(port int, uses map[int][]fwdUse) string {
	h := holderOf(port)
	switch {
	case h.VBox:
		for _, u := range uses[port] {
			if u.Running && u.VMName != "" {
				return fmt.Sprintf("lo tiene la máquina encendida «%s» (regla «%s»)", u.VMName, u.Rule)
			}
		}
		return "lo tiene VirtualBox (una máquina encendida lo está reenviando)"
	case len(h.Procs) > 0:
		return "lo está usando el programa " + strings.Join(h.Procs, " y ")
	case h.Reserved != "":
		return fmt.Sprintf("está reservado por Windows (rango %s; lo suelen reservar Hyper-V, WSL o Docker)", h.Reserved)
	}
	return "está ocupado por otro programa o reservado por Windows (Hyper-V, WSL o Docker reservan rangos de puertos)"
}

// fwdConflict es el estado de una regla de reenvío: con qué choca su puerto del PC.
type fwdConflict struct {
	Index  int    `json:"index"`
	Level  string `json:"level"` // error (no funcionará) | warn (puede fallar) | info
	Text   string `json:"text"`
	Holder string `json:"holder,omitempty"` // máquina o programa
}

// forwardConflicts revisa las reglas TCP de una máquina.
//   - Encendida: si el puerto lo tiene otro programa, la regla no funciona (VirtualBox no pudo ocuparlo).
//   - Apagada: si lo tiene otra máquina encendida o un programa, fallará al arrancar.
//   - Otras máquinas apagadas con el mismo puerto: aviso (solo una podrá estar encendida).
func forwardConflicts(vm VM) []fwdConflict {
	uses := allForwardUses()
	live := isLive(vm.State)
	var res []fwdConflict
	for i, f := range vm.Forwards {
		if f.Proto != "tcp" {
			continue
		}
		var others, runOthers []fwdUse
		for _, u := range uses[f.HostPort] {
			if u.UUID == vm.UUID && strings.EqualFold(u.Rule, f.Name) {
				continue
			}
			others = append(others, u)
			if u.Running || u.Network != "" {
				runOthers = append(runOthers, u)
			}
		}
		who := func(u fwdUse) string {
			if u.Network != "" {
				return fmt.Sprintf("la regla «%s» de la Red NAT «%s»", u.Rule, u.Network)
			}
			if u.UUID == vm.UUID {
				return fmt.Sprintf("otra regla de esta máquina («%s»)", u.Rule)
			}
			return fmt.Sprintf("la máquina encendida «%s» (regla «%s»)", u.VMName, u.Rule)
		}
		busy := hostPortFree(f.HostPort) != nil
		var h portHolder
		if busy {
			h = holderOf(f.HostPort)
		}
		prog := strings.Join(h.Procs, " y ")
		switch {
		case live && busy && len(h.Procs) > 0 && !h.VBox:
			res = append(res, fwdConflict{i, "error", fmt.Sprintf("No funciona: el puerto %d del PC lo tiene el programa %s, no VirtualBox", f.HostPort, prog), prog})
		case live && len(runOthers) > 0:
			res = append(res, fwdConflict{i, "warn", fmt.Sprintf("El puerto %d también lo usa %s: solo una de las dos lo consigue", f.HostPort, who(runOthers[0])), runOthers[0].VMName})
		case !live && len(runOthers) > 0:
			res = append(res, fwdConflict{i, "error", fmt.Sprintf("Al arrancar no funcionará: el puerto %d lo tiene %s", f.HostPort, who(runOthers[0])), runOthers[0].VMName})
		case !live && busy && len(h.Procs) > 0 && !h.VBox:
			res = append(res, fwdConflict{i, "error", fmt.Sprintf("Al arrancar no funcionará: el puerto %d del PC lo está usando el programa %s", f.HostPort, prog), prog})
		case busy && h.Reserved != "" && !h.VBox:
			res = append(res, fwdConflict{i, "error", fmt.Sprintf("Windows tiene reservado el puerto %d (rango %s, de Hyper-V, WSL o Docker): elige otro puerto del PC", f.HostPort, h.Reserved), "Windows"})
		case !live && busy && !h.VBox:
			res = append(res, fwdConflict{i, "error", fmt.Sprintf("Al arrancar no funcionará: el puerto %d del PC está ocupado", f.HostPort), ""})
		case len(others) > 0:
			names := []string{}
			for _, u := range others {
				if u.VMName != "" && u.UUID != vm.UUID {
					names = append(names, "«"+u.VMName+"»")
				}
			}
			if len(names) > 0 {
				res = append(res, fwdConflict{i, "info", fmt.Sprintf("El puerto %d también lo tiene %s (apagada): no las enciendas a la vez", f.HostPort, strings.Join(names, ", ")), ""})
			}
		}
	}
	return res
}

func handleForward(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID     string `json:"uuid"`
		Action   string `json:"action"` // suggest | check | startcheck | conflicts
		Name     string `json:"name"`   // regla que se está editando (no avisa de sí misma)
		HostPort int    `json:"hostPort"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	id, ok := vmID(c.UUID)
	if !ok {
		errJSON(w, errBadRequest, nil)
		return
	}
	vm, err := vmInfo(id)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	switch c.Action {
	case "suggest": // primer puerto del PC libre desde «hostPort» (de cualquier máquina, Red NAT o programa)
		base := c.HostPort
		if base < 1 || base > 65535 {
			errJSON(w, errBadRequest, nil)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "hostPort": suggestPort(base, allForwardUses(), vm.UUID)})

	case "check":
		if c.HostPort < 1 || c.HostPort > 65535 {
			writeJSON(w, 200, map[string]any{"ok": true, "problem": "el puerto debe estar entre 1 y 65535"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "problem": portProblem(c.HostPort, allForwardUses(), vm.UUID, c.Name)})

	case "conflicts": // estado de cada regla TCP (lo muestra el panel)
		writeJSON(w, 200, map[string]any{"ok": true, "conflicts": forwardConflicts(vm)})

	case "startcheck":
		// Antes de arrancar: ¿alguna de sus reglas choca con otra máquina encendida o con un programa?
		probs := []string{}
		if !isLive(vm.State) { // encendida ya tiene sus puertos
			uses := allForwardUses()
			for _, f := range vm.Forwards {
				if f.Via == "nat" && f.Proto == "tcp" {
					if p := startConflict(f, vm.UUID, uses); p != "" {
						probs = append(probs, p)
					}
				}
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "problems": probs})

	default:
		errJSON(w, errors.New("acción no válida"), nil)
	}
}

// suggestPort busca, desde base, el primer puerto que no use nadie (0 si no hay en 200 seguidos).
func suggestPort(base int, uses map[int][]fwdUse, uuid string) int {
	for p := base; p < base+200 && p <= 65535; p++ {
		if portProblem(p, uses, uuid, "") == "" {
			return p
		}
	}
	return 0
}

// startConflict: con la máquina apagada, ¿podrá VirtualBox ocupar el puerto de la regla al arrancar?
func startConflict(f PortFwd, uuid string, uses map[int][]fwdUse) string {
	for _, u := range uses[f.HostPort] {
		if u.UUID != uuid && u.Running {
			return fmt.Sprintf("«%s» (puerto %d): lo tiene la máquina encendida «%s»", f.Name, f.HostPort, u.VMName)
		}
	}
	if hostPortFree(f.HostPort) != nil {
		return fmt.Sprintf("«%s» (puerto %d): %s", f.Name, f.HostPort, busyWhy(f.HostPort, uses))
	}
	return ""
}

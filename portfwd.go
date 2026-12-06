// Crear y quitar reglas de reenvío de puertos de NAT, comprobando antes que el
// puerto del PC no lo use otra máquina ni otro programa.
package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Servicios con puerto sugerido: base en el PC y puerto en la máquina.
var fwdServices = map[string]struct {
	Name      string
	HostBase  int
	GuestPort int
}{
	"ssh":   {"ssh", 2222, 22},
	"http":  {"http", 8080, 80},
	"https": {"https", 8443, 443},
}

var reFwdName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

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
	if err := hostPortFree(port); err != nil {
		return fmt.Sprintf("el puerto %d del PC está ocupado por otro programa o reservado por Windows (Hyper-V, WSL o Docker reservan rangos de puertos)", port)
	}
	return ""
}

// suggestPort busca, desde base, el primer puerto que no use nadie.
func suggestPort(base int, uses map[int][]fwdUse, uuid string) int {
	for p := base; p < base+200 && p <= 65535; p++ {
		if portProblem(p, uses, uuid, "") == "" {
			return p
		}
	}
	return 0
}

// natSlots devuelve los adaptadores de la máquina conectados a NAT.
func natSlots(vm VM) []int {
	var s []int
	for _, n := range vm.NICs {
		if n.Type == "nat" {
			s = append(s, n.Slot)
		}
	}
	return s
}

func handleForward(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID      string `json:"uuid"`
		Action    string `json:"action"` // suggest | add | remove | startcheck
		Service   string `json:"service"`
		Name      string `json:"name"`
		Slot      int    `json:"slot"`
		HostPort  int    `json:"hostPort"`
		GuestPort int    `json:"guestPort"`
		DryRun    bool   `json:"dryRun"`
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
	case "suggest":
		svc, ok := fwdServices[c.Service]
		if !ok {
			errJSON(w, errors.New("servicio no válido"), nil)
			return
		}
		uses := allForwardUses()
		name := svc.Name
		for i := 2; hasRule(vm, name); i++ {
			name = fmt.Sprintf("%s%d", svc.Name, i)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "name": name, "hostPort": suggestPort(svc.HostBase, uses, vm.UUID), "guestPort": svc.GuestPort, "slots": natSlots(vm)})

	case "check":
		if c.HostPort < 1 || c.HostPort > 65535 {
			writeJSON(w, 200, map[string]any{"ok": true, "problem": "el puerto debe estar entre 1 y 65535"})
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "problem": portProblem(c.HostPort, allForwardUses(), vm.UUID, "")})

	case "startcheck":
		// Antes de arrancar: ¿alguna de sus reglas choca con otra máquina encendida o con un programa?
		var probs []string
		if isLive(vm.State) { // ya está encendida: sus puertos los tiene ella misma
			writeJSON(w, 200, map[string]any{"ok": true, "problems": []string{}})
			return
		}
		uses := allForwardUses()
		for _, f := range vm.Forwards {
			if f.Via != "nat" || f.Proto != "tcp" {
				continue
			}
			if p := startConflict(f, vm.UUID, uses); p != "" {
				probs = append(probs, p)
			}
		}
		if probs == nil {
			probs = []string{}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "problems": probs})

	case "add", "remove":
		if !vm.Writable {
			errJSON(w, permError(vm, "cambiar el reenvío de puertos de"), nil)
			return
		}
		live := isLive(vm.State)
		if !live && !isOff(vm.State) {
			errJSON(w, fmt.Errorf("en estado «%s» VirtualBox no deja cambiar el reenvío de puertos: arráncala o descarta el estado guardado", vm.State), nil)
			return
		}
		if !containsInt(natSlots(vm), c.Slot) {
			errJSON(w, fmt.Errorf("el adaptador %d no está conectado a NAT: el reenvío de puertos solo se puede configurar en adaptadores NAT", c.Slot), nil)
			return
		}
		var rule string
		var act string
		if c.Action == "add" {
			switch {
			case !reFwdName.MatchString(c.Name):
				errJSON(w, errors.New("el nombre de la regla solo puede llevar letras sin tildes, números, «-» y «_» (máximo 40)"), nil)
				return
			case hasRule(vm, c.Name):
				errJSON(w, fmt.Errorf("la máquina ya tiene una regla llamada «%s»", c.Name), nil)
				return
			case c.HostPort < 1 || c.HostPort > 65535 || c.GuestPort < 1 || c.GuestPort > 65535:
				errJSON(w, errors.New("los puertos deben estar entre 1 y 65535"), nil)
				return
			}
			if p := portProblem(c.HostPort, allForwardUses(), vm.UUID, ""); p != "" {
				errJSON(w, errors.New(p+". Elige otro puerto del PC"), nil)
				return
			}
			// Siempre en 127.0.0.1: solo este PC puede entrar, no el resto del aula.
			rule = fmt.Sprintf("%s,tcp,127.0.0.1,%d,,%d", c.Name, c.HostPort, c.GuestPort)
			act = fmt.Sprintf("Reenvío «%s»: %d → %d", c.Name, c.HostPort, c.GuestPort)
		} else {
			if !hasNatRule(vm, c.Name, c.Slot) {
				errJSON(w, fmt.Errorf("el adaptador %d no tiene ninguna regla llamada «%s»", c.Slot, c.Name), nil)
				return
			}
			act = fmt.Sprintf("Quitar reenvío «%s»", c.Name)
		}
		var a []string
		switch {
		case live && c.Action == "add":
			a = []string{"controlvm", id, fmt.Sprintf("natpf%d", c.Slot), rule}
		case live:
			a = []string{"controlvm", id, fmt.Sprintf("natpf%d", c.Slot), "delete", c.Name}
		case c.Action == "add":
			a = []string{"modifyvm", id, fmt.Sprintf("--natpf%d", c.Slot), rule}
		default:
			a = []string{"modifyvm", id, fmt.Sprintf("--natpf%d", c.Slot), "delete", c.Name}
		}
		modMu.Lock()
		defer modMu.Unlock()
		if !c.DryRun {
			defer invalidateForwardUses()
		}
		runPlanBackup(w, [][]string{a}, vm, act, c.DryRun)

	default:
		errJSON(w, errors.New("acción no válida"), nil)
	}
}

// startConflict: con la máquina apagada, ¿podrá VirtualBox ocupar el puerto de la regla al arrancar?
func startConflict(f PortFwd, uuid string, uses map[int][]fwdUse) string {
	for _, u := range uses[f.HostPort] {
		if u.UUID != uuid && u.Running {
			return fmt.Sprintf("«%s» (puerto %d): lo tiene la máquina encendida «%s»", f.Name, f.HostPort, u.VMName)
		}
	}
	if hostPortFree(f.HostPort) != nil {
		return fmt.Sprintf("«%s» (puerto %d): lo usa otro programa del PC o Windows lo tiene reservado", f.Name, f.HostPort)
	}
	return ""
}

func hasRule(vm VM, name string) bool {
	for _, f := range vm.Forwards {
		if f.Via == "nat" && strings.EqualFold(f.Name, name) {
			return true
		}
	}
	return false
}

func hasNatRule(vm VM, name string, slot int) bool {
	for _, f := range vm.Forwards {
		if f.Via == "nat" && f.Slot == slot && f.Name == name {
			return true
		}
	}
	return false
}

func containsInt(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

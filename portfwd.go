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

func handleForward(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID     string `json:"uuid"`
		Action   string `json:"action"` // suggest | check | startcheck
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
		return fmt.Sprintf("«%s» (puerto %d): lo usa otro programa del PC o Windows lo tiene reservado", f.Name, f.HostPort)
	}
	return ""
}

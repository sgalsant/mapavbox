// Encendido/apagado de las máquinas y ventana al frente.
package main

import (
	"errors"
	"net/http"
)

func handlePower(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID   string `json:"uuid"`
		Action string `json:"action"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	id, ok := vmID(c.UUID)
	if !ok {
		errJSON(w, errBadRequest, nil)
		return
	}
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

func handleFocus(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID string `json:"uuid"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	id, ok := vmID(c.UUID)
	if !ok {
		errJSON(w, errBadRequest, nil)
		return
	}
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

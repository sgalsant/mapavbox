// Quitar máquinas de VirtualBox (conservando o borrando sus archivos) y volver a registrarlas.
package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func handleVMReg(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID   string `json:"uuid"`
		Action string `json:"action"` // unregister | delete | register
		Cfg    string `json:"cfg"`
		DryRun bool   `json:"dryRun"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	if c.Action == "register" { // deshacer «quitar de la lista»
		p := filepath.Clean(strings.TrimSpace(c.Cfg))
		if !filepath.IsAbs(p) || !strings.EqualFold(filepath.Ext(p), ".vbox") {
			errJSON(w, errBadRequest, nil)
			return
		}
		if _, err := os.Stat(p); err != nil {
			errJSON(w, errors.New("ya no existe el archivo de la máquina: "+p), nil)
			return
		}
		modMu.Lock()
		defer modMu.Unlock()
		runPlan(w, [][]string{{"registervm", p}}, "", c.DryRun)
		return
	}
	id, ok := vmID(c.UUID)
	if !ok {
		errJSON(w, errBadRequest, nil)
		return
	}
	vm, err := vmInfo(id)
	if err != nil && !vm.Inaccessible {
		errJSON(w, err, nil)
		return
	}
	if isLive(vm.State) || !(isOff(vm.State) || vm.State == "saved" || vm.Inaccessible) {
		errJSON(w, errors.New("apaga la máquina antes de quitarla"), nil)
		return
	}
	var a []string
	switch c.Action {
	case "unregister":
		a = []string{"unregistervm", vm.UUID}
	case "delete":
		if !vm.Writable {
			errJSON(w, errors.New("tu usuario no puede borrar los archivos de esta máquina: "+vm.ReadOnlyWhy), nil)
			return
		}
		a = []string{"unregistervm", vm.UUID, "--delete"}
	default:
		errJSON(w, errBadRequest, nil)
		return
	}
	modMu.Lock()
	defer modMu.Unlock()
	if !c.DryRun {
		// copia del .vbox: con «quitar de la lista» permite volver a registrarla tal cual
		if _, err := backupVM(vm, map[string]string{"unregister": "Quitar de VirtualBox", "delete": "Borrar la máquina"}[c.Action]); err != nil && c.Action == "unregister" {
			errJSON(w, err, nil)
			return
		}
	}
	runPlan(w, [][]string{a}, vm.Name, c.DryRun)
}

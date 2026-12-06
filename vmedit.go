// Edición de nombre, descripción, procesadores y memoria.
package main

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const badNameChars = `\\/:*?"<>|`

func handleInfo(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID   string `json:"uuid"`
		Name   string `json:"name"`
		Desc   string `json:"description"`
		DryRun bool   `json:"dryRun"`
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

func handleHW(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID   string `json:"uuid"`
		CPUs   int    `json:"cpus"`
		Memory int    `json:"memory"`
		DryRun bool   `json:"dryRun"`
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

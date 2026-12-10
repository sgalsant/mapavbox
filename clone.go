// Clonar máquinas (completo o enlazado), siempre con MAC nuevas para no repetirlas en la red.
package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const cloneBaseSnap = "Base para clones"

func handleClone(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID   string `json:"uuid"`
		Name   string `json:"name"`
		Mode   string `json:"mode"` // full | linked
		Folder string `json:"folder"`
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
	plan, changesSource, err := planClone(vm, c.Name, c.Mode, c.Folder)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	modMu.Lock()
	defer modMu.Unlock()
	if changesSource { // el clon enlazado necesita una instantánea en la original
		runPlanBackup(w, plan, vm, "Instantánea «"+cloneBaseSnap+"» para clonar", c.DryRun)
		return
	}
	runPlan(w, plan, vm.Name, c.DryRun)
}

func planClone(vm VM, name, mode, folder string) ([][]string, bool, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return nil, false, errors.New("ponle un nombre al clon")
	case len([]rune(name)) > 80:
		return nil, false, errors.New("el nombre es demasiado largo (máximo 80 caracteres)")
	case strings.ContainsAny(name, badNameChars) || strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) || strings.HasSuffix(name, "."):
		return nil, false, errors.New("el nombre no puede llevar \\ / : * ? \" < > | ni terminar en punto")
	case strings.EqualFold(name, vm.Name):
		return nil, false, errors.New("el clon necesita un nombre distinto al de la original")
	}
	if list, err := listVMs(); err == nil {
		for _, v := range list {
			if strings.EqualFold(v.Name, name) {
				return nil, false, errors.New("ya existe una máquina llamada «" + v.Name + "»")
			}
		}
	}
	if isLive(vm.State) {
		return nil, false, errors.New("apaga la máquina (o guarda su estado) antes de clonarla")
	}
	if len(vm.DisksMissing) > 0 {
		return nil, false, errors.New("a la máquina le faltan discos: no se puede clonar")
	}
	folder = strings.TrimSpace(folder)
	if folder != "" {
		if !filepath.IsAbs(folder) {
			return nil, false, errors.New("la carpeta de destino debe ser una ruta completa (por ejemplo C:\\Users\\alumno\\VirtualBox VMs)")
		}
		if st, err := os.Stat(folder); err != nil || !st.IsDir() {
			return nil, false, errors.New("la carpeta de destino no existe")
		}
		if dirWritable(folder, false) == wNo {
			return nil, false, errors.New("tu usuario no puede escribir en la carpeta de destino")
		}
	}
	a := []string{"clonevm", vm.UUID, "--name", name, "--register", "--mode", "machine"}
	if folder != "" {
		a = append(a, "--basefolder", folder)
	}
	switch mode {
	case "full":
		return [][]string{a}, false, nil
	case "linked":
		if !vm.Writable {
			return nil, false, errors.New("el clon enlazado necesita poder modificar la original (para su instantánea) y tu usuario no puede: usa un clon completo")
		}
		var cur string
		for _, s := range vm.Snapshots {
			if s.Current {
				cur = s.UUID
			}
		}
		if cur != "" {
			return [][]string{append(a, "--snapshot", cur, "--options", "link")}, false, nil
		}
		take := []string{"snapshot", vm.UUID, "take", cloneBaseSnap, "--description", "Creada por MapaVBox para hacer clones enlazados. No la borres mientras existan sus clones."}
		return [][]string{take, append(a, "--snapshot", cloneBaseSnap, "--options", "link")}, true, nil
	}
	return nil, false, errBadRequest
}

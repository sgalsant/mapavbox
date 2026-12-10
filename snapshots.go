// Instantáneas (snapshots) de VirtualBox: ver el árbol, tomar, restaurar y borrar.
package main

import (
	"errors"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type Snapshot struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	Desc    string `json:"description,omitempty"`
	Depth   int    `json:"depth"`
	Current bool   `json:"current,omitempty"`
}

var reSnapKey = regexp.MustCompile(`^SnapshotName((?:-\d+)*)$`)

// parseSnapshots lee el árbol de instantáneas de «showvminfo --machinereadable».
// VirtualBox numera los nodos así: SnapshotName (raíz), SnapshotName-1 (su primer hijo),
// SnapshotName-1-2 (segundo hijo de este)… Se devuelven en orden de recorrido en profundidad.
func parseSnapshots(m map[string]string) []Snapshot {
	type node struct {
		path []int
		s    Snapshot
	}
	var list []node
	for k, name := range m {
		g := reSnapKey.FindStringSubmatch(k)
		if g == nil {
			continue
		}
		var path []int
		for _, p := range strings.Split(strings.TrimPrefix(g[1], "-"), "-") {
			if p == "" {
				continue
			}
			n, _ := strconv.Atoi(p)
			path = append(path, n)
		}
		list = append(list, node{path, Snapshot{
			UUID: strings.ToLower(m["SnapshotUUID"+g[1]]), Name: name,
			Desc: m["SnapshotDescription"+g[1]], Depth: len(path),
		}})
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].path, list[j].path
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	cur := strings.ToLower(m["CurrentSnapshotUUID"])
	out := make([]Snapshot, 0, len(list))
	for _, n := range list {
		n.s.Current = n.s.UUID != "" && n.s.UUID == cur
		out = append(out, n.s)
	}
	return out
}

func handleSnapshot(w http.ResponseWriter, r *http.Request) {
	var c struct {
		UUID   string `json:"uuid"`
		Action string `json:"action"` // take | restore | delete
		Name   string `json:"name"`
		Desc   string `json:"description"`
		Snap   string `json:"snap"`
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
	plan, label, err := planSnapshot(vm, c.Action, c.Name, c.Desc, c.Snap)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	runPlanBackup(w, plan, vm, label, c.DryRun)
}

func planSnapshot(vm VM, action, name, desc, snap string) ([][]string, string, error) {
	if !vm.Writable {
		return nil, "", errors.New("tu usuario no puede modificar esta máquina: " + vm.ReadOnlyWhy)
	}
	st := vm.State
	busy := !(isOff(st) || isLive(st) || st == "saved")
	if busy {
		return nil, "", errors.New("la máquina está cambiando de estado: espera un momento")
	}
	find := func() (Snapshot, bool) {
		for _, s := range vm.Snapshots {
			if s.UUID == strings.ToLower(snap) {
				return s, true
			}
		}
		return Snapshot{}, false
	}
	switch action {
	case "take":
		name = strings.TrimSpace(name)
		desc = strings.TrimSpace(strings.ReplaceAll(desc, "\r\n", "\n"))
		switch {
		case name == "":
			return nil, "", errors.New("ponle un nombre a la instantánea")
		case len([]rune(name)) > 80 || len([]rune(desc)) > 2000:
			return nil, "", errors.New("el nombre (máx. 80) o la descripción (máx. 2000) son demasiado largos")
		case strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) || strings.ContainsRune(desc, 0):
			return nil, "", errors.New("el nombre no puede llevar caracteres de control")
		}
		for _, s := range vm.Snapshots {
			if strings.EqualFold(s.Name, name) {
				return nil, "", errors.New("ya hay una instantánea con ese nombre: elige otro para no confundirlas")
			}
		}
		a := []string{"snapshot", vm.UUID, "take", name}
		if desc != "" {
			a = append(a, "--description", desc)
		}
		return [][]string{a}, "Instantánea · tomar «" + name + "»", nil
	case "restore":
		s, ok := find()
		if !ok {
			return nil, "", errors.New("esa instantánea ya no existe: actualiza")
		}
		if isLive(st) {
			return nil, "", errors.New("apaga la máquina (o guarda su estado) antes de volver a una instantánea")
		}
		return [][]string{{"snapshot", vm.UUID, "restore", s.UUID}}, "Instantánea · restaurar «" + s.Name + "»", nil
	case "delete":
		s, ok := find()
		if !ok {
			return nil, "", errors.New("esa instantánea ya no existe: actualiza")
		}
		return [][]string{{"snapshot", vm.UUID, "delete", s.UUID}}, "Instantánea · borrar «" + s.Name + "»", nil
	}
	return nil, "", errBadRequest
}

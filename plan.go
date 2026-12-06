// Ejecución de planes de comandos VBoxManage (con copia de seguridad previa).
package main

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
)

var modMu sync.Mutex // serializa los cambios en VirtualBox

// runPlan ejecuta (o, con dry, solo describe) una lista de comandos VBoxManage.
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

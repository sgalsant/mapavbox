package main

// Copias de seguridad del archivo .vbox (el "manifiesto" de la máquina) antes de
// cada cambio, y restauración segura desde esas copias.

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const maxBackups = 30

type BackupMeta struct {
	ID      string `json:"id"`
	Time    string `json:"time"`
	Action  string `json:"action"`
	VMName  string `json:"vmName"`
	CfgFile string `json:"cfgFile"`
	Size    int64  `json:"size"`
}

func backupRoot() string { return filepath.Join(filepath.Dir(mapsFile()), "copias") }

func backupDirFor(uuid string) string { return filepath.Join(backupRoot(), uuid) }

// backupVM copia el .vbox actual de la VM. Si no puede, devuelve error y no se cambia nada.
func backupVM(vm VM, action string) (string, error) {
	if vm.CfgFile == "" {
		return "", errors.New("no se conoce el archivo de configuración de la máquina")
	}
	data, err := os.ReadFile(vm.CfgFile)
	if err != nil {
		return "", fmt.Errorf("no se pudo leer %s para hacer la copia de seguridad: %v", vm.CfgFile, err)
	}
	dir := backupDirFor(vm.UUID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("no se pudo crear la carpeta de copias %s: %v", dir, err)
	}
	now := time.Now()
	id := now.Format("2006-01-02_15-04-05.000")
	id = strings.ReplaceAll(id, ".", "-")
	file := filepath.Join(dir, id+".vbox")
	if err := os.WriteFile(file, data, 0o644); err != nil {
		return "", fmt.Errorf("no se pudo guardar la copia de seguridad: %v", err)
	}
	meta := BackupMeta{ID: id, Time: now.Format(time.RFC3339), Action: action, VMName: vm.Name, CfgFile: vm.CfgFile, Size: int64(len(data))}
	mb, _ := json.MarshalIndent(meta, "", "  ")
	if err := os.WriteFile(filepath.Join(dir, id+".json"), mb, 0o644); err != nil {
		_ = os.Remove(file)
		return "", fmt.Errorf("no se pudo guardar la copia de seguridad: %v", err)
	}
	pruneBackups(dir)
	return file, nil
}

func listBackups(uuid string) []BackupMeta {
	dir := backupDirFor(uuid)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []BackupMeta{}
	}
	var res []BackupMeta
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var m BackupMeta
		if json.Unmarshal(b, &m) != nil || m.ID == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, m.ID+".vbox")); err != nil {
			continue
		}
		res = append(res, m)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].ID > res[j].ID })
	if res == nil {
		res = []BackupMeta{}
	}
	return res
}

func pruneBackups(dir string) {
	list := listBackups(filepath.Base(dir))
	for i := maxBackups; i < len(list); i++ {
		_ = os.Remove(filepath.Join(dir, list[i].ID+".vbox"))
		_ = os.Remove(filepath.Join(dir, list[i].ID+".json"))
	}
}

// lastKnownName devuelve el nombre de la VM según su copia más reciente (útil si está inaccesible).
func lastKnownName(uuid string) string {
	if l := listBackups(uuid); len(l) > 0 {
		return l[0].VMName
	}
	return ""
}

func handleBackups(w http.ResponseWriter, r *http.Request) {
	id := strings.ToLower(r.URL.Query().Get("uuid"))
	if !reUUID.MatchString(id) {
		errJSON(w, errors.New("VM no válida"), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "backups": listBackups(id), "folder": backupDirFor(id)})
}

var reBackupID = func(s string) bool {
	if len(s) < 10 || len(s) > 40 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func copyFileAtomic(src, dst string) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	tmp := dst + ".mapavbox-tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(dst)
		if err2 := os.Rename(tmp, dst); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

// handleRestore: desregistra la VM, sustituye su .vbox por la copia y la vuelve a registrar.
// Si el registro falla, deja todo como estaba.
func handleRestore(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	var c struct {
		UUID string `json:"uuid"`
		ID   string `json:"id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil || !reUUID.MatchString(c.UUID) || !reBackupID(c.ID) {
		errJSON(w, errors.New("petición no válida"), nil)
		return
	}
	id := strings.ToLower(c.UUID)
	dir := backupDirFor(id)
	src := filepath.Join(dir, c.ID+".vbox")
	mb, err := os.ReadFile(filepath.Join(dir, c.ID+".json"))
	if err != nil || !fileExists(src) {
		errJSON(w, errors.New("no se encuentra esa copia de seguridad"), nil)
		return
	}
	var meta BackupMeta
	_ = json.Unmarshal(mb, &meta)

	modMu.Lock()
	defer modMu.Unlock()

	vm, vmErr := vmInfo(id)
	registered := vmErr == nil
	cfg := meta.CfgFile
	if registered && vm.CfgFile != "" {
		cfg = vm.CfgFile // la carpeta pudo cambiar al renombrar
		if !isOff(vm.State) {
			errJSON(w, errors.New("apaga la máquina (y descarta el estado guardado si lo tiene) antes de restaurar una copia"), nil)
			return
		}
		if !vm.Writable {
			errJSON(w, permError(vm, "restaurar"), nil)
			return
		}
	}
	if cfg == "" || !filepath.IsAbs(cfg) {
		errJSON(w, errors.New("no se sabe dónde está el archivo de la máquina"), nil)
		return
	}
	name := meta.VMName
	if registered && vm.Name != "" && !vm.Inaccessible {
		name = vm.Name
	}
	var res []cmdResult
	step := func(display string, args ...string) error {
		cr := cmdResult{Cmd: display}
		if len(args) > 0 {
			out, err := vbox(args...)
			cr.Output = strings.TrimSpace(out)
			if err != nil {
				cr.Output = err.Error()
				res = append(res, cr)
				return err
			}
		}
		cr.OK = true
		res = append(res, cr)
		return nil
	}
	// 1) copia del estado actual, por si hay que deshacer la restauración
	var safety string
	if fileExists(cfg) {
		cur := vm
		cur.UUID, cur.CfgFile = id, cfg
		if cur.Name == "" || cur.Inaccessible {
			cur.Name = name
		}
		s, err := backupVM(cur, "Estado antes de restaurar la copia del "+humanTime(meta.Time))
		if err != nil {
			errJSON(w, err, nil)
			return
		}
		safety = s
	}
	// 2) desregistrar (sin borrar nada)
	if err := step(cmdString([]string{"unregistervm", name}), "unregistervm", id); err != nil && registered && !vm.Inaccessible {
		errJSON(w, friendly(err), res)
		return
	}
	// 3) sustituir el .vbox
	disp := fmt.Sprintf("copiar %s → %s", src, cfg)
	if err := copyFileAtomic(src, cfg); err != nil {
		res = append(res, cmdResult{Cmd: disp, Output: err.Error()})
		_ = step(cmdString([]string{"registervm", cfg}), "registervm", cfg)
		errJSON(w, fmt.Errorf("no se pudo copiar la copia de seguridad: %v", err), res)
		return
	}
	res = append(res, cmdResult{Cmd: disp, OK: true})
	// 4) registrar de nuevo
	if err := step(cmdString([]string{"registervm", cfg}), "registervm", cfg); err != nil {
		if safety != "" {
			if copyFileAtomic(safety, cfg) == nil {
				_ = step(cmdString([]string{"registervm", cfg}), "registervm", cfg)
			}
		}
		errJSON(w, fmt.Errorf("VirtualBox no aceptó la copia (%v). Se ha dejado la máquina como estaba", err), res)
		return
	}
	clearPermCache()
	writeJSON(w, 200, map[string]any{"ok": true, "commands": res})
}

func humanTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Format("02/01/2006 15:04:05")
}

func handleOpenBackups(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST", 405)
		return
	}
	var c struct {
		UUID string `json:"uuid"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c)
	dir := backupRoot()
	if reUUID.MatchString(c.UUID) {
		dir = backupDirFor(strings.ToLower(c.UUID))
	}
	_ = os.MkdirAll(dir, 0o755)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		errJSON(w, err, nil)
		return
	}
	go func() { _ = cmd.Wait() }()
	writeJSON(w, 200, map[string]any{"ok": true, "folder": dir})
}

package main

// Comprobación de permisos: con una cuenta sin privilegios, lo habitual es que
// falle por no poder escribir en los archivos de la máquina virtual.

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type UserInfo struct {
	Name      string `json:"name"`
	Elevated  bool   `json:"elevated"`
	Known     bool   `json:"known"`
	MapsWrite bool   `json:"mapsWritable"`
}

var (
	userOnce sync.Once
	userInfo UserInfo
)

func currentUser() UserInfo {
	userOnce.Do(func() {
		if u, err := user.Current(); err == nil {
			userInfo.Name = u.Username
		} else if n := os.Getenv("USERNAME"); n != "" {
			userInfo.Name = n
		} else {
			userInfo.Name = os.Getenv("USER")
		}
		userInfo.Elevated, userInfo.Known = isElevated()
	})
	u := userInfo
	u.MapsWrite = dirWritable(filepath.Dir(mapsFile()), true) != wNo
	return u
}

type wState int

const (
	wYes wState = iota
	wNo
	wUnknown
)

var (
	permMu    sync.Mutex
	permCache = map[string]struct {
		s  wState
		at time.Time
	}{}
)

func cached(key string, f func() wState) wState {
	permMu.Lock()
	if c, ok := permCache[key]; ok && time.Since(c.at) < 30*time.Second {
		permMu.Unlock()
		return c.s
	}
	permMu.Unlock()
	s := f()
	permMu.Lock()
	permCache[key] = struct {
		s  wState
		at time.Time
	}{s, time.Now()}
	permMu.Unlock()
	return s
}

func clearPermCache() {
	permMu.Lock()
	permCache = map[string]struct {
		s  wState
		at time.Time
	}{}
	permMu.Unlock()
}

// fileWritable abre el archivo para escritura sin modificarlo.
func fileWritable(p string) wState {
	return cached("f:"+p, func() wState {
		f, err := os.OpenFile(p, os.O_WRONLY, 0)
		if err == nil {
			f.Close()
			return wYes
		}
		if os.IsPermission(err) {
			return wNo
		}
		return wUnknown // p. ej. archivo en uso por la VM encendida
	})
}

// dirWritable crea y borra un archivo temporal en la carpeta.
func dirWritable(d string, create bool) wState {
	return cached("d:"+d, func() wState {
		if create {
			_ = os.MkdirAll(d, 0o755)
		}
		f, err := os.CreateTemp(d, ".mapavbox-*.tmp")
		if err == nil {
			n := f.Name()
			f.Close()
			_ = os.Remove(n)
			return wYes
		}
		if os.IsPermission(err) {
			return wNo
		}
		return wUnknown
	})
}

var diskExt = map[string]bool{".vdi": true, ".vmdk": true, ".vhd": true, ".vhdx": true, ".hdd": true, ".qcow": true, ".qcow2": true, ".qed": true}

// checkVMPerms rellena los campos de permisos de la VM.
func checkVMPerms(vm *VM, m map[string]string) {
	vm.Writable = true
	cfg := m["CfgFile"]
	if cfg == "" || !filepath.IsAbs(cfg) {
		return
	}
	vm.Folder = filepath.Dir(cfg)
	var why []string
	if fileWritable(cfg) == wNo {
		why = append(why, "no puede escribir en su archivo de configuración")
	}
	if dirWritable(vm.Folder, false) == wNo {
		why = append(why, "no puede escribir en su carpeta")
	}
	if len(why) > 0 {
		vm.Writable = false
		vm.ReadOnlyWhy = strings.Join(why, " y ")
	}
	seen := map[string]bool{}
	for k, v := range m {
		if strings.Contains(k, "ImageUUID") || !filepath.IsAbs(v) || seen[v] {
			continue
		}
		if !diskExt[strings.ToLower(filepath.Ext(v))] {
			continue
		}
		seen[v] = true
		if _, err := os.Stat(v); err != nil {
			if os.IsPermission(err) {
				vm.DisksBlocked = append(vm.DisksBlocked, v)
			} else {
				vm.DisksMissing = append(vm.DisksMissing, v)
			}
			continue
		}
		if fileWritable(v) == wNo {
			vm.DisksBlocked = append(vm.DisksBlocked, v)
		}
	}
}

func permError(vm VM, what string) error {
	u := currentUser().Name
	return fmt.Errorf("tu usuario «%s» no puede %s «%s»: %s (%s). Pide al profesor permiso de escritura en esa carpeta o importa la máquina con tu usuario", u, what, vm.Name, vm.ReadOnlyWhy, vm.Folder)
}

func startBlocked(vm VM) error {
	if len(vm.DisksMissing) > 0 {
		return fmt.Errorf("no arrancará: falta el disco %s (¿se movió o se borró?)", vm.DisksMissing[0])
	}
	if len(vm.DisksBlocked) > 0 {
		return fmt.Errorf("tu usuario «%s» no tiene permiso de escritura en el disco %s, así que la máquina no puede arrancar. Pide al profesor que te dé permiso en esa carpeta", currentUser().Name, vm.DisksBlocked[0])
	}
	if !vm.Writable {
		return permError(vm, "arrancar")
	}
	return nil
}

func isAccessError(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "e_accessdenied") || strings.Contains(l, "verr_access_denied") ||
		strings.Contains(l, "access is denied") || strings.Contains(l, "acceso denegado") ||
		strings.Contains(l, "permission denied")
}

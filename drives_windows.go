//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	pGetLogicalDrives = k32.NewProc("GetLogicalDrives")
	pGetDriveTypeW    = k32.NewProc("GetDriveTypeW")
)

// fixedDrives devuelve las unidades locales (discos fijos), sin red ni USB/CD.
func fixedDrives() []string {
	mask, _, _ := pGetLogicalDrives.Call()
	var res []string
	for i := 2; i < 26; i++ { // desde C:
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		p, _ := syscall.UTF16PtrFromString(root)
		t, _, _ := pGetDriveTypeW.Call(uintptr(unsafe.Pointer(p)))
		if t == 3 { // DRIVE_FIXED
			res = append(res, root)
		}
	}
	return res
}

//go:build windows

package main

import "syscall"

// isHiddenFile: archivos con el atributo «oculto» de Windows.
func isHiddenFile(p string) bool {
	u, err := syscall.UTF16PtrFromString(p)
	if err != nil {
		return false
	}
	a, err := syscall.GetFileAttributes(u)
	return err == nil && a&syscall.FILE_ATTRIBUTE_HIDDEN != 0
}

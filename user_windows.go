//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// isElevated indica si el proceso se ejecuta con privilegios de administrador (UAC elevado).
func isElevated() (bool, bool) {
	p, err := syscall.GetCurrentProcess()
	if err != nil {
		return false, false
	}
	var t syscall.Token
	if err := syscall.OpenProcessToken(p, syscall.TOKEN_QUERY, &t); err != nil {
		return false, false
	}
	defer t.Close()
	var elev uint32
	var n uint32
	const tokenElevation = 20
	if err := syscall.GetTokenInformation(t, tokenElevation, (*byte)(unsafe.Pointer(&elev)), uint32(unsafe.Sizeof(elev)), &n); err != nil {
		return false, false
	}
	return elev != 0, true
}

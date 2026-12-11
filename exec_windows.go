//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// hideWindow evita que cada llamada a VBoxManage abra una consola.
func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// hideConsoleOff: el MapaVBox que abre «-mcp» lleva su propia consola visible
// (CREATE_NEW_CONSOLE), para que el usuario vea que está abierto y pueda cerrarlo.
func hideConsoleOff(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010}
}

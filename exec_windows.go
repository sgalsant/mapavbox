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

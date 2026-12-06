//go:build !windows

package main

import (
	"errors"
	"os/exec"
)

// En Linux se intenta con wmctrl (si está instalado).
func focusVM(uuid, name string) (string, error) {
	if p, err := exec.LookPath("wmctrl"); err == nil {
		if exec.Command(p, "-a", name+" [").Run() == nil {
			return "window", nil
		}
	}
	return "", errors.New("traer la ventana al frente solo está disponible en Windows (o en Linux con wmctrl)")
}

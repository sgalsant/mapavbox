//go:build !windows

package main

import (
	"errors"
	"os"
	"os/exec"
)

// Fuera de Windows no hay DPAPI: se guarda sin cifrar (solo legible por el usuario).
func protect(b []byte) ([]byte, error)   { return append([]byte{}, b...), nil }
func unprotect(b []byte) ([]byte, error) { return append([]byte{}, b...), nil }

func setClipboard(s string) error { return errors.New("portapapeles no disponible") }

func terminalName() string { return "terminal del sistema" }

// openTerminal: en Linux se intenta con x-terminal-emulator y PowerShell (pwsh).
func openTerminal(title, encoded string) (string, error) {
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		return "", errors.New("abrir SSH desde MapaVBox solo está disponible en Windows (o en Linux con PowerShell «pwsh»)")
	}
	term, err := exec.LookPath("x-terminal-emulator")
	if err != nil {
		return "", errors.New("no se encuentra un terminal (x-terminal-emulator)")
	}
	cmd := exec.Command(term, "-T", title, "-e", pwsh, "-NoExit", "-EncodedCommand", encoded)
	cmd.Env = os.Environ()
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait() }()
	return "window", nil
}

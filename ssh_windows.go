//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// writeLauncher crea un .cmd temporal que abre PowerShell con el script.
// No lleva contraseñas: como mucho, la ruta del token cifrado de un solo uso.
func writeLauncher(ps, encoded string) (string, error) {
	dir := filepath.Join(sshDir(), "tmp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "terminal-*.cmd")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString("@\"" + ps + "\" -NoLogo -NoExit -EncodedCommand " + encoded + " & exit\r\n")
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

var (
	crypt32             = syscall.NewLazyDLL("crypt32.dll")
	pCryptProtectData   = crypt32.NewProc("CryptProtectData")
	pCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
	pLocalFree          = k32.NewProc("LocalFree")
	pGlobalAlloc        = k32.NewProc("GlobalAlloc")
	pGlobalLock         = k32.NewProc("GlobalLock")
	pGlobalUnlock       = k32.NewProc("GlobalUnlock")
	pRtlMoveMemory      = k32.NewProc("RtlMoveMemory")
	pOpenClipboard      = u32.NewProc("OpenClipboard")
	pCloseClipboard     = u32.NewProc("CloseClipboard")
	pEmptyClipboard     = u32.NewProc("EmptyClipboard")
	pSetClipboardData   = u32.NewProc("SetClipboardData")
)

type dataBlob struct {
	cb uint32
	pb *byte
}

func blobOf(b []byte) *dataBlob {
	if len(b) == 0 {
		return &dataBlob{}
	}
	return &dataBlob{cb: uint32(len(b)), pb: &b[0]}
}

func (d *dataBlob) bytes() []byte {
	if d.pb == nil || d.cb == 0 {
		return nil
	}
	out := make([]byte, d.cb)
	copy(out, unsafe.Slice(d.pb, d.cb))
	return out
}

var entropy = []byte("MapaVBox-SSH")

// protect cifra con DPAPI: solo el mismo usuario de Windows puede descifrarlo.
func protect(b []byte) ([]byte, error) {
	var out dataBlob
	r, _, err := pCryptProtectData.Call(uintptr(unsafe.Pointer(blobOf(b))), 0, uintptr(unsafe.Pointer(blobOf(entropy))), 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer pLocalFree.Call(uintptr(unsafe.Pointer(out.pb)))
	return out.bytes(), nil
}

func unprotect(b []byte) ([]byte, error) {
	var out dataBlob
	r, _, err := pCryptUnprotectData.Call(uintptr(unsafe.Pointer(blobOf(b))), 0, uintptr(unsafe.Pointer(blobOf(entropy))), 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	if r == 0 {
		return nil, err
	}
	defer pLocalFree.Call(uintptr(unsafe.Pointer(out.pb)))
	return out.bytes(), nil
}

func setClipboard(s string) error {
	if r, _, err := pOpenClipboard.Call(0); r == 0 {
		return err
	}
	defer pCloseClipboard.Call()
	pEmptyClipboard.Call()
	if s == "" {
		return nil
	}
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return err
	}
	size := uintptr(len(u) * 2)
	h, _, err := pGlobalAlloc.Call(0x0002, size) // GMEM_MOVEABLE
	if h == 0 {
		return err
	}
	p, _, err := pGlobalLock.Call(h)
	if p == 0 {
		return err
	}
	pRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&u[0])), size)
	pGlobalUnlock.Call(h)
	if r, _, err := pSetClipboardData.Call(13, h); r == 0 { // CF_UNICODETEXT
		return err
	}
	return nil
}

func findWT() string {
	if p, err := exec.LookPath("wt.exe"); err == nil {
		return p
	}
	p := filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WindowsApps", "wt.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

func terminalName() string {
	if findWT() != "" {
		return "Windows Terminal (pestañas)"
	}
	return "PowerShell (ventana nueva)"
}

func findPowerShell() string {
	p := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	if p, err := exec.LookPath("powershell.exe"); err == nil {
		return p
	}
	return ""
}

// openTerminal abre PowerShell con el script: como pestaña en la ventana
// «MapaVBox» de Windows Terminal si está instalado, o en una ventana nueva.
func openTerminal(title, encoded string) (string, error) {
	ps := findPowerShell()
	if ps == "" {
		return "", errors.New("no se encuentra powershell.exe")
	}
	// Una línea de un .cmd admite unos 8191 caracteres: si el script no cabe,
	// se abre directamente una ventana de PowerShell.
	if wt := findWT(); wt != "" && len(ps)+len(encoded) < 7800 {
		// Windows Terminal 1.25 junta en una sola cadena entre comillas el
		// programa y sus argumentos («El sistema no puede encontrar el archivo»):
		// se le pasa un único argumento, un .cmd temporal que lanza PowerShell.
		if launcher, err := writeLauncher(ps, encoded); err == nil {
			t := strings.NewReplacer(";", ",", `"`, "'").Replace(title)
			cmd := exec.Command(wt, "-w", "MapaVBox", "new-tab", "--title", t, "--suppressApplicationTitle", launcher)
			if err := cmd.Start(); err == nil {
				go func() {
					_ = cmd.Wait()
					time.Sleep(time.Minute) // Terminal lo lee al abrir la pestaña
					_ = os.Remove(launcher)
				}()
				return "tab", nil
			}
			_ = os.Remove(launcher)
		}
	}
	cmd := exec.Command(ps, "-NoLogo", "-NoExit", "-EncodedCommand", encoded)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait() }()
	return "window", nil
}

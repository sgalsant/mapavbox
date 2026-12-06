//go:build windows

package main

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	u32                       = syscall.NewLazyDLL("user32.dll")
	pEnumWindows              = u32.NewProc("EnumWindows")
	pGetWindowTextW           = u32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW     = u32.NewProc("GetWindowTextLengthW")
	pIsWindowVisible          = u32.NewProc("IsWindowVisible")
	pGetWindowThreadProcessId = u32.NewProc("GetWindowThreadProcessId")
	pIsIconic                 = u32.NewProc("IsIconic")
	pShowWindow               = u32.NewProc("ShowWindow")
	pSetForegroundWindow      = u32.NewProc("SetForegroundWindow")
	pBringWindowToTop         = u32.NewProc("BringWindowToTop")
	pGetForegroundWindow      = u32.NewProc("GetForegroundWindow")
	pAttachThreadInput        = u32.NewProc("AttachThreadInput")
	pKeybdEvent               = u32.NewProc("keybd_event")
	pSetWindowPos             = u32.NewProc("SetWindowPos")
	pOpenProcess              = k32.NewProc("OpenProcess")
	pQueryFullProcessImageW   = k32.NewProc("QueryFullProcessImageNameW")
	pCloseHandle              = k32.NewProc("CloseHandle")
	pGetCurrentThreadId       = k32.NewProc("GetCurrentThreadId")

	enumMu    sync.Mutex
	enumWant  string
	enumFound uintptr
	enumCB    = syscall.NewCallback(enumProc)
)

func windowTitle(h uintptr) string {
	n, _, _ := pGetWindowTextLengthW.Call(h)
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+1)
	pGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func processExe(pid uint32) string {
	const queryLimited = 0x1000
	hp, _, _ := pOpenProcess.Call(queryLimited, 0, uintptr(pid))
	if hp == 0 {
		return ""
	}
	defer pCloseHandle.Call(hp)
	buf := make([]uint16, 1024)
	size := uint32(len(buf))
	r, _, _ := pQueryFullProcessImageW.Call(hp, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return ""
	}
	return strings.ToLower(filepath.Base(syscall.UTF16ToString(buf[:size])))
}

func enumProc(h, _ uintptr) uintptr {
	if v, _, _ := pIsWindowVisible.Call(h); v == 0 {
		return 1
	}
	title := windowTitle(h)
	if title == "" {
		return 1
	}
	var pid uint32
	pGetWindowThreadProcessId.Call(h, uintptr(unsafe.Pointer(&pid)))
	if processExe(pid) != "virtualboxvm.exe" {
		return 1
	}
	// Título típico: "Nombre [En ejecución] - Oracle VirtualBox" o "Nombre (Instantánea) [Running] - …"
	t := strings.ToLower(title)
	if strings.HasPrefix(t, enumWant+" [") || strings.HasPrefix(t, enumWant+" (") || t == enumWant {
		enumFound = h
		return 0
	}
	return 1
}

func findVMWindow(name string) uintptr {
	enumMu.Lock()
	defer enumMu.Unlock()
	enumWant, enumFound = strings.ToLower(strings.TrimSpace(name)), 0
	pEnumWindows.Call(enumCB, 0)
	return enumFound
}

func bringToFront(h uintptr) {
	if ic, _, _ := pIsIconic.Call(h); ic != 0 {
		pShowWindow.Call(h, 9) // SW_RESTORE
	} else {
		pShowWindow.Call(h, 5) // SW_SHOW
	}
	fg, _, _ := pGetForegroundWindow.Call()
	cur, _, _ := pGetCurrentThreadId.Call()
	fgThread, _, _ := pGetWindowThreadProcessId.Call(fg, 0)
	if fgThread != 0 && fgThread != cur {
		pAttachThreadInput.Call(cur, fgThread, 1)
		defer pAttachThreadInput.Call(cur, fgThread, 0)
	}
	const swpNoMoveSize = 0x0001 | 0x0002
	pSetWindowPos.Call(h, ^uintptr(0), 0, 0, 0, 0, swpNoMoveSize) // HWND_TOPMOST
	pSetWindowPos.Call(h, ^uintptr(1), 0, 0, 0, 0, swpNoMoveSize) // HWND_NOTOPMOST
	pBringWindowToTop.Call(h)
	pSetForegroundWindow.Call(h)
	if now, _, _ := pGetForegroundWindow.Call(); now != h {
		// Windows bloquea a veces el cambio de primer plano: pulsación virtual de Alt
		pKeybdEvent.Call(0x12, 0, 0, 0)
		pKeybdEvent.Call(0x12, 0, 2, 0)
		pSetForegroundWindow.Call(h)
	}
}

// focusVM pone en primer plano la ventana de la VM. Si la VM se arrancó sin
// ventana, intenta abrirle una con VirtualBoxVM --separate.
func focusVM(uuid, name string) (string, error) {
	if h := findVMWindow(name); h != 0 {
		bringToFront(h)
		return "window", nil
	}
	vm := filepath.Join(filepath.Dir(getVBox()), "VirtualBoxVM.exe")
	if !fileExists(vm) {
		return "", errors.New("no encuentro su ventana (¿se inició «sin ventana»?)")
	}
	cmd := exec.Command(vm, "--startvm", uuid, "--separate")
	if err := cmd.Start(); err != nil {
		return "", errors.New("no encuentro su ventana y no se pudo abrir una nueva: " + err.Error())
	}
	go func() { _ = cmd.Wait() }()
	for i := 0; i < 16; i++ {
		time.Sleep(500 * time.Millisecond)
		if h := findVMWindow(name); h != 0 {
			bringToFront(h)
			return "opened", nil
		}
	}
	return "opening", nil
}

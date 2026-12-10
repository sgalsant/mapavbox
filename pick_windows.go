//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const nativePicker = true

var (
	comdlg                = syscall.NewLazyDLL("comdlg32.dll")
	pGetOpenFileNameW     = comdlg.NewProc("GetOpenFileNameW")
	pCommDlgExtendedError = comdlg.NewProc("CommDlgExtendedError")
	sh32                  = syscall.NewLazyDLL("shell32.dll")
	pSHBrowseForFolderW   = sh32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDListW = sh32.NewProc("SHGetPathFromIDListW")
	ole32                 = syscall.NewLazyDLL("ole32.dll")
	pCoInitializeEx       = ole32.NewProc("CoInitializeEx")
	pCoTaskMemFree        = ole32.NewProc("CoTaskMemFree")
	pFindWindowW          = u32.NewProc("FindWindowW")
	pSendMessageW         = u32.NewProc("SendMessageW")
	pSetWindowTextW       = u32.NewProc("SetWindowTextW")

	pickMu      sync.Mutex
	folderCB    = syscall.NewCallback(folderProc)
	folderTitle *uint16 // título de la ventana de carpetas en curso (protegido por pickMu)
)

// OPENFILENAMEW (misma disposición en memoria que en C para 64 bits)
type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         uintptr
	hInstance         uintptr
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	Flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        uintptr
	dwReserved        uint32
	FlagsEx           uint32
}

type browseInfoW struct {
	hwndOwner      uintptr
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// pickNative abre la ventana estándar de Windows. ok=false si el usuario la cancela.
func pickNative(folder bool, title, start string, exts []string, what string) (string, bool, error) {
	pickMu.Lock()
	defer pickMu.Unlock()
	type res struct {
		p   string
		ok  bool
		err error
	}
	ch := make(chan res, 1)
	go func() {
		// Las ventanas comunes necesitan un hilo propio con COM en modo apartamento.
		runtime.LockOSThread() // sin Unlock: el hilo termina con la goroutine
		pCoInitializeEx.Call(0, 0x2|0x4)
		var r res
		if folder {
			r.p, r.ok, r.err = pickFolder(title, start)
		} else {
			r.p, r.ok, r.err = pickFile(title, start, exts, what)
		}
		ch <- r
	}()
	r := <-ch
	return r.p, r.ok, r.err
}

func utf16List(parts ...string) []uint16 { // «a\0b\0…\0\0»
	var s []uint16
	for _, p := range parts {
		s = append(s, utf16.Encode([]rune(p))...)
		s = append(s, 0)
	}
	return append(s, 0)
}

// raiseDialog trae al frente la ventana del diálogo en cuanto aparece (el navegador tiene el foco).
func raiseDialog(title string, stop <-chan struct{}) {
	cls, _ := syscall.UTF16PtrFromString("#32770")
	t, _ := syscall.UTF16PtrFromString(title)
	for i := 0; i < 100; i++ {
		select {
		case <-stop:
			return
		case <-time.After(50 * time.Millisecond):
		}
		if h, _, _ := pFindWindowW.Call(uintptr(unsafe.Pointer(cls)), uintptr(unsafe.Pointer(t))); h != 0 {
			bringToFront(h)
			return
		}
	}
}

func pickFile(title, start string, exts []string, what string) (string, bool, error) {
	var filter []uint16
	switch what {
	case "ova":
		filter = utf16List("Máquinas virtuales (*.ova; *.ovf)", "*.ova;*.ovf", "Todos los archivos (*.*)", "*.*")
	case "vboxmanage":
		filter = utf16List("VBoxManage.exe", "VBoxManage.exe", "Programas (*.exe)", "*.exe")
	default:
		filter = utf16List("Todos los archivos (*.*)", "*.*")
	}
	buf := make([]uint16, 32768)
	t, _ := syscall.UTF16PtrFromString(title)
	dir, _ := syscall.UTF16PtrFromString(start)
	ofn := openFileNameW{lpstrFilter: &filter[0], nFilterIndex: 1, lpstrFile: &buf[0], nMaxFile: uint32(len(buf)),
		lpstrInitialDir: dir, lpstrTitle: t,
		Flags: 0x1000 | 0x800 | 0x8 | 0x80000 | 0x4} // FILEMUSTEXIST|PATHMUSTEXIST|NOCHANGEDIR|EXPLORER|HIDEREADONLY
	ofn.lStructSize = uint32(unsafe.Sizeof(ofn))
	stop := make(chan struct{})
	go raiseDialog(title, stop)
	ret, _, _ := pGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	close(stop)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(buf)
	if ret == 0 {
		if code, _, _ := pCommDlgExtendedError.Call(); code != 0 {
			return "", false, fmt.Errorf("la ventana de Windows falló (código %#x)", code)
		}
		return "", false, nil
	}
	return syscall.UTF16ToString(buf), true, nil
}

func folderProc(hwnd, msg, lp, data uintptr) uintptr {
	if msg == 1 { // BFFM_INITIALIZED
		if folderTitle != nil {
			pSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(folderTitle)))
		}
		if data != 0 {
			pSendMessageW.Call(hwnd, 0x467, 1, data) // BFFM_SETSELECTIONW
		}
		bringToFront(hwnd)
	}
	return 0
}

func pickFolder(title, start string) (string, bool, error) {
	disp := make([]uint16, 260)
	t, _ := syscall.UTF16PtrFromString("Elige la carpeta y pulsa Aceptar")
	folderTitle, _ = syscall.UTF16PtrFromString(title)
	var initial *uint16
	if st, err := os.Stat(start); err == nil && st.IsDir() {
		initial, _ = syscall.UTF16PtrFromString(filepath.Clean(start))
	}
	bi := browseInfoW{pszDisplayName: &disp[0], lpszTitle: t,
		ulFlags: 0x1 | 0x10 | 0x40, // RETURNONLYFSDIRS | EDITBOX | NEWDIALOGSTYLE
		lpfn:    folderCB, lParam: uintptr(unsafe.Pointer(initial))}
	pidl, _, _ := pSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	runtime.KeepAlive(initial)
	runtime.KeepAlive(disp)
	if pidl == 0 {
		return "", false, nil
	}
	defer pCoTaskMemFree.Call(pidl)
	path := make([]uint16, 1024)
	if ok, _, _ := pSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&path[0]))); ok == 0 {
		return "", false, fmt.Errorf("esa ubicación no es una carpeta del disco")
	}
	p := syscall.UTF16ToString(path)
	return strings.TrimSpace(p), p != "", nil
}

// Comprobación en compilación: las estructuras miden lo mismo que en C (88/152 y 32/64 bytes).
var (
	_ = [1]int{}[unsafe.Sizeof(openFileNameW{})-88-16*(unsafe.Sizeof(uintptr(0))-4)]
	_ = [1]int{}[unsafe.Sizeof(browseInfoW{})-8*unsafe.Sizeof(uintptr(0))]
)

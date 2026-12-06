//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

var (
	k32                   = syscall.NewLazyDLL("kernel32.dll")
	pGetSystemTimes       = k32.NewProc("GetSystemTimes")
	pGlobalMemoryStatusEx = k32.NewProc("GlobalMemoryStatusEx")
)

type memStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

// cpuTimes devuelve tiempo ocioso y total acumulados (en unidades de 100 ns).
func cpuTimes() (idle, total uint64, ok bool) {
	var i, k, u syscall.Filetime
	r, _, _ := pGetSystemTimes.Call(uintptr(unsafe.Pointer(&i)), uintptr(unsafe.Pointer(&k)), uintptr(unsafe.Pointer(&u)))
	if r == 0 {
		return 0, 0, false
	}
	ft := func(f syscall.Filetime) uint64 { return uint64(f.HighDateTime)<<32 | uint64(f.LowDateTime) }
	// el tiempo de kernel ya incluye el ocioso
	return ft(i), ft(k) + ft(u), true
}

// memInfo devuelve memoria total y disponible en bytes.
func memInfo() (total, avail uint64, ok bool) {
	m := memStatusEx{}
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, _ := pGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		return 0, 0, false
	}
	return m.TotalPhys, m.AvailPhys, true
}

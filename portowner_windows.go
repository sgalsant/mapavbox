//go:build windows

package main

import (
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	iphlp                      = syscall.NewLazyDLL("iphlpapi.dll")
	pGetExtendedTcpTable       = iphlp.NewProc("GetExtendedTcpTable")
	pQueryFullProcessImageName = k32.NewProc("QueryFullProcessImageNameW")
)

// tcpListeners devuelve los PID que escuchan en ese puerto TCP (IPv4 e IPv6).
// GetExtendedTcpTable no necesita permisos de administrador.
func tcpListeners(port int) []int {
	var pids []int
	seen := map[int]bool{}
	for _, fam := range []struct {
		af, row, portOff, pidOff int
	}{{2, 24, 8, 20}, {23, 56, 20, 52}} { // AF_INET (MIB_TCPROW_OWNER_PID), AF_INET6 (MIB_TCP6ROW_OWNER_PID)
		var size uint32
		_, _, _ = pGetExtendedTcpTable.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(fam.af), 3, 0) // 3 = TCP_TABLE_OWNER_PID_LISTENER
		if size == 0 {
			continue
		}
		buf := make([]byte, size+4096)
		size = uint32(len(buf))
		r, _, _ := pGetExtendedTcpTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(fam.af), 3, 0)
		if r != 0 {
			continue
		}
		n := int(*(*uint32)(unsafe.Pointer(&buf[0])))
		for i := 0; i < n; i++ {
			off := 4 + i*fam.row
			if off+fam.row > len(buf) {
				break
			}
			v := *(*uint32)(unsafe.Pointer(&buf[off+fam.portOff]))
			p := int((v&0xff)<<8 | (v>>8)&0xff) // orden de red
			if p != port {
				continue
			}
			pid := int(*(*uint32)(unsafe.Pointer(&buf[off+fam.pidOff])))
			if !seen[pid] {
				seen[pid] = true
				pids = append(pids, pid)
			}
		}
	}
	return pids
}

// processName devuelve el nombre del ejecutable de un proceso ("" si no se puede leer:
// procesos del sistema o de otro usuario sin permisos de administrador).
func processName(pid int) string {
	switch pid {
	case 0:
		return ""
	case 4:
		return "System"
	}
	h, _, _ := pOpenProcess.Call(0x1000, 0, uintptr(pid)) // PROCESS_QUERY_LIMITED_INFORMATION
	if h == 0 {
		return ""
	}
	defer syscall.CloseHandle(syscall.Handle(h))
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if r, _, _ := pQueryFullProcessImageName.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return filepath.Base(syscall.UTF16ToString(buf[:n]))
}

// reservedTCPRanges lee los rangos de puertos que Windows reserva (Hyper-V, WSL, Docker…):
// «netsh interface ipv4 show excludedportrange protocol=tcp» funciona sin administrador.
func reservedTCPRanges() [][2]int {
	cmd := exec.Command("netsh", "interface", "ipv4", "show", "excludedportrange", "protocol=tcp")
	hideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var res [][2]int
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		a, e1 := strconv.Atoi(f[0])
		b, e2 := strconv.Atoi(f[1])
		if e1 == nil && e2 == nil && a > 0 && b >= a {
			res = append(res, [2]int{a, b})
		}
	}
	return res
}

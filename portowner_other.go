//go:build !windows

package main

import (
	"os"
	"strconv"
	"strings"
)

// Fuera de Windows (pruebas) se simula con MAPAVBOX_PORTOWNER="puerto:pid:nombre,…"
// y MAPAVBOX_PORTRESERVED="inicio-fin,…".

func fakeOwners() [][3]string {
	var res [][3]string
	for _, s := range strings.Split(os.Getenv("MAPAVBOX_PORTOWNER"), ",") {
		if f := strings.SplitN(strings.TrimSpace(s), ":", 3); len(f) == 3 {
			res = append(res, [3]string{f[0], f[1], f[2]})
		}
	}
	return res
}

func tcpListeners(port int) []int {
	var pids []int
	for _, o := range fakeOwners() {
		if o[0] == strconv.Itoa(port) {
			if pid, err := strconv.Atoi(o[1]); err == nil {
				pids = append(pids, pid)
			}
		}
	}
	return pids
}

func processName(pid int) string {
	for _, o := range fakeOwners() {
		if o[1] == strconv.Itoa(pid) {
			return o[2]
		}
	}
	return ""
}

func reservedTCPRanges() [][2]int {
	var res [][2]int
	for _, s := range strings.Split(os.Getenv("MAPAVBOX_PORTRESERVED"), ",") {
		if f := strings.SplitN(strings.TrimSpace(s), "-", 2); len(f) == 2 {
			a, e1 := strconv.Atoi(f[0])
			b, e2 := strconv.Atoi(f[1])
			if e1 == nil && e2 == nil {
				res = append(res, [2]int{a, b})
			}
		}
	}
	return res
}

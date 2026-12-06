package main

import (
	"net"
	"strconv"
	"strings"
	"testing"
)

// freeTestPort pide al sistema un puerto libre y lo suelta.
func freeTestPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()
	return p
}

func TestPortProblem(t *testing.T) {
	p := freeTestPort(t)
	if msg := portProblem(p, nil, "", ""); msg != "" {
		t.Fatalf("puerto libre %d marcado como ocupado: %s", p, msg)
	}

	// Ocupado por otro programa
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	busy := l.Addr().(*net.TCPAddr).Port
	if msg := portProblem(busy, nil, "", ""); !strings.Contains(msg, "otro programa") {
		t.Fatalf("puerto ocupado %d no detectado: %q", busy, msg)
	}

	// Usado por la regla de otra máquina (aunque esté apagada)
	uses := map[int][]fwdUse{p: {{UUID: "aaaa", VMName: "kali", Rule: "ssh"}}}
	if msg := portProblem(p, uses, "bbbb", ""); !strings.Contains(msg, "«kali»") {
		t.Fatalf("conflicto con otra máquina no detectado: %q", msg)
	}
	// …pero no avisa de la propia regla
	if msg := portProblem(p, uses, "aaaa", "ssh"); msg != "" {
		t.Fatalf("avisa de su propia regla: %q", msg)
	}
	// Red NAT
	uses = map[int][]fwdUse{p: {{Rule: "web", Network: "lab"}}}
	if msg := portProblem(p, uses, "", ""); !strings.Contains(msg, "Red NAT «lab»") {
		t.Fatalf("conflicto con Red NAT no detectado: %q", msg)
	}
}

func TestSuggestPortSkipsUsed(t *testing.T) {
	base := freeTestPort(t)
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(base+1)))
	if err != nil {
		t.Skip("no se pudo ocupar el puerto de prueba")
	}
	defer l.Close()
	uses := map[int][]fwdUse{base: {{UUID: "x", VMName: "otra", Rule: "ssh"}}}
	got := suggestPort(base, uses, "")
	if got == base || got == base+1 || got == 0 {
		t.Fatalf("suggestPort(%d) = %d: debía saltar %d (regla) y %d (programa)", base, got, base, base+1)
	}
}

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestToUTF8(t *testing.T) {
	cases := map[string][]byte{
		"Máquina":  {'M', 0xA0, 'q', 'u', 'i', 'n', 'a'}, // CP850
		"Máquina ": {'M', 0xE1, 'q', 'u', 'i', 'n', 'a', ' '},
	}
	for want, in := range cases {
		if got := toUTF8(in); got != want {
			t.Errorf("toUTF8(%v) = %q, quería %q", in, got, want)
		}
	}
	if toUTF8([]byte("ñandú")) != "ñandú" {
		t.Error("UTF-8 válido debe quedar igual")
	}
}

func TestParseMachineReadable(t *testing.T) {
	m := parseMachineReadable("name=\"A\"\ndescription=\"Línea 1\\nDice \\\"hola\\\"\"\nCfgFile=\"C:\\\\VMs\\\\A\\\\A.vbox\"\n\"SATA-0-0\"=\"d.vdi\"\nmemory=2048\n")
	want := map[string]string{"name": "A", "description": "Línea 1\nDice \"hola\"", "CfgFile": `C:\VMs\A\A.vbox`, "SATA-0-0": "d.vdi", "memory": "2048"}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s = %q, quería %q", k, m[k], v)
		}
	}
	m = parseMachineReadable("description=\"uno\ndos=3\ntres\"\nCfgFile=\"C:\\new\\x.vbox\"\nostype=\"x\"")
	if m["description"] != "uno\ndos=3\ntres" || m["ostype"] != "x" || m["CfgFile"] != `C:\new\x.vbox` {
		t.Errorf("descripción multilínea mal leída: %#v", m)
	}
}

func TestParseListAndBlocks(t *testing.T) {
	l := parseListVMs("\"Mi VM\" {11111111-1111-1111-1111-111111111111}\n\"<inaccessible>\" {22222222-2222-2222-2222-222222222222}\r\n")
	if len(l) != 2 || l[0][0] != "Mi VM" || l[1][1] != "22222222-2222-2222-2222-222222222222" {
		t.Errorf("parseListVMs: %v", l)
	}
	b := parseBlocks("Name:   eth0\nIPAddress: 1.2.3.4\n\nName: eth1\nStatus: Up\n")
	if len(b) != 2 || b[0]["IPAddress"] != "1.2.3.4" || b[1]["Status"] != "Up" {
		t.Errorf("parseBlocks: %v", b)
	}
}

func TestGuestProps(t *testing.T) {
	old := parseGuestProps("Name: /VirtualBox/GuestInfo/Net/0/V4/IP, value: 10.0.2.15, timestamp: 1, flags: \n")
	nuevo := parseGuestProps("/VirtualBox/GuestInfo/Net/0/V4/IP = '10.0.2.15' @ 2026-01-01\n")
	if old["/VirtualBox/GuestInfo/Net/0/V4/IP"] != "10.0.2.15" || nuevo["/VirtualBox/GuestInfo/Net/0/V4/IP"] != "10.0.2.15" {
		t.Errorf("guestproperty: %v %v", old, nuevo)
	}
	if normMAC("08:00:27:aa:bb:cc") != "080027AABBCC" {
		t.Error("normMAC")
	}
}

func TestForwards(t *testing.T) {
	out := "nic1=\"nat\"\nnatnet1=\"nat\"\nForwarding(0)=\"ssh,tcp,,2222,,22\"\nnic2=\"nat\"\nForwarding(0)=\"web,tcp,127.0.0.1,8080,,80\"\n"
	f := parseNatForwards(out)
	if len(f) != 2 || f[0].Slot != 1 || f[0].HostPort != 2222 || f[1].Slot != 2 || f[1].HostIP != "127.0.0.1" {
		t.Fatalf("parseNatForwards: %+v", f)
	}
	if !isSSH(f[0]) || isSSH(f[1]) {
		t.Error("isSSH")
	}
	r := parseNatNetRules("Name:   NatNetwork\nPort-forwarding (ipv4)\n        ssh:tcp:[]:2223:[10.0.2.4]:22\n\nName: Otra\n")
	if len(r["NatNetwork"]) != 1 || r["NatNetwork"][0].GuestIP != "10.0.2.4" {
		t.Errorf("parseNatNetRules: %v", r)
	}
}

func TestCmdString(t *testing.T) {
	got := cmdString([]string{"modifyvm", "Mi VM", "--description", "a\nb"})
	if got != `VBoxManage modifyvm "Mi VM" --description a\nb` {
		t.Errorf("cmdString = %s", got)
	}
}

func TestPowerShellHelpers(t *testing.T) {
	if psq("it's") != "'it''s'" {
		t.Error("psq")
	}
	if encodePS("A") != "QQA=" {
		t.Errorf("encodePS = %s", encodePS("A"))
	}
}

func TestNormalizeVBoxPath(t *testing.T) {
	d := t.TempDir()
	exe := filepath.Join(d, exeName())
	if err := os.WriteFile(exe, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{d, `"` + exe + `"`, " " + exe + " "} {
		p, err := normalizeVBoxPath(in)
		if err != nil || p != exe {
			t.Errorf("normalizeVBoxPath(%q) = %q, %v", in, p, err)
		}
	}
	if _, err := normalizeVBoxPath(filepath.Join(d, "otro.exe")); err == nil {
		t.Error("debería rechazar un archivo que no existe")
	}
}

func TestBackupIDValidation(t *testing.T) {
	if !reBackupID("2026-12-06_06-40-12-123") || reBackupID("../../etc") || reBackupID("x") {
		t.Error("reBackupID")
	}
}

func TestParseRegistry(t *testing.T) {
	d := t.TempDir()
	x := filepath.Join(d, "VirtualBox.xml")
	// Ruta absoluta válida en el sistema donde corre la prueba: «/abs/b.vbox» no
	// es absoluta en Windows (le falta la unidad), y VirtualBox allí escribe «C:\…».
	abs := filepath.Join(t.TempDir(), "abs", "b.vbox")
	_ = os.WriteFile(x, []byte(`<?xml version="1.0"?><VirtualBox><Global><MachineRegistry><MachineEntry uuid="{1}" src="VMs/a/a.vbox"/><MachineEntry uuid="{2}" src="`+abs+`"/></MachineRegistry></Global></VirtualBox>`), 0o644)
	got := machineFiles(x)
	want := []string{filepath.Join(d, "VMs/a/a.vbox"), abs}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("machineFiles = %v", got)
	}
}

func TestNoUnreplacedPlaceholders(t *testing.T) {
	b, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "__TOKEN__") {
		t.Error("la página debe llevar el marcador __TOKEN__")
	}
}

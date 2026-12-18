package main

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"fmt"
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

func TestParseSnapshots(t *testing.T) {
	m := parseMachineReadable(`SnapshotName="Base"
SnapshotUUID="AAAA0000-0000-0000-0000-000000000001"
SnapshotName-1="Práctica 1"
SnapshotUUID-1="aaaa0000-0000-0000-0000-000000000002"
SnapshotDescription-1="con DHCP"
SnapshotName-1-1="Práctica 1b"
SnapshotUUID-1-1="aaaa0000-0000-0000-0000-000000000004"
SnapshotName-2="Otra rama"
SnapshotUUID-2="aaaa0000-0000-0000-0000-000000000003"
CurrentSnapshotName="Práctica 1"
CurrentSnapshotUUID="aaaa0000-0000-0000-0000-000000000002"
`)
	s := parseSnapshots(m)
	got := []string{}
	for _, x := range s {
		got = append(got, fmt.Sprintf("%d:%s:%v", x.Depth, x.Name, x.Current))
	}
	want := "0:Base:false 1:Práctica 1:true 2:Práctica 1b:false 1:Otra rama:false"
	if strings.Join(got, " ") != want {
		t.Fatalf("got %v", got)
	}
	if s[0].UUID != "aaaa0000-0000-0000-0000-000000000001" || s[1].Desc != "con DHCP" {
		t.Fatalf("uuid/desc: %+v", s[:2])
	}
	if len(parseSnapshots(map[string]string{})) != 0 {
		t.Fatal("sin instantáneas debe devolver lista vacía")
	}
}

func TestDHCP(t *testing.T) {
	l := parseDHCPServers(`NetworkName:    LAN
Dhcpd IP:       192.168.10.2
LowerIPAddress: 192.168.10.100
UpperIPAddress: 192.168.10.200
NetworkMask:    255.255.255.0
Enabled:        Yes
Global Configuration:
    minLeaseTime:     default
    Forced options:   None
        1/legacy: 255.255.255.0
        3/user: 192.168.10.1

NetworkName:    HostInterfaceNetworking-vboxnet0
Dhcpd IP:       192.168.56.2
LowerIPAddress: 192.168.56.3
UpperIPAddress: 192.168.56.254
NetworkMask:    255.255.255.0
Enabled:        No
`)
	if len(l) != 2 || l[0].Network != "LAN" || l[0].Gateway != "192.168.10.1" || !l[0].Enabled || l[1].Enabled {
		t.Fatalf("parse: %+v", l)
	}
	// VirtualBox 6.0: otros nombres, sin línea en blanco entre servidores y opciones «3:…».
	old := parseDHCPServers(`NetworkName: HostInterfaceNetworking-VirtualBox Host-Only Ethernet Adapter
IP: 192.168.56.100
NetworkMask: 255.255.255.0
lowerIPAddress: 192.168.56.101
upperIPAddress: 192.168.56.254
Enabled: Yes
Global options:
1:255.255.255.0
3:192.168.56.1
NetworkName: intnet
IP: 0.0.0.0
NetworkMask: 0.0.0.0
lowerIPAddress: 0.0.0.0
upperIPAddress: 0.0.0.0
Enabled: No
Global options:
1:0.0.0.0
`)
	if len(old) != 2 || old[0].IP != "192.168.56.100" || old[0].Lower != "192.168.56.101" || old[0].Upper != "192.168.56.254" || old[0].Gateway != "192.168.56.1" || !old[0].Enabled || !dhcpUnset(old[1]) {
		t.Fatalf("formato 6.0: %+v", old)
	}
	// Opciones de una máquina concreta: no son la puerta de enlace de toda la red.
	vmo := parseDHCPServers("NetworkName: LAN\nDhcpd IP: 10.0.0.2\nGlobal Configuration:\n    3/user: 10.0.0.1\nIndividual Configs:\n  VM: kali\n    3/user: 10.0.0.254\n")
	if len(vmo) != 1 || vmo[0].Gateway != "10.0.0.1" {
		t.Fatalf("opciones individuales: %+v", vmo)
	}
	ok := DHCPServer{IP: "192.168.10.2", Mask: "255.255.255.0", Lower: "192.168.10.100", Upper: "192.168.10.200", Gateway: "192.168.10.1"}
	if err := validDHCP(ok); err != nil {
		t.Fatal(err)
	}
	bad := []DHCPServer{
		{IP: "192.168.10.2", Mask: "255.0.255.0", Lower: "192.168.10.100", Upper: "192.168.10.200"},
		{IP: "192.168.10.150", Mask: "255.255.255.0", Lower: "192.168.10.100", Upper: "192.168.10.200"},
		{IP: "192.168.10.2", Mask: "255.255.255.0", Lower: "192.168.11.100", Upper: "192.168.11.200"},
		{IP: "192.168.10.2", Mask: "255.255.255.0", Lower: "192.168.10.200", Upper: "192.168.10.100"},
		{IP: "192.168.10.0", Mask: "255.255.255.0", Lower: "192.168.10.100", Upper: "192.168.10.200"},
		{IP: "192.168.10.2", Mask: "255.255.255.0", Lower: "192.168.10.100", Upper: "192.168.10.255"},
		{IP: "192.168.10.2", Mask: "255.255.255.0", Lower: "192.168.10.100", Upper: "192.168.10.200", Gateway: "10.0.0.1"},
	}
	for i, d := range bad {
		if validDHCP(d) == nil {
			t.Errorf("caso %d debería fallar", i)
		}
	}
}

func TestMCPDispatch(t *testing.T) {
	if mcpDispatch(rpcReq{Method: "notifications/initialized"}, "read") != nil {
		t.Fatal("una notificación no lleva respuesta")
	}
	r := mcpDispatch(rpcReq{ID: []byte("1"), Method: "tools/list"}, "read").(map[string]any)
	n := len(r["result"].(map[string]any)["tools"].([]tool))
	w := mcpDispatch(rpcReq{ID: []byte("2"), Method: "tools/list"}, "write").(map[string]any)
	m := len(w["result"].(map[string]any)["tools"].([]tool))
	if n != 4 || m <= n {
		t.Fatalf("herramientas: lectura %d, escritura %d", n, m)
	}
	if txt, isErr := mcpCall("encender_apagar", map[string]any{"maquina": "x", "accion": "iniciar"}, "read"); !isErr || !strings.Contains(txt, "solo permite consultar") {
		t.Fatalf("en modo lectura no debe cambiar nada: %q", txt)
	}
	e := mcpDispatch(rpcReq{ID: []byte("3"), Method: "nada"}, "read").(map[string]any)
	if e["error"] == nil {
		t.Fatal("método desconocido debe dar error")
	}
}

func TestKnownHosts(t *testing.T) {
	salt := []byte("0123456789abcdef0123")
	m := hmac.New(sha1.New, salt)
	m.Write([]byte("[127.0.0.1]:2222"))
	hashed := "|1|" + base64.StdEncoding.EncodeToString(salt) + "|" + base64.StdEncoding.EncodeToString(m.Sum(nil))
	in := "# comentario\n[127.0.0.1]:2222 ssh-ed25519 AAAA1\n" + hashed + " ssh-rsa AAAA2\n[127.0.0.1]:2223 ssh-ed25519 AAAA3\n127.0.0.1 ssh-ed25519 AAAA4\nfoo,[127.0.0.1]:2222 ssh-rsa AAAA5\n@revoked [127.0.0.1]:2222 ssh-rsa AAAA6\n"
	keep, n := khFilter([]byte(in), khName("127.0.0.1", 2222))
	want := "# comentario\n[127.0.0.1]:2223 ssh-ed25519 AAAA3\n127.0.0.1 ssh-ed25519 AAAA4\n@revoked [127.0.0.1]:2222 ssh-rsa AAAA6\n"
	if n != 3 || string(keep) != want {
		t.Fatalf("n=%d\n%s", n, keep)
	}
	if khName("10.0.0.1", 22) != "10.0.0.1" {
		t.Fatal("puerto 22")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MAPAVBOX_MAPAS", filepath.Join(home, "app", "mapas.json"))
	id := "abcdef12-0000-0000-0000-000000000000"
	_ = os.MkdirAll(sshDir(), 0o700)
	_ = os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	_ = os.WriteFile(appKnownHosts(id), []byte("[127.0.0.1]:2222 ssh-ed25519 X\n"), 0o600)
	_ = os.WriteFile(userKnownHosts(), []byte(in), 0o600)
	if a, u := knownHostState(id, "127.0.0.1", 2222); !a || u != 3 {
		t.Fatal("estado", a, u)
	}
	a, u, err := forgetHostKey(id, "127.0.0.1", 2222)
	if err != nil || !a || u != 3 || fileExists(appKnownHosts(id)) || !fileExists(appKnownHosts(id)+".old") {
		t.Fatal("borrar", a, u, err)
	}
	if b, _ := os.ReadFile(userKnownHosts()); string(b) != want {
		t.Fatal("usuario", string(b))
	}
	if b, _ := os.ReadFile(userKnownHosts() + ".old"); string(b) != in {
		t.Fatal("copia")
	}
}

func TestLongGroups(t *testing.T) {
	out := "Name:            Router\nGroups:          /Clase/SMR,/Pruebas\nUUID:            11111111-1111-1111-1111-111111111111\n" +
		"Shared folders:\nName: 'compartida', Host path: 'C:\\x'\n\n" +
		"Name:            Kali\nGroups:          /\nUUID:            66666666-6666-6666-6666-666666666666\nSnapshots:\n   Name: base (UUID: 99999999-9999-9999-9999-999999999999)\n\n" +
		"Name:            Web\nUUID:            22222222-2222-2222-2222-222222222222\nGroups:          /Clase\n"
	g := parseLongGroups(out)
	if len(g["11111111-1111-1111-1111-111111111111"]) != 2 || g["11111111-1111-1111-1111-111111111111"][0] != "/Clase/SMR" {
		t.Fatal("router", g)
	}
	if _, ok := g["66666666-6666-6666-6666-666666666666"]; ok {
		t.Fatal("kali sin grupo", g)
	}
	if len(g["22222222-2222-2222-2222-222222222222"]) != 1 {
		t.Fatal("web", g)
	}
}

func TestNatNetFormats(t *testing.T) {
	// VirtualBox 7.1
	v71 := "Name:         Red1\nNetwork:      10.0.50.0/24\nGateway:      10.0.50.1\nDHCP Server:  Yes\nIPv6:         No\nEnabled:      Yes\n" +
		"Port-forwarding (ipv4)\n        ssh:tcp:[]:2222:[10.0.50.4]:22\nPort-forwarding (ipv6)\n        ssh6:tcp:[]:2222:[fd17::4]:22\n" +
		"loopback mappings (ipv4)\n        127.0.0.1=2\n\n"
	// VirtualBox 6.x / 7.0
	v60 := "NetworkName:    Red2\nIP:             192.168.99.1\nNetwork:        192.168.99.0/24\nIPv6 Enabled:   No\nDHCP Enabled:   No\nEnabled:        No\nloopback mappings (ipv4)\n        127.0.0.1=2\n"
	r := parseNatNetRules(v71 + v60)
	if len(r["Red1"]) != 1 || r["Red1"][0].GuestIP != "10.0.50.4" {
		t.Fatalf("reglas: %v", r)
	}
	bs := parseBlocks(v71 + v60)
	if len(bs) != 2 || bs[0]["Gateway"] != "10.0.50.1" || bs[1]["IP"] != "192.168.99.1" || bs[1]["DHCP Enabled"] != "No" || bs[1]["Enabled"] != "No" {
		t.Fatalf("bloques: %v", bs)
	}
}

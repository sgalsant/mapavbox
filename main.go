// MapaVBox: mapa visual de la red de máquinas virtuales de VirtualBox.
// © 2026 Santiago Galván Sánchez. Licencia Creative Commons BY-NC 4.0:
// https://creativecommons.org/licenses/by-nc/4.0/deed.es
// Desarrollada con ayuda de inteligencia artificial (Claude, de Anthropic).
// Servidor web local (127.0.0.1) que usa VBoxManage para leer y modificar
// las tarjetas de red de las VMs. Sin dependencias externas.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const version = "2.2"

//go:embed web/index.html
var webFS embed.FS

var (
	vboxPath string
	token    string
	modMu    sync.Mutex // serializa cambios en VirtualBox
)

// ---------- Localizar y ejecutar VBoxManage ----------

func findVBoxManage() string {
	if c := candidates(); len(c) > 0 {
		return c[0]
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// toUTF8 convierte la salida si no es UTF-8 válido (consolas Windows en Latin-1/CP1252).
// En consolas españolas suele ser CP850 o Windows-1252: se elige la que da más letras españolas.
var cp850 = []rune("ÇüéâäàåçêëèïîìÄÅÉæÆôöòûùÿÖÜø£Ø×ƒáíóúñÑªº¿®¬½¼¡«»░▒▓│┤ÁÂÀ©╣║╗╝¢¥┐└┴┬├─┼ãÃ╚╔╩╦╠═╬¤ðÐÊËÈıÍÎÏ┘┌█▄¦Ì▀ÓßÔÒõÕµþÞÚÛÙýÝ¯´\u00ad±‗¾¶§÷¸°¨·¹³²■\u00a0")
var cp1252hi = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

func decodeWith(b []byte, hi func(byte) rune) string {
	r := make([]rune, 0, len(b))
	for _, c := range b {
		if c < 0x80 {
			r = append(r, rune(c))
		} else {
			r = append(r, hi(c))
		}
	}
	return string(r)
}

func spanishScore(s string) int {
	n := 0
	for _, c := range s {
		if strings.ContainsRune("áéíóúñÁÉÍÓÚÑüÜ¿¡çÇ", c) {
			n++
		}
	}
	return n
}

func toUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	a := decodeWith(b, func(c byte) rune { return cp850[c-0x80] })
	w := decodeWith(b, func(c byte) rune {
		if c < 0xA0 {
			return cp1252hi[c-0x80]
		}
		return rune(c)
	})
	if spanishScore(a) > spanishScore(w) {
		return a
	}
	return w
}

func vbox(args ...string) (string, error) {
	vp := getVBox()
	if vp == "" {
		return "", errors.New("no se encuentra VBoxManage: indica su ruta en Ajustes")
	}
	// límite de tiempo: si VirtualBox se cuelga, la interfaz no se queda esperando para siempre
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, vp, args...)
	hideWindow(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	o := strings.ReplaceAll(toUTF8(out.Bytes()), "\r\n", "\n")
	if err != nil {
		msg := strings.TrimSpace(toUTF8(errb.Bytes()))
		if msg == "" {
			msg = strings.TrimSpace(o)
		}
		if ctx.Err() != nil {
			msg = "VirtualBox no responde (más de 90 s). Prueba a cerrar y abrir VirtualBox."
		}
		if msg == "" {
			msg = err.Error()
		}
		return o, errors.New(msg)
	}
	return o, nil
}

func cmdString(args []string) string {
	parts := []string{"VBoxManage"}
	for _, a := range args {
		a = strings.ReplaceAll(a, "\n", `\n`) // descripciones de varias líneas
		if a == "" || strings.ContainsAny(a, " \t\"'()&;") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// ---------- Parsers ----------

// parseMachineReadable interpreta la salida de showvminfo --machinereadable.
func parseMachineReadable(s string) map[string]string {
	m := map[string]string{}
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines); i++ {
		line := strings.TrimRight(lines[i], "\r")
		if line == "" {
			continue
		}
		var key, val string
		if strings.HasPrefix(line, `"`) {
			j := strings.Index(line[1:], `"=`)
			if j < 0 {
				continue
			}
			key = line[1 : j+1]
			val = line[j+3:]
		} else {
			j := strings.Index(line, "=")
			if j < 0 {
				continue
			}
			key, val = line[:j], line[j+1:]
		}
		// La descripción puede ocupar varias líneas en versiones antiguas de VirtualBox
		if key == "description" && strings.HasPrefix(val, `"`) {
			for !closedQuote(val) && i+1 < len(lines) {
				i++
				val += "\n" + strings.TrimRight(lines[i], "\r")
			}
		}
		if len(val) >= 2 && strings.HasPrefix(val, `"`) && strings.HasSuffix(val, `"`) {
			val = val[1 : len(val)-1]
		}
		// VirtualBox 6.1+ escapa \\, \" y \n; las rutas escapadas llevan "\\"
		if key == "description" || strings.Contains(val, `\\`) {
			val = unescapeMR(val)
		}
		m[key] = val
	}
	return m
}

func closedQuote(v string) bool {
	if len(v) < 2 || !strings.HasSuffix(v, `"`) {
		return false
	}
	n := 0
	for k := len(v) - 2; k >= 0 && v[k] == '\\'; k-- {
		n++
	}
	return n%2 == 0
}

func unescapeMR(v string) string {
	if !strings.Contains(v, `\`) {
		return v
	}
	var b strings.Builder
	for k := 0; k < len(v); k++ {
		if v[k] == '\\' && k+1 < len(v) {
			switch v[k+1] {
			case 'n':
				b.WriteByte('\n')
				k++
				continue
			case '"', '\\':
				b.WriteByte(v[k+1])
				k++
				continue
			}
		}
		b.WriteByte(v[k])
	}
	return b.String()
}

// parseBlocks interpreta listados tipo "Clave:   valor" separados por líneas en blanco.
func parseBlocks(s string) []map[string]string {
	var res []map[string]string
	cur := map[string]string{}
	flush := func() {
		if len(cur) > 0 {
			res = append(res, cur)
			cur = map[string]string{}
		}
	}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		i := strings.Index(line, ":")
		if i < 0 {
			continue
		}
		k := strings.TrimSpace(line[:i])
		v := strings.TrimSpace(line[i+1:])
		if _, dup := cur[k]; dup && (k == "Name" || k == "NetworkName") {
			flush()
		}
		cur[k] = v
	}
	flush()
	return res
}

var reListVM = regexp.MustCompile(`^"(.*)" \{([0-9a-fA-F-]+)\}\s*$`)

func parseListVMs(s string) [][2]string {
	var res [][2]string
	for _, line := range strings.Split(s, "\n") {
		if m := reListVM.FindStringSubmatch(strings.TrimRight(line, "\r")); m != nil {
			res = append(res, [2]string{m[1], strings.ToLower(m[2])})
		}
	}
	return res
}

var (
	reGuestOld = regexp.MustCompile(`^Name: ([^,]+), value: (.*?), timestamp:`)
	reGuestNew = regexp.MustCompile(`^\s*(/\S+)\s*=\s*'(.*)'`)
)

func parseGuestProps(s string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimRight(line, "\r")
		if r := reGuestOld.FindStringSubmatch(line); r != nil {
			m[r[1]] = r[2]
		} else if r := reGuestNew.FindStringSubmatch(line); r != nil {
			m[r[1]] = r[2]
		}
	}
	return m
}

func normMAC(s string) string {
	return strings.ToUpper(strings.NewReplacer(":", "", "-", "", ".", "").Replace(strings.TrimSpace(s)))
}

// ---------- Modelo ----------

type NIC struct {
	Slot        int    `json:"slot"`
	Type        string `json:"type"` // nat natnetwork intnet bridged hostonly hostonlynetwork generic null none
	Network     string `json:"network"`
	NicType     string `json:"nicType"`
	MAC         string `json:"mac"`
	Cable       bool   `json:"cable"`
	GuestIP     string `json:"guestIP,omitempty"`
	GuestMask   string `json:"guestMask,omitempty"`
	GuestStatus string `json:"guestStatus,omitempty"`
}

type VM struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	State   string `json:"state"`
	OSType  string `json:"osType"`
	Desc    string `json:"description"`
	CfgFile string `json:"cfgFile,omitempty"`
	// VirtualBox no puede leer su configuración (archivo dañado o movido)
	Inaccessible bool   `json:"inaccessible,omitempty"`
	Chipset      string `json:"chipset"`
	CPUs         int    `json:"cpus"`
	Memory       int    `json:"memory"`
	VRAM         int    `json:"vram"`
	NICs         []NIC  `json:"nics"`
	// permisos del usuario actual sobre los archivos de la VM
	Writable     bool      `json:"writable"`
	ReadOnlyWhy  string    `json:"readOnlyWhy,omitempty"`
	Folder       string    `json:"folder,omitempty"`
	DisksBlocked []string  `json:"disksBlocked,omitempty"`
	DisksMissing []string  `json:"disksMissing,omitempty"`
	Forwards     []PortFwd `json:"forwards"`
	Guest        bool      `json:"guestInfo"`
	Error        string    `json:"error,omitempty"`
}

type VMListItem struct {
	UUID         string `json:"uuid"`
	Name         string `json:"name"`
	State        string `json:"state"` // running | off (lo detallado va en /api/details)
	Inaccessible bool   `json:"inaccessible,omitempty"`
}

func listVMs() ([]VMListItem, error) {
	out, err := vbox("list", "vms")
	if err != nil {
		return nil, err
	}
	runOut, _ := vbox("list", "runningvms")
	running := map[string]bool{}
	for _, v := range parseListVMs(runOut) {
		running[v[1]] = true
	}
	var res []VMListItem
	for _, v := range parseListVMs(out) {
		st := "off"
		if running[v[1]] {
			st = "running"
		}
		it := VMListItem{UUID: v[1], Name: v[0], State: st}
		if strings.Contains(strings.ToLower(v[0]), "inaccessible") {
			it.Inaccessible = true
			it.Name = lastKnownName(v[1])
			if it.Name == "" {
				it.Name = "Máquina inaccesible " + v[1][:8]
			}
		}
		res = append(res, it)
	}
	sort.SliceStable(res, func(i, j int) bool { return strings.ToLower(res[i].Name) < strings.ToLower(res[j].Name) })
	return res, nil
}

func netKeyFor(m map[string]string, typ string, i int) string {
	first := func(keys ...string) string {
		for _, k := range keys {
			if v, ok := m[fmt.Sprintf(k, i)]; ok && v != "" {
				return v
			}
		}
		return ""
	}
	switch typ {
	case "intnet":
		return first("intnet%d")
	case "bridged":
		return first("bridgeadapter%d")
	case "hostonly":
		return first("hostonlyadapter%d")
	case "natnetwork":
		return first("nat-network%d", "natnetwork%d", "natnet%d")
	case "hostonlynetwork":
		return first("hostonly-network%d", "hostonlynetwork%d")
	case "generic":
		return first("generic%d", "gdriver%d")
	}
	return ""
}

func vmInfo(uuid string) (VM, error) {
	out, err := vbox("showvminfo", uuid, "--machinereadable")
	if err != nil {
		return VM{UUID: uuid, Error: err.Error()}, err
	}
	m := parseMachineReadable(out)
	vm := VM{
		UUID:    strings.ToLower(m["UUID"]),
		Name:    m["name"],
		State:   m["VMState"],
		OSType:  m["ostype"],
		Desc:    m["description"],
		Chipset: m["chipset"],
		CfgFile: m["CfgFile"],
	}
	if vm.Name == "" || strings.Contains(strings.ToLower(vm.Name), "inaccessible") || m["accessible"] == "off" {
		vm.Inaccessible = true
		vm.Name = lastKnownName(uuid)
	}
	vm.CPUs, _ = strconv.Atoi(m["cpus"])
	vm.Memory, _ = strconv.Atoi(m["memory"])
	vm.VRAM, _ = strconv.Atoi(m["vram"])
	checkVMPerms(&vm, m)
	vm.Forwards = parseNatForwards(out)
	if vm.Forwards == nil {
		vm.Forwards = []PortFwd{}
	}
	if vm.UUID == "" {
		vm.UUID = uuid
	}
	maxSlots := 8
	for i := 1; i <= 36; i++ {
		typ, ok := m[fmt.Sprintf("nic%d", i)]
		if !ok {
			if i > maxSlots {
				break
			}
			typ = "none"
		}
		if i > maxSlots && typ == "none" {
			continue
		}
		mac := normMAC(m[fmt.Sprintf("macaddress%d", i)])
		nic := NIC{
			Slot:    i,
			Type:    typ,
			NicType: m[fmt.Sprintf("nictype%d", i)],
			MAC:     mac,
			Cable:   m[fmt.Sprintf("cableconnected%d", i)] != "off",
		}
		nic.Network = netKeyFor(m, typ, i)
		vm.NICs = append(vm.NICs, nic)
	}
	if vm.State == "running" || vm.State == "paused" {
		if g, err := vbox("guestproperty", "enumerate", uuid); err == nil {
			props := parseGuestProps(g)
			byMAC := map[string]int{}
			for k, v := range props {
				if strings.HasPrefix(k, "/VirtualBox/GuestInfo/Net/") && strings.HasSuffix(k, "/MAC") {
					parts := strings.Split(k, "/")
					if len(parts) >= 5 {
						if idx, err := strconv.Atoi(parts[4]); err == nil {
							byMAC[normMAC(v)] = idx
						}
					}
				}
			}
			for i := range vm.NICs {
				idx, ok := byMAC[vm.NICs[i].MAC]
				if !ok || vm.NICs[i].MAC == "" {
					continue
				}
				base := fmt.Sprintf("/VirtualBox/GuestInfo/Net/%d/", idx)
				vm.NICs[i].GuestIP = props[base+"V4/IP"]
				vm.NICs[i].GuestMask = props[base+"V4/Netmask"]
				vm.NICs[i].GuestStatus = props[base+"Status"]
				vm.Guest = true
			}
		}
	}
	return vm, nil
}

type HostIf struct {
	Name     string `json:"name"`
	Status   string `json:"status,omitempty"`
	IP       string `json:"ip,omitempty"`
	Mask     string `json:"mask,omitempty"`
	Wireless bool   `json:"wireless,omitempty"`
}

type NatNet struct {
	Rules   []PortFwd `json:"rules"`
	Name    string    `json:"name"`
	CIDR    string    `json:"cidr"`
	Enabled bool      `json:"enabled"`
	DHCP    bool      `json:"dhcp"`
}

type HostInfo struct {
	Bridged  []HostIf `json:"bridged"`
	HostOnly []HostIf `json:"hostonly"`
	NatNets  []NatNet `json:"natnets"`
	IntNets  []string `json:"intnets"`
	Version  string   `json:"version"`
}

func yes(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "yes" || s == "true" || s == "on" || s == "enabled" || s == "1"
}

var (
	hostCacheMu sync.Mutex
	hostCache   HostInfo
	hostCacheAt time.Time
)

// hostInfoCached evita lanzar cinco VBoxManage en cada refresco (cambia poco).
func hostInfoCached() HostInfo {
	hostCacheMu.Lock()
	defer hostCacheMu.Unlock()
	if time.Since(hostCacheAt) < 20*time.Second {
		return hostCache
	}
	hostCache, hostCacheAt = hostInfo(), time.Now()
	return hostCache
}

func invalidateHostCache() {
	hostCacheMu.Lock()
	hostCacheAt = time.Time{}
	hostCacheMu.Unlock()
}

func hostInfo() HostInfo {
	h := HostInfo{Bridged: []HostIf{}, HostOnly: []HostIf{}, NatNets: []NatNet{}, IntNets: []string{}}
	var wg sync.WaitGroup
	wg.Add(5)
	go func() {
		defer wg.Done()
		if out, err := vbox("list", "bridgedifs"); err == nil {
			for _, b := range parseBlocks(out) {
				if b["Name"] == "" {
					continue
				}
				h.Bridged = append(h.Bridged, HostIf{Name: b["Name"], Status: b["Status"], IP: b["IPAddress"], Mask: b["NetworkMask"], Wireless: yes(b["Wireless"])})
			}
		}
	}()
	go func() {
		defer wg.Done()
		if out, err := vbox("list", "hostonlyifs"); err == nil {
			for _, b := range parseBlocks(out) {
				if b["Name"] == "" {
					continue
				}
				h.HostOnly = append(h.HostOnly, HostIf{Name: b["Name"], Status: b["Status"], IP: b["IPAddress"], Mask: b["NetworkMask"]})
			}
		}
	}()
	go func() {
		defer wg.Done()
		if out, err := vbox("list", "natnetworks"); err == nil {
			rules := parseNatNetRules(out)
			for _, b := range parseBlocks(out) {
				name := b["Name"]
				if name == "" {
					name = b["NetworkName"]
				}
				if name == "" {
					continue
				}
				cidr := b["Network"]
				if cidr == "" {
					cidr = b["IPv4 Prefix"]
				}
				dhcp := b["DHCP Server"]
				if dhcp == "" {
					dhcp = b["DHCP Enabled"]
				}
				en, ok := b["Enabled"]
				rl := rules[name]
				if rl == nil {
					rl = []PortFwd{}
				}
				h.NatNets = append(h.NatNets, NatNet{Name: name, CIDR: cidr, Enabled: !ok || yes(en), DHCP: yes(dhcp), Rules: rl})
			}
		}
	}()
	go func() {
		defer wg.Done()
		if out, err := vbox("list", "intnets"); err == nil {
			for _, b := range parseBlocks(out) {
				if b["Name"] != "" {
					h.IntNets = append(h.IntNets, b["Name"])
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		if out, err := vbox("--version"); err == nil {
			h.Version = strings.TrimSpace(out)
		}
	}()
	wg.Wait()
	return h
}

// ---------- Cambios ----------

type NicChange struct {
	UUID    string `json:"uuid"`
	Slot    int    `json:"slot"`
	Type    string `json:"type"`
	Network string `json:"network"`
	NicType string `json:"nicType"`
	Cable   bool   `json:"cable"`
	NewMAC  bool   `json:"newMac"`
	DryRun  bool   `json:"dryRun"`
}

var validAttach = map[string]bool{"nat": true, "natnetwork": true, "intnet": true, "bridged": true, "hostonly": true, "null": true, "none": true}
var validNicType = map[string]bool{"Am79C970A": true, "Am79C973": true, "Am79C960": true, "82540EM": true, "82543GC": true, "82545EM": true, "virtio": true, "": true}
var reUUID = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)

func cleanName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", errors.New("falta el nombre de la red o del adaptador")
	}
	if len(s) > 200 || strings.ContainsAny(s, "\r\n\x00") {
		return "", errors.New("nombre no válido")
	}
	return s, nil
}

func isOff(state string) bool {
	return state == "poweroff" || state == "aborted" || state == "aborted-saved"
}
func isLive(state string) bool { return state == "running" || state == "paused" }

func planChange(c NicChange) ([][]string, VM, error) {
	if !reUUID.MatchString(c.UUID) {
		return nil, VM{}, errors.New("VM no válida")
	}
	if c.Slot < 1 || c.Slot > 8 {
		return nil, VM{}, errors.New("número de tarjeta no válido (1-8)")
	}
	if !validAttach[c.Type] {
		return nil, VM{}, errors.New("tipo de conexión no válido")
	}
	if !validNicType[c.NicType] {
		return nil, VM{}, errors.New("modelo de tarjeta no válido")
	}
	vm, err := vmInfo(c.UUID)
	if err != nil {
		return nil, VM{}, err
	}
	if !vm.Writable {
		return nil, vm, permError(vm, "cambiar la red de")
	}
	var cur NIC
	for _, n := range vm.NICs {
		if n.Slot == c.Slot {
			cur = n
		}
	}
	name := ""
	needsName := c.Type == "intnet" || c.Type == "natnetwork" || c.Type == "bridged" || c.Type == "hostonly"
	if needsName {
		if name, err = cleanName(c.Network); err != nil {
			return nil, VM{}, err
		}
	}
	s := strconv.Itoa(c.Slot)
	onoff := map[bool]string{true: "on", false: "off"}

	switch {
	case isOff(vm.State):
		a := []string{"modifyvm", c.UUID, "--nic" + s, c.Type}
		switch c.Type {
		case "intnet":
			a = append(a, "--intnet"+s, name)
		case "bridged":
			a = append(a, "--bridgeadapter"+s, name)
		case "hostonly":
			a = append(a, "--hostonlyadapter"+s, name)
		case "natnetwork":
			a = append(a, "--nat-network"+s, name)
		}
		if c.Type != "none" {
			if c.NicType != "" && c.NicType != cur.NicType {
				a = append(a, "--nictype"+s, c.NicType)
			}
			a = append(a, "--cableconnected"+s, onoff[c.Cable])
			if c.NewMAC || cur.Type == "none" && cur.MAC == "" {
				a = append(a, "--macaddress"+s, "auto")
			}
		}
		return [][]string{a}, vm, nil
	case isLive(vm.State):
		if c.Type == "none" || cur.Type == "none" {
			return nil, VM{}, errors.New("con la máquina encendida no se pueden añadir ni quitar tarjetas: apágala primero")
		}
		if c.NicType != "" && c.NicType != cur.NicType {
			return nil, VM{}, errors.New("el modelo de tarjeta solo se puede cambiar con la máquina apagada")
		}
		if c.NewMAC {
			return nil, VM{}, errors.New("la MAC solo se puede regenerar con la máquina apagada")
		}
		var cmds [][]string
		if c.Type != cur.Type || (needsName && name != cur.Network) {
			a := []string{"controlvm", c.UUID, "nic" + s, c.Type}
			if needsName {
				a = append(a, name)
			}
			cmds = append(cmds, a)
		}
		if c.Cable != cur.Cable {
			cmds = append(cmds, []string{"controlvm", c.UUID, "setlinkstate" + s, onoff[c.Cable]})
		}
		return cmds, vm, nil
	default:
		return nil, VM{}, fmt.Errorf("la máquina está en estado «%s»: apágala (o descarta el estado guardado) para cambiar su red", vm.State)
	}
}

// ---------- HTTP ----------

type cmdResult struct {
	Cmd    string `json:"cmd"`
	OK     bool   `json:"ok"`
	Output string `json:"output"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func errJSON(w http.ResponseWriter, err error, cmds []cmdResult) {
	writeJSON(w, 400, map[string]any{"ok": false, "error": err.Error(), "commands": cmds})
}

func guard(addr string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Host
		if h != addr && h != strings.Replace(addr, "127.0.0.1", "localhost", 1) {
			http.Error(w, "host no permitido", http.StatusForbidden)
			return
		}
		tk := r.Header.Get("X-Token")
		if r.URL.Path == "/api/events" && tk == "" {
			tk = r.URL.Query().Get("t") // EventSource no permite cabeceras
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && tk != token {
			http.Error(w, "token no válido", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func main() {
	if tok := os.Getenv("MAPAVBOX_ASKPASS"); tok != "" && len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		askpassMain(tok) // ssh nos llama como SSH_ASKPASS
		return
	}
	port := flag.Int("port", 47815, "puerto local (0 = automático)")
	noBrowser := flag.Bool("no-browser", false, "no abrir el navegador")
	flag.Parse()

	fmt.Printf("MapaVBox %s — mapa de red de VirtualBox\n", version)
	fmt.Println("© 2026 Santiago Galván Sánchez · Licencia CC BY-NC 4.0 (https://creativecommons.org/licenses/by-nc/4.0/deed.es) · Desarrollada con IA")
	resolveVBox()
	if getVBox() == "" {
		fmt.Println("AVISO: no se encuentra VBoxManage. Indica su ruta en MapaVBox → Ajustes.")
	} else {
		fmt.Println("VBoxManage:", getVBox(), "("+vboxSource+")")
	}

	startSampler()
	startWatcher()
	fmt.Println("Mapas guardados en:", mapsFile())
	if u := currentUser(); u.Name != "" {
		tipo := "usuario estándar"
		if u.Elevated {
			tipo = "administrador"
		}
		fmt.Printf("Usuario: %s (%s)\n", u.Name, tipo)
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token = hex.EncodeToString(b)

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil && *port != 0 && alreadyRunning(*port) {
		fmt.Println("MapaVBox ya está abierto: lo muestro en el navegador.")
		if !*noBrowser {
			openBrowser(fmt.Sprintf("http://127.0.0.1:%d/", *port))
			time.Sleep(time.Second)
		}
		return
	}
	if err != nil && *port != 0 {
		fmt.Printf("El puerto %d está ocupado (¿MapaVBox ya abierto?). Uso otro.\n", *port)
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		fmt.Println("No se puede abrir el puerto:", err)
		pause()
		os.Exit(1)
	}
	addr := ln.Addr().String()

	page, _ := webFS.ReadFile("web/index.html")
	page = bytes.Replace(page, []byte("__TOKEN__"), []byte(token), 1)
	page = bytes.ReplaceAll(page, []byte("__VERSION__"), []byte(version))

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		clearPermCache()
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(page)
	})
	mux.HandleFunc("/api/vms", func(w http.ResponseWriter, r *http.Request) {
		if getVBox() == "" {
			writeJSON(w, 200, map[string]any{"ok": true, "vms": []VMListItem{}, "vbox": false, "user": currentUser()})
			return
		}
		vms, err := listVMs()
		if err != nil {
			errJSON(w, err, nil)
			return
		}
		if vms == nil {
			vms = []VMListItem{}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "vms": vms, "vbox": true, "user": currentUser()})
	})
	mux.HandleFunc("/api/details", func(w http.ResponseWriter, r *http.Request) {
		var ids []string
		for _, id := range strings.Split(r.URL.Query().Get("ids"), ",") {
			if reUUID.MatchString(id) {
				ids = append(ids, strings.ToLower(id))
			}
		}
		vms := make([]VM, len(ids))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 6)
		for i, id := range ids {
			wg.Add(1)
			go func(i int, id string) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				vms[i], _ = vmInfo(id)
			}(i, id)
		}
		var host HostInfo
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r.URL.Query().Get("fresh") == "1" {
				invalidateHostCache()
			}
			host = hostInfoCached()
		}()
		wg.Wait()
		// reglas de Red NAT que apuntan a la IP de cada máquina
		for i := range vms {
			for _, n := range vms[i].NICs {
				if n.Type != "natnetwork" || n.GuestIP == "" {
					continue
				}
				for _, nn := range host.NatNets {
					if nn.Name != n.Network {
						continue
					}
					for _, r := range nn.Rules {
						if r.GuestIP == n.GuestIP {
							r.Slot = n.Slot
							vms[i].Forwards = append(vms[i].Forwards, r)
						}
					}
				}
			}
		}
		writeJSON(w, 200, map[string]any{"ok": true, "vms": vms, "host": host})
	})
	mux.HandleFunc("/api/nic", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST", 405)
			return
		}
		var c NicChange
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
			errJSON(w, errors.New("petición no válida"), nil)
			return
		}
		c.UUID = strings.ToLower(c.UUID)
		modMu.Lock()
		defer modMu.Unlock()
		plan, vm, err := planChange(c)
		if err != nil {
			errJSON(w, err, nil)
			return
		}
		act := fmt.Sprintf("Red · adaptador %d → %s", c.Slot, attachLabel[c.Type])
		if c.Network != "" && c.Type != "nat" && c.Type != "null" && c.Type != "none" {
			act += " «" + strings.TrimSpace(c.Network) + "»"
		}
		runPlanBackup(w, plan, vm, act, c.DryRun)
	})
	mux.HandleFunc("/api/maps", handleMaps)
	mux.HandleFunc("/api/power", handlePower)
	mux.HandleFunc("/api/hw", handleHW)
	mux.HandleFunc("/api/host", handleHost)
	mux.HandleFunc("/api/focus", handleFocus)
	mux.HandleFunc("/api/info", handleInfo)
	mux.HandleFunc("/api/settings", handleSettings)
	mux.HandleFunc("/api/search", handleSearch)
	mux.HandleFunc("/api/ssh", handleSSH)
	mux.HandleFunc("/api/events", handleEvents)
	mux.HandleFunc("/api/backups", handleBackups)
	mux.HandleFunc("/api/restore", handleRestore)
	mux.HandleFunc("/api/openbackups", handleOpenBackups)
	mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><rect width="28" height="28" rx="7" fill="#2563EB"/><circle cx="8" cy="9" r="3" fill="#fff"/><circle cx="20" cy="9" r="3" fill="#fff"/><rect x="9" y="17" width="10" height="5" rx="2.5" fill="#fff"/></svg>`))
	})
	mux.HandleFunc("/ping", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("MapaVBox")) })
	mux.HandleFunc("/api/natnetwork", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "POST", 405)
			return
		}
		var c struct {
			Name string `json:"name"`
			CIDR string `json:"cidr"`
			DHCP bool   `json:"dhcp"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&c); err != nil {
			errJSON(w, errors.New("petición no válida"), nil)
			return
		}
		name, err := cleanName(c.Name)
		if err != nil {
			errJSON(w, err, nil)
			return
		}
		ip, ipnet, err := net.ParseCIDR(strings.TrimSpace(c.CIDR))
		if err != nil || ip.To4() == nil {
			errJSON(w, errors.New("la red debe tener formato CIDR, por ejemplo 10.0.50.0/24"), nil)
			return
		}
		a := []string{"natnetwork", "add", "--netname", name, "--network", ipnet.String(), "--enable", "--dhcp", map[bool]string{true: "on", false: "off"}[c.DHCP]}
		modMu.Lock()
		defer modMu.Unlock()
		cr := cmdResult{Cmd: cmdString(a)}
		out, err := vbox(a...)
		cr.Output = strings.TrimSpace(out)
		if err != nil {
			cr.Output = err.Error()
			errJSON(w, err, []cmdResult{cr})
			return
		}
		cr.OK = true
		invalidateHostCache()
		writeJSON(w, 200, map[string]any{"ok": true, "commands": []cmdResult{cr}})
	})

	url := "http://" + addr + "/"
	fmt.Println("Abierto en:", url)
	fmt.Println("Deja esta ventana abierta mientras uses MapaVBox. Ciérrala para salir.")
	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}
	srv := &http.Server{Handler: guard(addr, mux), ReadHeaderTimeout: 10 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Println("Error:", err)
		pause()
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func pause() {
	fmt.Println("Pulsa Intro para salir…")
	var s string
	_, _ = fmt.Scanln(&s)
}

func alreadyRunning(port int) bool {
	c := http.Client{Timeout: 800 * time.Millisecond}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b := make([]byte, 16)
	n, _ := resp.Body.Read(b)
	return string(b[:n]) == "MapaVBox"
}

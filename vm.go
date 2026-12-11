// Modelo de máquina virtual y lectura de su configuración.
package main

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

var reUUID = regexp.MustCompile(`^[0-9a-fA-F-]{36}$`)

func isOff(state string) bool {
	return state == "poweroff" || state == "aborted" || state == "aborted-saved"
}

func isLive(state string) bool { return state == "running" || state == "paused" }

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
	Trace       bool   `json:"trace,omitempty"`     // captura de tráfico activada (nictrace)
	TraceFile   string `json:"traceFile,omitempty"` // archivo .pcap de esa captura
	Promisc     string `json:"promisc,omitempty"`   // modo promiscuo: deny | allow-vms | allow-all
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
	Writable     bool       `json:"writable"`
	ReadOnlyWhy  string     `json:"readOnlyWhy,omitempty"`
	Folder       string     `json:"folder,omitempty"`
	DisksBlocked []string   `json:"disksBlocked,omitempty"`
	DisksMissing []string   `json:"disksMissing,omitempty"`
	Forwards     []PortFwd  `json:"forwards"`
	Snapshots    []Snapshot `json:"snapshots"`
	Guest        bool       `json:"guestInfo"`
	Error        string     `json:"error,omitempty"`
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
	vm.Snapshots = parseSnapshots(m)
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
		nic.Trace = m[fmt.Sprintf("nictrace%d", i)] == "on"
		nic.TraceFile = m[fmt.Sprintf("nictracefile%d", i)]
		nic.Promisc = m[fmt.Sprintf("nicpromisc%d", i)]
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

// handleVMs: lista de máquinas registradas (rápida: solo «list vms» y «list runningvms»).
func handleVMs(w http.ResponseWriter, r *http.Request) {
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
}

// handleDetails: configuración completa de las máquinas pedidas y redes del PC.
func handleDetails(w http.ResponseWriter, r *http.Request) {
	var ids []string
	for _, s := range strings.Split(r.URL.Query().Get("ids"), ",") {
		if id, ok := vmID(s); ok {
			ids = append(ids, id)
		}
	}
	vms := make([]VM, len(ids))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6) // como mucho 6 VBoxManage a la vez
	for i, id := range ids {
		wg.Add(1)
		go func(i int, id string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			var err error
			if vms[i], err = vmInfo(id); err != nil {
				// Al arrancar, la sesión puede estar bloqueada un instante: un reintento.
				time.Sleep(400 * time.Millisecond)
				vms[i], _ = vmInfo(id)
			}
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
	for i := range vms {
		addNatNetForwards(&vms[i], host)
	}
	writeJSON(w, 200, map[string]any{"ok": true, "vms": vms, "host": host})
}

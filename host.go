// Recursos de red del PC anfitrión (adaptadores, Redes NAT, redes internas).
package main

import (
	"strings"
	"sync"
	"time"
)

type HostIf struct {
	Name     string `json:"name"`
	Status   string `json:"status,omitempty"`
	IP       string `json:"ip,omitempty"`
	Mask     string `json:"mask,omitempty"`
	Wireless bool   `json:"wireless,omitempty"`
	Network  string `json:"network,omitempty"` // solo-anfitrión: nombre interno (HostInterfaceNetworking-…), el de su DHCP
}

type NatNet struct {
	Rules   []PortFwd `json:"rules"`
	Name    string    `json:"name"`
	CIDR    string    `json:"cidr"`
	Enabled bool      `json:"enabled"`
	DHCP    bool      `json:"dhcp"`
	Gateway string    `json:"gateway,omitempty"` // puerta de enlace (y DNS) de la red: la .1
}

type HostInfo struct {
	Bridged  []HostIf     `json:"bridged"`
	HostOnly []HostIf     `json:"hostonly"`
	NatNets  []NatNet     `json:"natnets"`
	IntNets  []string     `json:"intnets"`
	DHCP     []DHCPServer `json:"dhcp"`
	VMFolder string       `json:"vmFolder"` // carpeta por defecto de las máquinas
	Version  string       `json:"version"`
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
	h := HostInfo{Bridged: []HostIf{}, HostOnly: []HostIf{}, NatNets: []NatNet{}, IntNets: []string{}, DHCP: []DHCPServer{}}
	var wg sync.WaitGroup
	wg.Add(7)
	go func() {
		defer wg.Done()
		if out, err := vbox("list", "systemproperties"); err == nil {
			for _, b := range parseBlocks(out) {
				if f := b["Default machine folder"]; f != "" {
					h.VMFolder = f
				}
			}
		}
	}()
	go func() {
		defer wg.Done()
		if out, err := vbox("list", "dhcpservers"); err == nil {
			h.DHCP = parseDHCPServers(out)
		}
	}()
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
				nw := b["VBoxNetworkName"]
				if nw == "" {
					nw = hostOnlyPrefix + b["Name"]
				}
				h.HostOnly = append(h.HostOnly, HostIf{Name: b["Name"], Status: b["Status"], IP: b["IPAddress"], Mask: b["NetworkMask"], Network: nw})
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
				gw := b["Gateway"]
				if gw == "" {
					gw = b["IP"] // VirtualBox 6.x y 7.0
				}
				h.NatNets = append(h.NatNets, NatNet{Name: name, CIDR: cidr, Enabled: !ok || yes(en), DHCP: yes(dhcp), Rules: rl, Gateway: gw})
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

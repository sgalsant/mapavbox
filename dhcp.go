// Servidores DHCP de VirtualBox para redes internas (las redes internas no traen DHCP).
package main

import (
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"strings"
)

type DHCPServer struct {
	Network string `json:"network"` // nombre de la red interna (o HostInterfaceNetworking-…)
	IP      string `json:"ip"`
	Mask    string `json:"mask"`
	Lower   string `json:"lower"`
	Upper   string `json:"upper"`
	Gateway string `json:"gateway,omitempty"`
	Enabled bool   `json:"enabled"`
}

// parseDHCPServers interpreta «VBoxManage list dhcpservers».
func parseDHCPServers(out string) []DHCPServer {
	res := []DHCPServer{}
	for _, b := range parseBlocks(out) {
		name := b["NetworkName"]
		if name == "" {
			continue
		}
		d := DHCPServer{Network: name, IP: b["Dhcpd IP"], Mask: b["NetworkMask"], Lower: b["LowerIPAddress"], Upper: b["UpperIPAddress"], Enabled: yes(b["Enabled"])}
		if d.IP == "" {
			d.IP = b["IP"]
		}
		for k, v := range b { // opción 3 (router) en cualquiera de sus formas: «3/legacy», «3/user», «3»…
			if k == "3" || strings.HasPrefix(k, "3/") {
				d.Gateway = strings.TrimSpace(v)
			}
		}
		res = append(res, d)
	}
	return res
}

func ip4(s string) (uint32, bool) {
	ip := net.ParseIP(strings.TrimSpace(s)).To4()
	if ip == nil {
		return 0, false
	}
	return binary.BigEndian.Uint32(ip), true
}

// validDHCP comprueba que la configuración tenga sentido y explica el fallo en castellano.
func validDHCP(d DHCPServer) error {
	srv, ok1 := ip4(d.IP)
	mask, ok2 := ip4(d.Mask)
	lo, ok3 := ip4(d.Lower)
	hi, ok4 := ip4(d.Upper)
	switch {
	case !ok1:
		return errors.New("la IP del servidor DHCP no es válida")
	case !ok2 || mask == 0 || (^mask)&(^mask+1) != 0:
		return errors.New("la máscara no es válida (por ejemplo 255.255.255.0)")
	case !ok3 || !ok4:
		return errors.New("el rango de IPs no es válido")
	}
	netw, bcast := srv&mask, srv&mask|^mask
	in := func(x uint32) bool { return x&mask == netw && x != netw && x != bcast }
	switch {
	case !in(srv):
		return errors.New("la IP del servidor no puede ser la dirección de red ni la de difusión")
	case !in(lo) || !in(hi):
		return errors.New("el rango debe estar dentro de la red del servidor DHCP (" + d.IP + " / " + d.Mask + ") y sin usar la dirección de red ni la de difusión")
	case lo > hi:
		return errors.New("la primera IP del rango es mayor que la última")
	case srv >= lo && srv <= hi:
		return errors.New("la IP del servidor no puede estar dentro del rango que reparte")
	}
	if d.Gateway != "" {
		gw, ok := ip4(d.Gateway)
		if !ok || !in(gw) {
			return errors.New("la puerta de enlace debe ser una IP de la misma red")
		}
	}
	return nil
}

func handleDHCP(w http.ResponseWriter, r *http.Request) {
	var c struct {
		DHCPServer
		Action string `json:"action"` // set | remove
		DryRun bool   `json:"dryRun"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	name := strings.TrimSpace(c.Network)
	if name == "" || len(name) > 120 || strings.ContainsFunc(name, func(r rune) bool { return r < 32 }) {
		errJSON(w, errBadRequest, nil)
		return
	}
	var cur *DHCPServer
	if out, err := vbox("list", "dhcpservers"); err == nil {
		for _, d := range parseDHCPServers(out) {
			if d.Network == name {
				d := d
				cur = &d
			}
		}
	}
	var a []string
	switch c.Action {
	case "remove":
		if cur == nil {
			errJSON(w, errors.New("esa red no tiene servidor DHCP"), nil)
			return
		}
		a = []string{"dhcpserver", "remove", "--network=" + name}
	case "set":
		d := c.DHCPServer
		d.Network, d.Gateway = name, strings.TrimSpace(d.Gateway)
		if err := validDHCP(d); err != nil {
			errJSON(w, err, nil)
			return
		}
		verb := "add"
		if cur != nil {
			verb = "modify"
		}
		a = []string{"dhcpserver", verb, "--network=" + name, "--server-ip=" + d.IP, "--netmask=" + d.Mask,
			"--lower-ip=" + d.Lower, "--upper-ip=" + d.Upper, map[bool]string{true: "--enable", false: "--disable"}[d.Enabled]}
		if d.Gateway != "" {
			a = append(a, "--global", "--set-opt=3", d.Gateway)
		} else if cur != nil && cur.Gateway != "" {
			a = append(a, "--global", "--del-opt=3")
		}
	default:
		errJSON(w, errBadRequest, nil)
		return
	}
	modMu.Lock()
	defer modMu.Unlock()
	if !c.DryRun {
		defer invalidateHostCache()
	}
	runPlan(w, [][]string{a}, "", c.DryRun)
}

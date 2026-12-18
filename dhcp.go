// Servidores DHCP de VirtualBox para redes internas (las redes internas no traen DHCP).
package main

import (
	"encoding/binary"
	"errors"
	"net"
	"net/http"
	"regexp"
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

// parseDHCPServers interpreta «VBoxManage list dhcpservers». Formatos:
//
//	6.1 y posteriores: «Dhcpd IP», «LowerIPAddress», «Global Configuration:» con opciones «3/legacy: …».
//	6.0 y anteriores:  «IP», «lowerIPAddress», «Global options:» con opciones «3:…».
//
// Solo se toma la puerta de enlace (opción 3) de la configuración global, no la de grupos o máquinas.
func parseDHCPServers(out string) []DHCPServer {
	res := []DHCPServer{}
	var cur *DHCPServer
	global := false
	optRe := regexp.MustCompile(`^(\d+)(?:/[A-Za-z]+)?:\s*(.*)$`)
	for _, line := range strings.Split(out, "\n") {
		t := strings.TrimSpace(strings.TrimRight(line, "\r"))
		if t == "" {
			continue
		}
		if m := optRe.FindStringSubmatch(t); m != nil {
			if cur != nil && global && m[1] == "3" {
				cur.Gateway = strings.TrimSpace(m[2])
			}
			continue
		}
		i := strings.Index(t, ":")
		if i < 0 {
			continue
		}
		k, v := strings.ToLower(strings.TrimSpace(t[:i])), strings.TrimSpace(t[i+1:])
		switch k {
		case "networkname":
			res = append(res, DHCPServer{Network: v})
			cur, global = &res[len(res)-1], false
		case "dhcpd ip", "ip":
			if cur != nil {
				cur.IP = v
			}
		case "networkmask":
			if cur != nil {
				cur.Mask = v
			}
		case "loweripaddress":
			if cur != nil {
				cur.Lower = v
			}
		case "upperipaddress":
			if cur != nil {
				cur.Upper = v
			}
		case "enabled":
			if cur != nil {
				cur.Enabled = yes(v)
			}
		case "global configuration", "global options":
			global = true
		case "groups", "individual configs", "individual configuration", "group", "config", "vm":
			global = false
		}
	}
	return res
}

// dhcpUnset: VirtualBox deja a veces un servidor «vacío» (0.0.0.0) al crear una red interna desde la GUI.
func dhcpUnset(d DHCPServer) bool { return d.IP == "" || d.IP == "0.0.0.0" }

const hostOnlyPrefix = "HostInterfaceNetworking-"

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
		if oldDHCPSyntax() {
			a[2] = "--netname=" + name
		}
	case "set":
		d := c.DHCPServer
		d.Network, d.Gateway = name, strings.TrimSpace(d.Gateway)
		if err := validDHCP(d); err != nil {
			errJSON(w, err, nil)
			return
		}
		if err := checkHostOnlyDHCP(d); err != nil {
			errJSON(w, err, nil)
			return
		}
		verb := "add"
		if cur != nil {
			verb = "modify"
		}
		en := map[bool]string{true: "--enable", false: "--disable"}[d.Enabled]
		if oldDHCPSyntax() { // VirtualBox 6.0 o anterior: otras opciones y sin opciones DHCP
			if d.Gateway != "" {
				errJSON(w, errors.New("tu VirtualBox ("+hostInfoCached().Version+") no permite anunciar la puerta de enlace desde VBoxManage; déjala vacía o actualiza a la 6.1 o posterior"), nil)
				return
			}
			a = []string{"dhcpserver", verb, "--netname=" + name, "--ip=" + d.IP, "--netmask=" + d.Mask,
				"--lowerip=" + d.Lower, "--upperip=" + d.Upper, en}
			break
		}
		a = []string{"dhcpserver", verb, "--network=" + name, "--server-ip=" + d.IP, "--netmask=" + d.Mask,
			"--lower-ip=" + d.Lower, "--upper-ip=" + d.Upper, en}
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

// oldDHCPSyntax: antes de la 6.1, «dhcpserver» usaba --netname, --ip, --lowerip y --upperip.
func oldDHCPSyntax() bool {
	v := hostInfoCached().Version
	return v != "" && newerVersion(strings.SplitN(v, "r", 2)[0], "6.1")
}

// checkHostOnlyDHCP: en una red solo-anfitrión el PC ya tiene una IP (192.168.56.1 normalmente);
// el servidor y el rango deben estar en su red y no pueden usar esa IP.
func checkHostOnlyDHCP(d DHCPServer) error {
	if !strings.HasPrefix(d.Network, hostOnlyPrefix) {
		return nil
	}
	for _, h := range hostInfoCached().HostOnly {
		if h.Network != d.Network {
			continue
		}
		pc, ok1 := ip4(h.IP)
		mask, ok2 := ip4(h.Mask)
		if !ok1 || !ok2 || mask == 0 {
			return nil
		}
		srv, _ := ip4(d.IP)
		lo, _ := ip4(d.Lower)
		hi, _ := ip4(d.Upper)
		switch {
		case srv&mask != pc&mask:
			return errors.New("el servidor DHCP debe estar en la red del adaptador del PC (" + h.IP + " / " + h.Mask + ")")
		case srv == pc:
			return errors.New("la IP del servidor no puede ser " + h.IP + ": es la del PC en esta red")
		case pc >= lo && pc <= hi:
			return errors.New("el rango no puede incluir " + h.IP + ", que es la IP del PC en esta red")
		}
	}
	return nil
}

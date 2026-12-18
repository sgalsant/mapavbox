// Cambios en las tarjetas de red de una máquina.
package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

type NicChange struct {
	UUID    string `json:"uuid"`
	Slot    int    `json:"slot"`
	Type    string `json:"type"`
	Network string `json:"network"`
	NicType string `json:"nicType"`
	Cable   bool   `json:"cable"`
	NewMAC  bool   `json:"newMac"`
	MAC     string `json:"mac"` // MAC concreta (para deshacer un cambio); vacía = no tocar
	DryRun  bool   `json:"dryRun"`
}

var validAttach = map[string]bool{"nat": true, "natnetwork": true, "intnet": true, "bridged": true, "hostonly": true, "null": true, "none": true}

var validNicType = map[string]bool{"Am79C970A": true, "Am79C973": true, "Am79C960": true, "82540EM": true, "82543GC": true, "82545EM": true, "virtio": true, "": true}

var reMAC = regexp.MustCompile(`^[0-9A-F]{12}$`)

var attachLabel = map[string]string{"nat": "NAT", "natnetwork": "Red NAT", "intnet": "Red interna", "bridged": "Puente", "hostonly": "Solo-anfitrión", "null": "No conectado", "none": "quitar tarjeta"}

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
	mac := normMAC(c.MAC)
	if mac != "" && !reMAC.MatchString(mac) {
		return nil, VM{}, errors.New("MAC no válida (12 cifras hexadecimales)")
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
			a = append(a, "--cableconnected"+s, onOff(c.Cable))
			switch {
			case mac != "" && mac != cur.MAC:
				a = append(a, "--macaddress"+s, mac)
			case mac == "" && (c.NewMAC || cur.Type == "none" && cur.MAC == ""):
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
		if c.NewMAC || (mac != "" && mac != cur.MAC) {
			return nil, VM{}, errors.New("la MAC solo se puede cambiar con la máquina apagada")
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
			cmds = append(cmds, []string{"controlvm", c.UUID, "setlinkstate" + s, onOff(c.Cable)})
		}
		return cmds, vm, nil
	default:
		return nil, VM{}, fmt.Errorf("la máquina está en estado «%s»: apágala (o descarta el estado guardado) para cambiar su red", vm.State)
	}
}

// handleNic añade, cambia o quita una tarjeta de red (o solo muestra el comando con dryRun).
func handleNic(w http.ResponseWriter, r *http.Request) {
	var c NicChange
	if !readJSON(w, r, &c) {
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
}

// handleNatNetwork crea, cambia o quita una Red NAT (no necesita permisos de administrador:
// las Redes NAT son de cada usuario de Windows).
//   - add (por defecto): natnetwork add --netname N --network CIDR --enable --dhcp on|off
//   - modify: cambiar la red (CIDR), el DHCP o habilitarla/deshabilitarla
//   - remove: quitarla, solo si ninguna tarjeta la usa
//   - restore: volver a crearla con sus reglas (para Deshacer un «remove»)
func handleNatNetwork(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Action  string    `json:"action"`
		Name    string    `json:"name"`
		CIDR    string    `json:"cidr"`
		DHCP    *bool     `json:"dhcp"`
		Enabled *bool     `json:"enabled"`
		Rules   []PortFwd `json:"rules"`
		DryRun  bool      `json:"dryRun"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	name, err := cleanName(c.Name)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	cidr := ""
	if strings.TrimSpace(c.CIDR) != "" {
		ip, ipnet, err := net.ParseCIDR(strings.TrimSpace(c.CIDR))
		if err != nil || ip.To4() == nil {
			errJSON(w, errors.New("la red debe tener formato CIDR, por ejemplo 10.0.50.0/24"), nil)
			return
		}
		if ones, _ := ipnet.Mask.Size(); ones > 29 {
			errJSON(w, errors.New("la red es demasiado pequeña: usa una /29 o mayor (por ejemplo /24)"), nil)
			return
		}
		cidr = ipnet.String()
	}
	var cur *NatNet
	for _, nn := range hostInfoCached().NatNets {
		if nn.Name == name {
			x := nn
			cur = &x
		}
	}
	var plan [][]string
	switch c.Action {
	case "", "add", "restore":
		if cur != nil {
			errJSON(w, fmt.Errorf("ya existe una Red NAT llamada «%s»", name), nil)
			return
		}
		if cidr == "" {
			errJSON(w, errors.New("indica la red, por ejemplo 10.0.50.0/24"), nil)
			return
		}
		dhcp := c.DHCP == nil || *c.DHCP
		add := []string{"natnetwork", "add", "--netname", name, "--network", cidr, "--enable", "--dhcp", onOff(dhcp)}
		if c.Enabled != nil && !*c.Enabled {
			add[6] = "--disable"
		}
		plan = append(plan, add)
		if c.Action == "restore" {
			for _, rl := range c.Rules {
				plan = append(plan, []string{"natnetwork", "modify", "--netname", name, "--port-forward-4",
					fmt.Sprintf("%s:%s:[%s]:%d:[%s]:%d", rl.Name, rl.Proto, rl.HostIP, rl.HostPort, rl.GuestIP, rl.GuestPort)})
			}
		}
	case "modify":
		if cur == nil {
			errJSON(w, fmt.Errorf("no existe la Red NAT «%s»", name), nil)
			return
		}
		_, running := natNetUsers(name)
		m := []string{"natnetwork", "modify", "--netname", name}
		if cidr != "" && cidr != cur.CIDR {
			if len(running) > 0 {
				errJSON(w, fmt.Errorf("para cambiar la red apaga antes: %s", strings.Join(running, ", ")), nil)
				return
			}
			m = append(m, "--network", cidr)
		}
		if c.DHCP != nil && *c.DHCP != cur.DHCP {
			m = append(m, "--dhcp", onOff(*c.DHCP))
		}
		if c.Enabled != nil && *c.Enabled != cur.Enabled {
			if !*c.Enabled && len(running) > 0 {
				errJSON(w, fmt.Errorf("no se puede deshabilitar mientras la usan máquinas encendidas: %s", strings.Join(running, ", ")), nil)
				return
			}
			if *c.Enabled {
				m = append(m, "--enable")
			} else {
				m = append(m, "--disable")
			}
		}
		if len(m) == 4 {
			writeJSON(w, 200, map[string]any{"ok": true, "commands": []cmdResult{}, "nothing": true})
			return
		}
		plan = append(plan, m)
	case "rule-add", "rule-delete": // reglas de reenvío de la propia Red NAT (desde su panel)
		if cur == nil {
			errJSON(w, fmt.Errorf("no existe la Red NAT «%s»", name), nil)
			return
		}
		if len(c.Rules) != 1 {
			errJSON(w, errBadRequest, nil)
			return
		}
		rl := c.Rules[0]
		del := c.Action == "rule-delete"
		if err := validRule(rl, del); err != nil {
			errJSON(w, err, nil)
			return
		}
		if del {
			plan = append(plan, []string{"natnetwork", "modify", "--netname", name, "--port-forward-4", "delete", rl.Name})
			break
		}
		for _, x := range cur.Rules {
			if strings.EqualFold(x.Name, rl.Name) {
				errJSON(w, fmt.Errorf("ya hay una regla «%s» en esta Red NAT", rl.Name), nil)
				return
			}
		}
		if rl.GuestIP == "" {
			errJSON(w, errors.New("indica la IP de la máquina dentro de la Red NAT (por ejemplo 10.0.2.4)"), nil)
			return
		}
		if _, ipn, err := net.ParseCIDR(cur.CIDR); err == nil && !ipn.Contains(net.ParseIP(rl.GuestIP)) {
			errJSON(w, fmt.Errorf("la IP %s no es de esta Red NAT (%s)", rl.GuestIP, cur.CIDR), nil)
			return
		}
		if h := strings.TrimSpace(rl.HostIP); rl.Proto == "tcp" && (h == "" || h == "127.0.0.1" || h == "0.0.0.0") {
			if p := portProblem(rl.HostPort, allForwardUses(), "", ""); p != "" {
				errJSON(w, errors.New(p+". Elige otro puerto del PC"), nil)
				return
			}
		}
		plan = append(plan, []string{"natnetwork", "modify", "--netname", name, "--port-forward-4",
			fmt.Sprintf("%s:%s:[%s]:%d:[%s]:%d", rl.Name, rl.Proto, rl.HostIP, rl.HostPort, rl.GuestIP, rl.GuestPort)})
	case "remove":
		if cur == nil {
			errJSON(w, fmt.Errorf("no existe la Red NAT «%s»", name), nil)
			return
		}
		if users, _ := natNetUsers(name); len(users) > 0 {
			errJSON(w, fmt.Errorf("no se puede quitar: la usan %s. Cambia antes sus tarjetas a otra red", strings.Join(users, ", ")), nil)
			return
		}
		plan = append(plan, []string{"natnetwork", "remove", "--netname", name})
	default:
		errJSON(w, errBadRequest, nil)
		return
	}
	var cmds []cmdResult
	if c.DryRun {
		for _, a := range plan {
			cmds = append(cmds, cmdResult{Cmd: cmdString(a), OK: true})
		}
		writeJSON(w, 200, map[string]any{"ok": true, "dryRun": true, "commands": cmds})
		return
	}
	modMu.Lock()
	defer modMu.Unlock()
	defer invalidateHostCache()
	for _, a := range plan {
		cr := cmdResult{Cmd: cmdString(a)}
		out, err := vbox(a...)
		cr.Output = strings.TrimSpace(out)
		if err != nil {
			cr.Output = err.Error()
			cmds = append(cmds, cr)
			errJSON(w, err, cmds)
			return
		}
		cr.OK = true
		cmds = append(cmds, cr)
	}
	if strings.HasPrefix(c.Action, "rule-") {
		invalidateForwardUses()
	}
	res := map[string]any{"ok": true, "commands": cmds}
	if cur != nil {
		res["before"] = cur // para Deshacer
	}
	writeJSON(w, 200, res)
}

// natNetUsers: máquinas con alguna tarjeta en esa Red NAT (todas, y las que están encendidas).
func natNetUsers(name string) (all, running []string) {
	vms, err := listVMs()
	if err != nil {
		return nil, nil
	}
	for _, it := range vms {
		vm, err := vmInfo(it.UUID)
		if err != nil {
			continue
		}
		for _, n := range vm.NICs {
			if n.Type == "natnetwork" && n.Network == name {
				all = append(all, "«"+vm.Name+"»")
				if isLive(vm.State) {
					running = append(running, "«"+vm.Name+"»")
				}
				break
			}
		}
	}
	return
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

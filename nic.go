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

// handleNatNetwork crea una Red NAT (no necesita permisos de administrador).
func handleNatNetwork(w http.ResponseWriter, r *http.Request) {
	var c struct {
		Name string `json:"name"`
		CIDR string `json:"cidr"`
		DHCP bool   `json:"dhcp"`
	}
	if !readJSON(w, r, &c) {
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
	a := []string{"natnetwork", "add", "--netname", name, "--network", ipnet.String(), "--enable", "--dhcp", onOff(c.DHCP)}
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
}

func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

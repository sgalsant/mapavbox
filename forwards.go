// Reenvío de puertos de NAT y de Red NAT.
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

type PortFwd struct {
	Name      string `json:"name"`
	Proto     string `json:"proto"`
	HostIP    string `json:"hostIP"`
	HostPort  int    `json:"hostPort"`
	GuestIP   string `json:"guestIP"`
	GuestPort int    `json:"guestPort"`
	Slot      int    `json:"slot"`
	Via       string `json:"via"` // nat | natnetwork
	Network   string `json:"network,omitempty"`
}

var (
	reNicLine = regexp.MustCompile(`^nic(\d+)=`)
	reFwdLine = regexp.MustCompile(`^Forwarding\(\d+\)="(.*)"\s*$`)
	reNatRule = regexp.MustCompile(`^\s+([^:\s]+):(tcp|udp):\[([^\]]*)\]:(\d+):\[([^\]]*)\]:(\d+)\s*$`)
)

// parseNatForwards lee las reglas NAT de showvminfo --machinereadable (van tras su nicN).
func parseNatForwards(out string) []PortFwd {
	var res []PortFwd
	cur := 0
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r")
		if m := reNicLine.FindStringSubmatch(l); m != nil {
			cur, _ = strconv.Atoi(m[1])
			continue
		}
		m := reFwdLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		f := strings.Split(m[1], ",")
		if len(f) < 6 {
			continue
		}
		hp, _ := strconv.Atoi(f[3])
		gp, _ := strconv.Atoi(f[5])
		res = append(res, PortFwd{Name: f[0], Proto: f[1], HostIP: f[2], HostPort: hp, GuestIP: f[4], GuestPort: gp, Slot: cur, Via: "nat"})
	}
	return res
}

// parseNatNetRules lee las reglas de "list natnetworks".
func parseNatNetRules(out string) map[string][]PortFwd {
	res := map[string][]PortFwd{}
	cur := ""
	ipv6 := false // las reglas de «Port-forwarding (ipv6)» no son de IPv4 aunque se parezcan
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r")
		t := strings.TrimSpace(l)
		for _, k := range []string{"Name:", "NetworkName:"} {
			if strings.HasPrefix(t, k) {
				cur, ipv6 = strings.TrimSpace(t[len(k):]), false
			}
		}
		low := strings.ToLower(t)
		switch {
		case strings.HasPrefix(low, "port-forwarding (ipv6)"):
			ipv6 = true
		case strings.HasPrefix(low, "port-forwarding (ipv4)"), strings.HasPrefix(low, "loopback mappings"):
			ipv6 = false
		}
		if m := reNatRule.FindStringSubmatch(l); m != nil && cur != "" && !ipv6 {
			hp, _ := strconv.Atoi(m[4])
			gp, _ := strconv.Atoi(m[6])
			res[cur] = append(res[cur], PortFwd{Name: m[1], Proto: m[2], HostIP: m[3], HostPort: hp, GuestIP: m[5], GuestPort: gp, Via: "natnetwork", Network: cur})
		}
	}
	return res
}

func isSSH(f PortFwd) bool {
	return f.Proto == "tcp" && (f.GuestPort == 22 || strings.Contains(strings.ToLower(f.Name), "ssh"))
}

// addNatNetForwards añade a la máquina las reglas de sus Redes NAT que apuntan a su IP.
func addNatNetForwards(vm *VM, host HostInfo) {
	for _, n := range vm.NICs {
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
					vm.Forwards = append(vm.Forwards, r)
				}
			}
		}
	}
}

// ---------- Edición de reglas ----------

type FwdChange struct {
	UUID    string  `json:"uuid"`
	Slot    int     `json:"slot"`
	Via     string  `json:"via"`     // nat | natnetwork
	Network string  `json:"network"` // Red NAT (solo via=natnetwork)
	Action  string  `json:"action"`  // add | delete | edit
	Rule    PortFwd `json:"rule"`
	DryRun  bool    `json:"dryRun"`
	// Para editar: la regla de antes y dónde estaba (se quita y se pone la nueva).
	Old        *PortFwd `json:"old,omitempty"`
	OldSlot    int      `json:"oldSlot,omitempty"`
	OldVia     string   `json:"oldVia,omitempty"`
	OldNetwork string   `json:"oldNetwork,omitempty"`

	skipName string // regla que se está editando: no cuenta como «ya existe» ni como puerto ocupado
	samePort bool   // el puerto del PC no cambia: lo ocupa la propia regla (VirtualBox ya escucha en él)
}

var reRuleName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,40}$`)

func validRule(r PortFwd, del bool) error {
	if !reRuleName.MatchString(r.Name) {
		return errors.New("nombre de regla no válido: usa letras, números, punto, guion o guion bajo (sin espacios)")
	}
	if del {
		return nil
	}
	if r.Proto != "tcp" && r.Proto != "udp" {
		return errors.New("protocolo no válido (tcp o udp)")
	}
	if r.HostPort < 1 || r.HostPort > 65535 || r.GuestPort < 1 || r.GuestPort > 65535 {
		return errors.New("los puertos deben estar entre 1 y 65535")
	}
	for _, ip := range []string{r.HostIP, r.GuestIP} {
		if ip != "" && net.ParseIP(ip) == nil {
			return fmt.Errorf("IP no válida: %s", ip)
		}
	}
	return nil
}

// planFwd prepara el comando para añadir o quitar una regla de reenvío.
func planFwd(c FwdChange) ([][]string, VM, error) {
	if c.Action == "edit" {
		return planFwdEdit(c)
	}
	r := c.Rule
	del := c.Action == "delete"
	if c.Action != "add" && !del {
		return nil, VM{}, errors.New("acción no válida")
	}
	if err := validRule(r, del); err != nil {
		return nil, VM{}, err
	}
	vm, err := vmInfo(c.UUID)
	if err != nil {
		return nil, VM{}, err
	}
	// El puerto del PC no debe usarlo otra regla (de cualquier máquina o Red NAT) ni otro programa.
	if h := strings.TrimSpace(r.HostIP); !del && r.Proto == "tcp" && (h == "" || h == "127.0.0.1" || h == "0.0.0.0") {
		if p := portProblemOpt(r.HostPort, allForwardUses(), vm.UUID, c.skipName, !c.samePort); p != "" {
			return nil, vm, errors.New(p + ". Elige otro puerto del PC")
		}
	}
	if c.Via == "natnetwork" {
		nn, err := cleanName(c.Network)
		if err != nil {
			return nil, vm, err
		}
		if del {
			return [][]string{{"natnetwork", "modify", "--netname", nn, "--port-forward-4", "delete", r.Name}}, vm, nil
		}
		if r.GuestIP == "" {
			return nil, vm, errors.New("en una Red NAT hay que indicar la IP de la máquina (la que tiene en esa red)")
		}
		spec := fmt.Sprintf("%s:%s:[%s]:%d:[%s]:%d", r.Name, r.Proto, r.HostIP, r.HostPort, r.GuestIP, r.GuestPort)
		return [][]string{{"natnetwork", "modify", "--netname", nn, "--port-forward-4", spec}}, vm, nil
	}
	if c.Via != "nat" {
		return nil, vm, errors.New("tipo de reenvío no válido")
	}
	if !vm.Writable {
		return nil, vm, permError(vm, "cambiar el reenvío de puertos de")
	}
	var cur NIC
	for _, n := range vm.NICs {
		if n.Slot == c.Slot {
			cur = n
		}
	}
	if cur.Type != "nat" {
		return nil, vm, fmt.Errorf("el adaptador %d no está en NAT: el reenvío de puertos solo existe en NAT y Red NAT", c.Slot)
	}
	if !del {
		for _, f := range vm.Forwards {
			if f.Via == "nat" && f.Slot == c.Slot && strings.EqualFold(f.Name, r.Name) && !strings.EqualFold(f.Name, c.skipName) {
				return nil, vm, fmt.Errorf("ya hay una regla llamada «%s» en ese adaptador", r.Name)
			}
		}
	}
	s := strconv.Itoa(c.Slot)
	arg := fmt.Sprintf("%s,%s,%s,%d,%s,%d", r.Name, r.Proto, r.HostIP, r.HostPort, r.GuestIP, r.GuestPort)
	switch {
	case isOff(vm.State):
		if del {
			return [][]string{{"modifyvm", c.UUID, "--natpf" + s, "delete", r.Name}}, vm, nil
		}
		return [][]string{{"modifyvm", c.UUID, "--natpf" + s, arg}}, vm, nil
	case isLive(vm.State):
		if del {
			return [][]string{{"controlvm", c.UUID, "natpf" + s, "delete", r.Name}}, vm, nil
		}
		return [][]string{{"controlvm", c.UUID, "natpf" + s, arg}}, vm, nil
	}
	return nil, vm, fmt.Errorf("la máquina está en estado «%s»: arráncala o apágala para cambiar el reenvío", vm.State)
}

// planFwdEdit cambia una regla: quita la de antes y añade la nueva (puede cambiar de adaptador).
func planFwdEdit(c FwdChange) ([][]string, VM, error) {
	if c.Old == nil {
		return nil, VM{}, errors.New("falta la regla que se quiere cambiar")
	}
	o := *c.Old
	oldVia, oldSlot, oldNet := c.OldVia, c.OldSlot, c.OldNetwork
	if oldVia == "" {
		oldVia, oldSlot, oldNet = c.Via, c.Slot, c.Network
	}
	del, vm, err := planFwd(FwdChange{UUID: c.UUID, Slot: oldSlot, Via: oldVia, Network: oldNet, Action: "delete", Rule: o})
	if err != nil {
		return nil, vm, err
	}
	sameTarget := oldVia == c.Via && oldSlot == c.Slot && strings.EqualFold(oldNet, c.Network)
	add := c
	add.Action, add.Old = "add", nil
	if sameTarget {
		add.skipName = o.Name
	}
	add.samePort = o.HostPort == c.Rule.HostPort && o.Proto == c.Rule.Proto
	if add.samePort || sameTarget {
		add.skipName = o.Name
	}
	addPlan, vm, err := planFwd(add)
	if err != nil {
		return nil, vm, err
	}
	return append(del, addPlan...), vm, nil
}

// handleFwd añade o quita una regla de reenvío de puertos.
func handleFwd(w http.ResponseWriter, r *http.Request) {
	var c FwdChange
	if !readJSON(w, r, &c) {
		return
	}
	id, ok := vmID(c.UUID)
	if !ok {
		errJSON(w, errBadRequest, nil)
		return
	}
	c.UUID = id
	modMu.Lock()
	defer modMu.Unlock()
	plan, vm, err := planFwd(c)
	if err != nil {
		errJSON(w, err, nil)
		return
	}
	if !c.DryRun {
		defer invalidateForwardUses()
	}
	verb := "Reenvío · añadir"
	if c.Action == "delete" {
		verb = "Reenvío · quitar"
	} else if c.Action == "edit" {
		verb = "Reenvío · cambiar"
	}
	if c.Via == "natnetwork" { // la regla es de la Red NAT, no de la máquina: sin copia del .vbox
		runPlan(w, plan, vm.Name, c.DryRun)
		if !c.DryRun {
			invalidateHostCache()
		}
		return
	}
	runPlanBackup(w, plan, vm, fmt.Sprintf("%s «%s» (%d→%d)", verb, c.Rule.Name, c.Rule.HostPort, c.Rule.GuestPort), c.DryRun)
}

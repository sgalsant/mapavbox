// Reenvío de puertos de NAT y de Red NAT.
package main

import (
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
	for _, l := range strings.Split(out, "\n") {
		l = strings.TrimRight(l, "\r")
		t := strings.TrimSpace(l)
		for _, k := range []string{"Name:", "NetworkName:"} {
			if strings.HasPrefix(t, k) {
				cur = strings.TrimSpace(t[len(k):])
			}
		}
		if m := reNatRule.FindStringSubmatch(l); m != nil && cur != "" {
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

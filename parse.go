// Intérpretes de la salida de VBoxManage.
package main

import (
	"regexp"
	"strings"
)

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

func yes(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "yes" || s == "true" || s == "on" || s == "enabled" || s == "1"
}

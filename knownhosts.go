package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Huellas de servidor SSH guardadas.
// MapaVBox usa un known_hosts propio por máquina (ssh/known_hosts_<id>), pero el alumno
// también puede haber conectado a mano con ssh, que guarda en %USERPROFILE%\.ssh\known_hosts.
// Cuando la máquina cambia de claves (reinstalada, clonada, claves regeneradas…) ssh se niega
// a conectar; borrar la huella vieja es lo mismo que «ssh-keygen -R [host]:puerto».

func appKnownHosts(id string) string { return filepath.Join(sshDir(), "known_hosts_"+id[:8]) }

func userKnownHosts() string {
	h, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(h, ".ssh", "known_hosts")
}

// khName es como ssh escribe el servidor: «host» con el puerto 22 y «[host]:puerto» con otro.
func khName(host string, port int) string {
	if port == 22 {
		return host
	}
	return "[" + host + "]:" + strconv.Itoa(port)
}

// khMatch dice si el primer campo de una línea de known_hosts nombra a ese servidor
// (en claro, en una lista separada por comas, o con el formato cifrado |1|sal|hash).
func khMatch(field, name string) bool {
	for _, p := range strings.Split(field, ",") {
		if p == name {
			return true
		}
		if strings.HasPrefix(p, "|1|") {
			parts := strings.Split(p[3:], "|")
			if len(parts) != 2 {
				continue
			}
			salt, e1 := base64.StdEncoding.DecodeString(parts[0])
			want, e2 := base64.StdEncoding.DecodeString(parts[1])
			if e1 != nil || e2 != nil {
				continue
			}
			m := hmac.New(sha1.New, salt)
			m.Write([]byte(name))
			if hmac.Equal(m.Sum(nil), want) {
				return true
			}
		}
	}
	return false
}

// khEntries cuenta las líneas de un known_hosts que nombran al servidor (las @revoked y
// @cert-authority no se tocan).
func khFilter(b []byte, name string) (keep []byte, removed int) {
	var out bytes.Buffer
	for _, line := range strings.SplitAfter(string(b), "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") && !strings.HasPrefix(t, "@") {
			if f := strings.Fields(t); len(f) > 0 && khMatch(f[0], name) {
				removed++
				continue
			}
		}
		out.WriteString(line)
	}
	return out.Bytes(), removed
}

// knownHostState dice dónde hay una huella guardada de ese servidor.
func knownHostState(id, host string, port int) (app bool, user int) {
	if fi, err := os.Stat(appKnownHosts(id)); err == nil && fi.Size() > 0 {
		app = true
	}
	if p := userKnownHosts(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			_, user = khFilter(b, khName(host, port))
		}
	}
	return
}

// forgetHostKey borra la huella de la máquina: el archivo propio de MapaVBox pasa a .old y,
// en el known_hosts del usuario, se quitan las líneas de ese servidor (copia en known_hosts.old,
// como hace ssh-keygen -R).
func forgetHostKey(id, host string, port int) (app bool, user int, err error) {
	if kh := appKnownHosts(id); fileExists(kh) {
		_ = os.Remove(kh + ".old")
		if err = os.Rename(kh, kh+".old"); err != nil {
			return
		}
		app = true
	}
	p := userKnownHosts()
	if p == "" {
		return
	}
	b, e := os.ReadFile(p)
	if e != nil {
		return
	}
	keep, n := khFilter(b, khName(host, port))
	if n == 0 {
		return
	}
	if err = os.WriteFile(p+".old", b, 0o600); err != nil {
		return
	}
	if err = os.WriteFile(p, keep, 0o600); err != nil {
		return
	}
	user = n
	return
}

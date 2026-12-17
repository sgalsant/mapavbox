package main

// Detección ligera de cambios en VirtualBox y aviso al navegador (Server-Sent Events).
//
// Coste: cada 1,5 s solo se consulta la fecha de modificación de VirtualBox.xml y
// de los .vbox (sin lanzar ningún programa); cada 5 s se ejecuta una única vez
// "VBoxManage list runningvms". Todo se detiene si no hay ninguna pestaña abierta.

import (
	"encoding/xml"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	evMu      sync.Mutex
	evClients = map[chan string]bool{}
)

func broadcast(msg string) {
	evMu.Lock()
	defer evMu.Unlock()
	for ch := range evClients {
		select {
		case ch <- msg:
		default: // cliente lento: se descarta, el siguiente aviso lo pondrá al día
		}
	}
}

func clientCount() int {
	evMu.Lock()
	defer evMu.Unlock()
	return len(evClients)
}

func handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "sin streaming", 500)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	ch := make(chan string, 8)
	evMu.Lock()
	evClients[ch] = true
	evMu.Unlock()
	defer func() {
		evMu.Lock()
		delete(evClients, ch)
		evMu.Unlock()
	}()
	fmt.Fprint(w, "retry: 3000\n\ndata: {\"type\":\"hello\"}\n\n")
	fl.Flush()
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m := <-ch:
			fmt.Fprintf(w, "data: %s\n\n", m)
			fl.Flush()
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---------- Vigilante ----------

func vboxUserHome() string {
	if d := os.Getenv("VBOX_USER_HOME"); d != "" {
		return d
	}
	h, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "windows":
		return filepath.Join(h, ".VirtualBox")
	case "darwin":
		return filepath.Join(h, "Library", "VirtualBox")
	}
	if p := filepath.Join(h, ".config", "VirtualBox"); fileExists(filepath.Join(p, "VirtualBox.xml")) {
		return p
	}
	return filepath.Join(h, ".VirtualBox")
}

type vboxGlobal struct {
	Entries []struct {
		UUID string `xml:"uuid,attr"`
		Src  string `xml:"src,attr"`
	} `xml:"Global>MachineRegistry>MachineEntry"`
}

// machineFiles lee de VirtualBox.xml la lista de archivos .vbox registrados.
func machineFiles(globalXML string) []string {
	b, err := os.ReadFile(globalXML)
	if err != nil {
		return nil
	}
	var g vboxGlobal
	if xml.Unmarshal(b, &g) != nil {
		return nil
	}
	var res []string
	base := filepath.Dir(globalXML)
	for _, e := range g.Entries {
		p := e.Src
		if p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(base, p)
		}
		res = append(res, p)
	}
	return res
}

func mtime(p string) int64 {
	if st, err := os.Stat(p); err == nil {
		return st.ModTime().UnixNano() ^ st.Size()
	}
	return -1
}

func startWatcher() {
	go func() {
		globalXML := filepath.Join(vboxUserHome(), "VirtualBox.xml")
		files := machineFiles(globalXML)
		stamps := map[string]int64{}
		gStamp := mtime(globalXML)
		for _, f := range files {
			stamps[f] = mtime(f)
		}
		lastRunning := ""
		tick := 0
		var pending []string
		var pendingAt time.Time
		for {
			time.Sleep(1500 * time.Millisecond)
			tick++
			if clientCount() == 0 || getVBox() == "" {
				lastRunning = ""
				continue
			}
			reason := ""
			// 1) VirtualBox.xml: máquinas añadidas/quitadas, Redes NAT…
			if s := mtime(globalXML); s != gStamp {
				gStamp = s
				files = machineFiles(globalXML)
				invalidateHostCache()
				reason = "registro"
			}
			// 2) .vbox de cada máquina: cambia al encender/apagar/guardar o al modificarla
			seen := map[string]bool{}
			for _, f := range files {
				seen[f] = true
				if s := mtime(f); s != stamps[f] {
					if _, known := stamps[f]; known && reason == "" {
						reason = "maquina"
					}
					stamps[f] = s
				}
			}
			for f := range stamps {
				if !seen[f] {
					delete(stamps, f)
				}
			}
			// 3) cada 5 s, qué máquinas están en marcha (detecta pausas, arranques desde otro programa…)
			if tick%3 == 0 {
				if out, err := vbox("list", "runningvms"); err == nil {
					ids := []string{}
					for _, v := range parseListVMs(out) {
						ids = append(ids, v[1])
					}
					sort.Strings(ids)
					cur := strings.Join(ids, ",")
					if lastRunning != "" && cur != lastRunning && reason == "" {
						reason = "encendidas"
					}
					lastRunning = cur
				}
			}
			if reason != "" {
				pending = append(pending, reason)
				if pendingAt.IsZero() {
					pendingAt = time.Now()
				}
			}
			// agrupa ráfagas (VirtualBox escribe varias veces seguidas)
			if len(pending) > 0 && time.Since(pendingAt) >= 1200*time.Millisecond {
				clearPermCache()
				invalidateGroups() // los grupos se guardan en los .vbox y en VirtualBox.xml
				broadcast(fmt.Sprintf(`{"type":"change","reason":%q}`, pending[0]))
				pending, pendingAt = nil, time.Time{}
			}
		}
	}()
}

// Uso de CPU y RAM del PC anfitrión.
package main

import (
	"net/http"
	"runtime"
	"strconv"
	"sync"
	"time"
)

type hostSample struct {
	T   int64   `json:"t"`
	CPU float64 `json:"cpu"`
	Mem float64 `json:"mem"`
}

var (
	statMu   sync.Mutex
	statHist []hostSample
	memTotal uint64
	memAvail uint64
	statsOK  bool
)

func startSampler() {
	go func() {
		pi, pt, ok := cpuTimes()
		for {
			time.Sleep(time.Second)
			i, t, ok2 := cpuTimes()
			cpu := -1.0
			if ok && ok2 && t > pt {
				cpu = 100 * (1 - float64(i-pi)/float64(t-pt))
				if cpu < 0 {
					cpu = 0
				}
			}
			pi, pt, ok = i, t, ok2
			tot, av, mok := memInfo()
			statMu.Lock()
			statsOK = ok2 || mok
			if mok {
				memTotal, memAvail = tot, av
			}
			mem := -1.0
			if mok && tot > 0 {
				mem = 100 * float64(tot-av) / float64(tot)
			}
			statHist = append(statHist, hostSample{T: time.Now().Unix(), CPU: cpu, Mem: mem})
			if len(statHist) > 90 {
				statHist = statHist[len(statHist)-90:]
			}
			statMu.Unlock()
		}
	}()
}

func hostTotalMB() int {
	statMu.Lock()
	defer statMu.Unlock()
	return int(memTotal / (1024 * 1024))
}

type runningVM struct {
	UUID   string `json:"uuid"`
	Name   string `json:"name"`
	CPUs   int    `json:"cpus"`
	Memory int    `json:"memory"`
}

func handleHost(w http.ResponseWriter, r *http.Request) {
	statMu.Lock()
	hist := append([]hostSample{}, statHist...)
	res := map[string]any{
		"ok": true, "available": statsOK, "cores": runtime.NumCPU(),
		"memTotalMB": int(memTotal / (1024 * 1024)), "memAvailMB": int(memAvail / (1024 * 1024)),
		"history": hist,
	}
	statMu.Unlock()
	if r.URL.Query().Get("detail") == "1" {
		out, _ := vbox("list", "runningvms")
		list := parseListVMs(out)
		vms := make([]runningVM, len(list))
		var wg sync.WaitGroup
		for i, v := range list {
			wg.Add(1)
			go func(i int, name, id string) {
				defer wg.Done()
				vms[i] = runningVM{UUID: id, Name: name}
				if o, err := vbox("showvminfo", id, "--machinereadable"); err == nil {
					m := parseMachineReadable(o)
					vms[i].CPUs, _ = strconv.Atoi(m["cpus"])
					vms[i].Memory, _ = strconv.Atoi(m["memory"])
				}
			}(i, v[0], v[1])
		}
		wg.Wait()
		res["running"] = vms
	}
	writeJSON(w, 200, res)
}

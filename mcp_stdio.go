// «MapaVBox.exe -mcp»: puente MCP por stdio (lo que esperan Claude Desktop y otros
// clientes). Reenvía cada mensaje al MapaVBox abierto, que es quien decide si el
// acceso está permitido; si no está abierto, lo abre.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

var serverAddr = "127.0.0.1:47815"

func osExecutable() (string, error) { return os.Executable() }

func mcpStdioMain() {
	in := bufio.NewReaderSize(os.Stdin, 1<<16)
	out := bufio.NewWriter(os.Stdout)
	client := &http.Client{Timeout: 25 * time.Minute} // clonar o una instantánea pueden tardar
	for {
		line, err := in.ReadBytes('\n')
		line = bytes.TrimSpace(line)
		if len(line) > 0 {
			if resp := mcpForward(client, line); resp != nil {
				out.Write(resp)
				out.WriteByte('\n')
				out.Flush()
			}
		}
		if err != nil {
			return // stdin cerrado: el cliente ha terminado
		}
	}
}

// mcpForward envía un mensaje JSON-RPC al servidor y devuelve la respuesta (nil si era una notificación).
func mcpForward(client *http.Client, msg []byte) []byte {
	var probe struct {
		ID json.RawMessage `json:"id"`
	}
	_ = json.Unmarshal(msg, &probe)
	fail := func(text string) []byte {
		if len(probe.ID) == 0 {
			return nil
		}
		b, _ := json.Marshal(rpcError(probe.ID, -32001, text))
		return b
	}
	c := loadConfig()
	if c.MCP == "" || c.MCPToken == "" {
		return fail(mcpOff)
	}
	addr := c.Addr
	if addr == "" {
		addr = serverAddr
	}
	post := func() (*http.Response, error) {
		req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/mcp", bytes.NewReader(msg))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		req.Header.Set("Authorization", "Bearer "+loadConfig().MCPToken)
		return client.Do(req)
	}
	resp, err := post()
	if err != nil { // MapaVBox no está abierto: se abre (con su ventana) y se reintenta
		if exe, e := os.Executable(); e == nil {
			cmd := exec.Command(exe)
			hideConsoleOff(cmd)
			_ = cmd.Start()
			for i := 0; i < 40 && err != nil; i++ {
				time.Sleep(250 * time.Millisecond)
				if c2 := loadConfig(); c2.Addr != "" {
					addr = c2.Addr
				}
				resp, err = post()
			}
		}
		if err != nil {
			return fail("MapaVBox no está abierto y no se ha podido abrir. Ábrelo y vuelve a intentarlo.")
		}
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode == http.StatusAccepted || len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if !strings.HasPrefix(strings.TrimSpace(string(body)), "{") && !strings.HasPrefix(strings.TrimSpace(string(body)), "[") {
		return fail(fmt.Sprintf("respuesta inesperada de MapaVBox (%d): %s", resp.StatusCode, strings.TrimSpace(string(body))))
	}
	return bytes.TrimSpace(body)
}

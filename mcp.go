// Servidor MCP (Model Context Protocol): deja que un asistente de IA consulte y,
// si se permite en Ajustes, cambie las máquinas con las mismas comprobaciones
// que la interfaz (cada herramienta llama al mismo manejador que la página).
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
)

// Modos: "" (desactivado) | "read" (solo consultar) | "write" (consultar y cambiar)
func mcpMode() (mode, tok string) {
	c := loadConfig()
	switch c.MCP {
	case "read", "write":
		return c.MCP, c.MCPToken
	}
	return "", c.MCPToken
}

func newMCPToken() string {
	b := make([]byte, 24)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// handleMCPConfig: la página lee y cambia el modo (con el token normal de /api/).
func handleMCPConfig(w http.ResponseWriter, r *http.Request) {
	reply := func() {
		c := loadConfig()
		exe, _ := osExecutable()
		writeJSON(w, 200, map[string]any{"ok": true, "mode": c.MCP, "token": c.MCPToken, "exe": exe, "url": "http://" + serverAddr + "/mcp"})
	}
	if r.Method == http.MethodGet {
		reply()
		return
	}
	var c struct {
		Mode  string `json:"mode"`
		Regen bool   `json:"regen"`
	}
	if !readJSON(w, r, &c) {
		return
	}
	if c.Mode != "" && c.Mode != "read" && c.Mode != "write" && c.Mode != "off" {
		errJSON(w, errBadRequest, nil)
		return
	}
	cfg := loadConfig()
	if c.Mode == "off" {
		cfg.MCP = ""
	} else if c.Mode != "" {
		cfg.MCP = c.Mode
	}
	if cfg.MCPToken == "" || c.Regen {
		cfg.MCPToken = newMCPToken()
	}
	if err := saveConfig(cfg); err != nil {
		errJSON(w, fmt.Errorf("no se pudo guardar la configuración: %v", err), nil)
		return
	}
	reply()
}

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

func rpcResult(id json.RawMessage, v any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": v}
}
func rpcError(id json.RawMessage, code int, msg string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}}
}

const mcpOff = "El acceso de asistentes de IA está desactivado en MapaVBox. Actívalo en MapaVBox → Ajustes → «Asistentes de IA (MCP)»."

// handleMCP: transporte HTTP «streamable» (respuestas JSON) en POST /mcp.
func handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "usa POST", http.StatusMethodNotAllowed)
		return
	}
	if o := r.Header.Get("Origin"); o != "" { // una página web no puede usar el MCP
		http.Error(w, "origen no permitido", http.StatusForbidden)
		return
	}
	mode, tok := mcpMode()
	got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if mode == "" {
		writeJSON(w, 403, rpcError(nil, -32001, mcpOff))
		return
	}
	if tok == "" || subtle.ConstantTimeCompare([]byte(got), []byte(tok)) != 1 {
		writeJSON(w, 401, rpcError(nil, -32001, "Clave del MCP no válida: cópiala de nuevo desde MapaVBox → Ajustes."))
		return
	}
	var body bytes.Buffer
	if _, err := body.ReadFrom(http.MaxBytesReader(w, r.Body, maxBody)); err != nil {
		writeJSON(w, 400, rpcError(nil, -32700, "petición demasiado grande"))
		return
	}
	raw := bytes.TrimSpace(body.Bytes())
	if len(raw) > 0 && raw[0] == '[' { // lote
		var reqs []rpcReq
		if json.Unmarshal(raw, &reqs) != nil {
			writeJSON(w, 400, rpcError(nil, -32700, "JSON no válido"))
			return
		}
		var out []any
		for _, q := range reqs {
			if res := mcpDispatch(q, mode); res != nil {
				out = append(out, res)
			}
		}
		if len(out) == 0 {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, 200, out)
		return
	}
	var q rpcReq
	if json.Unmarshal(raw, &q) != nil {
		writeJSON(w, 400, rpcError(nil, -32700, "JSON no válido"))
		return
	}
	res := mcpDispatch(q, mode)
	if res == nil { // notificación
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, 200, res)
}

func mcpDispatch(q rpcReq, mode string) any {
	if len(q.ID) == 0 { // notificaciones (initialized, cancelled…): sin respuesta
		return nil
	}
	switch q.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(q.Params, &p)
		pv := p.ProtocolVersion
		if pv == "" {
			pv = "2025-06-18"
		}
		perm := "solo puedes consultar"
		if mode == "write" {
			perm = "puedes consultar y hacer cambios"
		}
		return rpcResult(q.ID, map[string]any{
			"protocolVersion": pv,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "mapavbox", "title": "MapaVBox", "version": version},
			"instructions": "MapaVBox muestra y configura la red de las máquinas virtuales de VirtualBox de este PC (" + perm + "). " +
				"Antes de cambiar algo, consulta con ver_topologia o ver_maquina. Las máquinas se nombran por su nombre exacto. " +
				"Cada cambio guarda antes una copia del .vbox y aparece en la ventana de MapaVBox del usuario; usa simular=true para ver el comando VBoxManage sin ejecutarlo. " +
				"Explica al alumno qué haces y por qué: la herramienta es para aprender redes.",
		})
	case "ping":
		return rpcResult(q.ID, map[string]any{})
	case "tools/list":
		return rpcResult(q.ID, map[string]any{"tools": mcpTools(mode)})
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if json.Unmarshal(q.Params, &p) != nil {
			return rpcError(q.ID, -32602, "parámetros no válidos")
		}
		text, isErr := mcpCall(p.Name, p.Arguments, mode)
		return rpcResult(q.ID, map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": isErr})
	}
	return rpcError(q.ID, -32601, "método no disponible: "+q.Method)
}

// ---------- Herramientas ----------

type tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
	write       bool
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}
func str(desc string, enum ...string) map[string]any {
	s := map[string]any{"type": "string", "description": desc}
	if len(enum) > 0 {
		s["enum"] = enum
	}
	return s
}
func num(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

var (
	pMaquina = str("Nombre exacto de la máquina (o su UUID)")
	pSimular = map[string]any{"type": "boolean", "description": "true = solo muestra el comando VBoxManage, sin ejecutarlo"}
	ro       = map[string]any{"readOnlyHint": true}
	rw       = map[string]any{"readOnlyHint": false, "destructiveHint": false}
)

func allTools() []tool {
	return []tool{
		{Name: "listar_maquinas", Title: "Listar máquinas", Annotations: ro, InputSchema: obj(map[string]any{}),
			Description: "Lista las máquinas virtuales de VirtualBox con su estado y a qué red va cada tarjeta."},
		{Name: "ver_maquina", Title: "Ver una máquina", Annotations: ro, InputSchema: obj(map[string]any{"maquina": pMaquina}, "maquina"),
			Description: "Detalle de una máquina: tarjetas de red (tipo, red, MAC, IP si tiene Guest Additions, cable), reenvíos de puertos, instantáneas, CPU, memoria y permisos del usuario."},
		{Name: "ver_topologia", Title: "Ver la topología", Annotations: ro, InputSchema: obj(map[string]any{}),
			Description: "Resumen de la red: qué máquinas (y con qué IP) hay en cada red interna, Red NAT, solo-anfitrión o puente, y cuáles usan NAT."},
		{Name: "ver_redes_del_pc", Title: "Redes del PC", Annotations: ro, InputSchema: obj(map[string]any{}),
			Description: "Redes que ofrece VirtualBox en este PC: adaptadores puente y solo-anfitrión, Redes NAT, redes internas y servidores DHCP."},
		{Name: "encender_apagar", Title: "Encender o apagar", write: true, Annotations: rw,
			InputSchema: obj(map[string]any{"maquina": pMaquina, "accion": str("Qué hacer", "iniciar", "iniciar_sin_ventana", "apagar", "forzar_apagado", "reiniciar", "pausar", "reanudar", "guardar_estado")}, "maquina", "accion"),
			Description: "Enciende, apaga (ordenadamente o forzado), reinicia, pausa, reanuda o guarda el estado de una máquina."},
		{Name: "configurar_tarjeta", Title: "Configurar una tarjeta de red", write: true, Annotations: rw,
			InputSchema: obj(map[string]any{"maquina": pMaquina, "adaptador": num("Número de adaptador, de 1 a 8"),
				"tipo":  str("A qué se conecta: nat, natnetwork (Red NAT), intnet (red interna), bridged (puente), hostonly (solo-anfitrión), null (instalada pero sin conectar) o none (quitar la tarjeta)", "nat", "natnetwork", "intnet", "bridged", "hostonly", "null", "none"),
				"red":   str("Nombre de la red: red interna, Red NAT, adaptador puente o solo-anfitrión. No hace falta en nat, null y none"),
				"cable": map[string]any{"type": "boolean", "description": "Cable conectado (por defecto, como esté ahora)"}, "simular": pSimular}, "maquina", "adaptador", "tipo"),
			Description: "Conecta una tarjeta a una red, la cambia de red, la deja sin conectar o la quita. Para añadir o quitar tarjetas la máquina debe estar apagada; con ella encendida se puede cambiar la red a la que va."},
		{Name: "reenvio_puerto", Title: "Reenvío de puertos", write: true, Annotations: rw,
			InputSchema: obj(map[string]any{"maquina": pMaquina, "accion": str("anadir o quitar", "anadir", "quitar"), "nombre": str("Nombre de la regla (por ejemplo ssh o http)"),
				"protocolo": str("tcp o udp", "tcp", "udp"), "puerto_pc": num("Puerto del PC (127.0.0.1)"), "puerto_maquina": num("Puerto dentro de la máquina"),
				"adaptador": num("Adaptador NAT (por defecto el primero en NAT)"), "simular": pSimular}, "maquina", "accion", "nombre"),
			Description: "Añade o quita una regla de reenvío de puertos de una tarjeta NAT (escucha solo en 127.0.0.1). Rechaza puertos del PC ocupados por otra regla o programa."},
		{Name: "instantanea", Title: "Instantáneas", write: true, Annotations: map[string]any{"readOnlyHint": false, "destructiveHint": true},
			InputSchema: obj(map[string]any{"maquina": pMaquina, "accion": str("tomar, restaurar o borrar", "tomar", "restaurar", "borrar"), "nombre": str("Nombre de la instantánea"), "simular": pSimular}, "maquina", "accion", "nombre"),
			Description: "Toma, restaura (máquina apagada; pierde lo hecho desde entonces) o borra una instantánea."},
		{Name: "cambiar_hardware", Title: "Procesadores y memoria", write: true, Annotations: rw,
			InputSchema: obj(map[string]any{"maquina": pMaquina, "cpus": num("Procesadores"), "memoria_mb": num("Memoria en MB"), "simular": pSimular}, "maquina"),
			Description: "Cambia el número de procesadores y la memoria (máquina apagada)."},
	}
}

func mcpTools(mode string) []tool {
	var out []tool
	for _, t := range allTools() {
		if !t.write || mode == "write" {
			out = append(out, t)
		}
	}
	return out
}

func argStr(a map[string]any, k string) string {
	if v, ok := a[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}
func argInt(a map[string]any, k string) (int, bool) {
	switch v := a[k].(type) {
	case float64:
		return int(v), true
	case string:
		var n int
		_, err := fmt.Sscanf(v, "%d", &n)
		return n, err == nil
	}
	return 0, false
}
func argBool(a map[string]any, k string) (bool, bool) { v, ok := a[k].(bool); return v, ok }

// findVM busca por UUID o por nombre (exacto y, si no, sin distinguir mayúsculas).
func findVM(name string) (VM, error) {
	if name == "" {
		return VM{}, errors.New("falta el nombre de la máquina")
	}
	list, err := listVMs()
	if err != nil {
		return VM{}, err
	}
	var hit *VMListItem
	for i, v := range list {
		if strings.EqualFold(v.UUID, name) || v.Name == name {
			hit = &list[i]
			break
		}
	}
	if hit == nil {
		for i, v := range list {
			if strings.EqualFold(v.Name, name) {
				hit = &list[i]
				break
			}
		}
	}
	if hit == nil {
		names := []string{}
		for _, v := range list {
			names = append(names, v.Name)
		}
		return VM{}, fmt.Errorf("no hay ninguna máquina llamada «%s». Máquinas: %s", name, strings.Join(names, ", "))
	}
	return vmInfo(hit.UUID)
}

// callHandler ejecuta un manejador de /api/ como lo haría la página.
func callHandler(h http.HandlerFunc, body any) map[string]any {
	b, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/api/mcp", bytes.NewReader(b))
	rec := httptest.NewRecorder()
	h(rec, req)
	var out map[string]any
	if json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		return map[string]any{"ok": false, "error": strings.TrimSpace(rec.Body.String())}
	}
	return out
}

func toJSON(v any) string { b, _ := json.MarshalIndent(v, "", "  "); return string(b) }

// summarize convierte la respuesta de un manejador en texto para la IA y avisa a la página.
func summarize(what string, res map[string]any, dry bool) (string, bool) {
	var cmds []string
	if l, ok := res["commands"].([]any); ok {
		for _, c := range l {
			if m, ok := c.(map[string]any); ok {
				line, _ := m["cmd"].(string)
				if out, _ := m["output"].(string); out != "" && !dry {
					line += "\n  → " + strings.TrimSpace(out)
				}
				cmds = append(cmds, line)
			}
		}
	}
	ok, _ := res["ok"].(bool)
	if !ok {
		e, _ := res["error"].(string)
		if e == "" {
			e = "no se pudo hacer"
		}
		msg := "No se ha hecho: " + e
		if len(cmds) > 0 {
			msg += "\nComandos:\n" + strings.Join(cmds, "\n")
		}
		return msg, true
	}
	if dry {
		if len(cmds) == 0 {
			return "Simulación: no habría nada que cambiar.", false
		}
		return "Simulación (no se ha ejecutado). Se ejecutaría:\n" + strings.Join(cmds, "\n"), false
	}
	ev, _ := json.Marshal(map[string]any{"type": "mcp", "text": what, "commands": res["commands"]})
	broadcast(string(ev))
	if len(cmds) == 0 {
		return what + ": no había nada que cambiar.", false
	}
	return what + ". Hecho. Comandos ejecutados:\n" + strings.Join(cmds, "\n"), false
}

func mcpCall(name string, a map[string]any, mode string) (string, bool) {
	if a == nil {
		a = map[string]any{}
	}
	var t *tool
	for _, x := range allTools() {
		if x.Name == name {
			x := x
			t = &x
		}
	}
	if t == nil {
		return "Herramienta desconocida: " + name, true
	}
	if t.write && mode != "write" {
		return "MapaVBox solo permite consultar. Para hacer cambios, el usuario debe elegir «Consultar y cambiar» en MapaVBox → Ajustes → «Asistentes de IA (MCP)».", true
	}
	if getVBox() == "" {
		return "MapaVBox no encuentra VBoxManage: indícalo en MapaVBox → Ajustes.", true
	}
	dry, _ := argBool(a, "simular")
	switch name {
	case "listar_maquinas":
		list, err := listVMs()
		if err != nil {
			return err.Error(), true
		}
		var out []map[string]any
		for _, b := range list {
			vm, err := vmInfo(b.UUID)
			if err != nil {
				out = append(out, map[string]any{"nombre": b.Name, "uuid": b.UUID, "error": err.Error()})
				continue
			}
			nics := []string{}
			for _, n := range vm.NICs {
				if n.Type != "none" {
					d := fmt.Sprintf("adap. %d: %s", n.Slot, n.Type)
					if n.Network != "" {
						d += " «" + n.Network + "»"
					}
					if n.GuestIP != "" {
						d += " " + n.GuestIP
					}
					nics = append(nics, d)
				}
			}
			out = append(out, map[string]any{"nombre": vm.Name, "estado": vm.State, "so": vm.OSType, "tarjetas": nics})
		}
		return toJSON(out), false
	case "ver_maquina":
		vm, err := findVM(argStr(a, "maquina"))
		if err != nil {
			return err.Error(), true
		}
		nics := []NIC{}
		for _, n := range vm.NICs {
			if n.Type != "none" {
				nics = append(nics, n)
			}
		}
		vm.NICs = nics
		return toJSON(vm), false
	case "ver_redes_del_pc":
		h := hostInfo()
		return toJSON(h), false
	case "ver_topologia":
		return topologyText()
	case "encender_apagar":
		vm, err := findVM(argStr(a, "maquina"))
		if err != nil {
			return err.Error(), true
		}
		act := map[string]string{"iniciar": "start", "iniciar_sin_ventana": "headless", "apagar": "acpi", "forzar_apagado": "poweroff",
			"reiniciar": "reset", "pausar": "pause", "reanudar": "resume", "guardar_estado": "savestate"}[argStr(a, "accion")]
		if act == "" {
			return "acción no válida", true
		}
		return summarize("La IA ha usado «"+argStr(a, "accion")+"» en «"+vm.Name+"»", callHandler(handlePower, map[string]any{"uuid": vm.UUID, "action": act}), false)
	case "configurar_tarjeta":
		vm, err := findVM(argStr(a, "maquina"))
		if err != nil {
			return err.Error(), true
		}
		slot, _ := argInt(a, "adaptador")
		typ := argStr(a, "tipo")
		cable := true
		for _, n := range vm.NICs {
			if n.Slot == slot && n.Type != "none" {
				cable = n.Cable
			}
		}
		if v, ok := argBool(a, "cable"); ok {
			cable = v
		}
		ch := NicChange{UUID: vm.UUID, Slot: slot, Type: typ, Network: argStr(a, "red"), Cable: cable, DryRun: dry}
		if typ == "none" {
			ch.Cable = false
		}
		return summarize(fmt.Sprintf("La IA ha configurado el adaptador %d de «%s» (%s)", slot, vm.Name, typ), callHandler(handleNic, ch), dry)
	case "reenvio_puerto":
		vm, err := findVM(argStr(a, "maquina"))
		if err != nil {
			return err.Error(), true
		}
		slot, hasSlot := argInt(a, "adaptador")
		if !hasSlot {
			for _, n := range vm.NICs {
				if n.Type == "nat" {
					slot = n.Slot
					break
				}
			}
		}
		if slot == 0 {
			return "la máquina no tiene ninguna tarjeta en NAT", true
		}
		rule := PortFwd{Name: argStr(a, "nombre"), Proto: argStr(a, "protocolo"), HostIP: "127.0.0.1"}
		if rule.Proto == "" {
			rule.Proto = "tcp"
		}
		rule.HostPort, _ = argInt(a, "puerto_pc")
		rule.GuestPort, _ = argInt(a, "puerto_maquina")
		action := "add"
		if argStr(a, "accion") == "quitar" {
			action = "delete"
			for _, f := range vm.Forwards {
				if f.Via == "nat" && f.Slot == slot && strings.EqualFold(f.Name, rule.Name) {
					rule = f
				}
			}
		}
		res := callHandler(handleFwd, FwdChange{UUID: vm.UUID, Slot: slot, Via: "nat", Action: action, Rule: rule, DryRun: dry})
		return summarize(fmt.Sprintf("La IA ha %s la regla «%s» de «%s»", map[string]string{"add": "añadido", "delete": "quitado"}[action], rule.Name, vm.Name), res, dry)
	case "instantanea":
		vm, err := findVM(argStr(a, "maquina"))
		if err != nil {
			return err.Error(), true
		}
		nm := argStr(a, "nombre")
		act := map[string]string{"tomar": "take", "restaurar": "restore", "borrar": "delete"}[argStr(a, "accion")]
		snap := ""
		for _, s := range vm.Snapshots {
			if strings.EqualFold(s.Name, nm) {
				snap = s.UUID
			}
		}
		if act != "take" && snap == "" {
			names := []string{}
			for _, s := range vm.Snapshots {
				names = append(names, s.Name)
			}
			sort.Strings(names)
			return fmt.Sprintf("«%s» no tiene ninguna instantánea llamada «%s». Tiene: %s", vm.Name, nm, strings.Join(names, ", ")), true
		}
		res := callHandler(handleSnapshot, map[string]any{"uuid": vm.UUID, "action": act, "name": nm, "snap": snap, "dryRun": dry})
		return summarize(fmt.Sprintf("La IA ha usado «%s» con la instantánea «%s» de «%s»", argStr(a, "accion"), nm, vm.Name), res, dry)
	case "cambiar_hardware":
		vm, err := findVM(argStr(a, "maquina"))
		if err != nil {
			return err.Error(), true
		}
		cpus, ok1 := argInt(a, "cpus")
		mem, ok2 := argInt(a, "memoria_mb")
		if !ok1 {
			cpus = vm.CPUs
		}
		if !ok2 {
			mem = vm.Memory
		}
		res := callHandler(handleHW, map[string]any{"uuid": vm.UUID, "cpus": cpus, "memory": mem, "dryRun": dry})
		return summarize(fmt.Sprintf("La IA ha cambiado el hardware de «%s» (%d CPU, %d MB)", vm.Name, cpus, mem), res, dry)
	}
	return "herramienta no implementada", true
}

// topologyText agrupa las tarjetas por red.
func topologyText() (string, bool) {
	list, err := listVMs()
	if err != nil {
		return err.Error(), true
	}
	groups := map[string][]string{}
	var keys []string
	label := map[string]string{"nat": "NAT (cada tarjeta es una red privada aislada)", "natnetwork": "Red NAT", "intnet": "Red interna", "bridged": "Puente a la tarjeta del PC", "hostonly": "Solo-anfitrión", "null": "Sin conectar"}
	for _, b := range list {
		vm, err := vmInfo(b.UUID)
		if err != nil {
			continue
		}
		for _, n := range vm.NICs {
			if n.Type == "none" {
				continue
			}
			k := label[n.Type]
			if n.Network != "" && n.Type != "nat" {
				k += " «" + n.Network + "»"
			}
			d := fmt.Sprintf("%s (%s) adap. %d", vm.Name, vm.State, n.Slot)
			if n.GuestIP != "" {
				d += " IP " + n.GuestIP
				if n.GuestMask != "" {
					d += "/" + n.GuestMask
				}
			}
			if !n.Cable {
				d += " [cable desconectado]"
			}
			if _, ok := groups[k]; !ok {
				keys = append(keys, k)
			}
			groups[k] = append(groups[k], d)
		}
	}
	sort.Strings(keys)
	var sb strings.Builder
	for _, k := range keys {
		sb.WriteString(k + ":\n")
		for _, d := range groups[k] {
			sb.WriteString("  - " + d + "\n")
		}
	}
	if sb.Len() == 0 {
		return "No hay máquinas con tarjetas de red.", false
	}
	return sb.String(), false
}

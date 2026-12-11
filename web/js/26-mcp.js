// MapaVBox · Asistentes de IA (MCP): activar/desactivar en Ajustes y avisos de lo que hace la IA.
"use strict";

/* ---------- Ajustes: asistentes de IA (MCP) ---------- */
async function mcpSection(){
  const box = $("#mcpBox"); if (!box) return;
  let j; try{ j = await api("/api/mcp"); }catch(e){ return; }
  if (!j.ok || !$("#mcpBox")) return;
  const mode = j.mode || "";
  const desktop = JSON.stringify({mcpServers:{mapavbox:{command:j.exe, args:["-mcp"]}}}, null, 2);
  const code = `claude mcp add mapavbox -- "${j.exe}" -mcp`;
  const http = `claude mcp add --transport http mapavbox ${j.url} --header "Authorization: Bearer ${j.token||""}"`;
  const opt = (v, t, d) => `<label class="choice"><span style="display:flex;gap:8px;align-items:center;color:var(--ink)"><input type="radio" name="mcpMode" value="${v}" ${mode===v||(v==="off"&&!mode)?"checked":""}><b>${t}</b></span><span>${d}</span></label>`;
  box.innerHTML = `<div class="choices" style="margin-top:0">
      ${opt("off","Desactivado","Ninguna IA puede usar MapaVBox.")}
      ${opt("read","Solo consultar","La IA puede ver las máquinas, sus tarjetas y la topología, pero no cambiar nada.")}
      ${opt("write","Consultar y cambiar","Además puede encender y apagar, configurar tarjetas, reenvíos, instantáneas y hardware. Cada cambio guarda antes una copia de seguridad y aparece aquí.")}
    </div>` + (mode ? `
    <div class="hint" style="margin-top:10px"><b>Claude Desktop</b>: añade esto a su archivo de configuración (<span class="mono">claude_desktop_config.json</span>) y reinícialo. Si MapaVBox no está abierto, se abre solo.</div>
    <div class="cmd mcpcmd" id="mcpDesk">${esc(desktop)}</div><button class="btn sm" data-copy="mcpDesk">${I("copy")}Copiar</button>
    <div class="hint" style="margin-top:10px"><b>Claude Code</b> (o cualquier cliente MCP por línea de órdenes):</div>
    <div class="cmd mcpcmd" id="mcpCode">${esc(code)}</div><button class="btn sm" data-copy="mcpCode">${I("copy")}Copiar</button>
    <details style="margin-top:8px"><summary class="hint" style="cursor:pointer;display:inline">Conexión por HTTP (para clientes que lo admiten)</summary>
      <div class="cmd mcpcmd" id="mcpHttp">${esc(http)}</div><button class="btn sm" data-copy="mcpHttp">${I("copy")}Copiar</button>
      <button class="btn sm" id="mcpRegen" title="Las conexiones HTTP con la clave anterior dejarán de funcionar">${I("restart")}Nueva clave</button></details>
    <div class="hint">Solo funciona en este PC (127.0.0.1) y para tu usuario de Windows. Puedes desactivarlo cuando quieras: la IA dejará de tener acceso al momento.</div>` : "");
}
$("#insp").addEventListener("change", async e=>{
  if (e.target.name!=="mcpMode") return;
  const j = await apiSafe("/api/mcp", {mode:e.target.value});
  if (!j.ok){ toast(j.error, true); return; }
  toast({off:"Asistentes de IA desactivados", read:"La IA puede consultar MapaVBox", write:"La IA puede consultar y cambiar MapaVBox"}[e.target.value]);
  mcpSection();
});
$("#insp").addEventListener("click", async e=>{
  const c = e.target.closest("[data-copy]");
  if (c){ const t = $("#"+c.dataset.copy).textContent; try{ await navigator.clipboard.writeText(t); toast("Copiado"); }catch(_){ toast("No se pudo copiar: selecciónalo y usa Ctrl+C", true); } return; }
  if (e.target.closest("#mcpRegen")){
    if (!await askConfirm("Las conexiones por HTTP que usen la clave actual dejarán de funcionar hasta que copies la nueva.", {title:"¿Crear una clave nueva?", ok:"Crear clave nueva"})) return;
    const j = await apiSafe("/api/mcp", {regen:true}); if (j.ok){ toast("Clave nueva creada"); mcpSection(); }
  }
});
// Lo que hace la IA aparece en la página: aviso y registro de comandos
function onMCPEvent(m){
  toast(m.text || "La IA ha hecho un cambio");
  if (Array.isArray(m.commands) && m.commands.length) logCommands({commands:m.commands});
  renderDock();
}

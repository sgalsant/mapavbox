// MapaVBox · Ajustes: ruta de VBoxManage y búsqueda en disco.
"use strict";

/* ---------- Ajustes: ruta de VBoxManage ---------- */
let setDraft = null;
function openSettings(){ sel="settings"; editing=null; hwDraft=null; infoEdit=null; renderGraph(); renderInspector(); }
$("#bSettings").onclick = ()=>{ sel==="settings" ? (sel=null, renderInspector()) : openSettings(); };
async function settingsPanel(){
  const el=$("#insp");
  el.innerHTML = `<h3>Ajustes</h3><div class="sub">Comprobando VBoxManage…</div>`;
  let j; try{ j = await api("/api/settings"); }catch(e){ return; }
  if (sel!=="settings" || !j.ok) return;
  const src = {env:"variable de entorno MAPAVBOX_VBOXMANAGE", config:"ruta guardada en Ajustes", auto:"detectada automáticamente", none:"—"}[j.source] || j.source;
  const example = j.os==="windows" ? "C:\\Program Files\\Oracle\\VirtualBox\\VBoxManage.exe" : "/usr/bin/VBoxManage";
  let h = `<h3>Ajustes</h3><div class="sect">Ubicación de VBoxManage</div>`;
  if (j.path && j.version) h += `<div class="note blue">${I("check")} <b>Funcionando</b> · VirtualBox ${esc(j.version.split("r")[0])}<br><span class="mono" style="font-size:11.5px;word-break:break-all">${esc(j.path)}</span><br><span style="font-size:12px;color:var(--mute)">Origen: ${esc(src)}</span></div>`;
  else if (j.path) h += `<div class="note red"><b>La ruta configurada no funciona</b><br><span class="mono" style="font-size:11.5px;word-break:break-all">${esc(j.path)}</span><br>${esc(j.error)}</div>`;
  else h += `<div class="note red"><b>No se encuentra VBoxManage.</b> Es el programa de línea de órdenes que viene con VirtualBox; MapaVBox lo necesita para todo. Indica dónde está.</div>`;
  h += `<form class="ed" id="setForm" style="border:1px solid var(--line);border-radius:12px" onsubmit="return false">
    <label>Ruta del archivo o de la carpeta de VirtualBox<div class="pathrow"><input type="text" id="vbPath" value="${esc(setDraft ?? j.path ?? "")}" placeholder="${esc(example)}" autocomplete="off" spellcheck="false">${browseBtn("vbPath","file","vboxmanage","Elegir "+j.exe)}</div></label>
    <div class="hint">Truco: en el Explorador, pulsa <kbd>Mayús</kbd> + clic derecho sobre <b>${esc(j.exe)}</b> → «Copiar como ruta» y pégala aquí. También vale la carpeta (p. ej. <span class="mono">D:\\VirtualBox</span>) y variables como <span class="mono">%ProgramFiles%</span>.</div>
    <div class="row"><button type="button" class="btn" id="vbTest">Probar</button><button type="button" class="btn pri" id="vbSave">Guardar y usar</button><span style="flex:1"></span><button type="button" class="btn sm" id="vbAuto" title="Olvidar la ruta guardada y buscar VirtualBox automáticamente">Detección automática</button></div>
    <div id="vbResult"></div>
  </form>`;
  if (j.source==="env") h += `<div class="hint">La variable de entorno MAPAVBOX_VBOXMANAGE tiene prioridad al arrancar sobre la ruta guardada.</div>`;
  h += `<div class="sect">Encontrados en este PC</div>` + (j.candidates.length ? `<ul class="plain">${j.candidates.map(c=>`<li><span class="mono" style="flex:1;font-size:12px;word-break:break-all">${esc(c)}</span><button class="btn sm" data-cand="${esc(c)}">Usar</button></li>`).join("")}</ul>`
       : `<div class="sub">No he encontrado VBoxManage en las carpetas habituales${j.os==="windows"?" (Archivos de programa, registro de Windows, unidades C: a H:)":""}.</div>`);
  h += `<div class="sect">Buscar en el equipo</div>
    <div class="hint" style="margin-top:0">Busca el archivo <b>${esc(j.exe)}</b> por su nombre en los discos del PC${j.os==="windows"?" (C:, D:…)":""}, o solo en la carpeta que indiques. Puede tardar unos minutos.</div>
    <div class="row" style="margin-top:8px"><input type="text" id="srFolder" placeholder="Opcional: carpeta, p. ej. ${j.os==="windows"?"D:\\":"/opt"}" style="flex:1;min-width:0;padding:7px 9px;border:1px solid var(--line2);border-radius:8px" spellcheck="false">${browseBtn("srFolder","folder","","Carpeta donde buscar VBoxManage")}<button class="btn" id="srStart">${I("search")}Buscar</button></div>
    <div id="srBox" style="margin-top:8px"></div>`;
  h += `<div class="hint" style="margin-top:12px">La ruta se guarda para tu usuario en <span class="mono" style="word-break:break-all">${esc(j.configFile)}</span>.</div>`;
  h += `<div class="sect">Actualizaciones</div><div id="updBox"><div class="sub">Comprobando…</div></div>`;
  h += `<div class="sect">Asistentes de IA (MCP)</div><div class="hint" style="margin-top:0">Permite que una IA (Claude u otro cliente MCP) use MapaVBox para ver y configurar tus máquinas.</div><div id="mcpBox"></div>`;
  el.innerHTML = h;
  if (typeof mcpSection==="function") mcpSection();
  if (typeof updateSection==="function") updateSection(false);
  if (!j.path && !j.candidates.length && !settingsPanel.auto){ settingsPanel.auto = true; startSearch(""); }
  else pollSearch(true);
}
let srTimer = null;
async function startSearch(folder){
  const j = await api("/api/search", {action:"start", folder});
  if (!j.ok){ toast(j.error, true); return; }
  pollSearch();
}
async function pollSearch(once){
  clearTimeout(srTimer);
  let j; try{ j = await api("/api/search"); }catch(e){ return; }
  const box=$("#srBox"); if (!box || sel!=="settings" || !j.ok) return;
  const st=j.search, secs=Math.round(st.elapsed||0);
  if (!st.running && !st.done){ box.innerHTML=""; return; }
  let h = "";
  if (st.running) h += `<div class="note blue" style="margin:0 0 8px"><b>Buscando…</b> ${st.dirs.toLocaleString("es-ES")} carpetas revisadas · ${secs} s<br><span class="mono" style="font-size:11px;word-break:break-all;color:var(--mute)">${esc(st.current||st.roots[0]||"")}</span><div style="margin-top:6px"><button class="btn sm" id="srStop">Parar</button></div></div>`;
  else h += `<div class="note ${st.hits.some(x=>x.valid)?"blue":"amber"}" style="margin:0 0 8px">Búsqueda ${st.stopped?"detenida":st.timedOut?"detenida por tiempo (4 min)":"terminada"} en ${secs} s: ${st.dirs.toLocaleString("es-ES")} carpetas en ${st.roots.map(esc).join(", ")}. ${st.hits.length? st.hits.filter(x=>x.valid).length+" VBoxManage válido(s).":"No se ha encontrado ningún VBoxManage: ¿está instalado VirtualBox en este PC?"}</div>`;
  if (st.hits.length) h += `<ul class="plain">${st.hits.map(x=>`<li><span style="flex:1;min-width:0"><span class="mono" style="font-size:12px;word-break:break-all">${esc(x.path)}</span><br><span style="font-size:12px;color:${x.valid?"var(--ok)":"var(--err)"}">${x.valid?"VirtualBox "+esc(x.version.split("r")[0]):esc(x.error)}</span></span>${x.valid?`<button class="btn sm pri" data-cand="${esc(x.path)}">Usar</button>`:""}</li>`).join("")}</ul>`;
  box.innerHTML = h;
  if (st.running && !once) srTimer = setTimeout(pollSearch, 700);
  else if (st.running) srTimer = setTimeout(pollSearch, 700);
}
async function vbAction(save){
  const p=$("#vbPath").value; setDraft=p;
  const r=$("#vbResult"); r.innerHTML = `<div class="hint">Probando…</div>`;
  let j; try{ j = await api("/api/settings", {path:p, save}); }catch(e){ return; }
  if (!j.ok){ r.innerHTML = `<div class="note red" style="margin:4px 0 0">${esc(j.error)}</div>`; return; }
  if (!save){ r.innerHTML = `<div class="note blue" style="margin:4px 0 0">${I("check")} Funciona: VirtualBox ${esc(j.version)}<br><span class="mono" style="font-size:11.5px;word-break:break-all">${esc(j.path)}</span><br>Pulsa «Guardar y usar».</div>`; return; }
  setDraft=null; toast("Ruta guardada: VirtualBox "+j.version.split("r")[0]);
  await loadVMs(); needFit=true; await loadDetails(false, true); settingsPanel();
}
$("#insp").addEventListener("click", async e=>{
  if (sel!=="settings") return;
  if (e.target.id==="srStart") startSearch($("#srFolder").value);
  else if (e.target.id==="srStop") api("/api/search",{action:"stop"}).then(()=>setTimeout(()=>pollSearch(true),300));
  else if (e.target.id==="vbTest") vbAction(false);
  else if (e.target.id==="vbSave") vbAction(true);
  else if (e.target.id==="vbAuto"){ setDraft=null; const j=await api("/api/settings",{auto:true}); toast(j.ok&&j.path?"Detección automática: "+j.path : j.ok?"No se encontró VBoxManage automáticamente":j.error, !(j.ok&&j.path)); await loadVMs(); await loadDetails(false,true); settingsPanel(); }
  else { const c=e.target.closest("[data-cand]"); if (c){ $("#vbPath").value=c.dataset.cand; vbAction(true); } }
});
$("#insp").addEventListener("keydown", e=>{ if (e.target.id==="vbPath" && e.key==="Enter"){ e.preventDefault(); vbAction(true); } });

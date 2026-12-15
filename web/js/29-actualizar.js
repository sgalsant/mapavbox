// MapaVBox · Actualizaciones desde GitHub (update.go): aviso al arrancar, descarga y reinicio.
"use strict";

let updInfo = null;

// Notas de la release (Markdown sencillo) a HTML seguro.
function mdLite(s){
  const lines = esc(s||"").split(/\r?\n/), out = []; let list = false;
  const inl = t => t.replace(/\*\*(.+?)\*\*/g,"<b>$1</b>").replace(/`([^`]+)`/g,'<span class="mono">$1</span>');
  for (const l of lines){
    const li = l.match(/^\s*[-*·]\s+(.*)/);
    if (li){ if (!list){ out.push("<ul>"); list = true; } out.push("<li>"+inl(li[1])+"</li>"); continue; }
    if (list){ out.push("</ul>"); list = false; }
    const h = l.match(/^#{1,4}\s+(.*)/);
    if (h) out.push("<h4>"+inl(h[1])+"</h4>"); else if (l.trim()) out.push("<p>"+inl(l)+"</p>");
  }
  if (list) out.push("</ul>");
  return out.join("");
}
const updMB = b => b ? (b/1048576).toFixed(1).replace(".",",")+" MB" : "";

async function checkUpdateAtStart(){
  const j = await apiSafe("/api/update");
  if (!j.ok) return;
  updInfo = j;
  if (j.newer && !j.skipped && j.state && j.state.state==="idle") openUpdateDialog(j);
}

function busyWork(){
  const w = [];
  if (typeof capState!=="undefined" && capState && (capState.active||[]).length) w.push("hay capturas de tráfico en marcha (se pararán)");
  if (typeof FM!=="undefined" && FM.jobs.some(x=>x.state==="running")) w.push("hay copias de archivos en marcha (se cortarán)");
  return w;
}

function openUpdateDialog(j){
  const busy = busyWork();
  const md = openModal("updDlg", `<div class="body updbody">
    <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("down")}Hay una versión nueva de MapaVBox</h3>
    <div class="sub">Tienes la <b>${esc(j.current)}</b> · la nueva es la <b>${esc(j.latest)}</b>${j.published?` (${esc(new Date(j.published).toLocaleDateString("es-ES"))})`:""}</div>
    <div class="updnotes">${mdLite(j.notes)}</div>
    <div class="hint">Se descarga de GitHub (${updMB(j.size)})${j.sha256?", se comprueba su huella SHA-256":""} y MapaVBox se reinicia solo en unos segundos. Tus mapas, contraseñas guardadas y ajustes se conservan. Si la versión nueva no arranca, sigues con esta.</div>
    ${j.inPlace?"":`<div class="note">${I("info")} No puedes escribir en la carpeta donde está MapaVBox, así que la versión nueva se guardará en tu carpeta de MapaVBox (<span class="mono">%AppData%\\MapaVBox</span>) y se abrirá desde ahí. La próxima vez ábrela desde esa carpeta.</div>`}
    ${busy.length?`<div class="note red">${I("alert")} Ojo: ${esc(busy.join(" y "))}.</div>`:""}
    <div id="updProg"></div>
    <div class="row" style="margin-top:14px;justify-content:flex-end;flex-wrap:wrap">
      <a class="btn sm" href="${esc(j.page||"#")}" target="_blank" rel="noopener" style="margin-right:auto">${I("link")}Ver en GitHub</a>
      <button class="btn" id="updSkip" title="No volver a avisar de la ${esc(j.latest)}">No avisar de esta versión</button>
      <button class="btn" id="updLater">Más tarde</button>
      <button class="btn pri" id="updGo">${I("down")}Actualizar ahora</button>
    </div></div>`, 'style="max-width:560px" role="dialog" aria-label="Actualización"');
  if (!md) return;
  md.el.addEventListener("click", async e=>{
    if (e.target.closest("#updLater")) md.close();
    else if (e.target.closest("#updSkip")){ await apiSafe("/api/update", {action:"skip"}); md.close(); toast(`No se volverá a avisar de la ${j.latest}. Puedes actualizar desde Ajustes.`); }
    else if (e.target.closest("#updGo")){
      e.target.closest("#updGo").disabled = true; $("#updSkip").disabled = true;
      const r = await apiSafe("/api/update", {action:"install"});
      if (!r.ok){ toast(r.error, true); e.target.closest("#updGo").disabled = false; return; }
      onUpdateEvent({state:"downloading", done:0, total:j.size});
    }
  });
}

let updWaiting = false;
function onUpdateEvent(s){
  if (!s) return;
  if (!$("#updDlg") && s.state!=="idle" && updInfo) openUpdateDialog(updInfo);
  const box = $("#updProg"); if (!box) return;
  const pct = s.total ? Math.min(100, Math.round(s.done*100/s.total)) : 0;
  const txt = {downloading:`Descargando… ${pct}% (${updMB(s.done)} de ${updMB(s.total)})`, verifying:"Comprobando la descarga…",
    restarting:"Reiniciando MapaVBox con la versión nueva… la página se recargará sola", error:"No se ha podido actualizar: "+(s.error||"")}[s.state] || "";
  box.innerHTML = `<div class="updprog ${s.state}"><div class="bar ${s.state==="restarting"||s.state==="verifying"?"ind":""}"><i style="width:${s.state==="error"?100:pct}%"></i></div><span>${esc(txt)}</span></div>`;
  if (s.state==="error"){ const g=$("#updGo"); if (g){ g.disabled=false; g.innerHTML = I("refresh")+"Reintentar"; } }
  if (s.state==="restarting" && !updWaiting){ updWaiting = true; waitForNewVersion(updInfo ? updInfo.current : ""); }
}
// Espera a que conteste el MapaVBox nuevo (otra versión) y recarga la página.
async function waitForNewVersion(old){
  for (let i=0; i<90; i++){
    await new Promise(r=>setTimeout(r, 1000));
    try{
      const h = await (await fetch("/", {cache:"no-store"})).text();
      const m = h.match(/version:\s*"([^"]+)"/);
      if (m && m[1]!==old){ location.reload(); return; }
    }catch(_){ /* aún no contesta */ }
  }
  updWaiting = false;
  const box = $("#updProg"); if (box) box.innerHTML = `<div class="note red">${I("alert")} La versión nueva no ha contestado. Recarga la página o vuelve a abrir MapaVBox.</div>`;
}

// Sección de Ajustes
async function updateSection(force){
  const box = $("#updBox"); if (!box) return;
  if (force) box.innerHTML = `<div class="sub">Buscando en GitHub…</div>`;
  const j = await apiSafe("/api/update" + (force?"?force=1":""));
  if (!$("#updBox") || !j.ok) return;
  updInfo = j;
  const st = j.error ? `<div class="sub">${esc(j.error)}</div>` : !j.latest ? `<div class="sub">Tienes la ${esc(j.current)}.</div>`
    : j.newer ? `<div class="note blue">${I("down")} Hay una versión nueva: <b>${esc(j.latest)}</b> (tienes la ${esc(j.current)}). <button class="btn sm pri" id="updOpen">Ver y actualizar</button></div>`
    : `<div class="sub">${I("check")} Tienes la última versión (${esc(j.current)}).</div>`;
  box.innerHTML = `${st}
    <label class="ck" style="display:flex;gap:6px;align-items:center;margin-top:6px"><input type="checkbox" id="updAuto" ${j.check?"checked":""}> Comprobar al arrancar si hay una versión nueva</label>
    <div class="row" style="margin-top:6px"><button class="btn sm" id="updNow">${I("refresh")}Buscar ahora</button></div>`;
}
$("#insp").addEventListener("click", e=>{
  if (e.target.closest("#updNow")) updateSection(true);
  else if (e.target.closest("#updOpen") && updInfo) openUpdateDialog(updInfo);
});
$("#insp").addEventListener("change", async e=>{
  if (e.target.id!=="updAuto") return;
  await apiSafe("/api/update", {action:"check", on:e.target.checked});
  toast(e.target.checked ? "Se comprobará al arrancar" : "No se comprobará al arrancar");
});

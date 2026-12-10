// MapaVBox · Importar máquinas desde un archivo OVA.
"use strict";

/* ---------- Importar OVA ---------- */
function fmtSize(b){ return b>=1<<30 ? (b/(1<<30)).toFixed(1).replace(".",",")+" GB" : b>=1<<20 ? Math.round(b/(1<<20))+" MB" : Math.max(1,Math.round(b/1024))+" KB"; }
async function openImportDialog(){
  const st = {path:"", name:"", folder:(data.host||{}).vmFolder||"", addMap:!isAuto()};
  const md = openModal("ovaDlg", `<form class="body" id="ovForm" autocomplete="off">
      <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("folder")}Importar máquina (OVA)</h3>
      <div class="sub" style="margin-bottom:12px">Elige el archivo .ova que te han pasado. La máquina importada tendrá <b>MAC nuevas</b>.</div>
      <div class="ed nicdlg">
        <div><div class="hint" style="margin:0 0 4px">Encontrados en Descargas, Escritorio y Documentos:</div><div id="ovList" class="ovlist"><span class="sub">Buscando…</span></div></div>
        <label>Archivo<div class="pathrow"><input type="text" id="ovPath" placeholder="o escribe la ruta completa del .ova">${browseBtn("ovPath","file","ova","Elegir la máquina (.ova) que quieres importar")}</div></label>
        <label>Nombre de la máquina<input type="text" id="ovName" maxlength="80"></label>
        <label>Carpeta donde se guarda<div class="pathrow"><input type="text" id="ovFolder" value="${esc(st.folder)}" placeholder="carpeta por defecto de VirtualBox">${browseBtn("ovFolder","folder","","Carpeta donde guardar la máquina importada")}</div></label>
        <label class="ck"><input type="checkbox" id="ovMap" ${st.addMap?"checked":""} ${isAuto()?"disabled":""}> Añadirla a este mapa</label>
      </div>
      <div class="hint" style="margin:12px 0 4px">Se ejecutará:</div><div class="cmd" id="ovPrev">(elige un archivo)</div>
      <div class="hint" id="ovWait" style="display:none;color:var(--ink)"><b>Importando…</b> no cierres MapaVBox. Puede tardar varios minutos según el tamaño.</div>
      <div class="row" style="margin-top:14px;justify-content:flex-end"><button type="button" class="btn" id="ovNo">Cancelar</button><button type="submit" class="btn pri" id="ovYes" disabled>${I("plus")}Importar</button></div>
    </form>`, 'style="max-width:560px"');
  if (!md) return;
  const body = dry => ({action:"import", path:st.path, name:st.name, folder:st.folder, dryRun:dry});
  const prev = debounce(async ()=>{
    if (!md.el.isConnected) return;
    if (!st.path){ $("#ovPrev").textContent="(elige un archivo)"; $("#ovYes").disabled=true; return; }
    const j = await apiSafe("/api/ova", body(true));
    const el = $("#ovPrev"); if (!el) return;
    el.textContent = j.ok ? j.commands.map(c=>c.cmd).join("\n") : j.error; el.style.color = j.ok ? "" : "#FCA5A5";
    $("#ovYes").disabled = !j.ok;
  }, 250);
  let infoSeq = 0;
  const choose = async p => {
    st.path = p; $("#ovPath").value = p;
    md.el.querySelectorAll("[data-ova]").forEach(x=>x.classList.toggle("on", x.dataset.ova===p));
    const seq = ++infoSeq;
    const j = await apiSafe("/api/ova", {action:"info", path:p});
    if (seq!==infoSeq || !md.el.isConnected) return;
    if (j.ok && j.name){ st.name = uniqueVMName(j.name); $("#ovName").value = st.name; }
    else if (!j.ok){ $("#ovPrev").textContent = j.error; $("#ovPrev").style.color="#FCA5A5"; $("#ovYes").disabled=true; return; }
    prev();
  };
  md.el.addEventListener("click", e=>{
    if (e.target.closest("#ovNo") && !md.el.dataset.busy){ md.close(); return; }
    const it = e.target.closest("[data-ova]"); if (it) choose(it.dataset.ova);
  });
  md.el.addEventListener("input", e=>{
    if (e.target.id==="ovName") st.name = e.target.value;
    if (e.target.id==="ovFolder") st.folder = e.target.value;
    if (e.target.id==="ovMap") st.addMap = e.target.checked;
    if (e.target.id==="ovPath"){ st.path = e.target.value.trim().replace(/^"|"$/g,""); clearTimeout(md.t); md.t = setTimeout(()=>{ if (/\.(ova|ovf)$/i.test(st.path)) choose(st.path); else prev(); }, 400); return; }
    prev();
  });
  apiSafe("/api/ova").then(j=>{
    const el = $("#ovList"); if (!el) return;
    el.innerHTML = j.ok && j.files.length ? j.files.map(f=>`<button type="button" class="ovit" data-ova="${esc(f.path)}" title="${esc(f.path)}"><b>${esc(f.name)}</b><span>${esc(fmtSize(f.size))} · ${esc(new Date(f.modTime).toLocaleDateString("es-ES"))}</span></button>`).join("")
      : `<span class="sub">No hay archivos .ova en esas carpetas. Escribe la ruta abajo.</span>`;
  });
  $("#ovForm").onsubmit = async e=>{
    e.preventDefault(); if ($("#ovYes").disabled) return;
    md.el.dataset.busy="1"; $("#ovYes").disabled = $("#ovNo").disabled = true; $("#ovWait").style.display="";
    const j = await apiSafe("/api/ova", body(false));
    logCommands(j); delete md.el.dataset.busy;
    if (!j.ok){ $("#ovNo").disabled=false; $("#ovWait").style.display="none"; prev(); toast(j.error, true); dockTab="log"; renderDock(); return; }
    md.close();
    await loadVMs();
    const nv = vmList.find(v=>v.name===st.name.trim());
    if (nv && st.addMap && !isAuto()){ selected.add(nv.uuid); persistMap(); }
    await loadDetails(false, true);
    if (nv && selected.has(nv.uuid)){ sel="vm:"+nv.uuid; editing=null; renderGraph(); renderInspector(); }
    toast(`«${st.name.trim()}» importada`); renderDock();
  };
}
$("#ovaBtn").onclick = openImportDialog;

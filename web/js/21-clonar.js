// MapaVBox · Clonar una máquina (completo o enlazado) con MAC nuevas.
"use strict";

/* ---------- Clonar ---------- */
function uniqueVMName(base){
  const used = new Set(vmList.map(v=>v.name.toLowerCase()));
  let n = base, i = 2; while (used.has(n.toLowerCase())) n = `${base} ${i++}`;
  return n;
}
function cloneWhy(vm){
  return isLive(vm.state) ? "Apaga la máquina (o guarda su estado) para clonarla"
    : (vm.disksMissing||[]).length ? "Le faltan discos" : !(isOff(vm.state)||vm.state==="saved") ? "Está cambiando de estado" : "";
}
function openCloneDialog(vm){
  const why = cloneWhy(vm); if (why){ toast(why, true); return; }
  const canLink = canWrite(vm), hasSnap = (vm.snapshots||[]).some(s=>s.current);
  const st = {name: uniqueVMName(vm.name.replace(/ \(clon( \d+)?\)$/,"")+" (clon)"), mode: canLink ? "linked" : "full", folder: (data.host||{}).vmFolder||"", addMap: !isAuto()};
  const md = openModal("cloneDlg", `<form class="body" id="clForm" autocomplete="off">
      <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("copy")}Clonar «${esc(vm.name)}»</h3>
      <div class="sub" style="margin-bottom:12px">El clon tendrá <b>MAC nuevas</b> en todas sus tarjetas, para que no choque con la original en la misma red.</div>
      <div class="ed nicdlg">
        <label>Nombre del clon<input type="text" id="clName" maxlength="80" value="${esc(st.name)}"></label>
        <div class="choices" style="margin-top:0">
          <label class="choice"><span style="display:flex;gap:8px;align-items:center;color:var(--ink)"><input type="radio" name="clMode" value="linked" ${st.mode==="linked"?"checked":""} ${canLink?"":"disabled"}><b>Clon enlazado</b> (recomendado en el aula)</span>
            <span>Se crea en segundos y ocupa muy poco: comparte el disco de la original desde una instantánea. No borres la original ni esa instantánea mientras exista el clon.${canLink?(hasSnap?"":` Antes se tomará la instantánea «Base para clones».`):" Tu usuario no puede modificar la original."}</span></label>
          <label class="choice"><span style="display:flex;gap:8px;align-items:center;color:var(--ink)"><input type="radio" name="clMode" value="full" ${st.mode==="full"?"checked":""}><b>Clon completo</b></span>
            <span>Copia independiente de todos los discos. Tarda varios minutos y ocupa tanto como la original.</span></label>
        </div>
        <label>Carpeta donde se guarda<div class="pathrow"><input type="text" id="clFolder" value="${esc(st.folder)}" placeholder="carpeta por defecto de VirtualBox">${browseBtn("clFolder","folder","","Carpeta donde guardar el clon")}</div><span class="hint">Por defecto, la carpeta de máquinas de VirtualBox de tu usuario.</span></label>
        <label class="ck"><input type="checkbox" id="clMap" ${st.addMap?"checked":""} ${isAuto()?"disabled":""}> Añadir el clon a este mapa</label>
      </div>
      <div class="hint" style="margin:12px 0 4px">Se ejecutará:</div><div class="cmd" id="clPrev">…</div>
      <div class="hint" id="clWait" style="display:none;color:var(--ink)"><b>Clonando…</b> no cierres MapaVBox. Un clon completo puede tardar varios minutos.</div>
      <div class="row" style="margin-top:14px;justify-content:flex-end"><button type="button" class="btn" id="clNo">Cancelar</button><button type="submit" class="btn pri" id="clYes" disabled>${I("copy")}Clonar</button></div>
    </form>`, 'style="max-width:540px"');
  if (!md) return;
  const body = dry => ({uuid:vm.uuid, name:st.name, mode:st.mode, folder:st.folder, dryRun:dry});
  const prev = debounce(async ()=>{
    if (!md.el.isConnected) return;
    const j = await apiSafe("/api/clone", body(true));
    const el = $("#clPrev"); if (!el) return;
    el.textContent = j.ok ? j.commands.map(c=>c.cmd).join("\n") : j.error; el.style.color = j.ok ? "" : "#FCA5A5";
    $("#clYes").disabled = !j.ok;
  }, 200);
  md.el.addEventListener("input", e=>{
    if (e.target.id==="clName") st.name = e.target.value;
    if (e.target.id==="clFolder") st.folder = e.target.value;
    if (e.target.name==="clMode") st.mode = e.target.value;
    if (e.target.id==="clMap") st.addMap = e.target.checked;
    prev();
  });
  md.el.addEventListener("change", e=>{ if (e.target.name==="clMode"){ st.mode = e.target.value; prev(); } });
  md.el.addEventListener("click", e=>{ if (e.target.closest("#clNo") && !md.el.dataset.busy) md.close(); });
  $("#clName").focus(); $("#clName").select();
  prev();
  $("#clForm").onsubmit = async e=>{
    e.preventDefault(); if ($("#clYes").disabled) return;
    md.el.dataset.busy = "1"; $("#clYes").disabled = true; $("#clNo").disabled = true; $("#clWait").style.display = "";
    const j = await apiSafe("/api/clone", body(false));
    logCommands(j);
    delete md.el.dataset.busy;
    if (!j.ok){ $("#clNo").disabled = false; $("#clWait").style.display = "none"; prev(); toast(j.error, true); dockTab="log"; renderDock(); return; }
    md.close();
    await loadVMs();
    const nv = vmList.find(v=>v.name===st.name.trim());
    if (nv && st.addMap && !isAuto()){ selected.add(nv.uuid); persistMap(); }
    await loadDetails(false, true);
    if (nv && selected.has(nv.uuid)){ sel = "vm:"+nv.uuid; editing=null; renderGraph(); renderInspector(); }
    toast(`Clon «${st.name.trim()}» creado con MAC nuevas`); renderDock();
  };
}
$("#insp").addEventListener("click", e=>{
  const b = e.target.closest("#cloneBtn"); if (!b || b.disabled) return;
  const vm = data.vms.find(v=>v.uuid===b.dataset.uuid); if (vm) openCloneDialog(vm);
});

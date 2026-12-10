// MapaVBox · Edición de nombre, descripción, procesadores y memoria.
"use strict";

/* ---------- Nombre y descripción ---------- */
function infoForm(vm){
  return `<form class="ed" id="infForm" style="border:1px solid var(--ink);border-radius:12px;margin-top:10px" onsubmit="return false">
    <label>Nombre<input type="text" id="infName" maxlength="80" value="${esc(infoEdit.name)}" autocomplete="off"><span class="hint">Sin estos caracteres: \\ / : * ? " &lt; &gt; |. VirtualBox también renombra la carpeta de la máquina.</span></label>
    <label>Descripción<textarea class="ta" id="infDesc" maxlength="4000" placeholder="Por ejemplo: «Servidor DHCP de la práctica 3. Usuario: alumno»">${esc(infoEdit.description)}</textarea></label>
    <div><div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd" id="infPreview">(nada que cambiar)</div></div>
    <div class="row"><button type="button" class="btn pri" id="infSave" disabled>Guardar</button><button type="button" class="btn" id="infCancel">Cancelar</button></div>
  </form>`;
}
let infTimer=null;
function infoPreview(){
  clearTimeout(infTimer);
  infTimer = setTimeout(async ()=>{
    try{
      const j = await api("/api/info", {uuid:infoEdit.uuid, name:infoEdit.name, description:infoEdit.description, dryRun:true});
      const p=$("#infPreview"); if (!p) return;
      const has = j.ok && j.commands.length;
      p.textContent = j.ok ? (has ? j.commands.map(c=>c.cmd).join("\n") : "(nada que cambiar)") : "⚠ "+j.error;
      p.style.color = j.ok ? "" : "#FCA5A5";
      $("#infSave").disabled = !has;
    }catch(e){}
  }, 220);
}
async function saveInfo(){
  if (!infoEdit) return;
  $("#infSave").disabled = true;
  const vm = data.vms.find(v=>v.uuid===infoEdit.uuid), prev = {uuid:vm.uuid, name:vm.name, description:vm.description||""};
  const j = await apiSafe("/api/info", {uuid:infoEdit.uuid, name:infoEdit.name, description:infoEdit.description, dryRun:false});
  logCommands(j);
  if (!j.ok){ toast(j.error, true); $("#infSave").disabled=false; return; }
  if ((j.commands||[]).length) pushUndo(`nombre/descripción de «${prev.name}»`, async ()=>{ const r=await apiSafe("/api/info", prev); logCommands(r); if (!r.ok) toast(r.error, true); return r.ok; });
  offerUndo("Máquina actualizada"); infoEdit=null;
  await loadVMs(); await loadDetails();
}

/* ---------- Procesadores y memoria ---------- */
function hwSection(vm){
  const off = isOff(vm.state) && canWrite(vm), dis = off ? "" : "disabled";
  const d = hwDraft && hwDraft.uuid===vm.uuid ? hwDraft : {cpus:vm.cpus, memory:vm.memory};
  const cores = hostStats?.cores || Math.max(vm.cpus, 8), tot = hostStats?.memTotalMB || Math.max(vm.memory*2, 16384);
  const dirty = d.cpus!==vm.cpus || d.memory!==vm.memory;
  return `<div class="sect">Equipo</div><div class="hwgrid">
   <div class="hwrow"><span>Procesadores</span><div><div class="stepper"><button class="btn sm ico" data-step="cpus:-1" ${dis}>${I("minus")}</button><input type="number" id="hwCpus" min="1" max="${cores}" value="${d.cpus}" ${dis}><button class="btn sm ico" data-step="cpus:1" ${dis}>${I("plus")}</button><span class="sub" style="margin:0">de ${cores} del PC</span></div><div class="hint" id="hwCpuHint"></div></div></div>
   <div class="hwrow"><span>Memoria RAM</span><div><div class="stepper"><button class="btn sm ico" data-step="mem:-256" ${dis}>${I("minus")}</button><input type="number" id="hwMem" min="4" max="${tot}" step="256" value="${d.memory}" ${dis}><button class="btn sm ico" data-step="mem:256" ${dis}>${I("plus")}</button><span class="sub" style="margin:0">MB = <b id="hwMemGB">${fmtMem(d.memory)}</b></span></div>
     <input type="range" id="hwMemRange" min="256" max="${tot}" step="256" value="${d.memory}" ${dis}>
     <div class="membar" title="Verde: menos de la mitad de la RAM del PC · Ámbar: 50-75 % · Rojo: más del 75 %"><i id="hwMemMark" style="left:${Math.min(100,d.memory/tot*100)}%"></i></div>
     <div class="hint" id="hwMemHint"></div></div></div>
   <div class="hwrow"><span>Vídeo</span><span style="padding-top:6px">${vm.vram||"?"} MB</span></div>
  </div>` +
  (off ? `<div id="hwActions" style="display:${dirty?"block":"none"};margin-top:10px"><div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd" id="hwPreview">…</div><div class="row" style="margin-top:8px"><button class="btn pri" id="hwSave">Guardar cambios</button><button class="btn" id="hwCancel">Cancelar</button></div></div>`
       : `<div class="hint">${canWrite(vm) ? "Apaga la máquina para cambiar procesadores y memoria." : "Solo lectura para tu usuario."}</div>`);
}
function hwHints(){
  const c=$("#hwCpus"), m=$("#hwMem"); if (!c||!m) return;
  const cores = hostStats?.cores || 8, tot = hostStats?.memTotalMB || 16384, cpus=+c.value, mem=+m.value, pct = mem/tot*100;
  $("#hwCpuHint").textContent = cpus>cores ? "Más procesadores de los que tiene el PC: no es posible." : cpus>cores/2 ? "Más de la mitad de los procesadores del PC: el anfitrión puede ir lento." : "";
  $("#hwMemHint").textContent = pct>75 ? "Más del 75 % de la RAM del PC: el anfitrión se quedará sin memoria." : pct>50 ? "Más de la mitad de la RAM del PC: cuidado si arrancas varias máquinas a la vez." : `Es el ${Math.round(pct)} % de la RAM de este PC.`;
  $("#hwMemHint").style.color = pct>75 ? "var(--err)" : pct>50 ? "var(--warn)" : "";
  $("#hwCpuHint").style.color = cpus>cores/2 ? "var(--warn)" : "";
}
let hwTimer=null;
function hwUpdate(src){
  const vm = nodeById.get(sel)?.vm; if (!vm) return;
  const c=$("#hwCpus"), m=$("#hwMem"), r=$("#hwMemRange");
  if (src==="range") m.value = r.value; else r.value = m.value;
  const cpus = Math.max(1, Math.round(+c.value||1)), mem = Math.max(4, Math.round(+m.value||4));
  hwDraft = {uuid:vm.uuid, cpus, memory:mem};
  const tot = hostStats?.memTotalMB || 16384;
  $("#hwMemGB").textContent = fmtMem(mem);
  $("#hwMemMark").style.left = Math.min(100, mem/tot*100)+"%";
  hwHints();
  const dirty = cpus!==vm.cpus || mem!==vm.memory;
  if ($("#hwActions")) $("#hwActions").style.display = dirty ? "block" : "none";
  if (!dirty){ hwDraft=null; return; }
  clearTimeout(hwTimer);
  hwTimer = setTimeout(async ()=>{
    try{ const j = await api("/api/hw", {...hwDraft, dryRun:true}); const p=$("#hwPreview"); if (!p) return;
      p.textContent = j.ok ? (j.commands.map(x=>x.cmd).join("\n") || "(nada que cambiar)") : "⚠ "+j.error; p.style.color = j.ok?"":"#FCA5A5";
      $("#hwSave").disabled = !j.ok;
    }catch(e){}
  }, 200);
}
$("#insp").addEventListener("input", e=>{
  if (e.target.id==="vbPath"){ setDraft=e.target.value; return; }
  if (e.target.id==="infName" || e.target.id==="infDesc"){ infoEdit.name=$("#infName").value; infoEdit.description=$("#infDesc").value; infoPreview(); return; }
  if (e.target.id==="hwCpus") hwUpdate("cpus");
  else if (e.target.id==="hwMem") hwUpdate("mem");
  else if (e.target.id==="hwMemRange") hwUpdate("range");
});
async function saveHW(){
  if (!hwDraft) return;
  $("#hwSave").disabled = true;
  const vm = data.vms.find(v=>v.uuid===hwDraft.uuid), prev = {uuid:vm.uuid, cpus:vm.cpus, memory:vm.memory};
  const j = await apiSafe("/api/hw", {...hwDraft, dryRun:false});
  logCommands(j);
  if (!j.ok){ toast(j.error, true); $("#hwSave").disabled=false; return; }
  if ((j.commands||[]).length) pushUndo(`procesadores y memoria de «${vm.name}»`, async ()=>{ const r=await apiSafe("/api/hw", prev); logCommands(r); if (!r.ok) toast(r.error, true); return r.ok; });
  offerUndo("Procesadores y memoria actualizados"); hwDraft=null; await loadDetails();
}

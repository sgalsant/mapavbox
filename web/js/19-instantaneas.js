// MapaVBox · Instantáneas (snapshots): ver el árbol, tomar, volver a una y borrar.
"use strict";

/* ---------- Instantáneas ---------- */
let snapBusy = null; // uuid de la máquina con una operación de instantánea en curso

function snapSection(vm){
  const S = vm.snapshots||[], ro = !canWrite(vm), live = isLive(vm.state), busy = snapBusy===vm.uuid;
  const moving = !(isOff(vm.state) || live || vm.state==="saved");
  let h = `<div class="sect">Instantáneas${S.length?` (${S.length})`:""}</div>`;
  if (!S.length) h += `<div class="hint" style="margin-top:0">Una instantánea guarda cómo están ahora los discos (y la memoria, si está encendida) para poder volver a ese punto si la práctica sale mal.</div>`;
  else h += `<div class="snaps">` + S.map(s=>{
    const canRestore = !ro && !live && !moving && !busy;
    return `<div class="snap" style="--d:${Math.min(s.depth,6)}"><span class="sdot ${s.current?"cur":""}"></span>
      <div class="sn"><div><b>${esc(s.name)}</b>${s.current?'<span class="chip snow" title="El estado actual de la máquina parte de esta instantánea">Estás aquí</span>':""}</div>${s.description?`<div class="sd">${esc(s.description)}</div>`:""}</div>
      <button class="btn sm" data-snaprestore="${s.uuid}" ${canRestore?"":`disabled title="${ro?"Solo lectura para tu usuario":live?"Apaga la máquina (o guarda su estado) para volver a una instantánea":"Espera a que termine la operación en curso"}"`}>${I("restart")}Volver</button>
      <button class="btn sm ico dan" data-snapdel="${s.uuid}" title="Borrar esta instantánea (la máquina sigue como está)" ${!ro&&!moving&&!busy?"":"disabled"}>${I("trash")}</button></div>`;
  }).join("") + `</div>`;
  h += `<button class="btn sm" id="snapTake" data-uuid="${vm.uuid}" ${!ro&&!moving&&!busy?"":`disabled title="${ro?"Solo lectura para tu usuario":"Espera a que termine la operación en curso"}"`}>${I("save")}${busy?"Trabajando…":"Tomar instantánea"}</button>`;
  return h;
}

async function snapRun(vm, body, wait, done){
  snapBusy = vm.uuid; renderInspector(); toast(wait);
  const j = await apiSafe("/api/snapshot", {uuid:vm.uuid, ...body});
  snapBusy = null;
  logCommands(j);
  if (!j.ok){ toast(j.error, true); dockTab="log"; renderDock(); renderInspector(); return false; }
  toast(done); renderDock();
  await loadVMs(); await loadDetails();
  return true;
}
async function takeSnapshot(vm){
  const d = new Date(), def = `Instantánea ${d.toLocaleDateString("es-ES",{day:"2-digit",month:"2-digit"})} ${d.toLocaleTimeString("es-ES",{hour:"2-digit",minute:"2-digit"})}`;
  const used = new Set((vm.snapshots||[]).map(s=>s.name.toLowerCase()));
  const name = await askText(`Tomar instantánea de «${vm.name}»`, "Nombre (por ejemplo: «Antes de configurar DHCP»)", def,
    {ok:"Tomar instantánea", validate: t => !t.trim() ? "Escribe un nombre" : used.has(t.trim().toLowerCase()) ? "Ya hay una instantánea con ese nombre" : t.length>80 ? "Máximo 80 caracteres" : ""});
  if (name===null) return;
  await snapRun(vm, {action:"take", name:name.trim()}, isLive(vm.state) ? "Tomando instantánea (la máquina se detiene un momento)…" : "Tomando instantánea…", "Instantánea guardada");
}
async function restoreSnapshot(vm, s){
  if (!await askConfirm(`La máquina volverá a como estaba en «${s.name}». Se perderá lo que hayas hecho desde entonces y no esté en otra instantánea (archivos, configuración y estado guardado). Esto no se puede deshacer.`,
    {title:`¿Volver a «${s.name}»?`, ok:"Volver a la instantánea", danger:true})) return;
  await snapRun(vm, {action:"restore", snap:s.uuid}, "Volviendo a la instantánea…", `«${vm.name}» ha vuelto a «${s.name}»`);
}
async function deleteSnapshot(vm, s){
  if (!await askConfirm(`Se borra el punto de restauración «${s.name}». La máquina sigue exactamente como está ahora. VirtualBox tiene que fusionar los discos: puede tardar unos minutos.`,
    {title:`¿Borrar la instantánea «${s.name}»?`, ok:"Borrar instantánea", danger:true})) return;
  await snapRun(vm, {action:"delete", snap:s.uuid}, "Borrando la instantánea (fusionando discos)…", "Instantánea borrada");
}
$("#insp").addEventListener("click", e=>{
  const t = e.target.closest("#snapTake,[data-snaprestore],[data-snapdel]"); if (!t || t.disabled) return;
  const vm = sel && sel.startsWith("vm:") && data.vms.find(v=>"vm:"+v.uuid===sel); if (!vm) return;
  if (t.id==="snapTake"){ takeSnapshot(vm); return; }
  const s = (vm.snapshots||[]).find(x=>x.uuid===(t.dataset.snaprestore||t.dataset.snapdel)); if (!s) return;
  if (t.dataset.snaprestore) restoreSnapshot(vm, s); else deleteSnapshot(vm, s);
});

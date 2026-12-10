// MapaVBox · Copias de seguridad del .vbox y restauración.
"use strict";

/* ---------- Copias de seguridad ---------- */
const bakOpen = new Set();
function fmtWhen(iso){ const d=new Date(iso); return isNaN(d)? iso : d.toLocaleDateString("es-ES",{day:"2-digit",month:"2-digit",year:"numeric"})+" "+d.toLocaleTimeString("es-ES"); }
async function loadBackups(uuid, vm){
  let j; try{ j = await api("/api/backups?uuid="+uuid); }catch(e){ return; }
  const el=$("#bakList"); if (!el || el.dataset.uuid!==uuid || !j.ok) return;
  const it = vmList.find(v=>v.uuid===uuid);
  const canRestore = (it && it.inaccessible) || (vm && isOff(vm.state) && canWrite(vm));
  const why = vm && !isOff(vm.state) ? "Apaga la máquina para restaurar" : vm && !canWrite(vm) ? "Solo lectura para tu usuario" : "";
  const L = j.backups, all = bakOpen.has(uuid), shown = all ? L : L.slice(0,5);
  el.innerHTML = (L.length ? shown.map(b=>`<div class="bak"><div><div class="when">${esc(fmtWhen(b.time))}</div><div class="what">${esc(b.action)}</div></div><span style="flex:1"></span><button class="btn sm" data-restore="${esc(b.id)}" data-uuid="${uuid}" data-when="${esc(fmtWhen(b.time))}" ${canRestore?"":`disabled title="${why}"`}>Restaurar</button></div>`).join("")
      + (L.length>5 ? `<button class="btn sm" data-bakall="${uuid}" style="margin-top:6px">${all?"Ver menos":"Ver todas ("+L.length+")"}</button>` : "")
    : `<div class="sub">Aún no hay copias. Se crea una automáticamente antes de cada cambio que hagas desde MapaVBox.</div>`)
    + `<div class="hint">Cada copia es el archivo .vbox tal como estaba <b>antes</b> del cambio indicado. Se guardan las ${30} últimas. <a href="#" data-openbak="${uuid}">Abrir carpeta de copias</a></div>`;
}
async function doRestore(uuid, id, when){
  const it = vmList.find(v=>v.uuid===uuid);
  if (!await askConfirm("Se perderán los cambios de configuración posteriores (red, CPU, RAM, nombre…). Antes se guarda una copia del estado actual, por si quieres volver atrás.", {title:`¿Restaurar «${it?it.name:"la máquina"}» tal como estaba el ${when}?`, ok:"Restaurar"})) return;
  toast("Restaurando…");
  const j = await apiSafe("/api/restore", {uuid, id});
  logCommands(j);
  if (!j.ok){ toast(j.error, true); dockTab="log"; renderDock(); return; }
  toast("Copia restaurada");
  if (sel && sel.startsWith("bak:")) sel = "vm:"+uuid;
  await loadVMs(); await loadDetails(false, true); renderInspector();
}
$("#insp").addEventListener("click", e=>{
  const r=e.target.closest("[data-restore]"); if (r){ doRestore(r.dataset.uuid, r.dataset.restore, r.dataset.when); return; }
  const a=e.target.closest("[data-bakall]"); if (a){ const u=a.dataset.bakall; bakOpen.has(u)?bakOpen.delete(u):bakOpen.add(u); const vm=data.vms.find(v=>v.uuid===u); loadBackups(u, vm); return; }
  const o=e.target.closest("[data-openbak]"); if (o){ e.preventDefault(); api("/api/openbackups",{uuid:o.dataset.openbak}).then(j=>toast(j.ok?"Carpeta: "+j.folder:j.error, !j.ok)).catch(()=>{}); }
});

// MapaVBox · Quitar máquinas de VirtualBox (conservando o borrando sus archivos).
"use strict";

/* ---------- Eliminar ---------- */
function removeWhy(vm){
  return isLive(vm.state) ? "Apaga la máquina para quitarla" : !(isOff(vm.state)||vm.state==="saved") ? "Está cambiando de estado" : "";
}
async function removeVM(vm){
  const why = removeWhy(vm); if (why){ toast(why, true); return; }
  const pick = await askChoice(`«${vm.name}»`, {title:"¿Qué quieres hacer con esta máquina?", choices:[
    {id:"unregister", label:"Quitarla de VirtualBox", hint:"Desaparece de la lista, pero sus archivos se quedan en el disco. Se puede deshacer."},
    {id:"delete", cls:"dan", label:"Borrarla con sus discos", disabled:!canWrite(vm), hint: canWrite(vm) ? "Borra la configuración y los discos del PC. No se puede deshacer." : "Tu usuario no puede borrar sus archivos."}]});
  if (!pick) return;
  if (pick==="delete"){
    const t = await askText(`Borrar «${vm.name}» para siempre`, `Escribe el nombre de la máquina para confirmar`, "", {ok:"Borrar definitivamente",
      validate: v => v===vm.name ? "" : "El nombre no coincide"});
    if (t===null) return;
  }
  toast(pick==="delete" ? "Borrando la máquina y sus discos…" : "Quitando la máquina…");
  const cfg = vm.cfgFile;
  const j = await apiSafe("/api/vmreg", {uuid:vm.uuid, action:pick});
  logCommands(j);
  if (!j.ok){ toast(j.error, true); dockTab="log"; renderDock(); return; }
  const wasIn = selected.has(vm.uuid);
  selected.delete(vm.uuid); persistMap();
  if (sel==="vm:"+vm.uuid){ sel=null; editing=null; }
  if (pick==="unregister" && cfg){
    pushUndo(`quitar «${vm.name}» de VirtualBox`, async ()=>{
      const r = await apiSafe("/api/vmreg", {action:"register", cfg}); logCommands(r);
      if (!r.ok){ toast(r.error, true); return false; }
      if (wasIn && !isAuto()){ selected.add(vm.uuid); persistMap(); }
      await loadVMs(); await loadDetails(); return true;
    });
    offerUndo(`«${vm.name}» quitada de VirtualBox (sus archivos siguen en el disco)`);
  } else toast(`«${vm.name}» borrada`);
  renderDock(); await loadVMs(); await loadDetails();
}
$("#insp").addEventListener("click", e=>{
  const b = e.target.closest("#removeBtn"); if (!b || b.disabled) return;
  const vm = data.vms.find(v=>v.uuid===b.dataset.uuid); if (vm) removeVM(vm);
});

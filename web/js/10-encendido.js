// MapaVBox · Encender, apagar, pausar… las máquinas.
"use strict";

/* ---------- Encendido ---------- */
function powerSection(vm){
  const st=vm.state, u=vm.uuid;
  const noStart = (vm.disksBlocked||[]).length || (vm.disksMissing||[]).length || !canWrite(vm);
  const needW = {start:noStart, headless:noStart, savestate:!canWrite(vm), discard:!canWrite(vm)};
  const B = (act, label, cls) => `<button class="btn ${cls||""}" data-power="${act}" data-uuid="${u}" ${needW[act]?'disabled title="Tu usuario no tiene permiso para esto"':""}>${label}</button>`;
  let b="", hint="";
  if (isOff(st)) { b = B("start",I("play")+"Iniciar","go") + B("headless",I("cpu")+"Sin ventana"); hint = "«Sin ventana» arranca la máquina en segundo plano: útil para servidores a los que entras por SSH."; }
  else if (st==="saved") { b = B("start",I("play")+"Restaurar","go") + B("headless",I("cpu")+"Sin ventana") + B("discard",I("trash")+"Descartar estado","dan"); hint = "Está «congelada» en disco. Descartar el estado equivale a un apagado brusco, pero desbloquea la edición."; }
  else if (st==="running") { b = B("focus",I("window")+"Mostrar ventana","pri") + B("acpi",I("power")+"Apagar") + B("pause",I("pause")+"Pausar") + B("savestate",I("save")+"Guardar estado") + B("reset",I("restart")+"Reiniciar") + B("poweroff",I("stop")+"Forzar apagado","dan"); hint = "«Apagar» avisa al sistema invitado para que se cierre ordenadamente (como pulsar el botón de encendido). «Forzar apagado» es como quitar el enchufe. Truco: doble clic en la máquina del mapa para ver su ventana."; }
  else if (st==="paused") { b = B("focus",I("window")+"Mostrar ventana","pri") + B("resume",I("play")+"Reanudar","go") + B("savestate",I("save")+"Guardar estado") + B("poweroff",I("stop")+"Forzar apagado","dan"); }
  else hint = "La máquina está cambiando de estado…";
  return `<div class="sect">Encendido</div><div class="pw">${b}</div>${hint?`<div class="hint">${hint}</div>`:""}`;
}
async function doPower(uuid, action, btn){
  const vm = data.vms.find(v=>v.uuid===uuid); if (!vm) return;
  const ask = {
    poweroff:[`¿Forzar el apagado de «${vm.name}»?`, "Es como quitar el enchufe: se pierde lo que no esté guardado.", "Forzar apagado"],
    reset:   [`¿Reiniciar de golpe «${vm.name}»?`, "Es como pulsar el botón de reset: se pierde lo que no esté guardado.", "Reiniciar"],
    discard: [`¿Descartar el estado guardado de «${vm.name}»?`, "Será como si se hubiera apagado de golpe.", "Descartar estado"]}[action];
  if (ask && !await askConfirm(ask[1], {title:ask[0], ok:ask[2], danger:true})) return;
  if ((action==="start"||action==="headless") && hostStats && hostStats.memAvailMB && vm.memory > hostStats.memAvailMB){
    if (!await askConfirm(`«${vm.name}» necesita ${fmtMem(vm.memory)} de RAM y este PC solo tiene ${fmtMem(hostStats.memAvailMB)} libres. Puede ir muy lenta o no arrancar.`, {title:"Poca memoria libre", ok:"Iniciar igualmente"})) return;
  }
  document.querySelectorAll("[data-power]").forEach(x=>x.disabled=true);
  const wait = {start:"Iniciando…", headless:"Iniciando…", acpi:"Enviando orden de apagado…", savestate:"Guardando estado…"}[action];
  if (wait) toast(wait);
  const j = await apiSafe("/api/power", {uuid, action});
  logCommands(j);
  if (!j.ok){ toast(j.error, true); renderInspector(); return; }
  toast(action==="acpi" ? "Orden enviada: el sistema se apagará en unos segundos" : "Hecho");
  if (action==="start") setTimeout(()=>api("/api/focus",{uuid}).catch(()=>{}), 2500);
  await loadVMs(); await loadDetails();
  setTimeout(()=>{ if(!editing&&!hwDraft){ loadVMs(); loadDetails(true);} }, 3500);
  setTimeout(()=>{ if(!editing&&!hwDraft){ loadVMs(); loadDetails(true);} }, 10000);
}

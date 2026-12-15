// MapaVBox · Encender, apagar, pausar… las máquinas.
"use strict";

/* ---------- Encendido ---------- */
// Acciones de encendido posibles según el estado: [acción, icono, texto, clase, bloqueada].
function powerActions(vm){
  const st=vm.state;
  const noStart = (vm.disksBlocked||[]).length || (vm.disksMissing||[]).length || !canWrite(vm);
  const needW = {start:noStart, headless:noStart, savestate:!canWrite(vm), discard:!canWrite(vm)};
  const A = (act, icon, label, cls) => [act, icon, label, cls||"", !!needW[act]];
  if (isOff(st)) return [A("start","play","Iniciar","go"), A("headless","cpu","Sin ventana")];
  if (st==="saved") return [A("start","play","Restaurar","go"), A("headless","cpu","Sin ventana"), A("discard","trash","Descartar estado","dan")];
  if (st==="running") return [A("focus","window","Mostrar ventana","pri"), A("acpi","power","Apagar"), A("pause","pause","Pausar"), A("savestate","save","Guardar estado"), A("reset","restart","Reiniciar"), A("poweroff","stop","Forzar apagado","dan")];
  if (st==="paused") return [A("focus","window","Mostrar ventana","pri"), A("resume","play","Reanudar","go"), A("savestate","save","Guardar estado"), A("poweroff","stop","Forzar apagado","dan")];
  return [];
}
function powerSection(vm){
  const st=vm.state;
  const b = powerActions(vm).map(([act,ic,label,cls,blk]) => `<button class="btn ${cls}" data-power="${act}" data-uuid="${vm.uuid}" ${blk?'disabled title="Tu usuario no tiene permiso para esto"':""}>${I(ic)}${label}</button>`).join("");
  const hint = isOff(st) ? "«Sin ventana» arranca la máquina en segundo plano: útil para servidores a los que entras por SSH."
    : st==="saved" ? "Está «congelada» en disco. Descartar el estado equivale a un apagado brusco, pero desbloquea la edición."
    : st==="running" ? "«Apagar» pide al sistema que se cierre ordenadamente; «Forzar apagado» es como quitar el enchufe."
    : st==="paused" ? "" : "La máquina está cambiando de estado…";
  return `<div class="sect">Encendido</div><div class="pw">${b}</div>${hint?`<div class="hint">${hint}</div>`:""}`;
}

/* ---------- Menú contextual (clic derecho en una máquina del mapa) ---------- */
function closeCtxMenu(){ const m=$("#ctxmenu"); if (m) m.remove(); }
function openVMMenu(vm, x, y){
  closeCtxMenu();
  const ssh = (vm.forwards||[]).findIndex(isSSHf), live = isLive(vm.state), ro = !canWrite(vm);
  const items = powerActions(vm).map(([act,ic,label,cls,blk]) => ({ic, label, cls, dis:blk, tip:blk?"Tu usuario no tiene permiso para esto":"", run:()=> act==="focus" ? focusVM(vm.uuid) : doPower(vm.uuid, act)}));
  if (ssh>=0) items.push({sep:true}, {ic:"terminal", label:"Abrir SSH", dis:!live, tip:live?"":"Arranca la máquina primero", run:()=>openSSH(vm.uuid, ssh)},
    {ic:"folder", label:"Transferir archivos…", dis:!live, tip:live?"Copiar archivos por SCP entre este PC y la máquina":"Arranca la máquina primero", run:()=>openFiles({kind:"pc"}, {kind:"vm", uuid:vm.uuid, fwd:ssh})});
  const webs = (vm.forwards||[]).map((f,i)=>[f,i]).filter(([f])=>isWebf(f));
  if (webs.length) items.push(ssh>=0 ? null : {sep:true}, ...webs.map(([f,i])=>({ic:"link", label:`Abrir ${webURL(f)}`, dis:!live, tip:live?`Regla «${f.name}»: puerto ${f.hostPort} del PC → ${f.guestPort} de la máquina`:"Arranca la máquina primero", run:()=>openWeb(vm.uuid, i)})));
  if ((vm.forwards||[]).some(f=>!isSSHf(f) && !isWebf(f))) items.push({ic:"link", label:"Otros puertos reenviados…", run:()=>openPortsMenu(vm.uuid, x, y)});
  for (let k=items.length-1; k>=0; k--) if (!items[k]) items.splice(k,1);
  items.push({sep:true},
    {ic:"pencil", label:"Nombre y descripción…", dis:ro || !isOff(vm.state), tip:ro?"Solo lectura para tu usuario":!isOff(vm.state)?"Apaga la máquina para cambiarlo":"", run:()=>{ sel="vm:"+vm.uuid; editing=null; infoEdit={uuid:vm.uuid, name:vm.name, description:vm.description||""}; renderGraph(); renderInspector(); setTimeout(()=>{ const i=$("#infName"); if (i) i.focus(); },50); }},
    {ic:"save", label:"Tomar instantánea…", dis:ro || !(isOff(vm.state)||live||vm.state==="saved"), tip:ro?"Solo lectura para tu usuario":"", run:()=>{ sel="vm:"+vm.uuid; editing=null; renderGraph(); renderInspector(); takeSnapshot(vm); }},
    {ic:"copy", label:"Clonar…", dis:!!cloneWhy(vm), tip:cloneWhy(vm), run:()=>openCloneDialog(vm)},
    {ic:"eye", label:"Ver detalles", run:()=>{ sel="vm:"+vm.uuid; editing=null; renderGraph(); renderInspector(); }},
    {sep:true}, {ic:"trash", cls:"dan", label:"Quitar o borrar…", dis:!!removeWhy(vm), tip:removeWhy(vm), run:()=>removeVM(vm)});
  const m = document.createElement("div"); m.id="ctxmenu"; m.className="ctxmenu"; m.setAttribute("role","menu");
  m.innerHTML = `<div class="cmh">${esc(vm.name)}<span style="color:${stColor(vm.state)}">${esc(stLabel(vm.state))}</span></div>` +
    items.map((it,i)=> it.sep ? `<hr>` : `<button role="menuitem" data-i="${i}" class="${it.cls||""}" ${it.dis?"disabled":""} ${it.tip?`title="${esc(it.tip)}"`:""}>${I(it.ic)}${esc(it.label)}</button>`).join("");
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.min(x, innerWidth - r.width - 8)+"px"; m.style.top = Math.min(y, innerHeight - r.height - 8)+"px";
  m.addEventListener("click", e=>{ const b=e.target.closest("button[data-i]"); if (!b || b.disabled) return; closeCtxMenu(); items[+b.dataset.i].run(); });
  m.addEventListener("keydown", e=>{
    const bs=[...m.querySelectorAll("button:not(:disabled)")], k=bs.indexOf(document.activeElement);
    if (e.key==="ArrowDown"||e.key==="ArrowUp"){ e.preventDefault(); bs[(k+(e.key==="ArrowDown"?1:-1)+bs.length)%bs.length].focus(); }
    if (e.key==="Escape"){ e.stopPropagation(); closeCtxMenu(); }
  });
  const f = m.querySelector("button:not(:disabled)"); if (f) f.focus({preventScroll:true});
}
document.addEventListener("pointerdown", e=>{ if (!e.target.closest("#ctxmenu")) closeCtxMenu(); }, true);
window.addEventListener("blur", closeCtxMenu);
window.addEventListener("resize", closeCtxMenu);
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
  if ((action==="start"||action==="headless") && (vm.forwards||[]).some(f=>f.via==="nat")){
    const c = await apiSafe("/api/forward", {uuid, action:"startcheck"});
    if (c.ok && c.problems.length && !await askConfirm(`Estos reenvíos de puertos no van a funcionar porque el puerto del PC ya está ocupado:\n\n· ${c.problems.join("\n· ")}\n\nPuedes arrancarla igualmente (el resto funcionará) o cancelar y cambiar el puerto en «Reenvío de puertos».`,
        {title:`Puertos ocupados en «${vm.name}»`, ok:"Iniciar igualmente"})) return;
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

// Botón WEB del mapa: con una sola web la abre; con varias (p. ej. 80 y 443) deja elegir.
function openWebFromMap(uuid, idx, x, y){
  const vm = data.vms.find(v=>v.uuid===uuid); if (!vm) return;
  const webs = (vm.forwards||[]).map((f,i)=>[f,i]).filter(([f])=>isWebf(f));
  if (webs.length<2 || !isLive(vm.state)){ openWeb(uuid, idx); return; }
  closeCtxMenu();
  const m = document.createElement("div"); m.id="ctxmenu"; m.className="ctxmenu"; m.setAttribute("role","menu");
  m.innerHTML = `<div class="cmh">Abrir web de «${esc(trunc(vm.name,28))}»</div>` + webs.map(([f,i])=>
    `<button role="menuitem" data-i="${i}" title="Regla «${esc(f.name)}»: puerto ${f.hostPort} del PC → ${f.guestPort} de la máquina">${I("link")}<span style="display:grid;text-align:left;line-height:1.25"><span class="mono">${esc(webURL(f))}</span><span style="font-size:11.5px;color:var(--mute)">«${esc(f.name)}» · puerto ${f.guestPort} de la máquina${webURL(f).startsWith("https")?" · seguro":""}</span></span></button>`).join("");
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8))+"px"; m.style.top = Math.max(8, Math.min(y+8, innerHeight - r.height - 8))+"px";
  m.addEventListener("click", e=>{ const b=e.target.closest("button[data-i]"); if (!b) return; closeCtxMenu(); openWeb(uuid, +b.dataset.i); });
  m.addEventListener("keydown", e=>{
    const bs=[...m.querySelectorAll("button")], k=bs.indexOf(document.activeElement);
    if (e.key==="ArrowDown"||e.key==="ArrowUp"){ e.preventDefault(); bs[(k+(e.key==="ArrowDown"?1:-1)+bs.length)%bs.length].focus(); }
    if (e.key==="Escape"){ e.stopPropagation(); closeCtxMenu(); }
  });
  const fb = m.querySelector("button"); if (fb) fb.focus({preventScroll:true});
}

// Botón «⇄» del mapa: reenvíos que no son SSH ni web (p. ej. IRIS en 8445). Se puede abrir
// como web (https/http; queda recordado y pasa a ser un botón WEB), copiar la dirección
// o elegir cómo se abre.
function openPortsMenu(uuid, x, y){
  const vm = data.vms.find(v=>v.uuid===uuid); if (!vm) return;
  const list = (vm.forwards||[]).map((f,i)=>[f,i]).filter(([f])=>!isSSHf(f) && !isWebf(f));
  if (!list.length) return;
  closeCtxMenu();
  const live = isLive(vm.state), off = live ? "" : `disabled title="Arranca la máquina primero"`;
  const m = document.createElement("div"); m.id="ctxmenu"; m.className="ctxmenu portsmenu"; m.setAttribute("role","menu");
  m.innerHTML = `<div class="cmh">Puertos reenviados de «${esc(trunc(vm.name,26))}»</div>` + list.map(([f,i])=>{
    const addr = fwdHost(f)+":"+f.hostPort;
    return `<div class="pm">
      <div class="pmh"><span class="mono">${esc(addr)}</span><span class="chip fwp">${esc(f.proto.toUpperCase())}</span></div>
      <div class="pms">«${esc(f.name)}» · puerto ${f.guestPort} de la máquina</div>
      <div class="pma">${f.proto==="tcp"?`<button data-a="https" data-i="${i}" ${off}>${I("link")}Abrir https</button><button data-a="http" data-i="${i}" ${off}>${I("link")}Abrir http</button>`:""}<button data-a="copy" data-i="${i}">${I("copy")}Copiar</button>${f.proto==="tcp"?`<button data-a="as" data-i="${i}" title="SSH, web con ruta, sin botón…">${I("sliders")}Más…</button>`:""}</div>
    </div>`;}).join("") + `<div class="pmf">Al abrirlo como web se recuerda y la próxima vez sale con el botón WEB.</div>`;
  document.body.appendChild(m);
  const r = m.getBoundingClientRect();
  m.style.left = Math.max(8, Math.min(x, innerWidth - r.width - 8))+"px"; m.style.top = Math.max(8, Math.min(y+8, innerHeight - r.height - 8))+"px";
  m.addEventListener("click", e=>{
    const b = e.target.closest("button[data-a]"); if (!b || b.disabled) return;
    const i = +b.dataset.i, f = vm.forwards[i]; closeCtxMenu();
    if (b.dataset.a==="copy") copy(fwdHost(f)+":"+f.hostPort);
    else if (b.dataset.a==="as") openFwdAs(uuid, i);
    else { setFwdPref(f, b.dataset.a, "/"); renderGraph(); if (sel==="vm:"+uuid) renderInspector(); openWeb(uuid, i); }
  });
  m.addEventListener("keydown", e=>{
    const bs=[...m.querySelectorAll("button:not(:disabled)")], k=bs.indexOf(document.activeElement);
    if (["ArrowDown","ArrowRight"].includes(e.key)||["ArrowUp","ArrowLeft"].includes(e.key)){ e.preventDefault(); const d=["ArrowDown","ArrowRight"].includes(e.key)?1:-1; bs[(k+d+bs.length)%bs.length].focus(); }
    if (e.key==="Escape"){ e.stopPropagation(); closeCtxMenu(); }
  });
  const fb = m.querySelector("button:not(:disabled)"); if (fb) fb.focus({preventScroll:true});
}

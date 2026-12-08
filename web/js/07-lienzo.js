// MapaVBox · Ratón sobre el mapa: mover, seleccionar, doble clic y conectar arrastrando.
"use strict";

/* ---------- Interacción con el lienzo ---------- */
const cv=$("#cv"); let drag=null;
function toWorld(ev){ const r=cv.getBoundingClientRect(); return {x:(ev.clientX-r.left-view.x)/view.k, y:(ev.clientY-r.top-view.y)/view.k}; }
cv.addEventListener("pointerdown", ev=>{
  if (ev.button!==0) return;
  ev.preventDefault();
  const nEl=ev.target.closest("[data-node]"), eEl=ev.target.closest("[data-edge]");
  const pEl=ev.target.closest("[data-port]"), lEl=ev.target.closest("[data-elabel]");
  cv.setPointerCapture(ev.pointerId);
  const sEl=ev.target.closest("[data-sshbtn]"), wEl=ev.target.closest("[data-webbtn]");
  if (sEl){ drag={kind:"ssh", ref:sEl.dataset.sshbtn, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  if (wEl){ drag={kind:"web", ref:wEl.dataset.webbtn, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  if (pEl){ drag={kind:"connect", id:pEl.dataset.port, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  if (lEl){ const e=edges.find(x=>x.id===lEl.dataset.elabel); if (e){ drag={kind:"rewire", edge:e.id, e, sx:ev.clientX, sy:ev.clientY, moved:false, vx:view.x, vy:view.y}; return; } }
  if (nEl){ const id=nEl.dataset.node, w=toWorld(ev); drag={kind:"node", id, dx:w.x-pos[id].x, dy:w.y-pos[id].y, sx:ev.clientX, sy:ev.clientY, moved:false}; }
  else drag={kind:"pan", edge:eEl?eEl.dataset.edge:null, sx:ev.clientX, sy:ev.clientY, vx:view.x, vy:view.y, moved:false};
});
cv.addEventListener("pointermove", ev=>{
  if (!drag) return;
  if (Math.hypot(ev.clientX-drag.sx, ev.clientY-drag.sy)>4) drag.moved=true;
  if (!drag.moved || drag.kind==="ssh" || drag.kind==="web") return;
  if (drag.kind==="connect" || drag.kind==="rewire"){ wireMove(ev); return; }
  if (drag.kind==="node"){ const w=toWorld(ev); pos[drag.id]={x:w.x-drag.dx, y:w.y-drag.dy}; renderGraph(); }
  else { cv.classList.add("panning"); view.x=drag.vx+ev.clientX-drag.sx; view.y=drag.vy+ev.clientY-drag.sy; applyView(); }
});
cv.addEventListener("pointerup", ev=>{
  if (!drag) return; const d=drag; drag=null; cv.classList.remove("panning");
  if (d.kind==="ssh"){
    if (d.moved) return;
    const [u,i]=d.ref.split("|"), vm=data.vms.find(v=>v.uuid===u);
    if (vm && isLive(vm.state)) openSSH(u, +i);
    else if (vm) toast(`«${vm.name}» está ${stLabel(vm.state).toLowerCase()}: arráncala para abrir SSH`);
    return;
  }
  if (d.kind==="web"){ if (!d.moved){ const [u,i]=d.ref.split("|"); openWeb(u, +i); } return; }
  if (d.kind==="connect" || d.kind==="rewire"){
    wireEnd();
    if (d.moved){ wireDrop(d, ev); return; }
    if (d.kind==="rewire"){ d.kind="pan"; } else { const n=nodeById.get(d.id); if (n && !(isOff(n.vm.state)&&canWrite(n.vm))) toast(n.vm.state&&!isOff(n.vm.state)?"Apaga la máquina para añadir tarjetas":"Solo lectura para tu usuario", true); else toast("Arrastra desde el «+» hasta una red"); return; }
  }
  if (d.kind==="node" && d.moved){ savePos(); return; }
  if (d.moved) return;
  hwDraft=null; infoEdit=null; fwdDraft=null;
  if (d.kind==="node"){
    const now = Date.now();
    if (lastClick.id===d.id && now-lastClick.t < 450){ lastClick={id:null,t:0}; nodeDoubleClick(d.id); return; }
    lastClick = {id:d.id, t:now};
    if (sel===d.id) return;
    sel = d.id; editing=null;
  }
  else if (d.edge){ const e=edges.find(x=>x.id===d.edge); if (e){ sel=e.a; editing = (isOff(e.vm.state)||isLive(e.vm.state)) && canWrite(e.vm) ? {uuid:e.vm.uuid, slot:e.nic.slot, isNew:false} : null; } }
  else { sel=null; editing=null; }
  renderGraph(); renderInspector();
});

/* ---------- Conectar arrastrando ---------- */
function targetAt(ev){
  const el = document.elementFromPoint(ev.clientX, ev.clientY);
  const nEl = el && el.closest && el.closest("#vp [data-node]");
  return nEl ? nodeById.get(nEl.dataset.node) : null;
}
// ¿Qué haría soltar aquí? Devuelve {ok, text, changes[]} o null si no hay objetivo
function wirePlan(d, t){
  const NEW = {nicType:"82540EM", cable:true, newMac:false};
  const freeSlot = vm => (vm.nics||[]).find(x=>x.type==="none")?.slot;
  const canAdd = vm => !isOff(vm.state) ? "apágala primero" : !canWrite(vm) ? "es de solo lectura para tu usuario" : !freeSlot(vm) ? "no le quedan huecos libres" : "";
  const netOf = n => n.type==="nat" ? {type:"nat", network:""} : {type:n.type, network:n.name};
  const netLabel = n => n.type==="nat" ? "NAT (propia)" : `${T[n.type].label} «${n.name}»`;
  if (d.kind==="connect"){
    const vm = nodeById.get(d.id).vm, why = canAdd(vm);
    if (!t) return {ok:!why, empty:true, text: why ? `«${vm.name}»: ${why}` : `Soltar en vacío: tarjeta nueva para «${vm.name}» (eliges la red: NAT, puente, red interna…)`};
    if (t.id===d.id) return null;
    if (why) return {ok:false, text:`No se puede añadir una tarjeta a «${vm.name}»: ${why}`};
    if (t.kind==="net"){ const nn=netOf(t);
      return {ok:true, text:`Añadir adaptador ${freeSlot(vm)} a «${vm.name}» → ${netLabel(t)}`, changes:[{uuid:vm.uuid, slot:freeSlot(vm), ...nn, ...NEW, vm}]}; }
    const vm2 = t.vm, why2 = canAdd(vm2);
    if (why2) return {ok:false, text:`No se puede añadir una tarjeta a «${vm2.name}»: ${why2}`};
    return {ok:true, pair:true, text:`Unir «${vm.name}» y «${vm2.name}» con una red interna nueva`, vms:[vm, vm2]};
  }
  // rewire: mover un adaptador existente a otra red
  const e = d.e, vm = e.vm;
  if (!t || t.kind!=="net") return t ? {ok:false, text:"Suelta el adaptador sobre una red"} : null;
  if (t.id===e.b) return null;
  if (!canWrite(vm)) return {ok:false, text:`«${vm.name}» es de solo lectura para tu usuario`};
  if (!(isOff(vm.state)||isLive(vm.state))) return {ok:false, text:`«${vm.name}» está en estado «${stLabel(vm.state)}»: no se puede cambiar`};
  const nn = netOf(t);
  return {ok:true, text:`Mover el adaptador ${e.nic.slot} de «${vm.name}» → ${netLabel(t)}`, changes:[{uuid:vm.uuid, slot:e.nic.slot, ...nn, nicType:"", cable:e.nic.cable, newMac:false, vm}]};
}
function wireMove(ev){
  const w = toWorld(ev), t = targetAt(ev), d = drag;
  let from;
  if (d.kind==="connect"){ const n=nodeById.get(d.id); from={x:pos[d.id].x+n.w/2, y:pos[d.id].y}; }
  else { const p=pos[d.e.a]; from={x:p.x, y:p.y}; }
  const plan = wirePlan(d, t);
  const col = !plan ? "#64748B" : plan.ok ? "#16A34A" : "#DC2626";
  let h = `<line x1="${from.x}" y1="${from.y}" x2="${w.x}" y2="${w.y}" stroke="${col}" stroke-width="3" stroke-dasharray="8 6" stroke-linecap="round"/><circle cx="${w.x}" cy="${w.y}" r="6" fill="${col}"/>`;
  if (t && plan) { const p=pos[t.id]; h += `<rect x="${p.x-t.w/2-6}" y="${p.y-t.h/2-6}" width="${t.w+12}" height="${t.h+12}" rx="14" fill="none" stroke="${col}" stroke-width="3"/>`; }
  $("#tmp").innerHTML = h;
  const hint = $("#dragHint");
  hint.style.display = "";
  hint.style.background = plan && !plan.ok ? "#B91C1CEE" : "#0F172AEE";
  hint.textContent = plan ? plan.text : d.kind==="connect" ? "Suelta sobre una red para conectar · sobre otra máquina para unirlas · en vacío para elegir la red (NAT, puente, red interna…)" : "Suelta sobre otra red para mover este adaptador · Esc para cancelar";
}
function wireEnd(){ $("#tmp").innerHTML=""; $("#dragHint").style.display="none"; }
function uniqueIntnet(){ const used=new Set(knownIntnets().map(x=>x.toLowerCase())); let i=1; while (used.has("red"+i)) i++; return "red"+i; }
async function wireDrop(d, ev){
  const t = targetAt(ev), plan = wirePlan(d, t);
  if (!plan) return;
  if (!plan.ok){ toast(plan.text, true); return; }
  if (plan.empty){
    // Soltar en vacío: se abre en el panel el editor de tarjeta nueva, que
    // permite cualquier tipo de red (NAT, Red NAT, red interna, puente…).
    const vm = nodeById.get(d.id).vm, free = vm.nics.find(x=>x.type==="none");
    sel = "vm:"+vm.uuid; hwDraft=null; infoEdit=null; fwdDraft=null;
    editing = {uuid:vm.uuid, slot:free.slot, isNew:true, prefill:{type:"intnet", network:uniqueIntnet()}, dropAt:toWorld(ev)};
    renderGraph(); renderInspector();
    const f=$("#edForm"); if (f){ f.scrollIntoView({block:"nearest"}); $("#fType").focus({preventScroll:true}); }
    toast("Elige en el panel de la derecha a qué red conectar la tarjeta nueva");
    return;
  }
  let changes = plan.changes;
  if (plan.pair){
    const name = await askIntnet(plan.vms);
    if (!name) return;
    const vms = plan.vms;
    // la red aparece entre las dos máquinas (si no estaba ya en el mapa)
    if (!pos["intnet:"+name]) pos["intnet:"+name] = {x:(pos["vm:"+vms[0].uuid].x+pos["vm:"+vms[1].uuid].x)/2, y:(pos["vm:"+vms[0].uuid].y+pos["vm:"+vms[1].uuid].y)/2+90};
    changes = vms.map(vm=>({uuid:vm.uuid, slot:vm.nics.find(x=>x.type==="none").slot, type:"intnet", network:name, nicType:"82540EM", cable:true, newMac:false, vm}));
  }
  confirmChanges(plan.pair ? `Unir «${changes[0].vm.name}» y «${changes[1].vm.name}» con la red interna «${changes[0].network}»` : plan.text, changes);
}
// Red interna que unirá dos máquinas: una existente o un nombre nuevo.
function askIntnet(vms){
  return new Promise(resolve=>{
    const known = realIntnets();
    const md = openModal("intnetModal", `<form class="body ed" id="inForm" autocomplete="off" style="padding:18px">
      <h3 style="margin:0 0 6px">Unir «${esc(vms[0].name)}» y «${esc(vms[1].name)}»</h3>
      <div class="sub" style="margin-bottom:10px">Se añade a cada una una tarjeta conectada a la misma red interna.</div>
      <label>Red interna${intnetPicker("inName", uniqueIntnet())}</label>
      <div class="hint">Elige una red interna que ya existe o crea una nueva.</div>
      <div class="hint" id="inWarn"></div>
      <div class="row" style="margin-top:14px;justify-content:flex-end"><button type="button" class="btn" id="inNo">Cancelar</button><button type="submit" class="btn pri">Continuar</button></div>
    </form>`, 'style="max-width:460px"', ()=>resolve(picked));
    let picked = "";
    if (!md){ resolve(""); return; }
    const {el:m, close} = md, inp=$("#inName");
    const finish = v=>{ picked=v; close(); };
    wireIntnetPicker("inName", n=>{ $("#inWarn").textContent = known.includes(n) ? `Se unirán a la red interna «${n}», que ya existe.` : ""; });
    $("#inNameSel").focus();
    $("#inForm").onsubmit = e=>{ e.preventDefault(); const n=inp.value.trim(); if (!n){ toast("Escribe el nombre de la red interna", true); return; } finish(n); };
    m.addEventListener("click", e=>{ if (e.target.id==="inNo") finish(""); });
  });
}
async function confirmChanges(title, changes){
  const strip = c => { const {vm, ...r} = c; return r; };
  const cmds = [];
  for (const c of changes){
    const j = await apiSafe("/api/nic", {...strip(c), dryRun:true});
    if (!j.ok){ toast(j.error, true); return; }
    cmds.push(...j.commands.map(x=>x.cmd));
  }
  const md = openModal("wireModal", `<div class="body"><h3 style="margin:0 0 6px">${esc(title)}</h3>
    <div class="sub" style="margin-bottom:10px">Se guardará una copia de seguridad de cada máquina antes del cambio.</div>
    <div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd">${esc(cmds.join("\n"))}</div>
    <div class="row" style="margin-top:14px;justify-content:flex-end"><button class="btn" id="wmNo">Cancelar</button><button class="btn pri" id="wmYes">Aplicar</button></div></div>`, 'style="max-width:560px"');
  if (!md) return;
  const {el:m, close} = md;
  $("#wmYes").focus({preventScroll:true});
  m.addEventListener("click", async e=>{
    if (e.target.id==="wmNo"){ close(); return; }
    if (e.target.id!=="wmYes") return;
    e.target.disabled = true;
    for (const c of changes){ if (!await applyNic({...strip(c), dryRun:false})) break; }
    close(); await loadDetails();
  });
  m.addEventListener("keydown", e=>{ if (e.key==="Enter") $("#wmYes").click(); });
}

// Doble clic propio: el redibujado entre clics impide el evento dblclick nativo
let lastClick = {id:null, t:0};
function nodeDoubleClick(id){
  const n=nodeById.get(id); if (!n || n.kind!=="vm") return;
  const vm=n.vm, st=stLabel(vm.state).toLowerCase();
  if (isLive(vm.state)){ focusVM(vm.uuid); return; }
  if (!isOff(vm.state) && vm.state!=="saved"){ toast(`«${vm.name}» está ${st}: espera a que termine`); return; }
  // Mismas restricciones que el botón «Iniciar» del panel
  if (!canWrite(vm) || (vm.disksBlocked||[]).length || (vm.disksMissing||[]).length){
    toast(`«${vm.name}» está ${st} y tu usuario no puede iniciarla: mira el panel de la derecha`, true); return;
  }
  const q = vm.state==="saved"
    ? `«${vm.name}» tiene el estado guardado (está «congelada» en disco).\n\n¿Quieres restaurarla y seguir donde se quedó?`
    : `«${vm.name}» está ${st}.\n\n¿Quieres iniciarla?`;
  if (confirm(q)) doPower(vm.uuid, "start");
}
async function focusVM(uuid){
  const vm = data.vms.find(v=>v.uuid===uuid);
  toast("Mostrando la ventana de «"+(vm?vm.name:"la máquina")+"»…");
  try{
    const j = await api("/api/focus", {uuid});
    if (!j.ok) toast(j.error, true);
    else if (j.how==="opened") toast("Se ha abierto una ventana para la máquina (estaba sin ventana)");
    else if (j.how==="opening") toast("Abriendo una ventana para la máquina…");
  }catch(e){ toast("Sin conexión con MapaVBox", true); }
}
cv.addEventListener("wheel", ev=>{
  ev.preventDefault(); const r=cv.getBoundingClientRect(), mx=ev.clientX-r.left, my=ev.clientY-r.top;
  const k2=Math.min(2.5,Math.max(0.2, view.k*Math.exp(-ev.deltaY*0.0015)));
  view.x = mx-(mx-view.x)*k2/view.k; view.y = my-(my-view.y)*k2/view.k; view.k=k2; applyView();
},{passive:false});
window.addEventListener("resize", ()=>applyView());
document.addEventListener("keydown", e=>{ if (e.key==="Escape" && drag && (drag.kind==="connect"||drag.kind==="rewire")){ drag=null; wireEnd(); return; }
  if (e.key==="Escape" && !e.target.closest("input,select,textarea")){ sel=null; editing=null; hwDraft=null; infoEdit=null; fwdDraft=null; renderGraph(); renderInspector(); } });

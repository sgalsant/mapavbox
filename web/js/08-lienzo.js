// MapaVBox · Ratón sobre el mapa: mover, seleccionar, doble clic y conectar arrastrando.
"use strict";

/* ---------- Interacción con el lienzo ---------- */
const cv=$("#cv"); let drag=null;
function toWorld(ev){ const r=cv.getBoundingClientRect(); return {x:(ev.clientX-r.left-view.x)/view.k, y:(ev.clientY-r.top-view.y)/view.k}; }
cv.addEventListener("pointerdown", ev=>{
  if (ev.button!==0) return;
  ev.preventDefault();
  const nEl=ev.target.closest("[data-node]"), eEl=ev.target.closest("[data-edge]");
  const pEl=ev.target.closest("[data-port]"), lEl=ev.target.closest("[data-elabel]"), sEl=ev.target.closest("[data-stub]");
  const shEl=ev.target.closest("[data-sshbtn]"), wbEl=ev.target.closest("[data-webbtn]"), ptEl=ev.target.closest("[data-portbtn]");
  if (ptEl){ drag={kind:"ports", ref:ptEl.dataset.portbtn, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  if (shEl){ drag={kind:"ssh", ref:shEl.dataset.sshbtn, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  if (wbEl){ drag={kind:"web", ref:wbEl.dataset.webbtn, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  cv.setPointerCapture(ev.pointerId);
  if (sEl){ const e=stubEdge(sEl.dataset.stub); if (e){ drag={kind:"rewire", stub:true, edge:e.id, e, sx:ev.clientX, sy:ev.clientY, moved:false}; return; } }
  if (pEl){ drag={kind:"connect", id:pEl.dataset.port, sx:ev.clientX, sy:ev.clientY, moved:false}; return; }
  if (lEl){ const e=edges.find(x=>x.id===lEl.dataset.elabel); if (e){ drag={kind:"rewire", edge:e.id, e, sx:ev.clientX, sy:ev.clientY, moved:false, vx:view.x, vy:view.y}; return; } }
  if (nEl){ const id=nEl.dataset.node, w=toWorld(ev); drag={kind:"node", id, dx:w.x-pos[id].x, dy:w.y-pos[id].y, sx:ev.clientX, sy:ev.clientY, moved:false}; }
  else drag={kind:"pan", edge:eEl?eEl.dataset.edge:null, sx:ev.clientX, sy:ev.clientY, vx:view.x, vy:view.y, moved:false};
});
cv.addEventListener("pointermove", ev=>{
  if (!drag) return;
  if (Math.hypot(ev.clientX-drag.sx, ev.clientY-drag.sy)>4) drag.moved=true;
  if (!drag.moved || drag.kind==="ssh" || drag.kind==="web" || drag.kind==="ports") return;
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
  if (d.kind==="ports"){ if (!d.moved) openPortsMenu(d.ref, ev.clientX, ev.clientY); return; }
  if (d.kind==="web"){ if (!d.moved){ const [u,i]=d.ref.split("|"); openWebFromMap(u, +i, ev.clientX, ev.clientY); } return; }
  if (d.kind==="connect" || d.kind==="rewire"){
    wireEnd();
    if (d.moved){ wireDrop(d, ev); return; }
    if (d.kind==="rewire" && d.stub){
      const vm=d.e.vm;
      // máquina ya seleccionada y tarjeta resaltada: el clic abre el diálogo para conectarla
      if (sel===d.e.a && canWrite(vm) && (isOff(vm.state)||isLive(vm.state))){
        // queda seleccionada: al cerrar el diálogo, Supr la elimina
        selEdge=d.e.id; editing={uuid:vm.uuid, slot:d.e.nic.slot, isNew:false}; hwDraft=null; infoEdit=null; fwdDraft=null;
        renderGraph(); renderInspector();
        const p=pos[d.e.a], n=nodeById.get(d.e.a);
        openNicDialog({vms:[vm], at:{x:p.x, y:p.y+n.h/2+150}, fixed:[d.e.nic.slot], typeFirst:true});
        return;
      }
      // si no, el clic selecciona la máquina (y sus tarjetas libres se resaltan) y edita ese adaptador
      sel=d.e.a; selEdge=d.e.id; hwDraft=null; infoEdit=null; fwdDraft=null;
      editing = (isOff(vm.state)||isLive(vm.state)) && canWrite(vm) ? {uuid:vm.uuid, slot:d.e.nic.slot, isNew:false} : null;
      renderGraph(); renderInspector(); return;
    }
    if (d.kind==="rewire"){ d.kind="pan"; } else { const n=nodeById.get(d.id); if (n && !(isOff(n.vm.state)&&canWrite(n.vm))) toast(n.vm.state&&!isOff(n.vm.state)?"Apaga la máquina para añadir tarjetas":"Solo lectura para tu usuario", true); else toast("Arrastra desde el «+» hasta una red"); return; }
  }
  if (d.kind==="node" && d.moved){ savePos(); return; }
  if (d.moved) return;
  hwDraft=null; infoEdit=null; fwdDraft=null; dhcpDraft=null; selEdge = d.edge || null;
  if (d.kind==="node"){
    const now = Date.now();
    if (lastClick.id===d.id && now-lastClick.t < 450){ lastClick={id:null,t:0}; nodeDoubleClick(d.id); return; }
    lastClick = {id:d.id, t:now};
    if (sel===d.id) return;
    sel = d.id; editing=null;
  }
  else if (d.edge){
    // doble clic sobre el enlace (línea o etiqueta): su configuración en una ventana
    const now = Date.now(), k = "edge:"+d.edge;
    if (lastClick.id===k && now-lastClick.t < 450){
      lastClick = {id:null, t:0};
      const e = edges.find(x=>x.id===d.edge);
      if (e && e.nic){ sel = e.a; editing = null; renderGraph(); renderInspector(); openNicEditDialog(e.vm.uuid, e.nic.slot); }
      return;
    }
    lastClick = {id:k, t:now};
    const e=edges.find(x=>x.id===d.edge); if (e){ sel=e.a; editing = (isOff(e.vm.state)||isLive(e.vm.state)) && canWrite(e.vm) ? {uuid:e.vm.uuid, slot:e.nic.slot, isNew:false} : null; } }
  else { sel=null; editing=null; }
  renderGraph(); renderInspector();
});

/* ---------- Conectar arrastrando ---------- */
function targetAt(ev){
  const el = document.elementFromPoint(ev.clientX, ev.clientY);
  const nEl = el && el.closest && el.closest("#vp [data-node]");
  return nEl ? nodeById.get(nEl.dataset.node) : null;
}
// «Nueva red»: al arrastrar una conexión sobre una zona vacía aparece el icono «+ Nueva red»
// bajo el puntero; si se suelta ahí, se elige el tipo de red. Sobre una red o una máquina desaparece.
function overNewNet(ev){
  const r = $("#cv").getBoundingClientRect();
  if (ev.clientX<r.left || ev.clientX>r.right || ev.clientY<r.top || ev.clientY>r.bottom) return false;
  return !targetAt(ev) && !ev.target.closest("[data-node],[data-edge],[data-elabel]");
}
function newNetSVG(at, ok){
  const k = 1/view.k, col = ok ? "#16A34A" : "#DC2626";
  return `<g transform="translate(${at.x},${at.y}) scale(${k})" pointer-events="none">`+
    `<circle r="40" fill="${ok?"#F0FDF4":"#FEF2F2"}" fill-opacity=".96" stroke="${col}" stroke-width="2.5" stroke-dasharray="7 5"/>`+
    `<path d="M-10 -10h20M0 -20v20" stroke="${col}" stroke-width="3.5" stroke-linecap="round"/>`+
    `<text y="14" text-anchor="middle" font-family="${FONT}" font-size="11.5" font-weight="700" fill="${col}">Nueva red</text>`+
    `<text y="27" text-anchor="middle" font-family="${FONT}" font-size="9.5" fill="${col}">suelta aquí</text></g>`;
}
// ¿Qué haría soltar aquí? Devuelve {ok, text, changes[]} o null si no hay objetivo
function wirePlan(d, t, onNew){
  const NEW = {nicType:"82540EM", cable:true, newMac:false};
  const freeSlot = vm => (vm.nics||[]).find(x=>x.type==="none")?.slot;
  const canAdd = vm => !isOff(vm.state) ? "apágala primero" : !canWrite(vm) ? "es de solo lectura para tu usuario" : !freeSlot(vm) ? "no le quedan huecos libres" : "";
  const netOf = n => n.type==="nat" ? {type:"nat", network:""} : {type:n.type, network:n.name};
  const netLabel = n => n.type==="nat" ? "NAT (propia)" : `${T[n.type].label} «${n.name}»`;
  if (onNew){ // soltar en «Nueva red»: diálogo para elegir tipo y red
    const vm = d.kind==="connect" ? nodeById.get(d.id).vm : d.e.vm;
    const why = d.kind==="connect" ? canAdd(vm) : !canWrite(vm) ? "es de solo lectura para tu usuario" : !(isOff(vm.state)||isLive(vm.state)) ? `está en estado «${stLabel(vm.state)}»` : "";
    const what = d.kind==="connect" ? `una tarjeta nueva de «${vm.name}»` : `el adaptador ${d.e.nic.slot} de «${vm.name}»`;
    return {ok:!why, newnet:true, vm, text: why ? `«${vm.name}»: ${why}` : `Suelta para conectar ${what} a una red nueva o a otra que elijas`};
  }
  if (d.kind==="connect"){
    const vm = nodeById.get(d.id).vm, why = canAdd(vm);
    if (!t) return null; // fuera del lienzo
    if (t.id===d.id) return null;
    if (why) return {ok:false, text:`No se puede añadir una tarjeta a «${vm.name}»: ${why}`};
    if (t.kind==="net"){ const nn=netOf(t);
      return {ok:true, text:`Añadir adaptador ${freeSlot(vm)} a «${vm.name}» → ${netLabel(t)}`, changes:[{uuid:vm.uuid, slot:freeSlot(vm), ...nn, ...NEW, vm}]}; }
    const vm2 = t.vm, why2 = canAdd(vm2);
    if (why2) return {ok:false, text:`No se puede añadir una tarjeta a «${vm2.name}»: ${why2}`};
    return {ok:true, pair:true, text:`Unir «${vm.name}» y «${vm2.name}» con una red (la eliges al soltar)`, vms:[vm, vm2]};
  }
  // rewire: mover un adaptador existente a otra red (o conectar uno que está libre)
  const e = d.e, vm = e.vm;
  if (d.stub){
    const why = !canWrite(vm) ? "es de solo lectura para tu usuario" : !(isOff(vm.state)||isLive(vm.state)) ? `está en estado «${stLabel(vm.state)}»` : "";
    if (!t) return null; // fuera del lienzo
    if (t.id===e.a) return null;
    if (why) return {ok:false, text:`«${vm.name}» ${why}`};
    if (t.kind==="vm"){
      const vm2 = t.vm, why2 = canAdd(vm2);
      if (why2) return {ok:false, text:`No se puede añadir una tarjeta a «${vm2.name}»: ${why2}`};
      return {ok:true, pair:true, text:`Unir «${vm.name}» (adap. ${e.nic.slot}) y «${vm2.name}» con una red (la eliges al soltar)`, vms:[vm, vm2], fixed:[e.nic.slot]};
    }
    const nn = netOf(t);
    return {ok:true, text:`Conectar el adaptador ${e.nic.slot} de «${vm.name}» → ${netLabel(t)}`, changes:[{uuid:vm.uuid, slot:e.nic.slot, ...nn, nicType:"", cable:e.nic.cable, newMac:false, vm}]};
  }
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
  else if (d.stub){ const p=pos[d.e.a], n=nodeById.get(d.e.a); from={x:p.x, y:p.y+n.h/2}; }
  else { const p=pos[d.e.a]; from={x:p.x, y:p.y}; }
  const onNew = overNewNet(ev), plan = wirePlan(d, onNew ? null : t, onNew);
  const col = !plan ? "#64748B" : plan.ok ? "#16A34A" : "#DC2626";
  let h = `<line x1="${from.x}" y1="${from.y}" x2="${w.x}" y2="${w.y}" stroke="${col}" stroke-width="3" stroke-dasharray="8 6" stroke-linecap="round"/>`;
  h += onNew && plan ? newNetSVG(w, plan.ok) : `<circle cx="${w.x}" cy="${w.y}" r="6" fill="${col}"/>`;
  if (t && plan && !onNew) { const p=pos[t.id]; h += `<rect x="${p.x-t.w/2-6}" y="${p.y-t.h/2-6}" width="${t.w+12}" height="${t.h+12}" rx="14" fill="none" stroke="${col}" stroke-width="3"/>`; }
  $("#tmp").innerHTML = h;
  const hint = $("#dragHint");
  hint.style.display = "";
  hint.style.background = plan && !plan.ok ? "#B91C1CEE" : "#0F172AEE";
  hint.textContent = plan ? plan.text + " · Esc cancela" : d.stub ? "Suelta sobre una red, o en un hueco para crear una red nueva · Esc cancela" : d.kind==="connect" ? "Suelta sobre una red · sobre otra máquina para unirlas · en un hueco para crear una red nueva · Esc cancela" : "Suelta sobre otra red, o en un hueco para crear una red nueva · Esc cancela";
}
function wireEnd(){ $("#tmp").innerHTML=""; $("#dragHint").style.display="none"; }
async function wireDrop(d, ev){
  const onNew = overNewNet(ev), t = onNew ? null : targetAt(ev), plan = wirePlan(d, t, onNew);
  if (!plan) return;
  if (!plan.ok){ toast(plan.text, true); return; }
  if (plan.newnet){ // soltado en un hueco: la red nueva aparece donde se soltó
    openNicDialog({vms:[plan.vm], at:toWorld(ev), fixed: d.kind==="connect" ? null : [d.e.nic.slot], typeFirst:true});
    return;
  }
  if (plan.pair){
    const vms = plan.vms;
    const at = {x:(pos["vm:"+vms[0].uuid].x+pos["vm:"+vms[1].uuid].x)/2, y:(pos["vm:"+vms[0].uuid].y+pos["vm:"+vms[1].uuid].y)/2+90};
    openNicDialog({vms, at, fixed: plan.fixed || null});
    return;
  }
  confirmChanges(plan.text, plan.changes);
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
    await withUndoGroup(title, async ()=>{ for (const c of changes){ if (!await applyNic({...strip(c), dryRun:false})) break; } });
    offerUndo("Cambios aplicados · copia de seguridad guardada");
    close(); await loadDetails();
  });
  m.addEventListener("keydown", e=>{ if (e.key==="Enter") $("#wmYes").click(); });
}

// Doble clic propio: el redibujado entre clics impide el evento dblclick nativo
let lastClick = {id:null, t:0};
async function nodeDoubleClick(id){
  const n=nodeById.get(id); if (!n || n.kind!=="vm") return;
  const vm=n.vm, st=stLabel(vm.state).toLowerCase();
  if (isLive(vm.state)){ focusVM(vm.uuid); return; }
  if (!isOff(vm.state) && vm.state!=="saved"){ toast(`«${vm.name}» está ${st}: espera a que termine`); return; }
  // Mismas restricciones que el botón «Iniciar» del panel
  if (!canWrite(vm) || (vm.disksBlocked||[]).length || (vm.disksMissing||[]).length){
    toast(`«${vm.name}» está ${st} y tu usuario no puede iniciarla: mira el panel de la derecha`, true); return;
  }
  const saved = vm.state==="saved";
  if (await askConfirm(saved ? "Tiene el estado guardado (está «congelada» en disco): seguirá donde se quedó." : `Está ${st}.`,
      {title: saved ? `¿Restaurar «${vm.name}»?` : `¿Iniciar «${vm.name}»?`, ok: saved ? "Restaurar" : "Iniciar"})) doPower(vm.uuid, "start");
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
cv.addEventListener("contextmenu", ev=>{
  ev.preventDefault();
  const g = ev.target.closest("[data-node]"); if (!g) { closeCtxMenu(); return; }
  const n = nodeById.get(g.dataset.node); if (!n || n.kind!=="vm") { closeCtxMenu(); return; }
  openVMMenu(n.vm, ev.clientX, ev.clientY);
});
cv.addEventListener("wheel", ev=>{ closeCtxMenu();
  ev.preventDefault(); const r=cv.getBoundingClientRect(), mx=ev.clientX-r.left, my=ev.clientY-r.top;
  const k2=Math.min(2.5,Math.max(0.2, view.k*Math.exp(-ev.deltaY*0.0015)));
  view.x = mx-(mx-view.x)*k2/view.k; view.y = my-(my-view.y)*k2/view.k; view.k=k2; applyView();
},{passive:false});
window.addEventListener("resize", ()=>applyView());
document.addEventListener("keydown", e=>{ if (e.key==="Escape" && drag && (drag.kind==="connect"||drag.kind==="rewire")){ drag=null; wireEnd(); return; }
  if (e.key==="Escape" && !e.target.closest("input,select,textarea")){ sel=null; selEdge=null; editing=null; hwDraft=null; infoEdit=null; fwdDraft=null; dhcpDraft=null; renderGraph(); renderInspector(); } });

/* ---------- Quitar una conexión (enlace seleccionado + Supr) ---------- */
// Pseudo-enlace de una tarjeta «No conectada» (no está en «edges» porque no va a ninguna red).
function stubEdge(id){
  const i = id.lastIndexOf(":"), vm = data.vms.find(v=>v.uuid===id.slice(0,i)), slot = +id.slice(i+1);
  const nic = vm && (vm.nics||[]).find(x=>x.slot===slot && x.type==="null");
  return nic ? {id, a:"vm:"+vm.uuid, b:null, vm, nic} : null;
}
async function deleteEdge(eid){
  const e = edges.find(x=>x.id===eid) || stubEdge(eid);
  if (!e || sel!==e.a){ selEdge=null; renderGraph(); return; }   // la selección ya no es esa conexión
  const vm = e.vm, n = e.nic, off = isOff(vm.state), live = isLive(vm.state);
  const free = n.type==="null";
  const where = (T[n.type]||{label:n.type}).label + (n.type==="nat"||free ? "" : " «"+(n.network||"?")+"»");
  if (!canWrite(vm)){ toast(`«${vm.name}» es de solo lectura para tu usuario`, true); return; }
  if (!off && !live){ toast("La máquina está cambiando de estado: espera un momento", true); return; }
  const pick = await askChoice(free ? `Adaptador ${n.slot} de «${vm.name}», ahora sin conectar.` : `Adaptador ${n.slot} de «${vm.name}», conectado a ${where}.`, {
    title: free ? "¿Eliminar esta tarjeta?" : "¿Quitar esta conexión?",
    choices:[
      {id:"none", cls:"dan", label:"Eliminar la tarjeta de red", disabled:!off,
       hint: off ? `La máquina se queda sin el adaptador ${n.slot}.` : "Apaga la máquina para poder eliminar la tarjeta."},
      ...(free ? [] : [{id:"null", def:true, label:"Quitar solo la conexión",
       hint:`La tarjeta se queda instalada pero «No conectada» (sin red), con la misma MAC y modelo.${live?" Se aplica en caliente.":""}`}])]});
  if (!pick) return;
  const ok = await applyNic({uuid:vm.uuid, slot:n.slot, type:pick, network:"", nicType:"", cable:pick==="none"?false:n.cable, newMac:false});
  if (ok){ selEdge=null; editing=null; sel="vm:"+vm.uuid; await loadVMs(); await loadDetails(); }
}

// MapaVBox · Lista de máquinas, panel de revisión/comandos y aplicación de cambios.
"use strict";

/* ---------- Barra lateral ---------- */
function renderSidebar(){
  const q = $("#q").value.trim().toLowerCase();
  const detailState = new Map(data.vms.map(v=>[v.uuid,v.state]));
  const auto = isAuto();
  $(".sidelinks").style.display = auto ? "none" : "";
  const vmRow = v=>{
    const st = detailState.get(v.uuid) || (v.state==="running"?"running":"poweroff");
    if (v.inaccessible) return `<div class="vmi inacc" title="VirtualBox no puede leer su configuración"><span style="width:15px;display:flex;color:var(--err)">${I("alert")}</span><span class="nm">${esc(v.name)}</span><button class="btn sm" data-bak="${v.uuid}">Recuperar</button></div>`;
    return `<label class="vmi" title="${esc(v.name)} · ${esc(stLabel(st))}${(()=>{const d=data.vms.find(x=>x.uuid===v.uuid); return d&&d.description? "\n\n"+esc(d.description):"";})()}"><input type="checkbox" data-vm="${v.uuid}" ${selected.has(v.uuid)?"checked":""} ${auto?"disabled":""}>`+
      `<span class="dot ${st==="running"?"running":""}" style="${st!=="running"&&st!=="poweroff"?"background:"+stColor(st):""}"></span><span class="nm">${esc(v.name)}</span></label>`;
  };
  const shown = vmList.filter(v=>!q||v.name.toLowerCase().includes(q)||(v.groups||[]).some(g=>g.toLowerCase().includes(q)));
  $("#vmlist").innerHTML = (auto ? `<div class="note blue" style="margin:4px 6px 8px">Este mapa muestra <b>solas</b> las máquinas encendidas: aparecen al arrancarlas. Al apagar una, sigue 30 s (con borde discontinuo) para que puedas seleccionarla y cambiarla; mientras la tengas seleccionada no se quita.</div>` : "") +
    (vmList.some(v=>(v.groups||[]).length) ? groupedList(shown, vmRow, auto, !!q) : shown.map(vmRow).join("")) ||
    `<div style="padding:10px;color:var(--mute)">${vmList.length?"Sin resultados":"No hay máquinas"}</div>`;
  $("#sidefoot").innerHTML = (!vboxOK ? "Sin conexión con VirtualBox" : auto ? `${runningIds().length} encendidas de ${vmList.length} máquinas` : `${selected.size} de ${vmList.length} máquinas en el mapa`) +
    `<span class="livepill ${live?"on":""}" title="${live?"Los cambios de VirtualBox (encender, apagar, configurar…) se reflejan al instante":"Actualización periódica cada pocos segundos"}"><i></i>${live?"En vivo":"Periódico"}</span>`;
}
/* ---------- Grupos de VirtualBox en la lista ----------
   Como en VirtualBox: una cabecera por grupo («/Clase/SMR» se ve «Clase › SMR», con sangría),
   que se pliega y tiene una casilla para poner o quitar del mapa todas sus máquinas.
   Una máquina en varios grupos aparece en cada uno. */
let groupsClosed = new Set(ls.get("mv.groupsClosed", []));
const groupLabel = g => g.split("/").filter(Boolean).join(" › ");
function groupedList(vms, row, auto, searching){
  const by = new Map(), loose = [];
  for (const v of vms){ const gs = v.groups||[]; if (!gs.length) loose.push(v); for (const g of gs){ if (!by.has(g)) by.set(g, []); by.get(g).push(v); } }
  // también los grupos «padre» sin máquinas propias, para que se vea el árbol
  for (const g of [...by.keys()]){ const p = g.split("/").filter(Boolean); for (let i=1;i<p.length;i++){ const k="/"+p.slice(0,i).join("/"); if (!by.has(k)) by.set(k, []); } }
  const inside = g => vms.filter(v=>(v.groups||[]).some(x=>x===g || x.startsWith(g+"/")));
  const hidden = g => [...groupsClosed].some(c=>g!==c && g.startsWith(c+"/"));
  let h = "";
  for (const g of [...by.keys()].sort((a,b)=>a.localeCompare(b,"es"))){
    if (hidden(g) && !searching) continue;
    const all = inside(g), depth = g.split("/").filter(Boolean).length-1, closed = groupsClosed.has(g) && !searching;
    const nOn = all.filter(v=>selected.has(v.uuid)).length;
    h += `<div class="vgrp" style="--d:${depth}" data-group="${esc(g)}">
      <button class="vgtog" data-gtoggle="${esc(g)}" title="${closed?"Desplegar":"Plegar"} el grupo" aria-expanded="${!closed}">${I("down")}</button>
      <input type="checkbox" data-gsel="${esc(g)}" ${all.length&&nOn===all.length?"checked":""} ${auto||!all.length?"disabled":""} title="Poner o quitar del mapa todas las máquinas del grupo">
      <span class="vgnm" title="Grupo de VirtualBox ${esc(g)}">${esc(g.split("/").filter(Boolean).pop())}</span>
      <button class="vgjoin" data-gjoin="${esc(g)}" title="Colocar juntas en el mapa las máquinas de este grupo" ${nOn?"":"disabled"}>${I("layout")}</button><span class="vgn">${all.length}</span></div>`;
    if (!closed) h += `<div class="vgbody" style="--d:${depth}">${by.get(g).map(row).join("")}</div>`;
  }
  if (loose.length) h += `<div class="vgrp" style="--d:0"><span class="vgtog"></span><span></span><span class="vgnm">Sin grupo</span><span></span><span class="vgn">${loose.length}</span></div><div class="vgbody" style="--d:0">${loose.map(row).join("")}</div>`;
  // casillas a medias (algunas máquinas del grupo sí y otras no)
  setTimeout(()=>{ for (const c of document.querySelectorAll("[data-gsel]")){ const a=inside(c.dataset.gsel), n=a.filter(v=>selected.has(v.uuid)).length; c.indeterminate = n>0 && n<a.length; } });
  return h;
}
$("#vmlist").addEventListener("click", e=>{
  const t = e.target.closest("[data-gtoggle]");
  if (t){ const g=t.dataset.gtoggle; groupsClosed.has(g) ? groupsClosed.delete(g) : groupsClosed.add(g); ls.set("mv.groupsClosed", [...groupsClosed]); renderSidebar(); return; }
  const j = e.target.closest("[data-gjoin]"); if (j){ e.preventDefault(); joinGroup(j.dataset.gjoin); }
});
$("#vmlist").addEventListener("change", e=>{
  const g = e.target.dataset.gsel; if (g==null) return;
  const all = vmList.filter(v=>(v.groups||[]).some(x=>x===g || x.startsWith(g+"/")));
  all.forEach(v=> e.target.checked ? selected.add(v.uuid) : selected.delete(v.uuid));
  persistMap(); editing=null; loadDetails();
});
$("#vmlist").addEventListener("click", e=>{
  const b=e.target.closest("[data-bak]"); if (!b) return;
  sel="bak:"+b.dataset.bak; editing=null; hwDraft=null; infoEdit=null; renderGraph(); renderInspector();
});
$("#vmlist").addEventListener("change", e=>{
  const id=e.target.dataset.vm; if (!id) return;
  e.target.checked ? selected.add(id) : selected.delete(id);
  persistMap(); editing=null; loadDetails();
});
$("#q").addEventListener("input", renderSidebar);
$("#selAll").onclick = ()=>{ if (isAuto()) return; vmList.forEach(v=>selected.add(v.uuid)); persistMap(); loadDetails(); };
$("#selNone").onclick = ()=>{ selected.clear(); persistMap(); sel=null; editing=null; loadDetails(); };
$("#selRun").onclick = ()=>{ selected = new Set(vmList.filter(v=>v.state==="running").map(v=>v.uuid)); persistMap(); loadDetails(); };

/* ---------- Panel inferior ---------- */
function renderDock(){
  const ne = warnings.filter(w=>w.level==="error").length, nw = warnings.filter(w=>w.level==="warn").length;
  const c=$("#cntR"); c.textContent = warnings.length; c.className = "cnt" + (ne?" err": nw?" warn":"");
  $("#cntL").textContent = logs.length;
  // 22-practica.js se carga después: hasta entonces no hay pestaña «Práctica» que pintar
  if (typeof renderTaskTab==="function" && dockTab!=="task") renderTaskTab(document.createElement("div")); // mantiene al día su contador
  document.querySelectorAll(".tab").forEach(t=>t.classList.toggle("on", t.dataset.tab===dockTab));
  $("#copyAll").style.display = dockTab==="log" && logs.length ? "" : "none";
  const b=$("#dockbody");
  if (dockTab==="review"){
    b.innerHTML = warnings.length ? warnings.map((w,i)=>`<div class="rv" data-w="${i}"><span class="lvl ${w.level}">${w.level==="info"?"i":"!"}</span><div class="tx">${esc(w.text)}`+
      (w.fixes.length? `<div class="fix">${w.fixes.map((f,j)=>`<button class="btn sm" data-fix="${i}:${j}" ${f.off?"":"disabled title='Apaga la máquina primero o revisa los permisos'"}>${esc(f.label)}</button>`).join("")}</div>`:"")+
      `</div></div>`).join("") : `<div style="padding:10px 4px;color:var(--mute)">${selected.size? I("check")+" No veo problemas en la red de las máquinas seleccionadas.":"Selecciona máquinas para revisarlas."}</div>`;
  } else if (dockTab==="task"){
    if (typeof renderTaskTab==="function") renderTaskTab(b);
  } else {
    b.innerHTML = logs.length ? logs.slice().reverse().map(l=>`<div class="lg"><div class="meta"><span>${l.time}</span><span style="color:${l.ok?"var(--ok)":l.dry?"var(--mute)":"var(--err)"}">${l.ok?I("check")+" correcto":l.dry?"vista previa":I("x")+" error"}</span></div><div class="cmd">${esc(l.cmd)}</div>${!l.ok&&l.out?`<div class="out">${esc(l.out)}</div>`:""}</div>`).join("")
      : `<div style="padding:10px 4px;color:var(--mute)">Aquí aparecerán los comandos que MapaVBox ejecute. Sirven para aprender a hacer lo mismo desde la terminal.</div>`;
  }
}
document.querySelectorAll(".tab").forEach(t=>t.onclick=()=>{ dockTab=t.dataset.tab; $("#dock").classList.remove("min"); renderDock(); });
// Altura del panel inferior: se arrastra el borde superior y se recuerda.
(function(){
  const dock=$("#dock"), grip=$("#dockGrip");
  const setH = h => { const max = Math.max(120, $(".center").clientHeight*0.65); h = Math.round(Math.min(max, Math.max(90, h))); dock.style.height = h+"px"; return h; };
  try{ const h=+localStorage.getItem("mv.dockH"); if (h) setH(h); }catch(e){}
  grip.addEventListener("pointerdown", ev=>{
    if (dock.classList.contains("min")) return;
    ev.preventDefault(); grip.setPointerCapture(ev.pointerId); dock.classList.add("resizing");
    const y0=ev.clientY, h0=dock.getBoundingClientRect().height;
    const mv = e=>setH(h0-(e.clientY-y0));
    const up = e=>{ grip.removeEventListener("pointermove",mv); grip.removeEventListener("pointerup",up); dock.classList.remove("resizing");
      try{ localStorage.setItem("mv.dockH", parseInt(dock.style.height)); }catch(_){} applyView(); };
    grip.addEventListener("pointermove",mv); grip.addEventListener("pointerup",up);
  });
  grip.addEventListener("dblclick", ()=>{ dock.style.height=""; try{ localStorage.removeItem("mv.dockH"); }catch(e){} });
})();
$("#dockMin").onclick = ()=>{ $("#dock").classList.toggle("min"); $("#dockMin").innerHTML = I($("#dock").classList.contains("min")?"up":"down"); };
$("#copyAll").onclick = ()=>{ copy(logs.filter(l=>l.ok).map(l=>l.cmd).join("\n")); };
$("#dockbody").addEventListener("click", async e=>{
  const fb = e.target.closest("[data-fix]");
  if (fb){ e.stopPropagation(); const [i,j]=fb.dataset.fix.split(":").map(Number); const f=warnings[i].fixes[j]; await quickFix(f); return; }
  const r = e.target.closest("[data-w]");
  if (r){ const w=warnings[+r.dataset.w]; if (w.nodes[0]){ sel=w.nodes[0]; editing=null; renderGraph(); renderInspector(); } }
});
function copy(t){ navigator.clipboard?.writeText(t).then(()=>toast("Copiado al portapapeles"), ()=>toast("No se pudo copiar", true)); }

/* ---------- Aplicar cambios ---------- */
/* ---------- Deshacer ----------
   Cada cambio guarda cómo volver atrás (los valores anteriores). Ctrl+Z o el botón
   «Deshacer» los aplican en orden inverso; varios cambios de una vez forman un grupo. */
const undoStack = [];
let undoGroup = null, undoing = false;
function pushUndo(label, step){
  if (undoing) return;
  if (undoGroup){ undoGroup.steps.unshift(step); return; }
  undoStack.push({label, steps:[step]});
  if (undoStack.length > 30) undoStack.shift();
  renderUndo();
}
async function withUndoGroup(label, fn){
  const prev = undoGroup; undoGroup = {label, steps:[]};
  try{ return await fn(); }
  finally{ const g = undoGroup; undoGroup = prev; if (g.steps.length){ undoStack.push(g); renderUndo(); } }
}
function renderUndo(){
  const b = $("#bUndo"), last = undoStack[undoStack.length-1];
  b.disabled = !last; b.title = last ? `Deshacer: ${last.label} (Ctrl+Z)` : "No hay nada que deshacer";
}
function offerUndo(msg){ toast(msg, false, undoStack.length ? {label:"Deshacer", fn:undoLast} : null); }
async function undoLast(){
  const u = undoStack.pop(); renderUndo();
  if (!u){ toast("No hay nada que deshacer"); return; }
  undoing = true; let ok = true;
  try{ for (const step of u.steps){ if (!await step()){ ok = false; break; } } }
  finally{ undoing = false; }
  toast(ok ? "Deshecho: "+u.label : "No se pudo deshacer del todo: "+u.label, !ok);
  await loadVMs(); await loadDetails();
}

// Aplica un cambio de tarjeta y guarda cómo deshacerlo (valores que tenía antes).
async function applyNic(change){
  const vm = data.vms.find(v=>v.uuid===change.uuid);
  const cur = vm && vm.nics.find(n=>n.slot===change.slot);
  const j = await apiSafe("/api/nic", change);
  logCommands(j);
  if (!j.ok){ toast(j.error, true); dockTab="log"; renderDock(); return false; }
  if (!(j.commands||[]).length){ toast("No había nada que cambiar"); return true; }
  if (cur && cur.type==="none" && change.type!=="none" && !change.dryRun){ // tarjeta nueva: resaltarla
    markFresh(vm, change.slot, change.type==="null" ? null : nodeIdFor(change.type, change.network, vm, change.slot));
    if (!undoGroup && sel !== "vm:"+vm.uuid){ sel = "vm:"+vm.uuid; editing=null; hwDraft=null; infoEdit=null; fwdDraft=null; }
  }
  if (cur && !change.dryRun){
    const back = {uuid:change.uuid, slot:change.slot, type:cur.type, network:cur.network||"", nicType:cur.type==="none"?"":(cur.nicType||""),
                  cable:cur.cable, newMac:false, mac: cur.type==="none" ? "" : cur.mac};
    pushUndo(`red de «${vm.name}» (adap. ${change.slot})`, async ()=>{
      const r = await apiSafe("/api/nic", back); logCommands(r);
      if (!r.ok) toast(r.error, true);
      return r.ok;
    });
  }
  if (!undoGroup) offerUndo("Cambios aplicados · copia de seguridad guardada");
  renderDock();
  return true;
}
async function quickFix(f){
  if (f.kind==="bak"){ sel="bak:"+f.uuid; editing=null; renderGraph(); renderInspector(); return; }
  const vm = data.vms.find(v=>v.uuid===f.uuid), n = vm && vm.nics.find(x=>x.slot===f.slot);
  if (!n) return;
  const ch = {uuid:vm.uuid, slot:n.slot, type:n.type, network:n.network, nicType:"", cable:n.cable, newMac:false};
  if (f.kind==="mac") ch.newMac = true;
  if (f.kind==="cable") ch.cable = true;
  if (await applyNic(ch)) await loadDetails();
}

/* ---------- Mostrar u ocultar los paneles izquierdo y derecho ---------- */
// Se recuerda entre sesiones. Atajos: [ (izquierdo) y ] (derecho).
function setPanel(side, show, save=true){
  const L = side==="L", cls = L ? "hideL" : "hideR", b = $(L ? "#togL" : "#togR");
  document.body.classList.toggle(cls, !show);
  b.classList.toggle("off", !show);
  b.title = (show ? "Ocultar" : "Mostrar") + (L ? " el panel de máquinas ([)" : " el panel de detalles (])");
  if (save) ls.set("mv.panel"+side, show);
  panelBadge();
  // el lienzo cambia de ancho: se mantiene centrado lo que se estaba viendo
  const cv = $("#cv"), w0 = cv.clientWidth;
  setTimeout(()=>{ const dw = cv.clientWidth - w0; if (dw){ view.x += dw/2; } applyView(); }, 200);
}
function panelOpen(side){ return !document.body.classList.contains(side==="L" ? "hideL" : "hideR"); }
function togglePanel(side){ setPanel(side, !panelOpen(side)); }
// Con el panel derecho oculto, un punto en su botón avisa de que hay algo seleccionado.
function panelBadge(){
  const b = $("#togR"); if (!b) return;
  let d = b.querySelector(".badge");
  const need = !panelOpen("R") && (sel || selEdge);
  if (need && !d){ d = document.createElement("span"); d.className = "badge"; d.textContent = "1"; b.appendChild(d); }
  else if (!need && d) d.remove();
}
$("#togL").onclick = ()=>togglePanel("L");
$("#togR").onclick = ()=>togglePanel("R");
setPanel("L", ls.get("mv.panelL", true), false);
setPanel("R", ls.get("mv.panelR", true), false);

/* ---------- Ancho de los paneles (arrastrando su borde) ---------- */
// El ancho se guarda en este navegador; doble clic en el borde vuelve al normal.
// Con el teclado: flechas izquierda/derecha sobre el borde (Mayús = pasos grandes).
const PANEL_W = {L:{min:180, max:520, key:"mv.panelLW", prop:"--lw"}, R:{min:280, max:640, key:"mv.panelRW", prop:"--rw"}};
function setPanelWidth(side, w, save=true){
  const p = PANEL_W[side], main = document.querySelector("main");
  const max = Math.min(p.max, Math.max(p.min, innerWidth - 420)); // que quede sitio para el mapa
  if (w==null){ main.style.removeProperty(p.prop); if (save) ls.set(p.key, null); return; }
  w = Math.round(Math.max(p.min, Math.min(max, w)));
  main.style.setProperty(p.prop, w+"px");
  if (save) ls.set(p.key, w);
  return w;
}
function panelWidth(side){ return (side==="L" ? $("aside.left") : $("aside.right")).getBoundingClientRect().width; }
for (const side of ["L","R"]){
  const el = $("#split"+side); if (!el) continue;
  const saved = ls.get(PANEL_W[side].key, null); if (saved) setPanelWidth(side, saved, false);
  el.addEventListener("pointerdown", e=>{
    if (e.button!==0) return;
    e.preventDefault(); el.setPointerCapture(e.pointerId);
    const x0 = e.clientX, w0 = panelWidth(side);
    document.body.classList.add("resizing"); el.classList.add("on");
    const move = ev=>{ const dx = ev.clientX - x0; setPanelWidth(side, side==="L" ? w0+dx : w0-dx, false); applyView(); };
    const up = ()=>{
      el.removeEventListener("pointermove", move); el.removeEventListener("pointerup", up); el.removeEventListener("pointercancel", up);
      document.body.classList.remove("resizing"); el.classList.remove("on");
      setPanelWidth(side, panelWidth(side)); applyView();
    };
    el.addEventListener("pointermove", move); el.addEventListener("pointerup", up); el.addEventListener("pointercancel", up);
  });
  el.addEventListener("dblclick", ()=>{ setPanelWidth(side, null); setTimeout(applyView, 50); toast("Ancho normal del panel"); });
  el.addEventListener("keydown", e=>{
    if (e.key!=="ArrowLeft" && e.key!=="ArrowRight") return;
    e.preventDefault();
    const step = (e.shiftKey ? 60 : 16) * (e.key==="ArrowRight" ? 1 : -1) * (side==="L" ? 1 : -1);
    setPanelWidth(side, panelWidth(side) + step); applyView();
  });
}
addEventListener("resize", debounce(()=>{ for (const s of ["L","R"]){ const v = ls.get(PANEL_W[s].key, null); if (v) setPanelWidth(s, v, false); } }, 200));

// Coloca juntas (en rejilla, alrededor de donde estaban) las máquinas de un grupo que están
// en el mapa, para que su marco no abarque otras máquinas.
function joinGroup(g){
  const ns = nodes.filter(n=>n.kind==="vm" && (vmList.find(v=>v.uuid===n.vm.uuid)?.groups||[]).some(x=>x===g || x.startsWith(g+"/")));
  if (!ns.length){ toast("Ninguna máquina de ese grupo está en el mapa", true); return; }
  const cx = ns.reduce((a,n)=>a+pos[n.id].x,0)/ns.length, cy = ns.reduce((a,n)=>a+pos[n.id].y,0)/ns.length;
  const cols = Math.ceil(Math.sqrt(ns.length)), rows = Math.ceil(ns.length/cols);
  const w = Math.max(...ns.map(n=>n.w)) + 40, h = Math.max(...ns.map(n=>n.h)) + 50;
  ns.sort((a,b)=>a.vm.name.localeCompare(b.vm.name,"es")).forEach((n,i)=>{
    pos[n.id] = {x: cx + (i%cols - (cols-1)/2)*w, y: cy + (Math.floor(i/cols) - (rows-1)/2)*h};
  });
  // las máquinas de fuera que hayan quedado dentro del marco se apartan a la derecha
  const pad = 40, mem = new Set(ns.map(n=>n.id));
  const x0 = Math.min(...ns.map(n=>pos[n.id].x-n.w/2))-pad, x1 = Math.max(...ns.map(n=>pos[n.id].x+n.w/2))+pad;
  const y0 = Math.min(...ns.map(n=>pos[n.id].y-n.h/2))-pad, y1 = Math.max(...ns.map(n=>pos[n.id].y+n.h/2))+pad;
  let off = 0;
  for (const n of nodes){
    if (mem.has(n.id)) continue;
    const p = pos[n.id]; if (!p) continue;
    if (p.x+n.w/2 > x0 && p.x-n.w/2 < x1 && p.y+n.h/2 > y0 && p.y-n.h/2 < y1){ pos[n.id] = {x: x1 + n.w/2 + 30, y: y0 + n.h/2 + off}; off += n.h + 30; }
  }
  savePos(); renderGraph();
  toast(`Máquinas de «${g.split("/").filter(Boolean).join(" › ")}» colocadas juntas`);
}

// MapaVBox · Lista de máquinas, panel de revisión/comandos y aplicación de cambios.
"use strict";

/* ---------- Barra lateral ---------- */
function renderSidebar(){
  const q = $("#q").value.trim().toLowerCase();
  const detailState = new Map(data.vms.map(v=>[v.uuid,v.state]));
  const auto = isAuto();
  $(".sidelinks").style.display = auto ? "none" : "";
  $("#vmlist").innerHTML = (auto ? `<div class="note blue" style="margin:4px 6px 8px">Este mapa muestra <b>solas</b> las máquinas encendidas: aparecen al arrancarlas y desaparecen al apagarlas.</div>` : "") + vmList.filter(v=>!q||v.name.toLowerCase().includes(q)).map(v=>{
    const st = detailState.get(v.uuid) || (v.state==="running"?"running":"poweroff");
    if (v.inaccessible) return `<div class="vmi inacc" title="VirtualBox no puede leer su configuración"><span style="width:15px;display:flex;color:var(--err)">${I("alert")}</span><span class="nm">${esc(v.name)}</span><button class="btn sm" data-bak="${v.uuid}">Recuperar</button></div>`;
    return `<label class="vmi" title="${esc(v.name)} · ${esc(stLabel(st))}${(()=>{const d=data.vms.find(x=>x.uuid===v.uuid); return d&&d.description? "\n\n"+esc(d.description):"";})()}"><input type="checkbox" data-vm="${v.uuid}" ${selected.has(v.uuid)?"checked":""} ${auto?"disabled":""}>`+
      `<span class="dot ${st==="running"?"running":""}" style="${st!=="running"&&st!=="poweroff"?"background:"+stColor(st):""}"></span><span class="nm">${esc(v.name)}</span></label>`;
  }).join("") || `<div style="padding:10px;color:var(--mute)">${vmList.length?"Sin resultados":"No hay máquinas"}</div>`;
  $("#sidefoot").innerHTML = (!vboxOK ? "Sin conexión con VirtualBox" : auto ? `${selected.size} encendidas de ${vmList.length} máquinas` : `${selected.size} de ${vmList.length} máquinas en el mapa`) +
    `<span class="livepill ${live?"on":""}" title="${live?"Los cambios de VirtualBox (encender, apagar, configurar…) se reflejan al instante":"Actualización periódica cada pocos segundos"}"><i></i>${live?"En vivo":"Periódico"}</span>`;
}
$("#vmlist").addEventListener("click", e=>{
  const b=e.target.closest("[data-bak]"); if (!b) return;
  sel="bak:"+b.dataset.bak; editing=null; hwDraft=null; infoEdit=null; fwdDraft=null; renderGraph(); renderInspector();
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
  document.querySelectorAll(".tab").forEach(t=>t.classList.toggle("on", t.dataset.tab===dockTab));
  $("#copyAll").style.display = dockTab==="log" && logs.length ? "" : "none";
  const b=$("#dockbody");
  if (dockTab==="review"){
    b.innerHTML = warnings.length ? warnings.map((w,i)=>`<div class="rv" data-w="${i}"><span class="lvl ${w.level}">${w.level==="info"?"i":"!"}</span><div class="tx">${esc(w.text)}`+
      (w.fixes.length? `<div class="fix">${w.fixes.map((f,j)=>`<button class="btn sm" data-fix="${i}:${j}" ${f.off?"":"disabled title='Apaga la máquina primero o revisa los permisos'"}>${esc(f.label)}</button>`).join("")}</div>`:"")+
      `</div></div>`).join("") : `<div style="padding:10px 4px;color:var(--mute)">${selected.size? I("check")+" No veo problemas en la red de las máquinas seleccionadas.":"Selecciona máquinas para revisarlas."}</div>`;
  } else {
    b.innerHTML = logs.length ? logs.slice().reverse().map(l=>`<div class="lg"><div class="meta"><span>${l.time}</span><span style="color:${l.ok?"var(--ok)":l.dry?"var(--mute)":"var(--err)"}">${l.ok?I("check")+" correcto":l.dry?"vista previa":I("x")+" error"}</span></div><div class="cmd">${esc(l.cmd)}</div>${!l.ok&&l.out?`<div class="out">${esc(l.out)}</div>`:""}</div>`).join("")
      : `<div style="padding:10px 4px;color:var(--mute)">Aquí aparecerán los comandos que MapaVBox ejecute. Sirven para aprender a hacer lo mismo desde la terminal.</div>`;
  }
}
document.querySelectorAll(".tab").forEach(t=>t.onclick=()=>{ dockTab=t.dataset.tab; $("#dock").classList.remove("min"); renderDock(); });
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
async function applyNic(change){
  const vm = data.vms.find(v=>v.uuid===change.uuid), prev = vm && (vm.nics||[]).find(n=>n.slot===change.slot);
  const adding = !change.dryRun && prev && prev.type==="none" && change.type!=="none";
  const j = await apiSafe("/api/nic", change);
  logCommands(j);
  if (!j.ok){ toast(j.error, true); dockTab="log"; renderDock(); return false; }
  if (adding){
    markFresh(vm, change.slot, change.type==="null" ? null : netIdOf(vm, {type:change.type, network:change.network, slot:change.slot}));
    // el panel muestra la máquina con su tarjeta nueva (sin borradores de otra máquina)
    if (sel !== "vm:"+vm.uuid){ sel = "vm:"+vm.uuid; hwDraft=null; infoEdit=null; fwdDraft=null; }
  }
  if (!(j.commands||[]).length) toast("No había nada que cambiar");
  else toast("Cambios aplicados · copia de seguridad guardada");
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

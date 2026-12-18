// MapaVBox · Redes NAT: configuración (red, DHCP, habilitada), quitarla y sus reglas de
// reenvío de puertos desde el panel de la propia red (nic.go: /api/natnetwork).
"use strict";

let nnDraft = null; // {name, cidr, dhcp, enabled}
let nnRule = null;  // {name, proto, hostPort, guestIP, guestPort} mientras se añade una regla

function natNetOf(name){ return (data.host.natnets||[]).find(x=>x.name===name); }
// IP de cada máquina conectada (si se conoce), para saber a quién apunta cada regla
function natNetIPs(name){
  const m = new Map();
  for (const v of data.vms) for (const n of v.nics||[]) if (n.type==="natnetwork" && n.network===name && n.guestIP) m.set(n.guestIP, v);
  return m;
}

function natNetSection(n, conn){
  const nn = natNetOf(n.name); if (!nn) return "";
  const running = conn.filter(e=>isLive(e.vm.state)).map(e=>e.vm.name);
  const d = nnDraft && nnDraft.name===nn.name ? nnDraft : null;
  const ips = natNetIPs(nn.name);
  let h = `<div class="sect">Configuración de la Red NAT</div>`;
  if (!d){
    h += `<div class="row"><button class="btn sm" id="nnEdit">${I("pencil")}Cambiar red, DHCP o estado</button>
      <button class="btn sm dan" id="nnDel" ${conn.length?`disabled title="La usan ${esc(conn.map(e=>e.vm.name).join(", "))}: cambia antes sus tarjetas"`:""}>${I("trash")}Quitar la Red NAT</button></div>`;
  } else {
    h += `<form class="ed" id="nnForm" onsubmit="return false">
      <label>Red (CIDR)<input type="text" id="nnCidr" value="${esc(d.cidr)}" spellcheck="false" ${running.length?`disabled title="Apaga antes: ${esc(running.join(", "))}"`:""}></label>
      ${running.length?`<div class="hint">Para cambiar la red apaga antes: ${esc(running.join(", "))}.</div>`:""}
      <label class="ck"><input type="checkbox" id="nnDhcp" ${d.dhcp?"checked":""}> DHCP: dar IP automáticamente a las máquinas</label>
      <label class="ck"><input type="checkbox" id="nnEn" ${d.enabled?"checked":""} ${running.length&&d.enabled?"disabled":""}> Habilitada</label>
      <div class="hint">Se ejecutará:</div><div class="cmd" id="nnPrev">…</div>
      <div class="row"><button class="btn pri" id="nnSave" disabled>${I("check")}Guardar</button><button class="btn" id="nnCancel">Cancelar</button></div>
    </form>`;
  }
  h += `<div class="sect">Reenvío de puertos de la red (${nn.rules.length})</div>`;
  h += `<div class="hint" style="margin-top:0">En una Red NAT las reglas son de la red y apuntan a la IP de una máquina dentro de ella.</div>`;
  h += nn.rules.length ? `<ul class="fwl">${nn.rules.map((r,i)=>{ const vm = ips.get(r.guestIP);
      return `<li class="fwr"><div class="fwh"><b>${esc(r.name)}</b><span class="chip fwp">${esc(r.proto.toUpperCase())}</span><span class="sp"></span>
        <button class="btn sm ico dan" data-nnrdel="${i}" title="Quitar esta regla">${I("trash")}</button></div>
        <div class="fwa"><span class="mono">${esc(r.hostIP||"todas")}:${r.hostPort}</span> → <span class="mono">${esc(r.guestIP)}:${r.guestPort}</span></div>
        <div class="fwm">${vm ? `de «${esc(vm.name)}»` : "máquina sin identificar (no se conoce su IP: ¿tiene Guest Additions?)"}</div></li>`; }).join("")}</ul>`
    : `<div class="sub">Sin reglas.</div>`;
  if (!nnRule || nnRule.net!==nn.name) h += `<div class="row" style="margin-top:6px"><button class="btn sm" id="nnRuleAdd">${I("plus")}Añadir regla</button></div>`;
  else {
    const opts = [...ips.entries()].map(([ip,v])=>`<option value="${esc(ip)}">${esc(ip)} · ${esc(v.name)}</option>`).join("");
    h += `<form class="ed" id="nnRuleForm" onsubmit="return false" style="margin-top:6px">
      <div class="g2"><label>Nombre<input type="text" id="nrName" value="${esc(nnRule.name)}" spellcheck="false"></label>
      <label>Protocolo<select id="nrProto"><option value="tcp" ${nnRule.proto==="tcp"?"selected":""}>TCP</option><option value="udp" ${nnRule.proto==="udp"?"selected":""}>UDP</option></select></label></div>
      <div class="g2"><label>Puerto del PC<input type="number" id="nrHost" min="1" max="65535" value="${esc(nnRule.hostPort)}"></label>
      <label>Puerto de la máquina<input type="number" id="nrGuestPort" min="1" max="65535" value="${esc(nnRule.guestPort)}"></label></div>
      <label>IP de la máquina en la red<input type="text" id="nrGuestIP" list="nrIPs" value="${esc(nnRule.guestIP)}" spellcheck="false" placeholder="${esc((nn.cidr||"10.0.2.0/24").replace(/\.\d+\/\d+$/,".4"))}"><datalist id="nrIPs">${opts}</datalist></label>
      <div class="hint">Se ejecutará:</div><div class="cmd" id="nrPrev">…</div>
      <div class="row"><button class="btn pri" id="nrSave" disabled>${I("plus")}Añadir regla</button><button class="btn" id="nrCancel">Cancelar</button></div>
    </form>`;
  }
  setTimeout(()=>{ if ($("#nnForm")) nnPreview(); if ($("#nnRuleForm")) nrPreview(); });
  return h;
}

function nnBody(){ return {action:"modify", name:nnDraft.name, cidr:$("#nnCidr").value.trim(), dhcp:$("#nnDhcp").checked, enabled:$("#nnEn").checked}; }
const nnPreview = debounce(async ()=>{
  if (!$("#nnForm")) return;
  const j = await apiSafe("/api/natnetwork", {...nnBody(), dryRun:true});
  const p = $("#nnPrev"); if (!p) return;
  if (!j.ok){ p.textContent = j.error; p.classList.add("bad"); $("#nnSave").disabled = true; return; }
  p.classList.remove("bad");
  p.textContent = j.nothing || !(j.commands||[]).length ? "(no hay cambios)" : j.commands.map(c=>c.cmd).join("\n");
  $("#nnSave").disabled = !!j.nothing || !(j.commands||[]).length;
}, 200);
function nrBody(){ return {action:"rule-add", name:nnRule.net, rules:[{name:$("#nrName").value.trim(), proto:$("#nrProto").value, hostIP:"127.0.0.1", hostPort:+$("#nrHost").value||0, guestIP:$("#nrGuestIP").value.trim(), guestPort:+$("#nrGuestPort").value||0}]}; }
const nrPreview = debounce(async ()=>{
  if (!$("#nnRuleForm")) return;
  const j = await apiSafe("/api/natnetwork", {...nrBody(), dryRun:true});
  const p = $("#nrPrev"); if (!p) return;
  if (!j.ok){ p.textContent = j.error; p.classList.add("bad"); $("#nrSave").disabled = true; return; }
  p.classList.remove("bad"); p.textContent = j.commands.map(c=>c.cmd).join("\n"); $("#nrSave").disabled = false;
}, 200);

async function nnCall(body, undoLabel, undoBody){
  const j = await apiSafe("/api/natnetwork", body);
  logCommands(j);
  if (!j.ok){ toast(j.error, true); return null; }
  if (undoLabel && undoBody) pushUndo(undoLabel, async ()=>{ const r = await apiSafe("/api/natnetwork", typeof undoBody==="function" ? undoBody(j) : undoBody); logCommands(r); if (!r.ok) toast(r.error, true); return r.ok; });
  await loadDetails(false, true);
  return j;
}

$("#insp").addEventListener("click", async e=>{
  const t = e.target, n = sel && nodeById.get(sel); if (!n || n.type!=="natnetwork") return;
  const nn = natNetOf(n.name); if (!nn) return;
  if (t.closest("#nnEdit")){ nnDraft = {name:nn.name, cidr:nn.cidr, dhcp:nn.dhcp, enabled:nn.enabled}; renderInspector(); return; }
  if (t.closest("#nnCancel")){ nnDraft = null; renderInspector(); return; }
  if (t.closest("#nnSave")){
    const body = nnBody();
    const ok = await nnCall(body, `cambio de la Red NAT «${nn.name}»`, {action:"modify", name:nn.name, cidr:nn.cidr, dhcp:nn.dhcp, enabled:nn.enabled});
    if (ok){ nnDraft = null; offerUndo(`Red NAT «${nn.name}» cambiada`); renderInspector(); }
    return;
  }
  if (t.closest("#nnDel")){
    if (!await askConfirm(`Se quitará la Red NAT «${nn.name}» (${nn.cidr})${nn.rules.length?` con sus ${nn.rules.length} reglas de reenvío`:""}. Ninguna máquina la usa. Se puede deshacer con Ctrl+Z.`, {title:`¿Quitar la Red NAT «${nn.name}»?`, ok:"Quitar", danger:true})) return;
    const ok = await nnCall({action:"remove", name:nn.name}, `quitar la Red NAT «${nn.name}»`, {action:"restore", name:nn.name, cidr:nn.cidr, dhcp:nn.dhcp, enabled:nn.enabled, rules:nn.rules});
    if (ok){ sel = null; offerUndo(`Red NAT «${nn.name}» quitada`); renderGraph(); renderInspector(); }
    return;
  }
  if (t.closest("#nnRuleAdd")){
    const port = typeof freeHostPort==="function" ? freeHostPort("tcp", 2222) : 2222;
    const ip = [...natNetIPs(nn.name).keys()][0] || "";
    nnRule = {net:nn.name, name:"ssh", proto:"tcp", hostPort:port||2222, guestIP:ip, guestPort:22}; renderInspector(); return;
  }
  if (t.closest("#nrCancel")){ nnRule = null; renderInspector(); return; }
  if (t.closest("#nrSave")){
    const body = nrBody(), r = body.rules[0];
    const ok = await nnCall(body, `regla «${r.name}» de la Red NAT «${nn.name}»`, {action:"rule-delete", name:nn.name, rules:[r]});
    if (ok){ nnRule = null; offerUndo(`Regla «${r.name}» añadida: 127.0.0.1:${r.hostPort} → ${r.guestIP}:${r.guestPort}`); renderInspector(); }
    return;
  }
  const rd = t.closest("[data-nnrdel]");
  if (rd){
    const r = nn.rules[+rd.dataset.nnrdel]; if (!r) return;
    if (!await askConfirm(`Se quitará la regla «${r.name}» (${r.hostPort} → ${r.guestIP}:${r.guestPort}) de la Red NAT «${nn.name}».`, {title:"¿Quitar la regla?", ok:"Quitar", danger:true})) return;
    const ok = await nnCall({action:"rule-delete", name:nn.name, rules:[r]}, `quitar la regla «${r.name}»`, {action:"rule-add", name:nn.name, rules:[r]});
    if (ok){ offerUndo(`Regla «${r.name}» quitada`); renderInspector(); }
  }
});
function nnSync(){ if (nnDraft && $("#nnForm")) nnDraft = {...nnDraft, cidr:$("#nnCidr").value, dhcp:$("#nnDhcp").checked, enabled:$("#nnEn").checked}; }
$("#insp").addEventListener("input", e=>{
  if (e.target.closest("#nnForm")){ nnSync(); nnPreview(); }
  if (e.target.closest("#nnRuleForm")){ nnRule = {...nnRule, name:$("#nrName").value, proto:$("#nrProto").value, hostPort:$("#nrHost").value, guestIP:$("#nrGuestIP").value, guestPort:$("#nrGuestPort").value}; nrPreview(); }
});
$("#insp").addEventListener("change", e=>{ if (e.target.closest("#nnForm")){ nnSync(); nnPreview(); } if (e.target.closest("#nnRuleForm")) nrPreview(); });

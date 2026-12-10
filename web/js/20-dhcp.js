// MapaVBox · Servidor DHCP de VirtualBox en las redes internas.
"use strict";

/* ---------- DHCP de redes internas ---------- */
let dhcpDraft = null; // {network, ip, mask, lower, upper, gateway, enabled}

const dhcpOf = name => ((data.host||{}).dhcp||[]).find(d=>d.network===name);
const ipToN = s => { const p=String(s||"").trim().split("."); if (p.length!==4 || p.some(x=>!/^\d{1,3}$/.test(x)||+x>255)) return null; return ((+p[0]<<24)>>>0) + (+p[1]<<16) + (+p[2]<<8) + (+p[3]); };
const nToIp = n => [n>>>24, (n>>>16)&255, (n>>>8)&255, n&255].join(".");

// Propuesta a partir de las IP que ya tienen las máquinas de esa red (o 192.168.100.0/24).
function suggestDHCP(name){
  const conn = edges.filter(e=>e.nic.type==="intnet" && e.nic.network===name && e.nic.guestIP);
  let base = ipToN("192.168.100.0"), mask = ipToN("255.255.255.0"), gw = "";
  const f = conn.find(e=>ipToN(e.nic.guestIP)!==null);
  if (f){ const m = ipToN(f.nic.guestMask) ?? mask; mask = m; base = (ipToN(f.nic.guestIP) & m)>>>0; }
  const size = (~mask>>>0)+1, used = new Set(conn.map(e=>ipToN(e.nic.guestIP)));
  for (const e of conn){ const x=ipToN(e.nic.guestIP); if (x!==null && ((x&mask)>>>0)===base && (x-base===1)) gw = e.nic.guestIP; }
  const pick = off => base + Math.min(off, size-2);
  let ip = pick(2); if (used.has(ip)) ip = pick(3);
  const lower = size>=256 ? pick(100) : pick(Math.floor(size/2)), upper = size>=256 ? pick(200) : pick(size-2);
  return {network:name, ip:nToIp(ip), mask:nToIp(mask), lower:nToIp(lower), upper:nToIp(upper), gateway:gw, enabled:true};
}

function dhcpSection(n){
  if (n.type!=="intnet") return "";
  const d = dhcpOf(n.name);
  let h = `<div class="sect">Servidor DHCP de VirtualBox</div>`;
  if (dhcpDraft && dhcpDraft.network===n.name) return h + dhcpForm(d);
  if (!d) return h + `<div class="hint" style="margin-top:0">Esta red no reparte IPs: cada máquina necesita una IP fija o un servidor DHCP propio. También puedes activar el DHCP que trae VirtualBox.</div>
    <button class="btn sm" id="dhcpNew">${I("plus")}Activar DHCP en «${esc(n.name)}»</button>`;
  h += `<dl class="kv" style="padding-left:0"><dt>Estado</dt><dd>${d.enabled?'<b style="color:#15803D">Activado</b>':'<b style="color:var(--warn)">Desactivado</b>'}</dd>
    <dt>Servidor</dt><dd class="mono">${esc(d.ip)} / ${esc(d.mask)}</dd><dt>Reparte</dt><dd class="mono">${esc(d.lower)} – ${esc(d.upper)}</dd>
    <dt>Puerta</dt><dd class="mono">${d.gateway?esc(d.gateway):'<span style="color:var(--mute)">sin indicar</span>'}</dd></dl>
    <div class="row"><button class="btn sm" id="dhcpEdit">${I("pencil")}Cambiar</button><button class="btn sm dan" id="dhcpDel">${I("trash")}Quitar</button></div>
    <div class="hint">VirtualBox arranca este DHCP con la primera máquina encendida de la red. Tras cambiarlo, renueva la IP en las máquinas (<span class="mono" style="white-space:nowrap">sudo dhclient -r; sudo dhclient</span> o <span class="mono" style="white-space:nowrap">ipconfig /renew</span>).</div>`;
  return h;
}
function dhcpForm(cur){
  const d = dhcpDraft, inp = (id, label, v, ph) => `<label>${label}<input type="text" id="${id}" value="${esc(v||"")}" placeholder="${ph||""}" inputmode="decimal" autocomplete="off"></label>`;
  return `<form class="ed" id="dhcpForm" style="border:1px solid var(--ink);border-radius:12px" onsubmit="return false">
    <div class="row" style="flex-wrap:nowrap">${inp("dhIP","IP del servidor DHCP",d.ip)}${inp("dhMask","Máscara",d.mask)}</div>
    <div class="row" style="flex-wrap:nowrap">${inp("dhLower","Reparte desde",d.lower)}${inp("dhUpper","hasta",d.upper)}</div>
    ${inp("dhGw","Puerta de enlace que anuncia (opcional)",d.gateway,"por ejemplo, la IP del router")}
    <label class="ck"><input type="checkbox" id="dhEn" ${d.enabled?"checked":""}> Activado</label>
    <div class="hint" style="margin-top:-4px">La IP del servidor no puede estar dentro del rango. Deja fuera del rango las IP fijas (router, servidores).</div>
    <div><div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd" id="dhPrev">…</div></div>
    <div class="row"><button type="button" class="btn pri" id="dhSave" disabled>${cur?"Guardar cambios":"Activar DHCP"}</button><button type="button" class="btn" id="dhCancel">Cancelar</button></div>
  </form>`;
}
const dhcpPayload = (d, action, dry) => ({network:d.network, ip:d.ip, mask:d.mask, lower:d.lower, upper:d.upper, gateway:d.gateway||"", enabled:!!d.enabled, action, dryRun:dry});
const dhcpPreview = debounce(async ()=>{
  const el=$("#dhPrev"); if (!el || !dhcpDraft) return;
  const j = await apiSafe("/api/dhcp", dhcpPayload(dhcpDraft, "set", true));
  if (!$("#dhPrev")) return;
  el.textContent = j.ok ? j.commands.map(c=>c.cmd).join("\n") : j.error; el.style.color = j.ok ? "" : "#FCA5A5";
  $("#dhSave").disabled = !j.ok;
}, 200);
async function dhcpApply(d, action, label){
  const prev = dhcpOf(d.network);
  const j = await apiSafe("/api/dhcp", dhcpPayload(d, action, false));
  logCommands(j);
  if (!j.ok){ toast(j.error, true); dockTab="log"; renderDock(); return false; }
  const back = prev ? {...prev} : null;
  pushUndo(label, async ()=>{
    const r = await apiSafe("/api/dhcp", back ? dhcpPayload(back, "set", false) : {network:d.network, action:"remove"});
    logCommands(r); if (!r.ok) toast(r.error, true);
    await loadDetails(false, true); return r.ok;
  });
  renderDock();
  await loadDetails(false, true);
  return true;
}
$("#insp").addEventListener("click", async e=>{
  const id = e.target.closest("button") && e.target.closest("button").id; if (!id || !id.startsWith("dh")) return;
  const n = sel && nodeById.get(sel); if (!n || n.type!=="intnet") return;
  if (id==="dhcpNew"){ dhcpDraft = suggestDHCP(n.name); renderInspector(); dhcpPreview(); return; }
  if (id==="dhcpEdit"){ dhcpDraft = {...dhcpOf(n.name)}; renderInspector(); dhcpPreview(); return; }
  if (id==="dhCancel"){ dhcpDraft = null; renderInspector(); return; }
  if (id==="dhSave"){
    e.target.disabled = true; const d = dhcpDraft, isNew = !dhcpOf(d.network);
    if (await dhcpApply(d, "set", `DHCP de «${d.network}»`)){ dhcpDraft = null; renderInspector(); offerUndo(isNew ? `DHCP activado en «${d.network}»` : "DHCP actualizado"); }
    else e.target.disabled = false;
    return;
  }
  if (id==="dhcpDel"){
    if (!await askConfirm(`Las máquinas de «${n.name}» dejarán de recibir IP automáticamente (las que ya la tienen la conservan hasta que caduque).`, {title:`¿Quitar el DHCP de «${n.name}»?`, ok:"Quitar DHCP", danger:true})) return;
    if (await dhcpApply({...dhcpOf(n.name)}, "remove", `quitar DHCP de «${n.name}»`)){ renderInspector(); offerUndo("DHCP quitado"); }
  }
});
$("#insp").addEventListener("input", e=>{
  if (!dhcpDraft || !e.target.closest("#dhcpForm")) return;
  const k = {dhIP:"ip", dhMask:"mask", dhLower:"lower", dhUpper:"upper", dhGw:"gateway"}[e.target.id];
  if (k) dhcpDraft[k] = e.target.value.trim();
  if (e.target.id==="dhEn") dhcpDraft.enabled = e.target.checked;
  dhcpPreview();
});
$("#insp").addEventListener("change", e=>{ if (e.target.id==="dhEn" && dhcpDraft){ dhcpDraft.enabled = e.target.checked; dhcpPreview(); } });

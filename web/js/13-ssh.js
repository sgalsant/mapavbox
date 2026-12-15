// MapaVBox · Reenvío de puertos y sesiones SSH.
"use strict";

/* ---------- Reenvío de puertos y SSH ---------- */
const FWD_PRESETS = [ // [etiqueta, protocolo, puerto de la máquina, puerto del PC sugerido]
  ["SSH","tcp",22,2222], ["HTTP (web)","tcp",80,8080], ["HTTPS","tcp",443,8443], ["RDP (escritorio remoto)","tcp",3389,3390],
  ["FTP","tcp",21,2121], ["DNS","udp",53,5353], ["Otro","tcp",0,0]];
let fwdDraft = null; // {uuid, preset, name, proto, hostPort, guestPort, guestIP, target:"nat:1" | "natnetwork:Red|slot"}

// Todos los puertos del PC ya reenviados (de las máquinas cargadas y de las Redes NAT).
function usedHostPorts(){
  const used = new Set();
  for (const v of data.vms) for (const f of v.forwards||[]) used.add(f.proto+":"+f.hostPort);
  for (const n of data.host.natnets||[]) for (const r of n.rules||[]) used.add(r.proto+":"+r.hostPort);
  return used;
}
function freeHostPort(proto, base){
  const used = usedHostPorts(); let p = base || 10000;
  while (used.has(proto+":"+p) && p < 65535) p++;
  return p;
}
// Adaptadores donde se puede poner una regla: NAT (en la máquina) o Red NAT (en la red, con la IP de la máquina).
function fwdTargets(vm){
  return (vm.nics||[]).filter(n=>n.type==="nat"||n.type==="natnetwork").map(n=>({
    key: n.type==="nat" ? `nat:${n.slot}` : `natnetwork:${n.slot}`, slot:n.slot, via:n.type, network:n.network, guestIP:n.guestIP||"",
    label: `Adaptador ${n.slot} · ${n.type==="nat" ? "NAT" : "Red NAT «"+n.network+"»"}`}));
}
function canEditFwd(vm, t){ return t && (t.via==="natnetwork" || (canWrite(vm) && (isOff(vm.state)||isLive(vm.state)))); }

function fwdSection(vm){
  const F = vm.forwards||[], live = isLive(vm.state), targets = fwdTargets(vm);
  if (!F.length && !targets.length) return "";
  let h = `<div class="sect">Reenvío de puertos${F.length?` (${F.length})`:""}</div>`;
  if (!F.length) h += `<div class="hint" style="margin-top:0">No tiene reglas. Para entrar desde el PC a una máquina en NAT (por ejemplo por SSH) hay que reenviar un puerto del PC a uno de la máquina, como 2222 → 22.</div>`;
  h += `<ul class="plain">` + F.map((f,i)=>{
    const ssh = isSSHf(f), web = isWebf(f), t = targets.find(x=>x.via===f.via && x.slot===f.slot);
    const editing = fwdDraft && fwdDraft.uuid===vm.uuid && fwdDraft.edit && fwdDraft.edit.idx===i;
    return `<li class="fwr${editing?" editing":""}"><div class="fwh"><b>${esc(f.name)}</b><span class="chip fwp">${esc(f.proto.toUpperCase())}</span><span class="sp"></span>
      ${ssh?`<button class="btn sm ${live?"pri":""}" data-ssh="${vm.uuid}|${i}" ${live?"":'disabled title="Arranca la máquina primero"'}>${I("terminal")}Abrir SSH</button><button class="btn sm" data-files="${vm.uuid}|${i}" ${live?'title="Copiar archivos por SCP entre este PC y la máquina"':'disabled title="Arranca la máquina primero"'}>${I("folder")}Archivos</button>`:""}
      ${web?`<button class="btn sm" data-web="${vm.uuid}|${i}" ${live?`title="${esc(webURL(f))}"`:'disabled title="Arranca la máquina primero"'}>${I("link")}Abrir web</button>`:""}
      <button class="btn sm ico" data-fwdedit="${vm.uuid}|${i}" title="Cambiar esta regla (puertos, nombre, protocolo)" ${canEditFwd(vm,t)?"":"disabled"}>${I("pencil")}</button>
      <button class="btn sm ico dan" data-fwddel="${vm.uuid}|${i}" title="Quitar esta regla" ${canEditFwd(vm,t)?"":"disabled"}>${I("trash")}</button></div>
      <div class="fwa"><span class="mono">${esc(f.hostIP||"127.0.0.1")}:${f.hostPort}</span><span class="arr">→</span><span class="mono">${esc(f.guestIP||"máquina")}:${f.guestPort}</span></div>
      ${fwcHTML(vm, i)}
      <div class="fwm"><span>Adap. ${f.slot} · ${f.via==="nat"?"NAT":"Red NAT «"+esc(f.network)+"»"}</span>${f.proto==="tcp"?`<button class="fwas${fwdPref(f)?" set":""}" data-fwdas="${vm.uuid}|${i}" title="Elegir cómo se abre esta regla">${I("sliders")}${esc(fwdAsLabel(f))}</button>`:""}</div></li>`;
  }).join("") + `</ul>`;
  refreshFwdConflicts(vm);
  if (fwdDraft && fwdDraft.uuid===vm.uuid) h += fwdForm(vm, targets);
  else if (targets.length) h += `<button class="btn sm" id="fwdAdd" ${targets.some(t=>canEditFwd(vm,t))?"":'disabled title="Solo lectura para tu usuario, o la máquina está cambiando de estado"'}>${I("plus")}Añadir regla</button>`;
  return h;
}
function fwdForm(vm, targets){
  const d = fwdDraft, t = targets.find(x=>x.key===d.target) || targets[0];
  d.target = t.key;
  const needIP = t.via==="natnetwork";
  if (needIP && !d.guestIP) d.guestIP = t.guestIP;
  const sel = (id, opts, v) => `<select id="${id}">${opts.map(o=>`<option value="${esc(o[0])}" ${String(o[0])===String(v)?"selected":""}>${esc(o[1])}</option>`).join("")}</select>`;
  const taken = fwdTaken(d);
  const ed = d.edit;
  return `<form class="ed" id="fwdForm" style="border:1px solid var(--ink);border-radius:12px;margin-top:8px" onsubmit="return false">
    ${ed?`<div style="font-weight:700;display:flex;gap:6px;align-items:center">${I("pencil")}Cambiar la regla «${esc(ed.rule.name)}»</div><div class="hint" style="margin-top:0">Se quita la regla de antes y se pone la nueva${isLive(vm.state)?" (con la máquina encendida, sin reiniciarla)":""}.</div>`:""}
    <label>Servicio${sel("fwPreset", FWD_PRESETS.map((p,i)=>[i, p[0]+(p[2]?` (puerto ${p[2]})`:"")]), d.preset)}</label>
    ${targets.length>1?`<label>Adaptador${sel("fwTarget", targets.map(x=>[x.key,x.label]), d.target)}</label>`:`<div class="hint">${esc(t.label)}</div>`}
    <div class="row" style="flex-wrap:nowrap">
      <label style="flex:1">Puerto del PC<input type="text" id="fwHost" inputmode="numeric" value="${d.hostPort}"></label>
      <span style="padding-top:22px">→</span>
      <label style="flex:1">Puerto de la máquina<input type="text" id="fwGuest" inputmode="numeric" value="${d.guestPort}"></label>
      <label style="width:86px">Protocolo${sel("fwProto", [["tcp","TCP"],["udp","UDP"]], d.proto)}</label>
    </div>
    ${needIP?`<label>IP de la máquina en la Red NAT<input type="text" id="fwIP" value="${esc(d.guestIP)}" placeholder="p. ej. 10.0.2.15"></label>`:""}
    <label>Nombre de la regla<input type="text" id="fwName" value="${esc(d.name)}" spellcheck="false"></label>
    <div class="hint" id="fwWarn" style="color:var(--warn);${taken?"":"display:none"}">El puerto ${d.hostPort} del PC ya está reenviado a otra máquina: solo funcionará en una de ellas.</div>
    <div class="hint">Para conectarte desde este PC usarás <span class="mono">127.0.0.1:${d.hostPort}</span>.${d.hostPort<1024?" Los puertos menores de 1024 pueden fallar sin permisos de administrador.":""}</div>
    <div><div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd" id="fwPrev">…</div></div>
    <div class="row"><button type="button" class="btn pri" id="fwSave" disabled>${ed?I("check")+"Guardar cambios":I("plus")+"Añadir regla"}</button><button type="button" class="btn" id="fwCancel">Cancelar</button></div>
  </form>`;
}
function fwdPayload(vm, action, rule, t){
  return {uuid:vm.uuid, slot:t.slot, via:t.via, network:t.network||"", action, rule};
}
// Al editar: quitar la regla de antes (en su adaptador) y poner la nueva.
function fwdEditPayload(vm, rule, t, old, ot){
  return {...fwdPayload(vm, "edit", rule, t), old, oldSlot:ot.slot, oldVia:ot.via, oldNetwork:ot.network||""};
}
// ¿El puerto del PC ya lo usa otra regla? (al editar, la propia regla no cuenta)
function fwdTaken(d){
  const k = d.proto+":"+(+d.hostPort);
  if (d.edit && d.edit.rule.proto+":"+d.edit.rule.hostPort===k) return false;
  return usedHostPorts().has(k);
}
function payloadFor(vm, d, rule, t){
  return d.edit ? fwdEditPayload(vm, rule, t, d.edit.rule, d.edit.t) : fwdPayload(vm, "add", rule, t);
}
function fwdDraftRule(){
  const d = fwdDraft;
  // Siempre en 127.0.0.1: solo este PC puede entrar (no el resto del aula) y Windows no pide permiso al Firewall.
  return {name:d.name.trim(), proto:d.proto, hostIP:"127.0.0.1", hostPort:+d.hostPort||0, guestIP:d.target.startsWith("natnetwork")?d.guestIP.trim():"", guestPort:+d.guestPort||0};
}
const fwdPreview = debounce(async ()=>{
  const p = $("#fwPrev"); if (!p || !fwdDraft) return;
  const vm = data.vms.find(v=>v.uuid===fwdDraft.uuid), t = fwdTargets(vm).find(x=>x.key===fwdDraft.target);
  const j = await apiSafe("/api/fwd", {...payloadFor(vm, fwdDraft, fwdDraftRule(), t), dryRun:true});
  if (!$("#fwPrev")) return;
  p.textContent = j.ok ? j.commands.map(c=>c.cmd).join("\n") : "⚠ "+j.error;
  p.style.color = j.ok ? "" : "#FCA5A5";
  $("#fwSave").disabled = !j.ok;
}, 180);
// Nombre de regla libre en ese adaptador: ssh, ssh2, ssh3…
function uniqueRuleName(vm, base){
  const used = new Set((vm.forwards||[]).map(f=>f.name.toLowerCase()));
  let n = base, i = 2; while (used.has(n.toLowerCase())) n = base + (i++);
  return n;
}
// Pide al servidor el primer puerto del PC libre de verdad (otras máquinas, Redes NAT, programas, reservas de Windows).
async function suggestHostPort(base){
  const d = fwdDraft; if (!d || d.proto!=="tcp") return;
  const seq = d.seq = (d.seq||0)+1;
  const j = await apiSafe("/api/forward", {uuid:d.uuid, action:"suggest", hostPort:base});
  if (fwdDraft!==d || d.seq!==seq || !j.ok || !j.hostPort || String(d.hostPort)!==String(d.autoPort)) return; // el alumno ya lo cambió
  d.hostPort = d.autoPort = j.hostPort; renderInspector();
}
function startFwd(vm){
  const t = fwdTargets(vm).find(x=>canEditFwd(vm,x)); if (!t) return;
  const p = FWD_PRESETS[0], hostPort = freeHostPort(p[1], p[3]);
  fwdDraft = {uuid:vm.uuid, preset:0, name:uniqueRuleName(vm, "ssh"), proto:p[1], hostPort, autoPort:hostPort, guestPort:p[2], guestIP:"", target:t.key};
  renderInspector(); suggestHostPort(hostPort);
}
function editFwd(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid), f = vm && (vm.forwards||[])[idx]; if (!f) return;
  const targets = fwdTargets(vm), t = targets.find(x=>x.via===f.via && x.slot===f.slot) || {slot:f.slot, via:f.via, network:f.network, key:`${f.via}:${f.slot}`};
  const pi = FWD_PRESETS.findIndex(p=>p[2]===f.guestPort && p[1]===f.proto);
  const rule = {name:f.name, proto:f.proto, hostIP:f.hostIP, hostPort:f.hostPort, guestIP:f.guestIP, guestPort:f.guestPort};
  fwdDraft = {uuid, preset: pi>=0 ? pi : FWD_PRESETS.length-1, name:f.name, proto:f.proto, hostPort:f.hostPort, autoPort:-1, guestPort:f.guestPort, guestIP:f.guestIP||"", target:t.key, edit:{idx, rule, t}};
  renderInspector();
  const fm = $("#fwdForm"); if (fm) fm.scrollIntoView({block:"nearest", behavior:"smooth"});
}
function fwdSync(changedPreset){
  const d = fwdDraft;
  if (changedPreset){
    const p = FWD_PRESETS[+$("#fwPreset").value]; d.preset = +$("#fwPreset").value;
    if (p[2]){ d.proto=p[1]; d.guestPort=p[2]; d.hostPort=d.autoPort=freeHostPort(p[1], p[3]); d.name=uniqueRuleName(data.vms.find(v=>v.uuid===d.uuid), p[0].split(" ")[0].toLowerCase()); }
    renderInspector(); if (p[2]) suggestHostPort(d.hostPort); return;
  }
  d.hostPort = $("#fwHost").value.trim(); d.guestPort = $("#fwGuest").value.trim(); d.proto = $("#fwProto").value; d.name = $("#fwName").value;
  if ($("#fwTarget") && $("#fwTarget").value!==d.target){ d.target = $("#fwTarget").value; d.guestIP=""; renderInspector(); return; }
  if ($("#fwIP")) d.guestIP = $("#fwIP").value;
  const taken = fwdTaken(d);
  $("#fwWarn").style.display = taken ? "" : "none";
  fwdPreview();
}
async function saveFwd(){
  const d = fwdDraft, vm = data.vms.find(v=>v.uuid===d.uuid), t = fwdTargets(vm).find(x=>x.key===d.target), rule = fwdDraftRule();
  $("#fwSave").disabled = true;
  if (d.edit){
    const old = d.edit.rule, ot = d.edit.t;
    const j = await apiSafe("/api/fwd", fwdEditPayload(vm, rule, t, old, ot));
    logCommands(j);
    if (!j.ok){ toast(j.error, true); $("#fwSave").disabled=false; return; }
    // si cambió el puerto, «Abrir como» sigue a la regla
    const pk = old.proto+":"+old.hostPort, nk = rule.proto+":"+rule.hostPort;
    if (pk!==nk && fwdOpen[pk]){ fwdOpen[nk] = fwdOpen[pk]; delete fwdOpen[pk]; ls.set("mv.fwdOpen", fwdOpen); }
    pushUndo(`cambio de la regla «${old.name}» de «${vm.name}»`, async ()=>{ const r=await apiSafe("/api/fwd", fwdEditPayload(vm, old, ot, rule, t)); logCommands(r); if (!r.ok) toast(r.error,true); return r.ok; });
    fwdDraft = null; offerUndo(`Regla «${rule.name}» cambiada: ${rule.hostPort} → ${rule.guestPort}`);
    await loadDetails(false, true);
    return;
  }
  const j = await apiSafe("/api/fwd", fwdPayload(vm, "add", rule, t));
  logCommands(j);
  if (!j.ok){ toast(j.error, true); $("#fwSave").disabled=false; return; }
  pushUndo(`regla «${rule.name}» de «${vm.name}»`, async ()=>{ const r=await apiSafe("/api/fwd", fwdPayload(vm, "delete", rule, t)); logCommands(r); if (!r.ok) toast(r.error,true); return r.ok; });
  fwdDraft = null; offerUndo(`Regla añadida: ${rule.hostPort} → ${rule.guestPort}`);
  await loadDetails(false, true);
}
async function deleteFwd(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid), f = vm.forwards[idx];
  const t = fwdTargets(vm).find(x=>x.via===f.via && x.slot===f.slot) || {slot:f.slot, via:f.via, network:f.network};
  if (!await askConfirm(`Dejará de funcionar ${f.hostIP||"127.0.0.1"}:${f.hostPort} → ${f.guestPort}.`, {title:`¿Quitar la regla «${f.name}»?`, ok:"Quitar regla", danger:true})) return;
  const rule = {name:f.name, proto:f.proto, hostIP:f.hostIP, hostPort:f.hostPort, guestIP:f.guestIP, guestPort:f.guestPort};
  const j = await apiSafe("/api/fwd", fwdPayload(vm, "delete", rule, t));
  logCommands(j);
  if (!j.ok){ toast(j.error, true); return; }
  pushUndo(`quitar la regla «${f.name}»`, async ()=>{ const r=await apiSafe("/api/fwd", fwdPayload(vm, "add", rule, t)); logCommands(r); if (!r.ok) toast(r.error,true); return r.ok; });
  offerUndo(`Regla «${f.name}» quitada`);
  await loadDetails(false, true);
}
$("#insp").addEventListener("click", e=>{
  if (e.target.closest("#fwdAdd")){ const vm=nodeById.get(sel).vm; startFwd(vm); return; }
  if (e.target.closest("#fwCancel")){ fwdDraft=null; renderInspector(); return; }
  if (e.target.closest("#fwSave")){ saveFwd(); return; }
  const d = e.target.closest("[data-fwddel]"); if (d){ const [u,i]=d.dataset.fwddel.split("|"); deleteFwd(u, +i); return; }
  const ed = e.target.closest("[data-fwdedit]"); if (ed){ const [u,i]=ed.dataset.fwdedit.split("|"); editFwd(u, +i); }
});
$("#insp").addEventListener("input", e=>{ if (fwdDraft && e.target.closest("#fwdForm") && e.target.id!=="fwPreset") fwdSync(false); });
$("#insp").addEventListener("change", e=>{ if (!fwdDraft || !e.target.closest("#fwdForm")) return; if (e.target.id==="fwPreset") fwdSync(true); else if (e.target.id==="fwTarget"||e.target.id==="fwProto") fwdSync(false); });

async function openSSH(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid); if (!vm) return;
  const f = vm.forwards[idx];
  const host = (f.hostIP && f.hostIP!=="0.0.0.0") ? f.hostIP : "127.0.0.1";
  const info = await apiSafe(`/api/ssh?uuid=${uuid}&host=${encodeURIComponent(host)}&port=${f.hostPort}`);
  if (!info.ok){ toast(info.error, true); return; }
  if (!info.ssh){ toast("No está instalado el cliente SSH de Windows: Configuración → Aplicaciones → Características opcionales → «Cliente OpenSSH»", true); return; }
  const kn = info.known, hasKey = kn && (kn.app || kn.user>0);
  const md = openModal("sshModal", `<form class="body" id="sshForm" autocomplete="off">
    <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("terminal")}SSH a «${esc(vm.name)}»</h3>
    <div class="sub" style="margin-bottom:12px"><span class="mono">${esc(host)}:${f.hostPort}</span> → puerto ${f.guestPort} de la máquina · se abrirá en ${esc(info.terminal)}</div>
    <label style="display:grid;gap:4px;font-size:12.5px;font-weight:600;color:var(--ink2);margin-bottom:10px">Usuario
      <input type="text" id="sshUser" value="${esc(info.user||"")}" placeholder="por ejemplo, alumno" spellcheck="false" style="padding:8px 10px;border:1px solid var(--line2);border-radius:8px;font-weight:400"></label>
    <label style="display:grid;gap:4px;font-size:12.5px;font-weight:600;color:var(--ink2)">Contraseña
      <span style="display:flex;gap:6px"><input type="password" id="sshPass" placeholder="${info.hasPassword?"(guardada: déjala vacía para usarla)":""}" style="flex:1;padding:8px 10px;border:1px solid var(--line2);border-radius:8px;font-weight:400"><button type="button" class="btn ico" id="sshEye" title="Mostrar u ocultar">${I("eye")}</button></span></label>
    <label class="ck" style="display:flex;gap:8px;align-items:center;margin-top:10px;font-size:13px"><input type="checkbox" id="sshRem" checked> Recordar usuario y contraseña para esta máquina</label>
    <div class="hint">La contraseña se guarda cifrada para tu usuario de Windows${info.when?` · último acceso ${esc(fmtWhen(info.when))}`:""}.${info.hasPassword||info.user?' <a href="#" id="sshForget">Olvidar datos guardados</a>':""}</div>
    ${hasKey?`<div class="hint" id="sshKeyRow" style="display:flex;gap:6px;align-items:flex-start">${I("key")}<span>Hay una huella guardada de este servidor. Si al conectar avisa de que ha cambiado (<i>REMOTE HOST IDENTIFICATION HAS CHANGED</i>), <a href="#" id="sshKey">bórrala</a> y vuelve a conectar.</span></div>`:""}
    <div class="row" style="margin-top:16px;justify-content:flex-end"><button type="button" class="btn" id="sshNo">Cancelar</button><button type="submit" class="btn pri" id="sshGo">Conectar</button></div>
  </form>`, 'style="max-width:460px"');
  if (!md) return;
  const {el:m, close} = md;
  (info.user ? $("#sshPass") : $("#sshUser")).focus({preventScroll:true});
  m.addEventListener("click", async e=>{
    if (e.target.id==="sshNo") close();
    else if (e.target.id==="sshEye"){ const p=$("#sshPass"); p.type = p.type==="password"?"text":"password"; }
    else if (e.target.id==="sshKey"){ e.preventDefault(); forgetHostKey(uuid, host, f.hostPort, kn); }
    else if (e.target.id==="sshForget"){ e.preventDefault(); await api("/api/ssh",{uuid, forget:true}); toast("Datos SSH olvidados"); close(); }
  });
  $("#sshForm").onsubmit = async e=>{
    e.preventDefault();
    const user=$("#sshUser").value.trim(); if (!user){ toast("Escribe el usuario", true); return; }
    if (!$("#sshPass").value && !info.hasPassword && !await askConfirm("La tendrás que escribir en la ventana de SSH cuando te la pida.", {title:"No has escrito la contraseña", ok:"Continuar"})) return;
    $("#sshGo").disabled = true;
    const j = await apiSafe("/api/ssh", {uuid, host, port:f.hostPort, guestPort:f.guestPort, user, password:$("#sshPass").value, remember:$("#sshRem").checked});
    if (!j.ok){ toast(j.error, true); $("#sshGo").disabled=false; return; }
    logCommands({commands:[{cmd:j.cmd, ok:true, output:""}]});
    close();
    toast((j.how==="tab" ? "SSH abierto en una pestaña de Windows Terminal" : "SSH abierto en una ventana de PowerShell") + (j.clipboard ? " · contraseña copiada al portapapeles (pégala con clic derecho)" : ""));
  };
}
$("#insp").addEventListener("click", e=>{ const b=e.target.closest("[data-ssh]"); if (b){ const [u,i]=b.dataset.ssh.split("|"); openSSH(u, +i); } });
$("#insp").addEventListener("click", e=>{ const b=e.target.closest("[data-web]"); if (b && !b.disabled){ const [u,i]=b.dataset.web.split("|"); openWeb(u, +i); } });

// Borra la huella guardada del servidor SSH (lo mismo que «ssh-keygen -R»): la de MapaVBox y,
// si el alumno conectó a mano con ssh, la de su known_hosts.
async function forgetHostKey(uuid, host, port, kn){
  const where = [kn.app ? "la que guarda MapaVBox para esta máquina" : "", kn.user>0 ? `la de tu archivo ${kn.userFile} (queda una copia en known_hosts.old)` : ""].filter(Boolean).join(" y ");
  if (!await askConfirm(`La huella identifica al servidor SSH. Cambia cuando la máquina se reinstala, se clona o se le regeneran las claves, y entonces ssh se niega a conectar para protegerte de una suplantación.

Se borrará ${where}. En la próxima conexión se guardará la nueva.

Bórrala solo si sabes por qué ha cambiado.`, {title:`¿Borrar la huella de ${kn.name}?`, ok:"Borrar la huella", danger:true})) return;
  const j = await apiSafe("/api/ssh", {uuid, host, port, forgetHostKey:true});
  if (!j.ok){ toast(j.error, true); return; }
  logCommands({commands:[{cmd:j.cmd, ok:true, output:""}]});
  const r = $("#sshKeyRow"); if (r) r.remove();
  toast(j.app||j.user ? "Huella borrada: al conectar se guardará la nueva" : "No había ninguna huella guardada");
}

/* ---------- «Abrir como»: cómo se abre cada regla de reenvío ---------- */
const FWD_AS = [["auto","Automático"],["https","Web (https)"],["http","Web (http)"],["ssh","SSH"],["none","Nada (solo el reenvío)"]];
function fwdAsLabel(f){
  const as = fwdAs(f), name = {https:"Web https", http:"Web http", ssh:"SSH", none:"Sin botón"}[as];
  return fwdPref(f) ? name : name + " (auto)";
}
function openFwdAs(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid), f = vm && (vm.forwards||[])[idx]; if (!f) return;
  const p = fwdPref(f), cur = p ? p.as : "auto", auto = autoAs(f);
  const autoTxt = {https:"web por https", http:"web por http", ssh:"SSH", none:"sin botón"}[auto];
  const md = openModal("fwdAsDlg", `<form class="body" id="fwdAsForm" autocomplete="off">
    <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("link")}Abrir la regla «${esc(f.name)}»</h3>
    <div class="sub" style="margin-bottom:12px"><span class="mono">${esc(fwdHost(f))}:${f.hostPort}</span> → puerto ${f.guestPort} de «${esc(vm.name)}»</div>
    <div style="display:grid;gap:6px">${FWD_AS.map(([v,t])=>`<label class="ck" style="display:flex;gap:8px;align-items:center;font-size:13.5px"><input type="radio" name="fwas" value="${v}" ${v===cur?"checked":""}> ${t}${v==="auto"?` <span class="hint" style="margin:0">(ahora: ${autoTxt}, por el puerto y el nombre)</span>`:""}</label>`).join("")}</div>
    <label id="fwasPathRow" style="display:grid;gap:4px;font-size:12.5px;font-weight:600;color:var(--ink2);margin-top:12px">Ruta (opcional)
      <input type="text" id="fwasPath" value="${esc(p&&p.path||"/")}" spellcheck="false" placeholder="/" style="padding:8px 10px;border:1px solid var(--line2);border-radius:8px;font-weight:400;font-family:var(--mono)"></label>
    <div class="hint">Se abrirá: <span class="mono" id="fwasURL"></span></div>
    <div class="hint">Se guarda en este navegador para el puerto ${f.hostPort} del PC. No cambia nada en VirtualBox.</div>
    <div class="row" style="margin-top:16px;justify-content:flex-end"><button type="button" class="btn" id="fwasNo">Cancelar</button><button type="submit" class="btn pri">Guardar</button></div>
  </form>`, 'style="max-width:460px"');
  if (!md) return;
  const {el:m, close} = md;
  const val = ()=> m.querySelector('input[name="fwas"]:checked').value;
  const eff = ()=> val()==="auto" ? auto : val();
  const upd = ()=>{
    const as = eff(), web = as==="http"||as==="https";
    $("#fwasPathRow").style.display = web && val()!=="auto" ? "" : "none";
    let path = $("#fwasPath").value.trim() || "/"; if (!path.startsWith("/")) path = "/"+path;
    $("#fwasURL").textContent = web ? `${as}://${fwdHost(f)}:${f.hostPort}${val()==="auto"?"/":path}` : as==="ssh" ? `ssh -p ${f.hostPort} usuario@${fwdHost(f)}` : "nada (no se muestra botón)";
  };
  m.addEventListener("input", upd); upd();
  m.addEventListener("click", e=>{ if (e.target.id==="fwasNo") close(); });
  $("#fwdAsForm").onsubmit = e=>{
    e.preventDefault();
    let path = $("#fwasPath").value.trim() || "/"; if (!path.startsWith("/")) path = "/"+path;
    if (/\s/.test(path)){ toast("La ruta no puede tener espacios", true); return; }
    setFwdPref(f, val(), path);
    close(); renderGraph(); renderInspector();
    toast(val()==="auto" ? `«${f.name}» vuelve a abrirse de forma automática` : `«${f.name}» se abrirá como ${fwdAsLabel(f).toLowerCase()}`);
  };
}
$("#insp").addEventListener("click", e=>{ const b=e.target.closest("[data-fwdas]"); if (b){ const [u,i]=b.dataset.fwdas.split("|"); openFwdAs(u, +i); } });

/* ---------- Conflictos de puertos del PC ---------- */
// El servidor mira, para cada regla TCP, si su puerto del PC lo tiene otra máquina encendida,
// un programa (con su nombre y PID) o un rango que Windows reserva. Se guarda unos segundos.
const fwcCache = new Map(); // uuid → {at, key, list}
function fwcHTML(vm, i){
  const c = fwcCache.get(vm.uuid), it = c && c.list.find(x=>x.index===i);
  return `<div class="fwc ${it?it.level:""}" data-fwc="${vm.uuid}|${i}" ${it?"":"hidden"}>${it?I(it.level==="info"?"info":"alert")+`<span>${esc(it.text)}</span>`:""}</div>`;
}
function refreshFwdConflicts(vm){
  if (!(vm.forwards||[]).some(f=>f.proto==="tcp")) return;
  const key = vm.state + "|" + (vm.forwards||[]).map(f=>f.proto+f.hostPort+f.name).join(","), c = fwcCache.get(vm.uuid);
  if (c && c.key===key && Date.now()-c.at < 6000) return;
  if (c && c.loading) return;
  fwcCache.set(vm.uuid, {...(c||{list:[]}), loading:true, at:c?c.at:0, key:c?c.key:""});
  apiSafe("/api/forward", {uuid:vm.uuid, action:"conflicts"}).then(j=>{
    fwcCache.set(vm.uuid, {at:Date.now(), key, list: j.ok ? (j.conflicts||[]) : [], loading:false});
    for (const el of document.querySelectorAll(`[data-fwc^="${vm.uuid}|"]`)){
      const i = +el.dataset.fwc.split("|")[1], it = (j.conflicts||[]).find(x=>x.index===i);
      el.hidden = !it; el.className = "fwc " + (it?it.level:"");
      el.innerHTML = it ? I(it.level==="info"?"info":"alert")+`<span>${esc(it.text)}</span>` : "";
    }
  });
}

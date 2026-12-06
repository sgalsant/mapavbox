// MapaVBox · Reenvío de puertos y sesiones SSH.
"use strict";

/* ---------- Reenvío de puertos y SSH ---------- */
function fwdSection(vm){
  const F = vm.forwards||[], live = isLive(vm.state);
  const natNics = (vm.nics||[]).filter(n=>n.type==="nat");
  if (!F.length && !natNics.length) return "";
  const canEdit = natNics.length && canWrite(vm) && (live || isOff(vm.state));
  const why = !natNics.length ? "Necesita un adaptador conectado a NAT" : !canWrite(vm) ? "Solo lectura para tu usuario" : !canEdit ? `En estado «${stLabel(vm.state)}» no se puede cambiar` : "";
  let h = `<div class="sect">Reenvío de puertos${F.length?` (${F.length})`:""}</div>`;
  if (!F.length) h += `<div class="hint" style="margin-top:0">No tiene reglas. Con NAT, la máquina sale a Internet pero desde el PC no se puede entrar en ella: para eso hay que reenviar un puerto del PC (por ejemplo 2222) a uno de la máquina (22 para SSH).</div>`;
  else h += `<ul class="plain">` + F.map((f,i)=>{
    const del = f.via==="nat" && canEdit ? `<button class="btn sm ico" data-fwddel="${vm.uuid}|${i}" title="Quitar esta regla">${I("trash")}</button>` : "";
    return `<li style="align-items:flex-start"><span style="flex:1;min-width:0"><b>${esc(f.name)}</b> <span class="chip" style="color:#9A3412;border-color:#FDBA74;font-size:11px">${esc(f.proto.toUpperCase())}</span><br>
      <span class="mono" style="font-size:12px">${esc(f.hostIP||"todas las IP del PC")}:${f.hostPort} → ${esc(f.guestIP||"máquina")}:${f.guestPort}</span><br>
      <span style="font-size:12px;color:var(--mute)">Adap. ${f.slot} · ${f.via==="nat"?"NAT":"Red NAT «"+esc(f.network)+"»"}</span></span>
      <span style="display:flex;flex-direction:column;gap:4px;align-items:flex-end">
      ${isSSHf(f)?`<button class="btn sm ${live?"pri":""}" data-ssh="${vm.uuid}|${i}" ${live?"":'disabled title="Arranca la máquina primero"'}>${I("terminal")}Abrir SSH</button>`:""}
      ${isWebf(f)?`<button class="btn sm ${live?"pri":""}" data-web="${vm.uuid}|${i}" ${live?`title="${esc(webURL(f))}"`:'disabled title="Arranca la máquina primero"'}>Abrir web</button>`:""}
      ${del}</span></li>`;
  }).join("") + `</ul>`;
  if (fwdDraft && fwdDraft.uuid===vm.uuid) return h + fwdForm(vm);
  const has = s => F.some(f=>f.via==="nat" && (s==="ssh"?isSSHf(f):s==="https"?isWebf(f)&&webURL(f).startsWith("https"):isWebf(f)&&!webURL(f).startsWith("https")));
  h += `<div class="row" style="margin-top:8px;gap:6px;flex-wrap:wrap">` + [["ssh","SSH"],["http","HTTP"],["https","HTTPS"]].map(([s,l])=>
    `<button class="btn sm" data-fwdadd="${s}" ${canEdit?(has(s)?`title="Ya tiene una regla de ${l}; puedes añadir otra"`:`title="Reenviar un puerto libre del PC al ${s==="ssh"?22:s==="http"?80:443} de la máquina"`):`disabled title="${esc(why)}"`}>+ ${l}</button>`).join("") + `</div>`;
  return h;
}

/* ---------- Nueva regla de reenvío ---------- */
function fwdForm(vm){
  const d = fwdDraft, slots = d.slots||[];
  return `<form class="ed" id="fwdForm" style="border:1px solid var(--ink);border-radius:12px;margin-top:10px" onsubmit="return false">
    <label>Nombre de la regla<input type="text" id="fwdName" maxlength="40" value="${esc(d.name)}" autocomplete="off" spellcheck="false"><span class="hint">Letras sin tildes, números, «-» y «_».</span></label>
    <div class="row" style="gap:10px">
      <label style="flex:1">Puerto del PC<input type="number" id="fwdHost" min="1" max="65535" value="${d.hostPort||""}"></label>
      <label style="flex:1">Puerto de la máquina<input type="number" id="fwdGuest" min="1" max="65535" value="${d.guestPort}"></label>
    </div>
    <div id="fwdCheck" class="hint" style="margin-top:0">${d.hostPort?"":"No se ha encontrado un puerto libre cerca: escribe uno."}</div>
    ${slots.length>1?`<label>Adaptador NAT<select id="fwdSlot">${slots.map(s=>`<option value="${s}" ${s===d.slot?"selected":""}>Adaptador ${s}</option>`).join("")}</select></label>`:""}
    <div class="hint" style="margin-top:0">Solo escucha en 127.0.0.1: se entra desde este PC, no desde el resto del aula.${isLive(vm.state)?" Al estar encendida, se aplica al momento.":""}</div>
    <div><div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd" id="fwdPreview">…</div></div>
    <div class="row"><button type="button" class="btn pri" id="fwdSave" disabled>Añadir regla</button><button type="button" class="btn" id="fwdCancel">Cancelar</button></div>
  </form>`;
}
let fwdTimer=null;
function fwdBody(dry){ const d=fwdDraft; return {uuid:d.uuid, action:"add", name:d.name, slot:d.slot, hostPort:+d.hostPort, guestPort:+d.guestPort, dryRun:dry}; }
function fwdPreview(){
  clearTimeout(fwdTimer);
  fwdTimer = setTimeout(async ()=>{
    try{
      const d=fwdDraft; if (!d) return;
      const j = await api("/api/forward", fwdBody(true));
      const p=$("#fwdPreview"), k=$("#fwdCheck"); if (!p || fwdDraft!==d) return;
      p.textContent = j.ok ? j.commands.map(x=>x.cmd).join("\n") : "(no se puede añadir)";
      p.style.color = j.ok ? "" : "#FCA5A5";
      if (k){ k.textContent = j.ok ? `✓ Puerto ${d.hostPort} del PC libre` : "⚠ "+j.error; k.style.color = j.ok ? "var(--ok)" : "var(--err)"; }
      $("#fwdSave").disabled = !j.ok;
    }catch(e){}
  }, 250);
}
async function startFwd(vm, service){
  const j = await apiSafe("/api/forward", {uuid:vm.uuid, action:"suggest", service});
  if (!j.ok){ toast(j.error, true); return; }
  if (!j.slots.length){ toast("La máquina no tiene ningún adaptador en NAT", true); return; }
  fwdDraft = {uuid:vm.uuid, name:j.name, hostPort:j.hostPort||"", guestPort:j.guestPort, slot:j.slots[0], slots:j.slots};
  renderInspector(); fwdPreview();
  const f=$("#fwdHost"); if (f) f.focus({preventScroll:true});
  $("#fwdForm")?.scrollIntoView({block:"nearest"});
}
async function saveFwd(){
  if (!fwdDraft) return;
  $("#fwdSave").disabled = true;
  const j = await apiSafe("/api/forward", fwdBody(false));
  logCommands(j);
  if (!j.ok){ toast(j.error, true); $("#fwdSave").disabled=false; return; }
  toast(`Regla «${fwdDraft.name}» añadida: puerto ${fwdDraft.hostPort} del PC → ${fwdDraft.guestPort} de la máquina`);
  fwdDraft=null; await loadDetails();
}
async function delFwd(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid), f = vm && vm.forwards[idx]; if (!f) return;
  const body = {uuid, action:"remove", name:f.name, slot:f.slot};
  const pv = await apiSafe("/api/forward", {...body, dryRun:true});
  if (!pv.ok){ toast(pv.error, true); return; }
  if (!confirm(`¿Quitar la regla «${f.name}» (puerto ${f.hostPort} del PC → ${f.guestPort} de la máquina)?\n\nSe ejecutará:\n${pv.commands.map(x=>x.cmd).join("\n")}`)) return;
  const j = await apiSafe("/api/forward", body);
  logCommands(j);
  if (!j.ok){ toast(j.error, true); return; }
  toast(`Regla «${f.name}» quitada`); await loadDetails();
}
$("#insp").addEventListener("input", e=>{
  if (!fwdDraft || !e.target.closest("#fwdForm")) return;
  fwdDraft.name=$("#fwdName").value.trim(); fwdDraft.hostPort=$("#fwdHost").value; fwdDraft.guestPort=$("#fwdGuest").value;
  const s=$("#fwdSlot"); if (s) fwdDraft.slot=+s.value;
  $("#fwdSave").disabled = true; fwdPreview();
});
async function openSSH(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid); if (!vm) return;
  const f = vm.forwards[idx];
  const info = await apiSafe("/api/ssh?uuid="+uuid);
  if (!info.ok){ toast(info.error, true); return; }
  if (!info.ssh){ toast("No está instalado el cliente SSH de Windows: Configuración → Aplicaciones → Características opcionales → «Cliente OpenSSH»", true); return; }
  const host = (f.hostIP && f.hostIP!=="0.0.0.0") ? f.hostIP : "127.0.0.1";
  const md = openModal("sshModal", `<form class="body" id="sshForm" autocomplete="off">
    <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("terminal")}SSH a «${esc(vm.name)}»</h3>
    <div class="sub" style="margin-bottom:12px"><span class="mono">${esc(host)}:${f.hostPort}</span> → puerto ${f.guestPort} de la máquina · se abrirá en ${esc(info.terminal)}</div>
    <label style="display:grid;gap:4px;font-size:12.5px;font-weight:600;color:var(--ink2);margin-bottom:10px">Usuario
      <input type="text" id="sshUser" value="${esc(info.user||"")}" placeholder="por ejemplo, alumno" spellcheck="false" style="padding:8px 10px;border:1px solid var(--line2);border-radius:8px;font-weight:400"></label>
    <label style="display:grid;gap:4px;font-size:12.5px;font-weight:600;color:var(--ink2)">Contraseña
      <span style="display:flex;gap:6px"><input type="password" id="sshPass" placeholder="${info.hasPassword?"(guardada: déjala vacía para usarla)":""}" style="flex:1;padding:8px 10px;border:1px solid var(--line2);border-radius:8px;font-weight:400"><button type="button" class="btn ico" id="sshEye" title="Mostrar u ocultar">${I("eye")}</button></span></label>
    <label class="ck" style="display:flex;gap:8px;align-items:center;margin-top:10px;font-size:13px"><input type="checkbox" id="sshRem" checked> Recordar usuario y contraseña para esta máquina</label>
    <div class="hint">La contraseña se guarda cifrada para tu usuario de Windows${info.when?` · último acceso ${esc(fmtWhen(info.when))}`:""}.${info.hasPassword||info.user?' <a href="#" id="sshForget">Olvidar datos guardados</a>':""}</div>
    <div class="row" style="margin-top:16px;justify-content:flex-end"><button type="button" class="btn" id="sshNo">Cancelar</button><button type="submit" class="btn pri" id="sshGo">Conectar</button></div>
  </form>`, 'style="max-width:460px"');
  if (!md) return;
  const {el:m, close} = md;
  (info.user ? $("#sshPass") : $("#sshUser")).focus({preventScroll:true});
  m.addEventListener("click", async e=>{
    if (e.target.id==="sshNo") close();
    else if (e.target.id==="sshEye"){ const p=$("#sshPass"); p.type = p.type==="password"?"text":"password"; }
    else if (e.target.id==="sshForget"){ e.preventDefault(); await api("/api/ssh",{uuid, forget:true}); toast("Datos SSH olvidados"); close(); }
  });
  $("#sshForm").onsubmit = async e=>{
    e.preventDefault();
    const user=$("#sshUser").value.trim(); if (!user){ toast("Escribe el usuario", true); return; }
    if (!$("#sshPass").value && !info.hasPassword && !confirm("No has escrito la contraseña: la tendrás que escribir en la ventana de SSH. ¿Continuar?")) return;
    $("#sshGo").disabled = true;
    const j = await apiSafe("/api/ssh", {uuid, host, port:f.hostPort, guestPort:f.guestPort, user, password:$("#sshPass").value, remember:$("#sshRem").checked});
    if (!j.ok){ toast(j.error, true); $("#sshGo").disabled=false; return; }
    logCommands({commands:[{cmd:j.cmd, ok:true, output:""}]});
    close();
    toast((j.how==="tab" ? "SSH abierto en una pestaña de Windows Terminal" : "SSH abierto en una ventana de PowerShell") + (j.clipboard ? " · contraseña copiada al portapapeles (pégala con clic derecho)" : ""));
  };
}
$("#insp").addEventListener("click", e=>{
  const b=e.target.closest("[data-ssh]"); if (b){ const [u,i]=b.dataset.ssh.split("|"); openSSH(u, +i); return; }
  const w=e.target.closest("[data-web]"); if (w){ const [u,i]=w.dataset.web.split("|"); openWeb(u, +i); return; }
  const a=e.target.closest("[data-fwdadd]"); if (a){ const n=nodeById.get(sel); if (n && n.vm) startFwd(n.vm, a.dataset.fwdadd); return; }
  const d=e.target.closest("[data-fwddel]"); if (d){ const [u,i]=d.dataset.fwddel.split("|"); delFwd(u, +i); return; }
  if (e.target.id==="fwdSave"){ saveFwd(); return; }
  if (e.target.id==="fwdCancel"){ fwdDraft=null; renderInspector(); }
});

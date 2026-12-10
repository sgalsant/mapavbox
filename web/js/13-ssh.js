// MapaVBox · Reenvío de puertos y sesiones SSH.
"use strict";

/* ---------- Reenvío de puertos y SSH ---------- */
function fwdSection(vm){
  const F = vm.forwards||[], live = isLive(vm.state);
  const natNics = (vm.nics||[]).filter(n=>n.type==="nat");
  if (!F.length) return natNics.length ? `<div class="sect">Reenvío de puertos</div><div class="hint" style="margin-top:0">No tiene reglas. Con NAT, para entrar desde el PC (por ejemplo por SSH) hay que reenviar un puerto, como 2222 → 22, en Configuración → Red → Avanzadas → Reenvío de puertos.</div>` : "";
  return `<div class="sect">Reenvío de puertos (${F.length})</div><ul class="plain">` + F.map((f,i)=>{
    const ssh = isSSHf(f);
    return `<li style="align-items:flex-start"><span style="flex:1;min-width:0"><b>${esc(f.name)}</b> <span class="chip" style="color:#9A3412;border-color:#FDBA74;font-size:11px">${esc(f.proto.toUpperCase())}</span><br>
      <span class="mono" style="font-size:12px">${esc(f.hostIP||"127.0.0.1")}:${f.hostPort} → ${esc(f.guestIP||"máquina")}:${f.guestPort}</span><br>
      <span style="font-size:12px;color:var(--mute)">Adap. ${f.slot} · ${f.via==="nat"?"NAT":"Red NAT «"+esc(f.network)+"»"}</span></span>
      ${ssh?`<button class="btn sm ${live?"pri":""}" data-ssh="${vm.uuid}|${i}" ${live?"":'disabled title="Arranca la máquina primero"'}>${I("terminal")}Abrir SSH</button>`:""}</li>`;
  }).join("") + `</ul>`;
}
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

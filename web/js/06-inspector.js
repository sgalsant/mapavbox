// MapaVBox · Panel derecho: máquina, red, tarjetas y formularios de edición.
"use strict";

/* ---------- Inspector ---------- */
function typeBadge(t){ const c=(T[t]||T.generic).color; return `<span class="chip" style="color:${c};border-color:${c}55;background:${c}12">${esc((T[t]||{label:t}).label)}</span>`; }
function renderInspector(){
  const el=$("#insp");
  if (sel==="host"){ el.innerHTML = hostPanel(); return; }
  if (sel==="settings"){ settingsPanel(); return; }
  if (sel && sel.startsWith("bak:")){ const u=sel.slice(4), it=vmList.find(v=>v.uuid===u);
    el.innerHTML = `<h3>${esc(it?it.name:"Máquina")}</h3><div class="sub">${it&&it.inaccessible?'<span class="lockb">${I("alert")}Inaccesible</span>':""}</div>`+
      (it&&it.inaccessible?`<div class="note red">VirtualBox no puede leer el archivo de configuración (.vbox) de esta máquina: puede estar dañado o haberse movido. Si se estropeó al hacer un cambio, restaura la copia anterior.</div>`:"")+
      `<div class="sect">Copias de seguridad</div><div id="bakList" data-uuid="${u}">Cargando…</div>`;
    loadBackups(u, null); return; }
  if (!sel){ el.innerHTML = helpPanel(); return; }
  const n = nodeById.get(sel);
  if (!n){ sel=null; el.innerHTML = helpPanel(); return; }
  el.innerHTML = n.kind==="vm" ? vmPanel(n.vm) + `<div class="sect">Copias de seguridad</div><div id="bakList" data-uuid="${n.vm.uuid}"><span class="sub">Cargando…</span></div>` : netPanel(n);
  if (n.kind==="vm"){ hwHints(); if (hwDraft && hwDraft.uuid===n.vm.uuid) hwUpdate("cpus"); loadBackups(n.vm.uuid, n.vm); }
  if (editing) wireForm();
  // Llevar la vista a la tarjeta recién añadida (una sola vez)
  const fc = el.querySelector(".nic.fresh");
  if (fc && !fresh.scrolled){ fresh.scrolled = true; fc.scrollIntoView({block:"center", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth"}); }
}
function helpPanel(){
  return `<h3>Cómo leer el mapa</h3><div class="sub">Cada caja blanca es una máquina virtual; cada píldora de color, una red. Las líneas son las tarjetas de red (Adaptador 1, 2…).</div>
  <div class="note blue">Pulsa una máquina para ver y <b>editar sus tarjetas de red</b>, o pulsa una red para ver quién está conectado. Arrastra para mover; rueda del ratón para acercar. <b>Doble clic</b> en una máquina para ver su ventana (si está apagada, pregunta si quieres iniciarla).</div>
  <div class="note ic">${I("plug")}<div><b>Conectar arrastrando:</b> arrastra el <b>+</b> de una máquina apagada hasta una red, hasta otra máquina para unirlas con una red interna, o a un hueco vacío para elegir el tipo de red (NAT, puente, red interna…). Para cambiar de red un adaptador, arrastra su etiqueta «Adap. N» hasta otra red.</div></div>
  <div class="note ic">${I("life")}<div>Antes de cada cambio, MapaVBox guarda una <b>copia del archivo .vbox</b> de la máquina. Si algo sale mal, ábrela y pulsa «Restaurar» en «Copias de seguridad».</div></div>
  <div class="sect">Tipos de conexión de VirtualBox</div>
  <div class="typegrid">${["nat","natnetwork","intnet","bridged","hostonly","null"].map(t=>`<div class="ty"><i style="background:${T[t].color}"></i><div><b>${T[t].label}</b>${esc(T[t].desc)}</div></div>`).join("")}</div>
  ${userHelp()}
  <div class="sect">Pregunta clave</div>
  <div class="note">¿Estas dos máquinas se ven? Solo si hay una <b>misma red</b> (misma píldora) que las una, y además sus IPs están en la misma subred. Si entre ellas hay otra máquina conectada a las dos redes, esa máquina tiene que hacer de <b>router</b>.</div>`;
}
function vmPanel(vm){
  const off=isOff(vm.state), live=isLive(vm.state);
  const vw = warnings.filter(w=>w.nodes.includes("vm:"+vm.uuid) || w.fixes.some(f=>f.uuid===vm.uuid));
  const act = vm.nics.filter(n=>n.type!=="none");
  const free = vm.nics.filter(n=>n.type==="none").map(n=>n.slot);
  const ro = !canWrite(vm);
  let h = `<h3>${esc(vm.name)}</h3><div class="sub"><span class="chip" style="color:${stColor(vm.state)};border-color:${stColor(vm.state)}55">${esc(stLabel(vm.state))}</span> ${esc(osShort(vm.osType))}${ro?'<span class="lockb">${I("lock")}Solo lectura</span>':""}</div>`;
  h += infoEdit && infoEdit.uuid===vm.uuid ? infoForm(vm) :
    (vm.description ? `<div class="desc">${esc(vm.description)}</div>` : "") +
    `<button class="btn sm" id="infoEditBtn" style="margin-top:${vm.description?0:8}px" ${isOff(vm.state)&&!ro?"":"disabled"} title="${ro?"Solo lectura para tu usuario":!isOff(vm.state)?"Apaga la máquina para cambiar el nombre o la descripción":"Cambiar el nombre y la descripción"}">${I("pencil")}${vm.description?"Nombre y descripción":"Renombrar / añadir descripción"}</button>`;
  if (ro) h += `<div class="note red"><b>Tu usuario${me?" «"+esc(me.name)+"»":""} no puede modificar esta máquina</b>: ${esc(vm.readOnlyWhy||"sin permiso de escritura")}.<br><span class="mono" style="font-size:11.5px">${esc(vm.folder||"")}</span><br>Puedes verla${(vm.disksBlocked||[]).length?"":" y encenderla/apagarla"}, pero no cambiar su red ni su hardware. Solución: que el profesor dé permiso de escritura a tu usuario en esa carpeta, o importar la máquina con tu usuario.</div>`;
  h += powerSection(vm);
  if (live) h += `<div class="note amber">Está <b>encendida</b>: puedes cambiar a qué red va cada tarjeta y conectar/desconectar el cable al momento. Para añadir o quitar tarjetas, cambiar el modelo o la MAC, apágala.</div>`;
  else if (!off) h += `<div class="note amber">En estado «${esc(stLabel(vm.state))}» VirtualBox no deja cambiar la red. Arráncala o descarta el estado guardado.</div>`;
  if (live && !vm.guestInfo) h += `<div class="note">No veo sus IPs: instala las <b>Guest Additions</b> en la máquina para que aparezcan.</div>`;
  if (vw.length) h += `<div class="sect">Avisos</div>` + vw.map(w=>`<div class="rv" style="cursor:default"><span class="lvl ${w.level}">${w.level==="info"?"i":"!"}</span><div class="tx">${esc(w.text)}</div></div>`).join("");
  h += fwdSection(vm);
  h += hwSection(vm);
  h += `<div class="sect">Tarjetas de red (${act.length})</div>`;
  for (const n of act) h += nicCard(vm, n);
  if (editing && editing.isNew && editing.uuid===vm.uuid) h += nicCard(vm, {slot:editing.slot, type:"none"}, true);
  else h += `<button class="btn" id="addNic" ${off&&free.length&&!ro?"":"disabled"} title="${ro?"Solo lectura para tu usuario":!off?"Apaga la máquina para añadir tarjetas":!free.length?"No quedan huecos libres":""}">${I("plus")}Añadir tarjeta de red</button>`;
  return h;
}
function nicCard(vm, n, isNew){
  const ed = editing && editing.uuid===vm.uuid && editing.slot===n.slot;
  const col = isNew? "#0F172A" : (T[n.type]||T.generic).color;
  const fr = !isNew && isFreshCard(vm.uuid, n.slot);
  let h = `<div class="nic ${ed?"editing":""} ${fr?"fresh":""}"><div class="nichead" style="border-left-color:${col}"><span class="t">Adaptador ${n.slot}</span>${isNew?'<span class="chip" style="color:#0F172A;border-color:#CBD5E1">Nueva</span>':typeBadge(n.type)}${fr?'<span class="chip freshchip">Recién añadida</span>':""}<span class="sp"></span>`+
    (!isNew && !ed ? `<button class="btn sm" data-edit="${n.slot}" ${(isOff(vm.state)||isLive(vm.state)) && canWrite(vm)?"":"disabled"} ${canWrite(vm)?"":'title="Solo lectura para tu usuario"'}>Editar</button>`:"")+`</div>`;
  if (!isNew){
    h += `<dl class="kv">`;
    if (n.network) h += `<dt>${n.type==="bridged"?"Tarjeta física":n.type==="hostonly"?"Adaptador":"Red"}</dt><dd><b>${esc(n.network)}</b></dd>`;
    if (n.type==="nat") h += `<dt>Red</dt><dd>Privada de esta tarjeta</dd>`;
    h += `<dt>IP</dt><dd class="mono">${n.guestIP? esc(n.guestIP)+(n.guestMask?" / "+esc(n.guestMask):"") : '<span style="color:var(--mute)">'+(isLive(vm.state)?"desconocida":"—")+'</span>'}</dd>`;
    h += `<dt>MAC</dt><dd class="mono">${fmtMAC(n.mac)}</dd><dt>Modelo</dt><dd>${esc((NIC_MODELS.find(m=>m[0]===n.nicType)||[0,n.nicType||"—"])[1])}</dd>`;
    h += `<dt>Cable</dt><dd>${n.cable?"Conectado":'<b style="color:var(--warn)">Desconectado</b>'}</dd></dl>`;
  }
  if (ed) h += editForm(vm, n, isNew);
  return h + `</div>`;
}
function optionsFor(type, current){
  const h=data.host||{};
  if (type==="bridged") return (h.bridged||[]).map(b=>[b.name, b.name+(b.ip&&b.ip!=="0.0.0.0"?" — "+b.ip:"")+(b.status&&b.status!=="Up"?" (sin conexión)":"")]);
  if (type==="hostonly") return (h.hostonly||[]).map(b=>[b.name, b.name+(b.ip?" — "+b.ip:"")]);
  if (type==="natnetwork") return (h.natnets||[]).map(b=>[b.name, b.name+(b.cidr?" — "+b.cidr:"")+(b.enabled?"":" (deshabilitada)")]);
  return [];
}
function knownIntnets(){
  const s=new Set(data.host.intnets||[]); for (const vm of data.vms) for (const n of vm.nics||[]) if (n.type==="intnet"&&n.network) s.add(n.network);
  if (!s.size) s.add("intnet"); return [...s].sort();
}
// Redes internas que existen de verdad (sin el «intnet» de reserva de knownIntnets).
function realIntnets(){
  const s=new Set(data.host.intnets||[]); for (const vm of data.vms) for (const n of vm.nics||[]) if (n.type==="intnet"&&n.network) s.add(n.network);
  return [...s].sort();
}
// Selector de red interna: lista desplegable de las que ya existen y «Nueva…»,
// que muestra un campo para escribir el nombre. (Un <datalist> no sirve: el
// navegador solo sugiere las que coinciden con lo ya escrito y parece vacío.)
function intnetPicker(id, value){
  const known = realIntnets(), isNew = !known.includes(value);
  return `<select id="${id}Sel">${known.map(x=>`<option value="${esc(x)}" ${x===value?"selected":""}>${esc(x)}</option>`).join("")}`+
    `<option value="__new" ${isNew?"selected":""}>＋ Nueva red interna…</option></select>`+
    `<input type="text" id="${id}" value="${esc(value)}" autocomplete="off" spellcheck="false" placeholder="Nombre de la red interna nueva" style="display:${isNew?"":"none"};margin-top:6px">`+
    `<span class="hint" id="${id}Warn" style="color:var(--warn)"></span>`;
}
// onChange(nombre, válido): válido es false si el nombre está vacío.
function wireIntnetPicker(id, onChange){
  const s=$("#"+id+"Sel"), t=$("#"+id), w=$("#"+id+"Warn"); if (!s || !t) return;
  const update = ()=>{
    const n=t.value.trim(), known=realIntnets(), ex=known.find(x=>x!==n && x.toLowerCase()===n.toLowerCase());
    if (w) w.textContent = !n ? "Escribe el nombre de la red interna." : ex ? `Ya existe «${ex}»: «${n}» sería OTRA red distinta (VirtualBox distingue mayúsculas).` : "";
    onChange(n, !!n);
  };
  s.onchange = ()=>{
    if (s.value==="__new"){ t.style.display=""; if (realIntnets().includes(t.value)) t.value=uniqueIntnet(); t.focus(); t.select(); }
    else { t.style.display="none"; t.value=s.value; }
    update();
  };
  t.oninput = update; t.onchange = null;
  update();
}
function editForm(vm, n, isNew){
  const live=isLive(vm.state), pf=editing.prefill||{};
  const type = editing.type || pf.type || (isNew? "intnet" : n.type);
  let net = editing.network ?? pf.network ?? (type===n.type? n.network : "");
  const opts = optionsFor(type);
  if ((type==="bridged"||type==="hostonly"||type==="natnetwork") && !opts.some(o=>o[0]===net)){ if (!net || type!=="natnetwork") net = opts[0]?.[0] || net; }
  if (type==="intnet" && !net) net = knownIntnets()[0];
  editing.type=type; editing.network=net;
  const model = editing.nicType ?? (isNew? "82540EM" : n.nicType);
  const cable = editing.cable ?? (isNew? true : n.cable);
  let h = `<form class="ed" id="edForm"><label>Conectado a<select id="fType">${EDIT_TYPES.map(t=>`<option value="${t}" ${t===type?"selected":""}>${T[t].label}</option>`).join("")}</select><span class="hint">${esc(T[type].desc)}</span></label>`;
  if (type==="intnet") h += `<label>Red interna${intnetPicker("fNet", net)}<span class="hint">Elige una que ya existe para conectarla con esas máquinas, o crea una nueva. Las máquinas se ven solo si el nombre es idéntico (distingue mayúsculas).</span></label>`;
  if (type==="bridged"||type==="hostonly"||type==="natnetwork"){
    h += `<label>${type==="bridged"?"Tarjeta física del PC":type==="hostonly"?"Adaptador solo-anfitrión":"Red NAT"}<select id="fNet">${opts.map(o=>`<option value="${esc(o[0])}" ${o[0]===net?"selected":""}>${esc(o[1])}</option>`).join("")}`+
      (net && !opts.some(o=>o[0]===net) ? `<option value="${esc(net)}" selected>${esc(net)} (no existe)</option>`:"")+
      (type==="natnetwork"?`<option value="__new">＋ Crear una Red NAT nueva…</option>`:"")+`</select>`+
      (!opts.length? `<span class="hint" style="color:var(--err)">No hay ninguna en este PC${type==="natnetwork"?": crea una abajo.":type==="hostonly"?". Crear adaptadores solo-anfitrión requiere permisos de administrador: pídeselo al profesor.":"."}</span>`:"")+`</label>`;
    if (type==="natnetwork") h += `<div id="newNat" style="display:${editing.newNat||!opts.length?"grid":"none"};gap:6px;border:1px dashed var(--line2);border-radius:8px;padding:8px">
      <label>Nombre<input type="text" id="nnName" value="${esc(editing.nnName||"RedNAT"+((data.host.natnets||[]).length+1))}"></label>
      <label>Red (CIDR)<input type="text" id="nnCidr" value="${esc(editing.nnCidr||"10.0."+(10+(data.host.natnets||[]).length*10)+".0/24")}"></label>
      <label class="ck"><input type="checkbox" id="nnDhcp" checked> Con servidor DHCP</label>
      <button type="button" class="btn sm" id="nnCreate">Crear Red NAT</button></div>`;
  }
  if (type!=="null"){
    h += `<label>Modelo de tarjeta<select id="fModel" ${live?"disabled":""}>${NIC_MODELS.map(m=>`<option value="${m[0]}" ${m[0]===model?"selected":""}>${m[1]}</option>`).join("")}</select></label>`;
  }
  h += `<label class="ck"><input type="checkbox" id="fCable" ${cable?"checked":""}> Cable conectado</label>`;
  if (!isNew) h += `<label class="ck"><input type="checkbox" id="fMac" ${editing.newMac?"checked":""} ${live?"disabled":""}> Generar una MAC nueva <span class="mono" style="color:var(--mute)">(ahora ${fmtMAC(n.mac)})</span></label>`;
  if (isNew && n.slot>4) h += `<div class="hint" style="color:var(--warn)">Será el adaptador ${n.slot}: funciona, pero la ventana de Configuración de VirtualBox solo muestra los adaptadores 1 a 4.</div>`;
  h += `<div><div class="hint" style="margin-bottom:4px">Se ejecutará:</div><div class="cmd" id="preview">…</div></div>`;
  h += `<div class="row"><button type="submit" class="btn pri">${isNew?"Añadir tarjeta":"Aplicar"}</button><button type="button" class="btn" id="fCancel">Cancelar</button>`+
       (!isNew && isOff(vm.state) ? `<span style="flex:1"></span><button type="button" class="btn dan" id="fRemove">Quitar tarjeta</button>`:"")+`</div></form>`;
  return h;
}
function currentChange(dry){
  const vm = data.vms.find(v=>v.uuid===editing.uuid);
  return {uuid:vm.uuid, slot:editing.slot, type:editing.type, network:editing.network||"", nicType: $("#fModel")? $("#fModel").value : "",
          cable: $("#fCable").checked, newMac: $("#fMac")? $("#fMac").checked : false, dryRun:!!dry};
}
const schedulePreview = debounce(()=>preview(), 180);
async function preview(){
  const p=$("#preview"); if (!p) return;
  if (editing.type==="natnetwork" && editing.network==="__new"){ p.textContent="(crea primero la Red NAT)"; return; }
  try{ const j=await api("/api/nic", currentChange(true));
    if (!$("#preview")) return;
    p.textContent = j.ok ? (j.commands.length? j.commands.map(c=>c.cmd).join("\n") : "(nada que cambiar)") : "⚠ "+j.error;
    p.style.color = j.ok ? "" : "#FCA5A5";
  }catch(e){ p.textContent="—"; }
}
function wireForm(){
  const f=$("#edForm"); if (!f) return;
  const keep = ()=>{ editing.nicType=$("#fModel")?.value ?? editing.nicType; editing.cable=$("#fCable").checked; editing.newMac=$("#fMac")?.checked; };
  $("#fType").onchange = e=>{ keep(); editing.type=e.target.value; editing.network=undefined; editing.prefill=null; editing.newNat=false; renderInspector(); };
  const fn=$("#fNet");
  if (fn && fn.tagName==="SELECT"){ // puente, solo-anfitrión y Red NAT (la red interna tiene su propio selector)
    const h = e=>{ if (e.target.value==="__new"){ editing.newNat=true; $("#newNat").style.display="grid"; editing.network="__new"; } else { editing.network=e.target.value; } schedulePreview(); };
    fn.oninput=h; fn.onchange=h; }
  const sub=f.querySelector("button[type=submit]");
  wireIntnetPicker("fNet", (v, ok)=>{ editing.network=v; sub.disabled=!ok; schedulePreview(); });
  ["#fModel","#fCable","#fMac"].forEach(s=>{ const x=$(s); if (x) x.onchange=()=>{ keep(); schedulePreview(); }; });
  $("#fCancel").onclick = ()=>{ editing=null; renderInspector(); };
  const rm=$("#fRemove");
  if (rm) rm.onclick = async ()=>{
    if (!confirm(`¿Quitar el adaptador ${editing.slot}? La máquina perderá esa tarjeta de red.`)) return;
    const vm=data.vms.find(v=>v.uuid===editing.uuid);
    if (await applyNic({uuid:vm.uuid, slot:editing.slot, type:"none", network:"", nicType:"", cable:false, newMac:false})){ editing=null; await loadDetails(); }
  };
  const nc=$("#nnCreate");
  if (nc) nc.onclick = async ()=>{
    editing.nnName=$("#nnName").value; editing.nnCidr=$("#nnCidr").value; keep();
    const j = await api("/api/natnetwork", {name:$("#nnName").value, cidr:$("#nnCidr").value, dhcp:$("#nnDhcp").checked});
    logCommands(j);
    if (!j.ok){ toast(j.error, true); return; }
    toast("Red NAT creada"); editing.network=$("#nnName").value.trim(); editing.newNat=false;
    await loadDetails(); renderInspector();
  };
  f.onsubmit = async e=>{
    e.preventDefault();
    if (editing.type==="natnetwork" && editing.network==="__new"){ toast("Crea primero la Red NAT o elige una existente", true); return; }
    const btn=f.querySelector("button[type=submit]"); btn.disabled=true;
    const c = currentChange(false), dropAt = editing.dropAt;
    // Tarjeta creada soltando en vacío: su red aparece donde se soltó (si no estaba ya en el mapa).
    // Se coloca antes de aplicar, por si un refresco en vivo redibuja el mapa entretanto.
    const vm = data.vms.find(v=>v.uuid===c.uuid);
    const nid = dropAt && vm && c.type!=="null" ? netIdOf(vm, {type:c.type, network:c.network, slot:c.slot}) : null;
    const placed = nid && !pos[nid]; if (placed) pos[nid]={x:dropAt.x, y:dropAt.y};
    const ok = await applyNic(c);
    btn.disabled=false;
    if (!ok){ if (placed) delete pos[nid]; return; }
    editing=null; await loadDetails(); if (placed) savePos();
  };
  schedulePreview();
}
function netPanel(n){
  const ty=T[n.type]||T.generic, h0=data.host||{};
  const conn = edges.filter(e=>e.b===n.id);
  let h = `<div style="font-size:11.5px;font-weight:700;letter-spacing:1.2px;color:${ty.color}">${esc(ty.short)}</div><h3>${n.type==="nat"?"NAT de «"+esc(n.owner.name)+"» (adap. "+n.ownerSlot+")":esc(n.name)}</h3>`;
  h += `<div class="note">${esc(ty.desc)}</div>`;
  if (isMissing(n)) h += `<div class="note amber"><b>No existe en este PC.</b> ${n.type==="natnetwork"?"Crea la Red NAT o cambia la tarjeta a otra red.":"Cambia la tarjeta a un adaptador que exista aquí."}</div>`;
  const info=[];
  if (n.type==="natnetwork"){ const x=(h0.natnets||[]).find(a=>a.name===n.name); if (x) info.push(["Red",x.cidr],["DHCP",x.dhcp?"Sí":"No"],["Estado",x.enabled?"Habilitada":"Deshabilitada"]); }
  if (n.type==="bridged"){ const x=(h0.bridged||[]).find(a=>a.name===n.name); if (x) info.push(["IP del PC",x.ip||"—"],["Estado",x.status||"—"],["Wi-Fi",x.wireless?"Sí (puede dar problemas con DHCP)":"No"]); }
  if (n.type==="hostonly"){ const x=(h0.hostonly||[]).find(a=>a.name===n.name); if (x) info.push(["IP del PC",(x.ip||"—")+(x.mask?" / "+x.mask:"")]); }
  if (n.type==="nat") info.push(["Red típica","10.0.2.0/24 · puerta 10.0.2.2 · DNS 10.0.2.3"],["Desde fuera","Solo con reenvío de puertos"]);
  if (info.length) h += `<dl class="kv" style="padding-left:0">${info.map(([k,v])=>`<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join("")}</dl>`;
  h += `<div class="sect">Conectadas (${conn.length})</div><ul class="plain">${conn.map(e=>`<li><span class="dot ${e.vm.state==="running"?"running":""}"></span><a href="#" data-go="vm:${e.vm.uuid}" style="color:var(--ink);font-weight:600">${esc(e.vm.name)}</a><span style="color:var(--mute)">adap. ${e.nic.slot}</span><span class="sp" style="flex:1"></span><span class="mono">${esc(e.nic.guestIP||"")}</span></li>`).join("")}</ul>`;
  if (n.type!=="nat"){
    const cands = data.vms.filter(v=>isOff(v.state) && canWrite(v) && v.nics.some(x=>x.type==="none"));
    h += `<div class="sect">Conectar otra máquina aquí</div>` + (cands.length ? `<div class="row"><select id="joinVm" style="flex:1;padding:7px;border:1px solid var(--line2);border-radius:8px">${cands.map(v=>`<option value="${v.uuid}">${esc(v.name)}</option>`).join("")}</select><button class="btn" id="joinBtn">Añadir tarjeta</button></div><div class="sub" style="font-size:12px;margin-top:6px">Solo aparecen máquinas apagadas, con huecos libres y que tu usuario puede modificar.</div>`
      : `<div class="sub">No hay máquinas apagadas con huecos libres entre las seleccionadas.</div>`);
  }
  return h;
}
$("#insp").addEventListener("click", e=>{
  const pb=e.target.closest("[data-power]"); if (pb && pb.dataset.power==="focus"){ focusVM(pb.dataset.uuid); return; }
  if (pb){ doPower(pb.dataset.uuid, pb.dataset.power, pb); return; }
  const stp=e.target.closest("[data-step]"); if (stp){ const [k,d]=stp.dataset.step.split(":"); const inp = k==="cpus"? $("#hwCpus") : $("#hwMem"); inp.value = (+inp.value||0) + (+d); hwUpdate(k==="cpus"?"cpus":"mem"); return; }
  if (e.target.id==="hwSave"){ saveHW(); return; }
  if (e.target.id==="infoEditBtn"){ const vm=nodeById.get(sel).vm; infoEdit={uuid:vm.uuid, name:vm.name, description:vm.description||""}; renderInspector(); const f=$("#infName"); if (f){ f.focus(); f.select(); } return; }
  if (e.target.id==="infCancel"){ infoEdit=null; renderInspector(); return; }
  if (e.target.id==="infSave"){ saveInfo(); return; }
  if (e.target.id==="hwCancel"){ hwDraft=null; renderInspector(); return; }
  const go=e.target.closest("[data-go]"); if (go){ e.preventDefault(); sel=go.dataset.go; editing=null; renderGraph(); renderInspector(); return; }
  const eb=e.target.closest("[data-edit]");
  if (eb){ const vm=nodeById.get(sel).vm; editing={uuid:vm.uuid, slot:+eb.dataset.edit, isNew:false}; renderInspector(); return; }
  if (e.target.id==="addNic"){ const vm=nodeById.get(sel).vm; const free=vm.nics.find(n=>n.type==="none"); if (free){ editing={uuid:vm.uuid, slot:free.slot, isNew:true}; renderInspector(); } return; }
  if (e.target.id==="joinBtn"){ const n=nodeById.get(sel); const vm=data.vms.find(v=>v.uuid===$("#joinVm").value); const free=vm.nics.find(x=>x.type==="none");
    sel="vm:"+vm.uuid; editing={uuid:vm.uuid, slot:free.slot, isNew:true, prefill:{type:n.type, network:n.name}}; renderGraph(); renderInspector(); }
});

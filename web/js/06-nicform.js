// MapaVBox · Formulario reutilizable de tarjeta de red (panel derecho y diálogos).
"use strict";

/* ---------- Formulario de tarjeta de red ----------
   El estado vive en un objeto «st» que sobrevive a los redibujados:
     {type, network, nicType, cable, newMac, newNat, nnName, nnCidr}
   Opciones «o»: {isNew, live, cur (tarjeta actual o null), types (tipos permitidos), onChange}
   Los campos se buscan dentro de su contenedor (data-f="…"), así puede haber
   varios formularios a la vez (panel derecho y diálogo). */

let nicFormSeq = 0;

function uniqueIntnet(){ const used=new Set(knownIntnets().map(x=>x.toLowerCase())); let i=1; while (used.has("red"+i)) i++; return "red"+i; }  // primer nombre libre: red1, red2…

// Estado inicial: el de la tarjeta actual, o valores por defecto para una nueva.
function nicState(cur, prefill){
  prefill = prefill || {};
  if (!cur || cur.type==="none")
    return {type: prefill.type || "intnet", network: prefill.network ?? "", nicType:"82540EM", cable:true, newMac:false};
  return {type: prefill.type || cur.type, network: prefill.network ?? cur.network, nicType: cur.nicType, cable: cur.cable, newMac:false};
}

// Nombre de red interna que solo se diferencia en mayúsculas/espacios de otro existente.
function similarIntnet(name){
  const norm = s => (s||"").toLowerCase().replace(/[\s_\-]/g,"");
  return knownIntnets().find(x=>x!==name && norm(x)===norm(name));
}

function nicFormHTML(st, o){
  const types = o.types || EDIT_TYPES;
  if (!types.includes(st.type)) { st.type = types[0]; st.network = ""; }
  const type = st.type, opts = optionsFor(type), seq = ++nicFormSeq;
  let net = st.network;
  if ((type==="bridged"||type==="hostonly"||type==="natnetwork") && net!=="__new" && !opts.some(x=>x[0]===net)){ if (!net || type!=="natnetwork") net = opts[0]?.[0] || net; }
  const known = realIntnets();
  if (type==="intnet" && !net) net = o.suggestNew || !known.length ? uniqueIntnet() : known[0];
  st.network = net;
  // Red interna: lista desplegable con las que existen y «Nueva…», que muestra el campo del nombre.
  // (Un <datalist> no sirve: el navegador solo sugiere las que coinciden con lo ya escrito y parece vacío.)
  const isNewNet = type==="intnet" && (st.intNew ?? !known.includes(net));
  const sim = type==="intnet" ? similarIntnet(net) : null;
  let h = `<label>Conectado a<select data-f="type">${types.map(t=>`<option value="${t}" ${t===type?"selected":""}>${T[t].label}</option>`).join("")}</select><span class="hint">${esc(T[type].desc)}</span></label>`;
  if (type==="intnet") h += `<label>Red interna<select data-f="intsel">${known.map(x=>`<option value="${esc(x)}" ${!isNewNet&&x===net?"selected":""}>${esc(x)}</option>`).join("")}<option value="__new" ${isNewNet?"selected":""}>＋ Nueva red interna…</option></select>
      <input type="text" data-f="net" value="${esc(net)}" autocomplete="off" spellcheck="false" placeholder="Nombre de la red interna nueva" style="display:${isNewNet?"":"none"};margin-top:6px">
      <span class="hint">Elige una que ya existe para conectarla con esas máquinas, o crea una nueva. Las máquinas se ven solo si el nombre es idéntico (distingue mayúsculas).</span>
      <span class="hint" data-f="netwarn" style="color:var(--warn);${sim?"":"display:none"}">${sim?`Ya existe «${esc(sim)}»: para VirtualBox «${esc(net)}» sería otra red distinta.`:""}</span></label>`;
  if (type==="bridged"||type==="hostonly"||type==="natnetwork"){
    h += `<label>${type==="bridged"?"Tarjeta física del PC":type==="hostonly"?"Adaptador solo-anfitrión":"Red NAT"}<select data-f="net">${opts.map(x=>`<option value="${esc(x[0])}" ${x[0]===net?"selected":""}>${esc(x[1])}</option>`).join("")}`+
      (net && net!=="__new" && !opts.some(x=>x[0]===net) ? `<option value="${esc(net)}" selected>${esc(net)} (no existe)</option>`:"")+
      (type==="natnetwork"?`<option value="__new" ${net==="__new"?"selected":""}>+ Crear una Red NAT nueva…</option>`:"")+`</select>`+
      (!opts.length? `<span class="hint" style="color:var(--err)">No hay ninguna en este PC${type==="natnetwork"?": crea una abajo.":type==="hostonly"?". Crear adaptadores solo-anfitrión requiere permisos de administrador: pídeselo al profesor.":"."}</span>`:"")+`</label>`;
    if (type==="natnetwork"){
      const nn=(data.host.natnets||[]).length;
      h += `<div data-f="newnat" style="display:${st.newNat||!opts.length||net==="__new"?"grid":"none"};gap:6px;border:1px dashed var(--line2);border-radius:8px;padding:8px">
        <label>Nombre<input type="text" data-f="nnName" value="${esc(st.nnName||"RedNAT"+(nn+1))}"></label>
        <label>Red (CIDR)<input type="text" data-f="nnCidr" value="${esc(st.nnCidr||"10.0."+(10+nn*10)+".0/24")}"></label>
        <label class="ck"><input type="checkbox" data-f="nnDhcp" checked> Con servidor DHCP</label>
        <button type="button" class="btn sm" data-f="nnCreate">${I("plus")}Crear Red NAT</button></div>`;
    }
  }
  if (type!=="null")
    h += `<label>Modelo de tarjeta<select data-f="model" ${o.live?"disabled":""}>${NIC_MODELS.map(m=>`<option value="${m[0]}" ${m[0]===st.nicType?"selected":""}>${m[1]}</option>`).join("")}</select></label>`;
  h += `<label class="ck"><input type="checkbox" data-f="cable" ${st.cable?"checked":""}> Cable conectado</label>`;
  if (!o.isNew && o.cur) h += `<label class="ck"><input type="checkbox" data-f="mac" ${st.newMac?"checked":""} ${o.live?"disabled":""}> Generar una MAC nueva <span class="mono" style="color:var(--mute)">(ahora ${fmtMAC(o.cur.mac)})</span></label>`;
  return h;
}

// Pinta el formulario en «box» y conecta sus eventos. Se vuelve a llamar al cambiar de tipo.
function mountNicForm(box, st, o){
  // Al sustituir el HTML, el campo que tenía el foco lanza un «change» tardío (aún conectado):
  // cada montaje tiene su número y los eventos de montajes anteriores se ignoran.
  const gen = box._gen = (box._gen||0) + 1;
  const stale = ()=> box._gen !== gen;
  box.innerHTML = nicFormHTML(st, o);
  const f = k => box.querySelector(`[data-f="${k}"]`);
  const changed = ()=>{ o.onChange && o.onChange(); };
  const keep = ()=>{ if (f("model")) st.nicType=f("model").value; st.cable=f("cable").checked; if (f("mac")) st.newMac=f("mac").checked; };
  f("type").onchange = e=>{ if (stale()) return; keep(); st.type=e.target.value; st.network=""; st.newNat=false; st.intNew=undefined; mountNicForm(box, st, o); changed(); };
  const isel = f("intsel");
  if (isel) isel.onchange = ()=>{
    if (stale()) return;
    const t = f("net");
    if (isel.value==="__new"){ st.intNew = true; t.style.display=""; if (realIntnets().includes(t.value)) t.value = uniqueIntnet(); t.focus(); t.select(); }
    else { st.intNew = false; t.style.display="none"; t.value = isel.value; }
    t.dispatchEvent(new Event("input"));
  };
  const net = f("net");
  if (net){
    const h = e=>{
      if (stale()) return;
      st.network = e.target.value;
      if (st.network==="__new"){ st.newNat=true; f("newnat").style.display="grid"; }
      const w = f("netwarn");
      if (w){ const sim=similarIntnet(st.network); w.style.display = sim?"":"none"; w.textContent = sim?`Ya existe «${sim}»: para VirtualBox «${st.network}» sería otra red distinta.`:""; }
      changed();
    };
    net.oninput = h; net.onchange = h;
  }
  ["model","cable","mac"].forEach(k=>{ const x=f(k); if (x) x.onchange=()=>{ if (stale()) return; keep(); changed(); }; });
  const nc = f("nnCreate");
  if (nc) nc.onclick = async ()=>{
    st.nnName=f("nnName").value; st.nnCidr=f("nnCidr").value; keep();
    nc.disabled = true;
    const j = await apiSafe("/api/natnetwork", {name:st.nnName, cidr:st.nnCidr, dhcp:f("nnDhcp").checked});
    logCommands(j);
    nc.disabled = false;
    if (!j.ok){ toast(j.error, true); return; }
    toast("Red NAT creada"); st.network=st.nnName.trim(); st.newNat=false;
    await loadDetails(false, true);
    if (box.isConnected){ mountNicForm(box, st, o); changed(); }
  };
}

// Valores actuales del formulario, listos para /api/nic.
function nicFormValue(box, st){
  const f = k => box.querySelector(`[data-f="${k}"]`);
  return {type:st.type, network: st.type==="nat"||st.type==="null" ? "" : (st.network||""), nicType: f("model") ? f("model").value : "",
          cable: f("cable").checked, newMac: f("mac") ? f("mac").checked : false};
}

// Muestra en «el» los comandos que se ejecutarían; devuelve true si se puede aplicar.
async function previewChanges(el, changes){
  if (!el || !el.isConnected) return false;
  if (changes.some(c=>c.network==="__new")){ el.textContent="(crea primero la Red NAT)"; el.style.color=""; return false; }
  const cmds = [];
  for (const c of changes){
    const j = await apiSafe("/api/nic", {...c, dryRun:true});
    if (!el.isConnected) return false;
    if (!j.ok){ el.textContent = "⚠ "+j.error; el.style.color = "#FCA5A5"; return false; }
    cmds.push(...j.commands.map(x=>x.cmd));
  }
  el.textContent = cmds.length ? cmds.join("\n") : "(nada que cambiar)"; el.style.color = "";
  return cmds.length > 0;
}

/* ---------- Diálogo «Nueva conexión» ----------
   Se abre al soltar el «+» de una máquina en un hueco libre (una máquina)
   o sobre otra máquina (dos máquinas unidas por la misma red). */
function nodeIdFor(type, network, vm, slot){ return type==="nat" ? `nat:${vm.uuid}:${slot}` : `${type}:${network}`; }

// fixed: adaptadores ya instalados (sin conectar) que se configuran en lugar de añadir uno nuevo.
// typeFirst: primero se elige el tipo de conexión con botones grandes y luego se configura.
function openNicDialog({vms, at, fixed, typeFirst}){
  const pair = vms.length===2;
  const types = pair ? ["intnet","natnetwork","hostonly","bridged"] : EDIT_TYPES.filter(t=>t!=="null");
  const slots = vms.map((v,i)=>(fixed && fixed[i]) || v.nics.find(x=>x.type==="none").slot);
  const stubNic = fixed && fixed[0] ? vms[0].nics.find(x=>x.slot===fixed[0]) : null;
  const st = nicState(stubNic, {type:"intnet", network:""});
  if (stubNic && stubNic.type!=="null"){ st.type = "intnet"; st.network = ""; } // cambiar una conexión: se parte de cero
  const live = !!stubNic && isLive(vms[0].state);
  const names = vms.map(v=>"«"+esc(v.name)+"»");
  const moving = stubNic && stubNic.type!=="null";
  const curLabel = moving ? (T[stubNic.type]||{label:stubNic.type}).label + (stubNic.type==="nat"?"":" «"+esc(stubNic.network||"")+"»") : "";
  const title = pair ? `Unir ${names[0]} y ${names[1]}` : moving ? `Cambiar la conexión del adaptador ${slots[0]} de ${names[0]}` : stubNic ? `Conectar el adaptador ${slots[0]} de ${names[0]}` : `Nueva conexión de ${names[0]}`;
  const sub = moving ? `Ahora va a ${curLabel}. Se cambiará solo a qué se conecta (la MAC y el modelo no cambian)`
    : stubNic ? `Se configurará el adaptador ${slots[0]} de ${names[0]}, que ahora está sin conectar${pair?`, y se añadirá el adaptador ${slots[1]} de ${names[1]}`:""}`
    : vms.map((v,i)=>`adaptador ${slots[i]} de ${names[i]}`).join(" y ");
  const tiles = types.map(t=>`<button type="button" class="ntile" data-ntype="${t}" style="--c:${T[t].color}"><b>${esc(T[t].label)}</b><span>${esc(T[t].desc.split(/(?<=\.)\s/)[0])}</span></button>`).join("");
  const md = openModal("nicDlg", `<form class="body" id="ndForm" autocomplete="off">
      <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("plug")}${title}</h3>
      <div class="sub" style="margin-bottom:12px">${stubNic?sub:"Se añadirá el "+sub}.${pair?" Elige una red que puedan compartir las dos.":""}</div>
      ${typeFirst?`<div id="ndStep1"><div class="hint" style="margin:0 0 8px"><b>1.</b> ¿A qué tipo de red la conectas?</div><div class="ntiles">${tiles}</div></div>`:""}
      <div id="ndStep2" ${typeFirst?'style="display:none"':""}>${typeFirst?`<div class="hint" style="margin:0 0 8px;display:flex;align-items:center;gap:8px"><b>2.</b> Configura la conexión <button type="button" class="btn sm" id="ndBack" style="margin-left:auto">← Cambiar tipo</button></div>`:""}
      <div class="ed nicdlg" data-f="fields"></div>
      ${slots.some(s=>s>4)?`<div class="hint" style="color:var(--warn)">Los adaptadores 5 a 8 funcionan, pero la ventana de Configuración de VirtualBox solo muestra del 1 al 4.</div>`:""}
      <div class="hint" style="margin:12px 0 4px">Se ejecutará:</div><div class="cmd" id="ndPrev">…</div>
      <div class="hint">Antes se guardará una copia de seguridad de ${pair?"cada máquina":"la máquina"}.</div></div>
      <div class="row" style="margin-top:14px;justify-content:flex-end"><button type="button" class="btn" id="ndNo">Cancelar</button><button type="submit" class="btn pri" id="ndYes" disabled>${I("plug")}Conectar</button></div>
    </form>`, 'style="max-width:520px"');
  if (!md) return;
  const box = md.el.querySelector('[data-f="fields"]');
  const changes = ()=>vms.map((vm,i)=>({uuid:vm.uuid, slot:slots[i], ...nicFormValue(box, st), newMac:false}));
  const prev = debounce(async ()=>{
    if (!md.el.isConnected) return;
    const ok = await previewChanges($("#ndPrev"), changes());
    if ($("#ndYes")) $("#ndYes").disabled = !ok;
  }, 180);
  const step2 = ()=>{
    if (typeFirst){ $("#ndStep1").style.display="none"; $("#ndStep2").style.display=""; }
    mountNicForm(box, st, {isNew:!moving, live, types, suggestNew:true, onChange:prev});
    prev();
    const first = box.querySelector('[data-f="net"]:not([style*="none"])') || box.querySelector('[data-f="intsel"]') || box.querySelector('[data-f="type"]');
    if (first){ first.focus({preventScroll:true}); if (first.select) first.select(); }
  };
  if (typeFirst){ const t0 = md.el.querySelector(".ntile"); if (t0) t0.focus({preventScroll:true}); }
  else step2();
  md.el.addEventListener("click", e=>{
    if (e.target.closest("#ndNo")) return md.close();
    const tl = e.target.closest("[data-ntype]");
    if (tl){ st.type = tl.dataset.ntype; st.network = ""; st.newNat = false; st.intNew = undefined; step2(); return; }
    if (e.target.closest("#ndBack")){ $("#ndStep2").style.display="none"; $("#ndStep1").style.display=""; $("#ndYes").disabled = true;
      const cur = md.el.querySelector(`[data-ntype="${st.type}"]`); if (cur) cur.focus({preventScroll:true}); }
  });
  $("#ndForm").onsubmit = async e=>{
    e.preventDefault();
    if ($("#ndYes").disabled) return;
    $("#ndYes").disabled = true;
    const list = changes();
    // la red nueva aparece donde se soltó el «+» (o entre las dos máquinas)
    const id = nodeIdFor(list[0].type, list[0].network, vms[0], slots[0]);
    if (at && !pos[id]) pos[id] = at;
    await withUndoGroup(pair ? `unir «${vms[0].name}» y «${vms[1].name}»` : moving ? `cambiar el adaptador ${slots[0]} de «${vms[0].name}»` : `nueva conexión de «${vms[0].name}»`, async ()=>{
      for (const c of list){ if (!await applyNic(c)) break; }
    });
    offerUndo(moving ? "Conexión cambiada · copia de seguridad guardada" : "Conexión creada · copia de seguridad guardada");
    md.close(); await loadDetails();
  };
}

/* ---------- Diálogo «Editar el enlace» ----------
   Doble clic sobre un enlace del mapa (la línea o su etiqueta) o el lápiz de la tarjeta:
   la configuración de ese adaptador en una ventana, con la vista previa del comando. */
function openNicEditDialog(uuid, slot){
  const vm = data.vms.find(v=>v.uuid===uuid), cur = vm && (vm.nics||[]).find(n=>n.slot===slot);
  if (!vm || !cur) return;
  const live = isLive(vm.state), off = isOff(vm.state);
  const can = canWrite(vm) && (live || off);
  const ty = T[cur.type] || {label:cur.type, color:"#64748B"};
  const now = cur.type==="null" ? "sin conectar" : ty.label + (cur.type==="nat" ? "" : ` «${cur.network||""}»`);
  const why = !canWrite(vm) ? "Tu usuario solo puede ver esta máquina, no cambiarla."
            : !(live||off) ? `La máquina está ${stLabel(vm.state).toLowerCase()}: espera a que termine para cambiar el adaptador.` : "";
  const facts = [["Conectado a", now], ["MAC", fmtMAC(cur.mac)], cur.guestIP ? ["IP", cur.guestIP] : null, ["Cable", cur.cable ? "conectado" : "desconectado"]].filter(Boolean);
  const md = openModal("nicEditDlg", `<form class="body" id="neForm" autocomplete="off">
      <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center"><span class="netdot" style="background:${ty.color}"></span>Adaptador ${slot} de «${esc(vm.name)}»</h3>
      <dl class="kv nefacts">${facts.map(([k,v])=>`<dt>${esc(k)}</dt><dd>${esc(v)}</dd>`).join("")}</dl>
      ${why ? `<div class="note amber">${esc(why)}</div>` : `
      ${live ? `<div class="note">${I("info")} Está encendida: puedes cambiar a qué red va y el cable al momento. Para cambiar el modelo o la MAC, apágala.</div>` : ""}
      <div class="ed nicdlg" data-f="fields"></div>
      <div class="hint" style="margin:12px 0 4px">Se ejecutará:</div><div class="cmd" id="nePrev">…</div>
      <div class="hint">Antes se guardará una copia de seguridad de la máquina. Se puede deshacer con Ctrl+Z.</div>`}
      <div class="row" style="margin-top:14px;justify-content:flex-end;flex-wrap:wrap">
        ${can && off ? `<button type="button" class="btn dan" id="neRemove" style="margin-right:auto">${I("trash")}Quitar tarjeta</button>` : ""}
        <button type="button" class="btn" id="neNo">${why?"Cerrar":"Cancelar"}</button>
        ${why ? "" : `<button type="submit" class="btn pri" id="neYes" disabled>${I("check")}Aplicar</button>`}
      </div>
    </form>`, 'style="max-width:520px" role="dialog" aria-label="Editar adaptador"');
  if (!md) return;
  md.el.querySelector("#neNo").onclick = ()=>md.close();
  if (why) return;
  const box = md.el.querySelector('[data-f="fields"]'), st = nicState(cur);
  const change = dry => ({uuid, slot, ...nicFormValue(box, st), dryRun:!!dry});
  const prev = debounce(async ()=>{
    if (!md.el.isConnected) return;
    const ok = await previewChanges($("#nePrev"), [change(true)]);
    const y = $("#neYes"); if (y) y.disabled = !ok;
  }, 180);
  mountNicForm(box, st, {isNew:false, live, cur, onChange:prev});
  prev();
  const first = box.querySelector("select,input"); if (first) first.focus();
  $("#neForm").onsubmit = async e=>{
    e.preventDefault();
    if (st.network==="__new"){ toast("Crea primero la Red NAT o elige una existente", true); return; }
    const y = $("#neYes"); y.disabled = true;
    const ok = await applyNic(change(false));
    if (ok){ md.close(); editing = null; await loadDetails(); }
    else y.disabled = false;
  };
  const rm = $("#neRemove");
  if (rm) rm.onclick = async ()=>{
    if (!await askConfirm(`La máquina «${vm.name}» perderá el adaptador ${slot}. Antes se guardará una copia de seguridad.`, {title:`¿Quitar el adaptador ${slot}?`, ok:"Quitar tarjeta", danger:true})) return;
    if (await applyNic({uuid, slot, type:"none", network:"", nicType:"", cable:false, newMac:false})){ md.close(); editing = null; await loadDetails(); }
  };
}

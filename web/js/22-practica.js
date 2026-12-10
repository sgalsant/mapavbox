// MapaVBox · Enunciados de práctica: el profesor guarda cómo debe quedar la red y el alumno lo comprueba.
"use strict";

/* ---------- Enunciado de la práctica ---------- */
const TASK_KIND = "MapaVBox-enunciado";
const curTask = () => (!isAuto() && mapsDoc && curMap() && curMap().task) || null;
const needsNet = t => t==="intnet" || t==="natnetwork";

// Máquina del alumno que corresponde a una del enunciado: la que asoció a mano (alias) o la del mismo nombre.
const taskAliases = () => ((curMap()||{}).taskAlias) || {};
function taskVM(m){
  const u = taskAliases()[m.nombre];
  if (u) return {vm: data.vms.find(v=>v.uuid===u), uuid:u, alias:true};
  const n = String(m.nombre).toLowerCase();
  return {vm: data.vms.find(v=>v.name===m.nombre) || data.vms.find(v=>v.name.toLowerCase()===n), alias:false};
}
const byNameAll = n => vmList.find(v=>v.name===n) || vmList.find(v=>v.name.toLowerCase()===String(n).toLowerCase());

// Lista de comprobaciones: {ok: true|false|null(sin datos), text, hint, node}
function taskChecks(task){
  const out = [];
  for (const m of task.maquinas||[]){
    const {vm, uuid, alias} = taskVM(m);
    if (!vm){
      const ex = alias ? vmList.find(v=>v.uuid===uuid) : byNameAll(m.nombre);
      out.push({ok:false, text:`Máquina «${m.nombre}»`, hint: alias
        ? (ex ? `La asociaste a «${ex.name}», que no está en este mapa: márcala en la lista de la izquierda.` : "La máquina que asociaste ya no existe: elige otra en «Mis máquinas».")
        : ex ? "Existe, pero no está en este mapa: márcala en la lista de la izquierda." : "No hay ninguna con ese nombre: si la tuya se llama distinto, asóciala en «Mis máquinas»; si no, créala, clónala o impórtala."});
      continue;
    }
    const node = "vm:"+vm.uuid, who = vm.name===m.nombre ? `«${vm.name}»` : `«${m.nombre}» (tu «${vm.name}»)`;
    if (!alias && vm.name!==m.nombre) out.push({ok:false, text:`Nombre «${m.nombre}»`, hint:`Se llama «${vm.name}»: revisa mayúsculas o asóciala en «Mis máquinas».`, node});
    const want = new Set();
    for (const a of m.adaptadores||[]){
      want.add(+a.n);
      const nic = (vm.nics||[]).find(x=>x.slot===+a.n) || {type:"none"};
      const label = (T[a.tipo]||{label:a.tipo}).label + (needsNet(a.tipo) ? ` «${a.red}»` : "");
      const typeOK = nic.type===a.tipo, netOK = !needsNet(a.tipo) || nic.network===a.red;
      let hint = "";
      if (!typeOK) hint = nic.type==="none" ? `No tiene el adaptador ${a.n}: añádelo.` : nic.type==="null" ? `El adaptador ${a.n} está sin conectar.` : `Ahora está en ${(T[nic.type]||{label:nic.type}).label}${needsNet(nic.type)?" «"+nic.network+"»":""}.`;
      else if (!netOK) hint = String(nic.network||"").toLowerCase().replace(/\s+/g,"")===String(a.red).toLowerCase().replace(/\s+/g,"") ? `Está en «${nic.network}»: para VirtualBox no es la misma red que «${a.red}» (mayúsculas o espacios).` : `Ahora está en «${nic.network}».`;
      out.push({ok:typeOK&&netOK, text:`${who} adaptador ${a.n} → ${label}`, hint, node});
      if (typeOK && netOK && a.cable!==false && !nic.cable) out.push({ok:false, text:`${who} adaptador ${a.n}: cable conectado`, hint:"Tiene el cable desconectado.", node});
      if (a.ip){
        const [ip, pre] = String(a.ip).split("/");
        const t = `${who} adaptador ${a.n}: IP ${a.ip}`;
        if (!isLive(vm.state)) out.push({ok:null, text:t, hint:"Arranca la máquina para comprobar su IP.", node});
        else if (!nic.guestIP) out.push({ok:null, text:t, hint:"No veo su IP: ¿tiene las Guest Additions y la red configurada?", node});
        else {
          const maskOK = !pre || !nic.guestMask || maskBits(nic.guestMask)===+pre;
          out.push({ok: nic.guestIP===ip && maskOK, text:t, hint: nic.guestIP!==ip ? `Tiene ${nic.guestIP}.` : maskOK ? "" : `La máscara es ${nic.guestMask} (/${maskBits(nic.guestMask)}), no /${pre}.`, node});
        }
      }
    }
    if (task.estricto) for (const n of vm.nics||[]) if (!want.has(n.slot) && n.type!=="none" && n.type!=="null")
      out.push({ok:false, text:`${who} sin adaptadores de más`, hint:`Sobra el adaptador ${n.slot} (${(T[n.type]||{label:n.type}).label}).`, node});
  }
  return out;
}
function maskBits(m){ const n = ipToN(m); if (n===null) return -1; let b=0; for (let i=31;i>=0;i--){ if (n>>>i & 1) b++; else break; } return b; }

let tkMapOpen = null; // estado abierto/cerrado de «Mis máquinas» (null = automático)
function aliasRows(task){
  const al = taskAliases();
  return (task.maquinas||[]).map(m=>{
    const auto = byNameAll(m.nombre), r = taskVM(m), linked = r.alias ? vmList.find(v=>v.uuid===r.uuid) : auto;
    return `<div class="tk-row"><span class="tk-n" title="Nombre en el enunciado">${esc(m.nombre)}</span><span class="tk-arr">→</span>
      <select data-alias="${esc(m.nombre)}" class="${linked?"":"miss"}"><option value="">${auto?`${esc(auto.name)} (mismo nombre)`:"— sin asociar —"}</option>${vmList.filter(v=>!auto||v.uuid!==auto.uuid).map(v=>`<option value="${v.uuid}" ${al[m.nombre]===v.uuid?"selected":""}>${esc(v.name)}</option>`).join("")}</select></div>`;
  }).join("");
}
function renderTaskTab(b){
  const task = curTask(), cnt = $("#cntT");
  if (b.isConnected && b.contains(document.activeElement) && document.activeElement.matches("select[data-alias]")){ // no cerrar el desplegable
    const C = taskChecks(task||{}), ok = C.filter(c=>c.ok===true).length; cnt.textContent = `${ok}/${C.length}`; return;
  }
  if (isAuto()){ cnt.textContent="–"; cnt.className="cnt"; b.innerHTML = `<div class="tk-empty">Elige un mapa con nombre (no «Máquinas encendidas») para usar un enunciado de práctica.</div>`; return; }
  if (!task){
    cnt.textContent="–"; cnt.className="cnt";
    b.innerHTML = `<div class="tk-empty"><b>Sin enunciado.</b> Carga el archivo que te ha dado el profesor para comprobar si tu red está como debe.
      <div class="row" style="margin-top:8px"><button class="btn sm pri" id="tkLoad">${I("folder")}Cargar enunciado…</button><button class="btn sm" id="tkMake" title="Para el profesor: guarda la red de este mapa como solución">${I("doc")}Crear enunciado desde este mapa…</button></div></div>`;
    return;
  }
  const C = taskChecks(task), ok = C.filter(c=>c.ok===true).length, unk = C.filter(c=>c.ok===null).length, pct = C.length ? Math.round(ok*100/C.length) : 0;
  cnt.textContent = `${ok}/${C.length}`; cnt.className = "cnt " + (ok===C.length ? "ok" : C.some(c=>c.ok===false) ? "err" : "warn");
  b.innerHTML = `<div class="tk-head"><div><b>${esc(task.titulo||"Práctica")}</b>${task.notas?`<div class="hint" style="margin:2px 0 0;white-space:pre-wrap">${esc(task.notas)}</div>`:""}</div><span class="sp"></span>
      <div class="tk-score ${ok===C.length?"done":""}"><span>${ok} de ${C.length}</span><i style="--p:${pct}%"></i></div>
      <button class="btn sm" id="tkLoad" title="Cargar otro enunciado">${I("folder")}</button><button class="btn sm ico" id="tkDel" title="Quitar el enunciado de este mapa">${I("x")}</button></div>` +
    (()=>{ const L = task.maquinas||[], linked = L.filter(m=>taskVM(m).vm).length, open = tkMapOpen ?? (linked<L.length);
      return `<details class="tk-map" ${open?"open":""}><summary>Mis máquinas <span class="cnt ${linked<L.length?"err":"ok"}">${linked}/${L.length}</span> <span class="hint" style="display:inline;margin:0">· si las tuyas se llaman distinto, elige cuál es cada una</span></summary><div class="tk-grid">${aliasRows(task)}</div></details>`; })() +
    (ok===C.length ? `<div class="tk-done">${I("check")}¡Todo correcto! La red coincide con el enunciado.</div>` : "") +
    C.map(c=>`<div class="rv tk" ${c.node?`data-go-node="${c.node}"`:""}><span class="lvl ${c.ok===true?"ok":c.ok===false?"error":"info"}">${c.ok===true?I("check"):c.ok===false?I("x"):"?"}</span><div class="tx">${esc(c.text)}${c.hint&&c.ok!==true?`<div class="hint" style="margin-top:1px">${esc(c.hint)}</div>`:""}</div></div>`).join("") +
    (unk ? `<div class="hint" style="padding:4px 8px">${unk} sin comprobar todavía (necesitan la máquina encendida).</div>` : "");
}

/* Profesor: crear el enunciado a partir del mapa actual */
function openTaskMaker(){
  if (!data.vms.length){ toast("El mapa no tiene máquinas", true); return; }
  const md = openModal("tkDlg", `<form class="body" id="tkForm" autocomplete="off">
      <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("doc")}Crear enunciado desde «${esc(curMap().name)}»</h3>
      <div class="sub" style="margin-bottom:12px">Se guarda cómo están ahora las ${data.vms.length} máquinas del mapa: a qué red va cada adaptador. Reparte el archivo a los alumnos; ellos lo cargan en la pestaña «Práctica».</div>
      <div class="ed nicdlg">
        <label>Título<input type="text" id="tkTitle" maxlength="120" value="${esc(curMap().name)}"></label>
        <label>Indicaciones para el alumno (opcional)<textarea class="ta" id="tkNotes" maxlength="2000" placeholder="Por ejemplo: «El router da salida a Internet a la LAN y a la DMZ»"></textarea></label>
        <label class="ck"><input type="checkbox" id="tkIPs"> Comprobar también las IP actuales de las máquinas encendidas</label>
        <label class="ck"><input type="checkbox" id="tkCable" checked> Exigir el cable conectado</label>
        <label class="ck"><input type="checkbox" id="tkStrict"> Avisar si sobran adaptadores</label>
      </div>
      <div class="row" style="margin-top:14px;justify-content:flex-end"><button type="button" class="btn" id="tkNo">Cancelar</button><button type="submit" class="btn pri">${I("save")}Guardar enunciado</button></div>
    </form>`, 'style="max-width:520px"');
  if (!md) return;
  md.el.addEventListener("click", e=>{ if (e.target.closest("#tkNo")) md.close(); });
  $("#tkTitle").focus(); $("#tkTitle").select();
  $("#tkForm").onsubmit = e=>{
    e.preventDefault();
    const ips = $("#tkIPs").checked, cable = $("#tkCable").checked;
    const task = {tipo:TASK_KIND, version:1, titulo:$("#tkTitle").value.trim()||curMap().name, notas:$("#tkNotes").value.trim(), estricto:$("#tkStrict").checked,
      creado:new Date().toISOString(), maquinas: data.vms.filter(v=>v.name).map(v=>({nombre:v.name, adaptadores:(v.nics||[]).filter(n=>n.type!=="none"&&n.type!=="null").map(n=>{
        const a = {n:n.slot, tipo:n.type}; if (needsNet(n.type)) a.red = n.network; if (!cable || !n.cable) a.cable = false; // solo se exige el cable que ahora está conectado
        if (ips && n.guestIP) a.ip = n.guestIP + (n.guestMask && maskBits(n.guestMask)>0 ? "/"+maskBits(n.guestMask) : "");
        return a; })}))};
    const blob = new Blob([JSON.stringify(task, null, 2)], {type:"application/json"});
    const a = document.createElement("a"); a.href = URL.createObjectURL(blob);
    a.download = "enunciado-" + task.titulo.replace(/[\\/:*?"<>|]+/g,"_").replace(/\s+/g,"-") + ".json"; a.click();
    curMap().task = task; delete curMap().taskAlias; persistMap(); md.close();
    dockTab = "task"; $("#dock").classList.remove("min"); renderDock();
    toast("Enunciado guardado: reparte el archivo descargado a los alumnos");
  };
}
function loadTaskFile(){
  const inp = document.createElement("input"); inp.type = "file"; inp.accept = ".json,application/json";
  inp.onchange = ()=>{
    const f = inp.files[0]; if (!f) return;
    if (f.size > 1<<20){ toast("El archivo es demasiado grande para ser un enunciado", true); return; }
    const r = new FileReader();
    r.onload = ()=>{
      let t; try{ t = JSON.parse(r.result); }catch(e){ toast("No es un archivo de enunciado válido", true); return; }
      if (!t || t.tipo!==TASK_KIND || !Array.isArray(t.maquinas)){ toast("Ese archivo no es un enunciado de MapaVBox", true); return; }
      curMap().task = t; delete curMap().taskAlias; tkMapOpen = null; persistMap();
      // añade al mapa las máquinas del enunciado que existen en este PC
      let added = 0;
      for (const m of t.maquinas){ const v = vmList.find(x=>x.name.toLowerCase()===String(m.nombre).toLowerCase()); if (v && !selected.has(v.uuid)){ selected.add(v.uuid); added++; } }
      if (added){ persistMap(); loadDetails(); }
      dockTab = "task"; renderDock();
      toast(`Enunciado «${t.titulo||"práctica"}» cargado${added?` · ${added} máquina(s) añadidas al mapa`:""}`);
    };
    r.readAsText(f);
  };
  inp.click();
}
$("#dockbody").addEventListener("click", async e=>{
  const t = e.target.closest("button, [data-go-node]"); if (!t) return;
  if (t.id==="tkLoad") return loadTaskFile();
  if (t.id==="tkMake") return openTaskMaker();
  if (t.id==="tkDel"){ if (await askConfirm("El mapa y las máquinas no cambian; solo deja de comprobarse.", {title:"¿Quitar el enunciado de este mapa?", ok:"Quitar"})){ delete curMap().task; delete curMap().taskAlias; persistMap(); renderDock(); } return; }
  if (t.dataset.goNode && nodeById.has(t.dataset.goNode)){ sel = t.dataset.goNode; editing=null; renderGraph(); renderInspector(); }
});
// Asociar (alias) una máquina del enunciado con una del alumno
$("#dockbody").addEventListener("change", e=>{
  const sl = e.target.closest("select[data-alias]"); if (!sl || !curTask()) return;
  const m = curMap(); m.taskAlias = m.taskAlias || {};
  if (sl.value) m.taskAlias[sl.dataset.alias] = sl.value; else delete m.taskAlias[sl.dataset.alias];
  sl.blur();
  if (sl.value && !selected.has(sl.value)){ selected.add(sl.value); persistMap(); loadDetails(); toast("Máquina añadida al mapa"); }
  else { persistMap(); renderDock(); }
});
$("#dockbody").addEventListener("toggle", e=>{ if (e.target.matches && e.target.matches("details.tk-map")) tkMapOpen = e.target.open; }, true);

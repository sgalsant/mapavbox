// MapaVBox · Botones de la cabecera, usuario y mapas con nombre.
"use strict";

/* ---------- Botones de cabecera ---------- */
$("#bIPs").classList.toggle("on", showIPs);
$("#bIPs").onclick = ()=>{ showIPs=!showIPs; ls.set("mv.ips",showIPs); $("#bIPs").classList.toggle("on",showIPs); renderGraph(); };
$("#bFit").onclick = fitView;
$("#bUndo").onclick = ()=>undoLast();
document.addEventListener("keydown", e=>{
  if (e.target.closest("input,textarea,select,[contenteditable]") || document.querySelector(".modal")) return;
  if ((e.ctrlKey||e.metaKey) && !e.shiftKey && e.key.toLowerCase()==="z"){ e.preventDefault(); undoLast(); }
  else if (e.key==="Delete" && selEdge){ e.preventDefault(); deleteEdge(selEdge); }
  else if (!e.ctrlKey && !e.metaKey && !e.altKey && e.key.toLowerCase()==="f"){ e.preventDefault(); fitView(); }
  // [ y ] (en el teclado español se escriben con AltGr, que llega como Ctrl+Alt)
  else if (!e.metaKey && e.key==="["){ e.preventDefault(); togglePanel("L"); }
  else if (!e.metaKey && e.key==="]"){ e.preventDefault(); togglePanel("R"); }
  else if (!e.ctrlKey && !e.metaKey && (e.key==="+"||e.key==="=")){ e.preventDefault(); zoomBy(1.2); }
  else if (!e.ctrlKey && !e.metaKey && (e.key==="-"||e.key==="_")){ e.preventDefault(); zoomBy(1/1.2); }
});
$("#legend").addEventListener("click", e=>{ if (e.target.closest("#legToggle")){ legendOpen=!legendOpen; ls.set("mv.legend", legendOpen); renderLegend(); } });
$("#legend").addEventListener("change", e=>{ if (e.target.id==="legGroups"){ showGroups = e.target.checked; ls.set("mv.showGroups", showGroups); renderGraph(); } });
$("#bLayout").onclick = ()=>{ layout(true); fitView(); renderGraph(); };
$("#bRefresh").onclick = async ()=>{ await loadVMs(); await loadDetails(false, true); toast("Actualizado"); };
$("#bPng").onclick = exportPNG;
$("#bReport").onclick = openReport;
$("#zIn").onclick = ()=>zoomBy(1.25);
$("#zOut").onclick = ()=>zoomBy(1/1.25);
$("#zPct").onclick = ()=>fitView();
function mapTitle(){ return isAuto() ? "Máquinas encendidas" : curMap().name; }

// SVG independiente del mapa actual (para la imagen PNG y el informe).
function mapSVG(){
  const keep=sel; sel=null; const inner=svgContent(true); sel=keep;
  const b=bounds(), pad=50, W=b.x1-b.x0+pad*2, H=b.y1-b.y0+pad*2+30;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="${b.x0-pad} ${b.y0-pad-30} ${W} ${H}">`+
    `<defs>${$("#cvdefs").innerHTML}</defs><rect x="${b.x0-pad}" y="${b.y0-pad-30}" width="${W}" height="${H}" fill="#ffffff"/>`+
    `<text x="${b.x0-pad+20}" y="${b.y0-pad-4}" font-family="${FONT}" font-size="14" font-weight="700" fill="#0F172A">Mapa «${esc(mapTitle())}» · ${new Date().toLocaleString("es-ES")}</text>${inner}</svg>`;
  return {svg, W, H};
}
function exportPNG(){
  if (!nodes.length){ toast("No hay nada que exportar", true); return; }
  const {svg, W, H} = mapSVG();
  const img=new Image(), url=URL.createObjectURL(new Blob([svg],{type:"image/svg+xml"}));
  img.onload=()=>{ const c=document.createElement("canvas"), s=2; c.width=W*s; c.height=H*s; const g=c.getContext("2d"); g.scale(s,s); g.drawImage(img,0,0);
    URL.revokeObjectURL(url); c.toBlob(bl=>{ const a=document.createElement("a"); a.href=URL.createObjectURL(bl); a.download="topologia-virtualbox.png"; a.click(); toast("Imagen guardada"); }); };
  img.onerror=()=>toast("No se pudo generar la imagen", true);
  img.src=url;
}

// Informe imprimible de la práctica: mapa, máquinas, tarjetas, reenvíos y revisión.
function reportHTML(){
  const {svg} = mapSVG(), now = new Date().toLocaleString("es-ES");
  const vb = ($("#vver").textContent||"").trim();
  const td = v => `<td>${v==null||v===""?"—":esc(v)}</td>`;
  const vms = data.vms.filter(v=>v.name).map(vm=>{
    const nics = (vm.nics||[]).filter(n=>n.type!=="none");
    const fw = vm.forwards||[];
    return `<section class="vm"><h3>${esc(vm.name)} <small>${esc(stLabel(vm.state))} · ${esc(osShort(vm.osType))} · ${vm.cpus||"?"} vCPU · ${esc(fmtMem(vm.memory))}</small></h3>
      ${vm.description?`<p class="desc">${esc(vm.description)}</p>`:""}
      <table class="nic"><tr><th>Adap.</th><th>Conectado a</th><th>Red / adaptador</th><th>MAC</th><th>IP</th><th>Cable</th></tr>
      ${nics.map(n=>`<tr>${td(n.slot)}${td((T[n.type]||{label:n.type}).label)}${td(n.type==="nat"?"(privada)":n.network)}${td(fmtMAC(n.mac))}${td(n.guestIP?(n.guestIP+(n.guestMask?" / "+n.guestMask:"")):"")}${td(n.cable?"Sí":"No")}</tr>`).join("") || `<tr><td colspan="6">Sin tarjetas de red</td></tr>`}</table>
      ${fw.length?`<table class="fw"><tr><th>Reenvío</th><th>Protocolo</th><th>Puerto del PC</th><th>Puerto de la máquina</th><th>Adap.</th></tr>${fw.map(f=>`<tr>${td(f.name)}${td(f.proto.toUpperCase())}${td((f.hostIP||"127.0.0.1")+":"+f.hostPort)}${td((f.guestIP||"")+":"+f.guestPort)}${td(f.slot)}</tr>`).join("")}</table>`:""}
    </section>`;
  }).join("");
  const nets = nodes.filter(n=>n.kind==="net" && n.type!=="nat").map(n=>`<li><b>${esc(T[n.type].label)} «${esc(n.name)}»</b>: ${edges.filter(e=>e.b===n.id).map(e=>esc(e.vm.name)+" (adap. "+e.nic.slot+(e.nic.guestIP?", "+esc(e.nic.guestIP):"")+")").join(", ")}${(()=>{ const d=n.type==="intnet"&&dhcpOf(n.name); return d ? ` · <i>DHCP de VirtualBox ${d.enabled?"":"(desactivado) "}${esc(d.lower)} – ${esc(d.upper)} / ${esc(d.mask)}${d.gateway?", puerta "+esc(d.gateway):""}</i>` : ""; })()}</li>`).join("");
  const warn = warnings.length ? `<ul class="warn">${warnings.map(w=>`<li class="${w.level}">${esc(w.text)}</li>`).join("")}</ul>` : `<p>No se han detectado problemas en la configuración de red.</p>`;
  return `<!DOCTYPE html><html lang="es"><head><meta charset="utf-8"><title>Informe de red · ${esc(mapTitle())}</title><style>
    body{font-family:"Segoe UI",system-ui,Arial,sans-serif;color:#0F172A;margin:28px auto;max-width:960px;padding:0 20px;font-size:13px}
    h1{font-size:22px;margin:0} h2{font-size:15px;margin:26px 0 8px;border-bottom:2px solid #0F172A;padding-bottom:4px}
    h3{font-size:14px;margin:18px 0 6px} h3 small{font-weight:400;color:#475569}
    .meta{color:#475569;margin:4px 0 0} .map svg{max-width:100%;height:auto;border:1px solid #E2E8F0;border-radius:8px}
    table{border-collapse:collapse;width:100%;margin:6px 0;table-layout:fixed} table.nic th:nth-child(1){width:7%} table.nic th:nth-child(2){width:16%} table.nic th:nth-child(3){width:25%} table.nic th:nth-child(4){width:22%} table.nic th:nth-child(5){width:22%} th,td{border:1px solid #CBD5E1;padding:4px 7px;text-align:left} th{background:#F1F5F9}
    td:nth-child(4),td:nth-child(5){font-family:Consolas,monospace} .desc{white-space:pre-wrap;color:#334155;margin:0 0 6px}
    .warn li{margin:3px 0} .warn .error{color:#B91C1C} .warn .warn{color:#92400E}
    ul.chk{list-style:none;padding:0} ul.chk li{margin:3px 0} ul.chk .ok{color:#166534} ul.chk .bad{color:#B91C1C} ul.chk .unk{color:#64748B} ul.chk span{color:#475569}
    .notes{border:1px solid #CBD5E1;border-radius:6px;min-height:140px;padding:8px;white-space:pre-wrap} .notes:empty::before{content:"Escribe aquí tus observaciones antes de imprimir…";color:#94A3B8} @media print{.notes:empty::before{content:""}}
    .bar{position:sticky;top:0;background:#fff;padding:8px 0;text-align:right} .bar button{font:inherit;padding:6px 14px;border-radius:8px;border:1px solid #0F172A;background:#0F172A;color:#fff;cursor:pointer}
    section.vm{break-inside:avoid} @media print{.bar{display:none} body{margin:0}}
  </style></head><body>
  <div class="bar"><button onclick="print()">Imprimir / guardar como PDF</button></div>
  <h1>Informe de red · ${esc(mapTitle())}</h1>
  <p class="meta">${esc(now)}${me?` · Usuario: ${esc(me.name)}`:""}${vb?` · ${esc(vb)}`:""} · Generado con MapaVBox ${esc(VERSION)}</p>
  <h2>Topología</h2><div class="map">${svg}</div>
  ${nets?`<h2>Redes</h2><ul>${nets}</ul>`:""}
  <h2>Máquinas</h2>${vms}
  ${(()=>{ const t=curTask(); if (!t) return ""; const C=taskChecks(t), ok=C.filter(c=>c.ok===true).length;
    return `<h2>Comprobación de la práctica · ${esc(t.titulo||"")} · ${ok} de ${C.length}</h2><ul class="chk">${C.map(c=>`<li class="${c.ok===true?"ok":c.ok===false?"bad":"unk"}">${c.ok===true?"✔":c.ok===false?"✘":"?"} ${esc(c.text)}${c.hint&&c.ok!==true?` — <span>${esc(c.hint)}</span>`:""}</li>`).join("")}</ul>`; })()}
  <h2>Revisión automática</h2>${warn}
  <h2>Observaciones</h2><div class="notes" contenteditable="true"></div>
  </body></html>`;
}
function openReport(){
  if (!data.vms.some(v=>v.name)){ toast("Añade primero máquinas al mapa", true); return; }
  const w = window.open(URL.createObjectURL(new Blob([reportHTML()], {type:"text/html"})), "_blank");
  if (!w) toast("El navegador ha bloqueado la ventana: permite ventanas emergentes para 127.0.0.1", true);
}

/* ---------- Usuario ---------- */
function renderUserChip(){
  const c=$("#userChip"); if (!me || !me.name){ c.style.display="none"; return; }
  const short = me.name.split("\\").pop();
  c.style.display=""; c.className = "hbtn " + (me.elevated ? "adm" : "std");
  c.innerHTML = `${I(me.elevated?"key":"user")}<span>${esc(short)}</span><span class="lbl" style="opacity:.65">${me.elevated?"admin.":"estándar"}</span>`;
}
$("#userChip").onclick = ()=>{ sel=null; editing=null; hwDraft=null; renderGraph(); renderInspector(); $(".right").scrollTop = 99999; };
function userHelp(){
  if (!me) return "";
  const ro = data.vms.filter(v=>!canWrite(v)).length;
  return `<div class="sect">Tu usuario</div><div class="note ${me.elevated?"amber":""}"><b>${esc(me.name)}</b> · ${me.elevated?"ejecutando como administrador":"usuario estándar (sin administrador)"}.<br>
  ${me.elevated ? "Cuidado: como administrador, VirtualBox muestra y guarda las máquinas del administrador. Para trabajar con las tuyas, abre MapaVBox con doble clic normal."
   : "Puedes encender, apagar y configurar tus propias máquinas y crear Redes NAT. No puedes crear adaptadores solo-anfitrión ni modificar máquinas guardadas en carpetas sin permiso de escritura (aparecen con 🔒)."}
  ${ro? `<br><b>${ro} máquina${ro>1?"s":""} del mapa en solo lectura.</b>`:""}${me.mapsWritable===false?"<br><b>No se pueden guardar los mapas</b> en tu carpeta de usuario.":""}</div>`;
}

/* ---------- Mapas con nombre ---------- */
function curMap(){
  if (isAuto()){ if (!mapsDoc.autoMap) mapsDoc.autoMap = {name:"Máquinas encendidas", vms:[], pos:{}}; return mapsDoc.autoMap; }
  return mapsDoc.maps.find(m=>m.name===mapsDoc.current) || mapsDoc.maps[0];
}
async function loadMaps(){
  try{ const j = await api("/api/maps"); if (j.ok && j.doc && Array.isArray(j.doc.maps) && j.doc.maps.length) mapsDoc = j.doc; }catch(e){}
  if (!mapsDoc){ mapsDoc = {current:"Mi mapa", maps:[{name:"Mi mapa", vms:[], pos:{}}]}; freshMaps = true; }
  useMap();
}
function useMap(){
  const m = curMap(); if (!isAuto()) mapsDoc.current = m.name;
  m.vms = m.vms || []; m.pos = m.pos || {};
  if (isAuto()) linger.clear();
  selected = new Set(isAuto() ? runningIds() : m.vms); pos = m.pos;
  renderMapBar();
}
let pmTimer = null;
function persistMap(){
  if (!mapsDoc) return;
  const m = curMap(); m.vms = [...selected]; m.pos = pos;
  clearTimeout(pmTimer);
  pmTimer = setTimeout(()=>api("/api/maps", {doc:mapsDoc}).then(j=>{ if(!j.ok) toast("No se pudo guardar el mapa: "+j.error, true); }).catch(()=>{}), 400);
}
function renderMapBar(){
  $("#mapSel").innerHTML = `<option value="${AUTO}" ${isAuto()?"selected":""}>● Máquinas encendidas</option>` +
    mapsDoc.maps.map(m=>`<option value="${esc(m.name)}" ${m.name===mapsDoc.current?"selected":""}>${esc(m.name)}</option>`).join("");
  $("#mapRen").disabled = $("#mapDel").disabled = isAuto();
  // En «Máquinas encendidas» no se renombra: se ofrece guardarlo como un mapa propio.
  $("#mapRen").hidden = isAuto(); $("#mapSave").hidden = !isAuto();
}
function switchMap(name){
  persistMap();
  mapsDoc.current = name; useMap(); persistMap();
  sel=null; editing=null; hwDraft=null; needFit=true;
  renderSidebar(); renderInspector(); loadDetails();
}
// Pide un nombre de mapa válido y único (o null si se cancela).
function askMapName(title, def, current){
  return askText(title, "Nombre del mapa", def, {validate: n =>
    n.length>60 ? "Demasiado largo (máximo 60 caracteres)" :
    n===AUTO ? "Nombre no válido" :
    mapsDoc.maps.some(m=>m!==current && m.name.toLowerCase()===n.toLowerCase()) ? "Ya existe un mapa con ese nombre" : ""});
}
$("#mapSel").onchange = e=>switchMap(e.target.value);
$("#mapNew").onclick = async ()=>{
  let i = mapsDoc.maps.length+1, def = "Práctica "+i;
  while (mapsDoc.maps.some(m=>m.name===def)) def = "Práctica "+(++i);
  const n = await askMapName("Nuevo mapa", def, null);
  if (!n) return;
  persistMap();
  mapsDoc.maps.push({name:n, vms:[], pos:{}});
  switchMap(n);
  toast("Mapa creado: marca a la izquierda las máquinas que quieres añadir");
};
$("#mapSave").onclick = async ()=>{
  if (!isAuto()) return;
  const ids = [...selected];
  if (!ids.length){ toast("No hay ninguna máquina encendida que guardar", true); return; }
  const d = new Date(), two = n=>String(n).padStart(2,"0");
  let def = `Encendidas ${two(d.getDate())}-${two(d.getMonth()+1)} ${two(d.getHours())}.${two(d.getMinutes())}`, k = 2;
  while (mapsDoc.maps.some(m=>m.name.toLowerCase()===def.toLowerCase())) def = def.replace(/ \(\d+\)$/,"") + ` (${k++})`;
  const n = await askMapName(`Guardar ${ids.length} máquina${ids.length>1?"s":""} como mapa`, def, null);
  if (!n) return;
  // Se copian las máquinas que se ven ahora (también las recién apagadas) y la colocación
  // de todo el mapa, redes incluidas, para que el mapa nuevo se vea igual.
  const keep = new Set(ids.map(u=>"vm:"+u)), p = {};
  for (const [id, v] of Object.entries(pos)) if (!id.startsWith("vm:") || keep.has(id)) p[id] = {x:v.x, y:v.y};
  persistMap();
  mapsDoc.maps.push({name:n, vms:ids, pos:p});
  switchMap(n);
  toast(`Mapa «${n}» guardado con ${ids.length} máquina${ids.length>1?"s":""}. Ya no cambia al encender o apagar máquinas`);
};
$("#mapRen").onclick = async ()=>{
  if (isAuto()) return;
  const m = curMap(), n = await askMapName("Renombrar mapa", m.name, m);
  if (!n || n===m.name) return;
  m.name = n; mapsDoc.current = n; renderMapBar(); persistMap(); toast("Mapa renombrado");
};
$("#mapDel").onclick = async ()=>{
  if (isAuto()) return;
  if (mapsDoc.maps.length<2){ toast("Es el único mapa: crea otro antes de borrar este", true); return; }
  const m = curMap();
  if (!await askConfirm("Las máquinas virtuales NO se borran: solo desaparece este mapa.", {title:`¿Eliminar el mapa «${m.name}»?`, ok:"Eliminar mapa", danger:true})) return;
  mapsDoc.maps = mapsDoc.maps.filter(x=>x!==m);
  mapsDoc.current = mapsDoc.maps[0].name; useMap();
  sel=null; editing=null; hwDraft=null; needFit=true;
  api("/api/maps", {doc:mapsDoc}); renderSidebar(); renderInspector(); loadDetails();
};

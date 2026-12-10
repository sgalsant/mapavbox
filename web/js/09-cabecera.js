// MapaVBox · Botones de la cabecera, usuario y mapas con nombre.
"use strict";

/* ---------- Botones de cabecera ---------- */
$("#bIPs").classList.toggle("on", showIPs);
$("#bIPs").onclick = ()=>{ showIPs=!showIPs; ls.set("mv.ips",showIPs); $("#bIPs").classList.toggle("on",showIPs); renderGraph(); };
$("#bFit").onclick = fitView;
$("#bUndo").onclick = ()=>undoLast();
document.addEventListener("keydown", e=>{
  if ((e.ctrlKey||e.metaKey) && !e.shiftKey && e.key.toLowerCase()==="z" && !e.target.closest("input,textarea,select") && !document.querySelector(".modal")){
    e.preventDefault(); undoLast();
  }
});
$("#legend").addEventListener("click", e=>{ if (e.target.closest("#legToggle")){ legendOpen=!legendOpen; ls.set("mv.legend", legendOpen); renderLegend(); } });
$("#bLayout").onclick = ()=>{ layout(true); fitView(); renderGraph(); };
$("#bRefresh").onclick = async ()=>{ await loadVMs(); await loadDetails(false, true); toast("Actualizado"); };
$("#bPng").onclick = exportPNG;
function exportPNG(){
  if (!nodes.length){ toast("No hay nada que exportar", true); return; }
  const keep=sel; sel=null; const inner=svgContent(true); sel=keep;
  const b=bounds(), pad=50, W=b.x1-b.x0+pad*2, H=b.y1-b.y0+pad*2+30;
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="${b.x0-pad} ${b.y0-pad-30} ${W} ${H}">`+
    `<defs>${$("#cvdefs").innerHTML}</defs><rect x="${b.x0-pad}" y="${b.y0-pad-30}" width="${W}" height="${H}" fill="#ffffff"/>`+
    `<text x="${b.x0-pad+20}" y="${b.y0-pad-4}" font-family="${FONT}" font-size="14" font-weight="700" fill="#0F172A">Mapa «${esc(isAuto()?"Máquinas encendidas":curMap().name)}» · ${new Date().toLocaleString("es-ES")}</text>${inner}</svg>`;
  const img=new Image(), url=URL.createObjectURL(new Blob([svg],{type:"image/svg+xml"}));
  img.onload=()=>{ const c=document.createElement("canvas"), s=2; c.width=W*s; c.height=H*s; const g=c.getContext("2d"); g.scale(s,s); g.drawImage(img,0,0);
    URL.revokeObjectURL(url); c.toBlob(bl=>{ const a=document.createElement("a"); a.href=URL.createObjectURL(bl); a.download="topologia-virtualbox.png"; a.click(); toast("Imagen guardada"); }); };
  img.onerror=()=>toast("No se pudo generar la imagen", true);
  img.src=url;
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

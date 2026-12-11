// MapaVBox · Carga de máquinas y detalles desde el servidor.
"use strict";

/* ---------- Carga ---------- */
async function loadVMs(){
  try{
    const j = await api("/api/vms");
    if (!j.ok){ vboxOK = false; vmList = []; renderSidebar(); renderEmpty(j.error); return; }
    const wasOK = vboxOK;
    vboxOK = j.vbox; vmList = j.vms;
    if (!vboxOK && (wasOK || !sel)){ sel="settings"; renderInspector(); }
    if (j.user){ me = j.user; renderUserChip(); }
    const ids = new Set(vmList.map(v=>v.uuid));
    if (isAuto()){
      const want = autoSelection(), same = want.size===selected.size && [...want].every(id=>selected.has(id));
      if (!same){ const grew = [...want].some(id=>!selected.has(id)); selected = want; if (grew) needFit = true; }
    } else if (vmList.length){ let ch=false; for (const id of [...selected]) if (!ids.has(id)){ selected.delete(id); ch=true; } if (ch) persistMap(); }
    if (freshMaps && vmList.length){ vmList.slice(0,8).forEach(v=>selected.add(v.uuid)); freshMaps=false; persistMap(); }
    renderSidebar();
  }catch(e){ renderEmpty("No hay conexión con MapaVBox. ¿Has cerrado la ventana del programa?"); }
}
async function loadDetails(quiet, fresh){
  const ids = [...selected];
  if (!vboxOK || !ids.length){ data = {vms:[], host:data.host}; afterData(); return; }
  if (busy && quiet) return;
  busy = true;
  try{
    const j = await api("/api/details?ids="+ids.join(",")+(fresh?"&fresh=1":""));
    if (j.ok){
      // Al arrancar una máquina, showvminfo puede fallar un instante (sesión bloqueada):
      // se conservan sus datos anteriores en vez de quitarla del mapa.
      const prev = new Map((data.vms||[]).filter(v=>v&&v.name).map(v=>[v.uuid, v]));
      j.vms = (j.vms||[]).map(v => (!v || !v.name) && prev.has(v&&v.uuid) ? prev.get(v.uuid) : v);
      data = j;
      if (j.host && j.host.version) $("#vver").textContent = "VirtualBox " + j.host.version.split("r")[0];
      afterData(quiet);
    }
  }catch(e){ if(!quiet) toast("No se pudo leer VirtualBox", true); }
  finally{ busy = false; }
}
function afterData(quiet){
  buildGraph();
  const added = layout(false);
  warnings = computeWarnings();
  if (sel && sel!=="host" && sel!=="settings" && !sel.startsWith("bak:") && !nodeById.has(sel)) sel = null;
  if (added===2 || (added && !quiet) || needFit){ fitView(); needFit=false; }
  renderGraph(); renderEmpty(); renderDock(); renderSidebar();
  if (!(quiet && (editing||hwDraft||infoEdit||fwdDraft||dhcpDraft||sel==="settings"))) renderInspector();
}

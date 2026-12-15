// MapaVBox · Arranque de la aplicación y refresco periódico.
"use strict";

/* ---------- Arranque y refresco ---------- */
(async ()=>{
  renderInspector(); renderDock(); renderLegend();
  await loadMaps(); await loadVMs(); needFit=true; await loadDetails();
  pollHost(); setInterval(pollHost, 2000);
  setInterval(()=>{
    if (!isAuto() || !linger.size) return;
    const want = autoSelection();
    if (want.size!==selected.size || [...want].some(id=>!selected.has(id))){
      selected = want;
      if (sel && sel.startsWith("vm:") && !selected.has(sel.slice(3))){ sel=null; editing=null; }
      loadDetails(true); return;
    }
    document.querySelectorAll("[data-linger]").forEach(t=>{ const id=t.dataset.linger;
      t.textContent = inUse(id) ? "Apagada · se queda mientras la usas" : `Apagada · se quita en ${lingerLeft(id)} s`; });
  }, 1000);
  startLive();
  setTimeout(()=>{ if (typeof checkUpdateAtStart==="function") checkUpdateAtStart(); }, 1500);
  // sondeo de respaldo (IPs de las Guest Additions); más lento si llegan avisos en vivo
  let lastPoll = 0;
  setInterval(async ()=>{
    const every = live ? 15000 : 6000;
    if (document.hidden || drag || editing || hwDraft || infoEdit || fwdDraft || dhcpDraft || Date.now()-lastPoll < every) return;
    lastPoll = Date.now();
    await loadVMs(); await loadDetails(true);
  }, 1000);
})();

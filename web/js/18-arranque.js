// MapaVBox · Arranque de la aplicación y refresco periódico.
"use strict";

/* ---------- Arranque y refresco ---------- */
(async ()=>{
  renderInspector(); renderDock(); renderLegend();
  await loadMaps(); await loadVMs(); needFit=true; await loadDetails();
  pollHost(); setInterval(pollHost, 2000);
  startLive();
  // sondeo de respaldo (IPs de las Guest Additions); más lento si llegan avisos en vivo
  let lastPoll = 0;
  setInterval(async ()=>{
    const every = live ? 15000 : 6000;
    if (document.hidden || drag || editing || hwDraft || infoEdit || fwdDraft || dhcpDraft || Date.now()-lastPoll < every) return;
    lastPoll = Date.now();
    await loadVMs(); await loadDetails(true);
  }, 1000);
})();

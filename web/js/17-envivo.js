// MapaVBox · Avisos en vivo del servidor (Server-Sent Events).
"use strict";

/* ---------- Cambios en vivo (avisos del servidor) ---------- */
let live = false, liveTimer = null, liveRefresh = null;
function startLive(){
  let es;
  try{ es = new EventSource("/api/events?t="+TOKEN); }catch(e){ return; }
  es.onopen = ()=>{ live = true; renderSidebar(); };
  es.onerror = ()=>{ live = false; renderSidebar(); };
  es.onmessage = ev=>{
    let m; try{ m = JSON.parse(ev.data); }catch(e){ return; }
    if (m.type==="capture"){ if (typeof onCaptureEvent==="function") onCaptureEvent(m); return; }
    if (m.type==="update"){ if (typeof onUpdateEvent==="function") onUpdateEvent(m.update); return; }
    if (m.type==="files"){ if (typeof onFilesEvent==="function") onFilesEvent(m); return; }
    if (m.type==="mcp"){ if (typeof onMCPEvent==="function") onMCPEvent(m); return; }
    if (m.type!=="change") return;
    clearTimeout(liveRefresh);
    liveRefresh = setTimeout(async ()=>{
      if (drag) return;
      await loadVMs(); await loadDetails(true);
      // tras encender, las IPs tardan en llegar: un repaso extra
      setTimeout(()=>{ if (!drag && !editing && !hwDraft && !infoEdit) loadDetails(true); }, 8000);
    }, 250);
  };
}

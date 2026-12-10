// MapaVBox · Uso de CPU y RAM del PC anfitrión.
"use strict";

/* ---------- Uso del anfitrión ---------- */
let hostTick = 0;
async function pollHost(){
  if (document.hidden) return;
  const detail = sel==="host" && (hostTick++ % 2 === 0 || !hostRunning);
  try{
    const j = await api("/api/host"+(detail?"?detail=1":""));
    if (!j.ok) return;
    hostStats = j; if (j.running) hostRunning = j.running;
    updateHostWidget();
    if (sel==="host") $("#insp").innerHTML = hostPanel();
    if (hwDraft==null && $("#hwCpus")) hwHints();
  }catch(e){}
}
function lastSample(){ const h=hostStats?.history||[]; return h[h.length-1] || {cpu:-1, mem:-1}; }
function lvlColor(p){ return p>85 ? "#EF4444" : p>60 ? "#F59E0B" : "#22C55E"; }
function updateHostWidget(){
  const s = lastSample();
  if (!hostStats.available || s.cpu<0){ $("#hostCpu").textContent="n/d"; } else { $("#hostCpu").textContent = Math.round(s.cpu)+" %"; $("#hostCpuBar").style.width = s.cpu+"%"; $("#hostCpuBar").style.background = lvlColor(s.cpu); }
  if (!hostStats.available || s.mem<0){ $("#hostMem").textContent="n/d"; } else {
    const used = hostStats.memTotalMB - hostStats.memAvailMB;
    $("#hostMem").textContent = (used/1024).toFixed(1).replace(".",",")+" / "+Math.round(hostStats.memTotalMB/1024)+" GB";
    $("#hostMemBar").style.width = s.mem+"%"; $("#hostMemBar").style.background = lvlColor(s.mem);
  }
}
function sparkline(vals, color){
  const W=300, H=54, n=90, pts = vals.slice(-n);
  if (pts.length<2) return `<svg viewBox="0 0 ${W} ${H}" width="100%" height="${H}"></svg>`;
  const step = W/(n-1), off = (n-pts.length)*step;
  const xy = pts.map((v,i)=>[off+i*step, H-2-(Math.max(0,Math.min(100,v))/100)*(H-4)]);
  const line = xy.map(p=>p[0].toFixed(1)+","+p[1].toFixed(1)).join(" ");
  return `<svg viewBox="0 0 ${W} ${H}" width="100%" height="${H}" preserveAspectRatio="none"><line x1="0" y1="${H/2}" x2="${W}" y2="${H/2}" stroke="#E2E8F0" stroke-dasharray="3 3"/><polygon points="${off},${H} ${line} ${W},${H}" fill="${color}" fill-opacity="0.12"/><polyline points="${line}" fill="none" stroke="${color}" stroke-width="2" vector-effect="non-scaling-stroke"/></svg>`;
}
function hostPanel(){
  if (!hostStats) return `<h3>Este PC</h3><div class="sub">Midiendo…</div>`;
  const s=lastSample(), hist=hostStats.history||[], tot=hostStats.memTotalMB, used=tot-hostStats.memAvailMB;
  let h = `<h3>Este PC (anfitrión)</h3><div class="sub">${hostStats.cores} procesadores lógicos · ${fmtMem(tot)} de RAM</div>`;
  if (!hostStats.available) return h + `<div class="note">No puedo medir el uso en este sistema.</div>`;
  h += `<div class="statcards">
    <div class="statcard"><div class="lbl">CPU</div><div class="big" style="color:${lvlColor(s.cpu)}">${Math.round(Math.max(0,s.cpu))} %</div>${sparkline(hist.map(x=>x.cpu), "#2563EB")}</div>
    <div class="statcard"><div class="lbl">RAM en uso</div><div class="big" style="color:${lvlColor(s.mem)}">${Math.round(Math.max(0,s.mem))} %</div><div class="sub" style="margin:0">${fmtMem(used)} de ${fmtMem(tot)}</div>${sparkline(hist.map(x=>x.mem), "#8B5CF6")}</div>
  </div><div class="hint">Últimos 90 segundos.</div>`;
  const run = hostRunning || [];
  const assigned = run.reduce((a,v)=>a+(v.memory||0),0), apct = tot? Math.min(100, assigned/tot*100) : 0;
  h += `<div class="sect">Máquinas encendidas (${run.length})</div>`;
  h += `<div style="font-size:13px">RAM reservada para ellas: <b>${fmtMem(assigned)}</b> de ${fmtMem(tot)} (${Math.round(apct)} %)</div><div class="assign"><i style="width:${apct}%;background:${lvlColor(apct)}"></i></div>`;
  h += run.length ? `<ul class="plain">${run.map(v=>{ const inMap = nodeById.has("vm:"+v.uuid);
      return `<li><span class="dot running"></span>${inMap?`<a href="#" data-go="vm:${v.uuid}" style="color:var(--ink);font-weight:600">${esc(v.name)}</a>`:`<span style="font-weight:600">${esc(v.name)}</span>`}<span style="flex:1"></span><span class="mono">${v.cpus} vCPU · ${esc(fmtMem(v.memory))}</span></li>`; }).join("")}</ul>`
    : `<div class="sub">Ninguna.</div>`;
  h += `<div class="note">Cada máquina encendida reserva su RAM del PC. Si la suma se acerca al total, el ordenador irá muy lento o VirtualBox no podrá arrancar más máquinas: baja la memoria de alguna o apágala.</div>`;
  return h;
}
$("#hostw").onclick = ()=>{ sel = sel==="host" ? null : "host"; editing=null; hwDraft=null; hostRunning=null; renderGraph(); renderInspector(); pollHost(); };

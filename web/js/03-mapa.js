// MapaVBox · Construcción del grafo, disposición automática y dibujo SVG del mapa.
"use strict";

/* ---------- Grafo ---------- */
function netIdOf(vm, nic){
  if (nic.type==="nat") return "nat:"+vm.uuid+":"+nic.slot;
  return nic.type+":"+(nic.network||"?");
}
function buildGraph(){
  nodes = []; edges = []; nodeById = new Map();
  const add = n => { if (!nodeById.has(n.id)){ nodeById.set(n.id,n); nodes.push(n);} return nodeById.get(n.id); };
  for (const vm of data.vms){
    if (!vm || !vm.name) continue;
    add({id:"vm:"+vm.uuid, kind:"vm", w:200, h: 76 + stubRows(unattachedNics(vm).length)*22, vm});
    for (const nic of vm.nics||[]){
      if (nic.type==="none" || nic.type==="null") continue;
      const id = netIdOf(vm,nic);
      const fw = nic.type==="nat" ? (vm.forwards||[]).filter(f=>f.via==="nat" && f.slot===nic.slot) : [];
      const n = add({id, kind:"net", type:nic.type, name:nic.network, w: nic.type==="nat"?(fw.length?150:128):184, h: nic.type==="nat"?(fw.length?60:44):50, owner: nic.type==="nat"? vm : null, ownerSlot:nic.slot, fwd:fw});
      edges.push({id:vm.uuid+":"+nic.slot, a:"vm:"+vm.uuid, b:n.id, vm, nic});
    }
  }
  // índice para aristas paralelas
  const groups = {};
  for (const e of edges){ const k=e.a+"|"+e.b; (groups[k]=groups[k]||[]).push(e); }
  for (const k in groups){ const g=groups[k]; g.forEach((e,i)=>{ e.par = i-(g.length-1)/2; }); }
}

/* ---------- Disposición automática (fuerzas) ---------- */
function hashRand(str){ let h=2166136261; for (const c of str){ h^=c.charCodeAt(0); h=Math.imul(h,16777619);} return ((h>>>0)%10000)/10000; }
function layout(full){
  let fresh = false;
  if (full){ pos = {}; }
  const newIds = nodes.filter(n=>!pos[n.id]).map(n=>n.id);
  if (!newIds.length) return 0;
  if (newIds.length === nodes.length){ fresh = true;
    const vms = nodes.filter(n=>n.kind==="vm"), R = 140 + vms.length*42;
    vms.forEach((n,i)=>{ const a = i/vms.length*Math.PI*2 - Math.PI/2; pos[n.id] = {x:Math.cos(a)*R*1.3, y:Math.sin(a)*R}; });
  }
  for (const id of newIds){
    if (pos[id]) continue;
    const nb = edges.filter(e=>e.a===id||e.b===id).map(e=>e.a===id?e.b:e.a).filter(o=>pos[o]);
    let x=0,y=0;
    if (nb.length){ nb.forEach(o=>{x+=pos[o].x;y+=pos[o].y;}); x/=nb.length; y/=nb.length; }
    else if (!fresh){ const c = centerOfView(); x=c.x; y=c.y; }
    if (nb.length===1){ const a=hashRand(id)*Math.PI*2; pos[id] = {x: x+Math.cos(a)*230, y: y+Math.sin(a)*170}; }
    else pos[id] = {x: x + (hashRand(id)-.5)*160, y: y + (hashRand(id+"y")-.5)*160};
  }
  const movable = new Set(fresh ? nodes.map(n=>n.id) : newIds);
  simulate(movable, fresh ? 500 : 250);
  savePos();
  return fresh ? 2 : 1;
}
function simulate(movable, iters){
  const N = nodes;
  for (let it=0; it<iters; it++){
    const alpha = 1 - it/iters;
    const d = new Map(N.map(n=>[n.id,{x:0,y:0}]));
    for (let i=0;i<N.length;i++) for (let j=i+1;j<N.length;j++){
      const a=N[i], b=N[j], pa=pos[a.id], pb=pos[b.id];
      let dx=pb.x-pa.x, dy=pb.y-pa.y; let dist=Math.hypot(dx,dy)||0.01;
      const minD = (Math.max(a.w,a.h)+Math.max(b.w,b.h))/2 + 46;
      let f = 26000/(dist*dist); if (dist<minD) f += (minD-dist)*0.6;
      dx/=dist; dy/=dist;
      d.get(a.id).x -= dx*f; d.get(a.id).y -= dy*f*1.25;
      d.get(b.id).x += dx*f; d.get(b.id).y += dy*f*1.25;
    }
    for (const e of edges){
      const pa=pos[e.a], pb=pos[e.b]; let dx=pb.x-pa.x, dy=pb.y-pa.y; const dist=Math.hypot(dx,dy)||0.01;
      const f=(dist-210)*0.06; dx/=dist; dy/=dist;
      d.get(e.a).x += dx*f; d.get(e.a).y += dy*f; d.get(e.b).x -= dx*f; d.get(e.b).y -= dy*f;
    }
    const cap = 34*alpha+2;
    for (const n of N){
      if (!movable.has(n.id)) continue;
      const v=d.get(n.id); v.x -= pos[n.id].x*0.012; v.y -= pos[n.id].y*0.018;
      const m=Math.hypot(v.x,v.y); const s = m>cap? cap/m : 1;
      pos[n.id].x += v.x*s; pos[n.id].y += v.y*s;
    }
  }
}
function savePos(){ persistMap(); }

/* ---------- Vista ---------- */
function stageSize(){ const r=$("#stage").getBoundingClientRect(); return {w:r.width,h:r.height}; }
function centerOfView(){ const s=stageSize(); return {x:(s.w/2-view.x)/view.k, y:(s.h/2-view.y)/view.k}; }
function bounds(){
  let x0=Infinity,y0=Infinity,x1=-Infinity,y1=-Infinity;
  for (const n of nodes){ const p=pos[n.id]; x0=Math.min(x0,p.x-n.w/2); y0=Math.min(y0,p.y-n.h/2); x1=Math.max(x1,p.x+n.w/2); y1=Math.max(y1,p.y+n.h/2); }
  return {x0,y0,x1,y1};
}
function fitView(){
  if (!nodes.length){ const s=stageSize(); view={x:s.w/2,y:s.h/2,k:1}; applyView(); return; }
  const b=bounds(), s=stageSize(), px=60, pt=40, pb=120;
  const k = Math.min(1.2, (s.w-px*2)/Math.max(1,b.x1-b.x0), (s.h-pt-pb)/Math.max(1,b.y1-b.y0));
  view.k = Math.max(0.25,k);
  view.x = s.w/2 - (b.x0+b.x1)/2*view.k;
  view.y = pt + (s.h-pt-pb)/2 - (b.y0+b.y1)/2*view.k;
  applyView();
}
function applyView(){ const t=`translate(${view.x},${view.y}) scale(${view.k})`; $("#vp").setAttribute("transform",t); $("#tmp").setAttribute("transform",t);
  const p=$("#zPct"); if (p) p.textContent = Math.round(view.k*100)+"%"; }
// Zoom con los botones o el teclado, centrado en el lienzo.
function zoomBy(f){
  const s=stageSize(), k2=Math.min(2.5,Math.max(0.2,view.k*f));
  view.x = s.w/2-(s.w/2-view.x)*k2/view.k; view.y = s.h/2-(s.h/2-view.y)*k2/view.k; view.k=k2; applyView();
}

/* ---------- Dibujo SVG ---------- */
const FONT = "Segoe UI, system-ui, Arial, sans-serif";
const MONO = "Consolas, Cascadia Mono, DejaVu Sans Mono, monospace";
function clipRect(n, p, tx, ty){
  const dx=tx-p.x, dy=ty-p.y; if (!dx && !dy) return {x:p.x,y:p.y};
  const hw=n.w/2+3, hh=n.h/2+3; const s = Math.min(hw/Math.abs(dx||1e-9), hh/Math.abs(dy||1e-9));
  return {x:p.x+dx*s, y:p.y+dy*s};
}
function nodeProblems(id){ let lv=null; for (const w of warnings) if (w.nodes.includes(id)){ if (w.level==="error") return "error"; if (w.level==="warn") lv="warn"; } return lv; }
function svgContent(exp){
  const related = new Set();
  const selN = !!sel && nodeById.has(sel);
  if (selN){ related.add(sel); for (const e of edges) if (e.a===sel||e.b===sel){ related.add(e.a); related.add(e.b); related.add("e:"+e.id);} }
  const dim = id => selN && !related.has(id) ? ' opacity="0.22"' : "";
  let E="", L="", Nd="";
  const placed=[];
  for (const e of edges){
    const A=nodeById.get(e.a), B=nodeById.get(e.b), pa=pos[e.a], pb=pos[e.b];
    const col=(T[e.nic.type]||T.generic).color;
    let cx=(pa.x+pb.x)/2, cy=(pa.y+pb.y)/2;
    if (e.par){ const dx=pb.x-pa.x, dy=pb.y-pa.y, L0=Math.hypot(dx,dy)||1; cx += -dy/L0*e.par*56; cy += dx/L0*e.par*56; }
    const s = clipRect(A,pa, e.par?cx:pb.x, e.par?cy:pb.y), t = clipRect(B,pb, e.par?cx:pa.x, e.par?cy:pa.y);
    const path = e.par ? `M${s.x},${s.y} Q${cx},${cy} ${t.x},${t.y}` : `M${s.x},${s.y} L${t.x},${t.y}`;
    const hl = selN && related.has("e:"+e.id);
    const dash = e.nic.cable ? "" : ' stroke-dasharray="7 6"';
    E += `<g data-edge="${e.id}"${dim("e:"+e.id)}${isFresh(e.id)?' class="fresh"':""}><title>Adaptador ${e.nic.slot} de «${esc(e.vm.name)}» · doble clic para cambiar su configuración</title><path d="${path}" stroke="transparent" stroke-width="14" fill="none"/>`+
         (selEdge===e.id ? `<path d="${path}" stroke="${col}" stroke-opacity=".22" stroke-width="12" fill="none" stroke-linecap="round"/>` : "")+
         `<path d="${path}" stroke="${col}" stroke-width="${hl?3.6:2.6}" fill="none" stroke-linecap="round"${dash}/></g>`;
    // etiqueta cerca de la VM
    let txt = "Adap. "+e.nic.slot; if (showIPs && e.nic.guestIP) txt += " · " + e.nic.guestIP;
    if (!e.nic.cable) txt += " · sin cable";
    // Máquina seleccionada que se puede cambiar: sus etiquetas se resaltan como asas para arrastrar
    const grab = !exp && sel===e.a && canWrite(e.vm) && (isOff(e.vm.state)||isLive(e.vm.state));
    const w = txt.length*6.7+14+(grab?14:0);
    // posición a lo largo de la línea que no choque con otras etiquetas ni con las cajas
    const at = tt => e.par ? {x:(1-tt)*(1-tt)*s.x+2*(1-tt)*tt*cx+tt*tt*t.x, y:(1-tt)*(1-tt)*s.y+2*(1-tt)*tt*cy+tt*tt*t.y} : {x:s.x+(t.x-s.x)*tt, y:s.y+(t.y-s.y)*tt};
    const hits = (x,y) => placed.some(r=>Math.abs(r.x-x)<(r.w+w)/2+4 && Math.abs(r.y-y)<22) ||
      nodes.some(nn=>{ const pp=pos[nn.id]; return Math.abs(pp.x-x)<nn.w/2+w/2-2 && Math.abs(pp.y-y)<nn.h/2+8; });
    let best = at(0.28);
    for (const tt of [0.28,0.4,0.2,0.5,0.34,0.6,0.15,0.7]){ const q=at(tt); if (!hits(q.x,q.y)){ best=q; break; } }
    const lx=best.x, ly=best.y; placed.push({x:lx,y:ly,w});
    const cls = [isFresh(e.id)?"fresh":"", grab?"grab":""].join(" ").trim();
    L += `<g data-edge="${e.id}" data-elabel="${e.id}"${dim("e:"+e.id)}${cls?` class="${cls}"`:""}><title>${grab?`Arrastra a otra red (o a «Nueva red») para cambiar a qué se conecta el adaptador ${e.nic.slot} · Esc cancela\n`:""}Doble clic: ver y cambiar la configuración del adaptador ${e.nic.slot}</title>`+
         (grab ? `<rect x="${lx-w/2-3}" y="${ly-13}" width="${w+6}" height="26" rx="13" fill="${col}" fill-opacity=".14"/>` : "")+
         `<rect x="${lx-w/2}" y="${ly-10}" width="${w}" height="20" rx="10" fill="${selEdge===e.id||grab?col+"1F":"#fff"}" stroke="${col}" stroke-width="${selEdge===e.id||grab?2.4:1.3}"/>`+
         (grab ? `<g fill="${col}">${[0,1,2].map(r=>[0,1].map(c=>`<circle cx="${lx-w/2+8+c*4}" cy="${ly-4+r*4}" r="1.3"/>`).join("")).join("")}</g>` : "")+
         (typeof capOf==="function" && capOf(e.vm.uuid, e.nic.slot) && !exp ? `<circle class="recmap" cx="${lx+w/2-2}" cy="${ly-9}" r="5" fill="#DC2626" stroke="#fff" stroke-width="1.5"><title>Capturando el tráfico de este adaptador</title></circle>` : "")+
         `<text x="${lx+(grab?6:0)}" y="${ly+4}" text-anchor="middle" font-family="${MONO}" font-size="11" fill="#0F172A"${grab?' font-weight="700"':""}>${esc(txt)}</text></g>`;
  }
  for (const n of nodes){
    const p=pos[n.id], x=p.x-n.w/2, y=p.y-n.h/2, isSel = sel===n.id, prob=nodeProblems(n.id);
    const lg = n.kind==="vm" && !exp && isAuto() && linger.has(n.vm.uuid) && !isLive(n.vm.state);
    let g = `<g data-node="${esc(n.id)}" transform="translate(${x},${y})"${dim(n.id)}${(isFresh(n.id)||lg)?` class="${[isFresh(n.id)?"fresh":"", lg?"lingering":""].join(" ").trim()}"`:""}>`;
    if (n.kind==="vm" && n.vm.description) g += `<title>${esc(n.vm.name+"\n\n"+n.vm.description)}</title>`;
    if (n.kind==="vm"){
      const vm=n.vm, sc=stColor(vm.state), on=vm.state==="running";
      g += (isSel?`<rect x="-5" y="-5" width="${n.w+10}" height="${n.h+10}" rx="15" fill="none" stroke="#2563EB" stroke-opacity="0.18" stroke-width="6"/>`:"")+
           `<rect width="${n.w}" height="${n.h}" rx="11" fill="#fff" stroke="${isSel?"#2563EB":"#D5DAE1"}" stroke-width="${isSel?2:1.2}" filter="url(#${isSel?"sh2":"sh"})"/>`+
           `<rect x="0" y="14" width="3.5" height="${76-28}" rx="1.75" fill="${sc}"/>`+
           `<rect x="12" y="20" width="30" height="21" rx="3" fill="#1E293B"/><rect x="15" y="23" width="24" height="15" rx="1.5" fill="${on?"#4ADE80":vm.state==="paused"?"#FBBF24":"#475569"}"/>`+
           `<rect x="24" y="42" width="6" height="5" fill="#1E293B"/><rect x="18" y="47" width="18" height="3" rx="1.5" fill="#1E293B"/>`+
           `<text x="52" y="25" font-family="${FONT}" font-size="13.5" font-weight="700" fill="#0F172A">${esc(trunc(vm.name,19))}</text>`+
           `<circle cx="56" cy="40" r="3.6" fill="${sc}"/>`+
           `<text x="64" y="44" font-family="${FONT}" font-size="11" fill="#64748B">${esc(trunc(stLabel(vm.state)+(vm.osType?" · "+osShort(vm.osType):""),21))}</text>`+
           `<text x="52" y="62" font-family="${MONO}" font-size="10.5" fill="#334155">${vm.cpus||"?"} vCPU · ${esc(fmtMem(vm.memory))} RAM</text>`;
    } else {
      const ty=T[n.type]||T.generic, col=ty.color, missing = isMissing(n);
      const rx = n.type==="nat"? 12 : n.h/2;
      g += `<rect width="${n.w}" height="${n.h}" rx="${rx}" fill="#fff" filter="url(#sh)"/>`+
           `<rect width="${n.w}" height="${n.h}" rx="${rx}" fill="${col}" fill-opacity="${isSel?0.16:0.09}" stroke="${missing?"#DC2626":col}" stroke-width="${isSel?2.6:1.5}"${missing?' stroke-dasharray="5 4"':""}/>`;
      if (n.type==="nat"){
        g += `<text x="${n.w/2}" y="19" text-anchor="middle" font-family="${FONT}" font-size="10" font-weight="700" letter-spacing="1" fill="${col}">NAT</text>`+
             `<text x="${n.w/2}" y="35" text-anchor="middle" font-family="${FONT}" font-size="12" font-weight="600" fill="#0F172A">→ Internet</text>`;
        if ((n.fwd||[]).length) g += `<text x="${n.w/2}" y="51" text-anchor="middle" font-family="${MONO}" font-size="10" fill="#9A3412"><title>Reenvío de puertos: puerto del PC → puerto de la máquina</title>⇄ ${esc(trunc(n.fwd.map(f=>f.hostPort+"→"+f.guestPort).join(" · "),22))}</text>`;
      } else {
        g += `<text x="${n.w/2}" y="19" text-anchor="middle" font-family="${FONT}" font-size="9.5" font-weight="700" letter-spacing="1" fill="${col}">${esc(ty.short)}</text>`+
             `<text x="${n.w/2}" y="37" text-anchor="middle" font-family="${FONT}" font-size="13" font-weight="700" fill="#0F172A">${esc(trunc(n.name,22))}</text>`;
        const dh = n.type==="intnet" && dhcpOf(n.name);
        if (dh) g += `<g><title>${dh.enabled?`DHCP de VirtualBox: reparte ${esc(dh.lower)} – ${esc(dh.upper)}`:"DHCP de VirtualBox desactivado"}</title><rect x="${n.w-46}" y="-8" width="40" height="16" rx="8" fill="${dh.enabled?"#15803D":"#94A3B8"}" stroke="#fff" stroke-width="1.5"/><text x="${n.w-26}" y="3.5" text-anchor="middle" font-family="${FONT}" font-size="9" font-weight="800" letter-spacing=".5" fill="#fff">DHCP</text></g>`;
      }
    }
    if (n.kind==="vm" && !exp){
      const ok = isOff(n.vm.state) && canWrite(n.vm) && (n.vm.nics||[]).some(x=>x.type==="none");
      g += `<g data-port="${esc(n.id)}" style="cursor:${ok?"crosshair":"not-allowed"}"><title>${ok?"Arrastra hasta una red para conectar una tarjeta nueva (o hasta otra máquina para unirlas con una red interna)":!canWrite(n.vm)?"Solo lectura para tu usuario":!isOff(n.vm.state)?"Apaga la máquina para añadir tarjetas":"No quedan huecos para más tarjetas"}</title><circle cx="${n.w}" cy="${n.h/2}" r="10" fill="${ok?"#0F172A":"#CBD5E1"}" stroke="#fff" stroke-width="2"/><path d="M${n.w-4.5} ${n.h/2}h9M${n.w} ${n.h/2-4.5}v9" stroke="#fff" stroke-width="2" stroke-linecap="round"/></g>`;
    }
    if (n.kind==="vm") g += stubsSVG(n, exp);
    // Mapa automático: máquina recién apagada que sigue visible unos segundos
    if (n.kind==="vm" && !exp && isAuto() && linger.has(n.vm.uuid) && !isLive(n.vm.state)){
      const id=n.vm.uuid, txt = inUse(id) ? "Apagada · se queda mientras la usas" : `Apagada · se quita en ${lingerLeft(id)} s`;
      g += `<rect x="-5" y="-5" width="${n.w+10}" height="${n.h+10}" rx="16" fill="none" stroke="#94A3B8" stroke-width="1.6" stroke-dasharray="6 5"/>`+
           `<g><rect x="${n.w/2-98}" y="-24" width="196" height="18" rx="9" fill="#475569"/>`+
           `<text data-linger="${esc(id)}" x="${n.w/2}" y="-11.5" text-anchor="middle" font-family="${FONT}" font-size="10.5" font-weight="700" fill="#fff">${txt}</text></g>`;
    }
    // Botones «>_ SSH» y «↗ WEB» sobre el borde inferior de la caja (no en la imagen exportada)
    const sshIdx = n.kind==="vm" && !exp ? (n.vm.forwards||[]).findIndex(isSSHf) : -1;
    if (sshIdx>=0){
      const live=isLive(n.vm.state), f=n.vm.forwards[sshIdx], bx=n.w-84, by=n.h-9;
      g += `<g data-sshbtn="${esc(n.vm.uuid)}|${sshIdx}" style="cursor:${live?"pointer":"not-allowed"}"><title>${live?`Abrir SSH (puerto ${+f.hostPort} del PC → ${+f.guestPort} de la máquina)`:"Arranca la máquina para abrir SSH"}</title>`+
           `<rect x="${bx}" y="${by}" width="52" height="18" rx="9" fill="${live?"#0D9488":"#fff"}" stroke="${live?"#fff":"#CBD5E1"}" stroke-width="${live?2:1.2}"/>`+
           `<text x="${bx+26}" y="${by+12.5}" text-anchor="middle" font-family="${MONO}" font-size="10.5" font-weight="700" fill="${live?"#fff":"#94A3B8"}">&gt;_ SSH</text></g>`;
    }
    // Si hay varias webs, se prefiere la HTTPS (el 80 suele redirigir al 443 del PC, que no es el reenviado)
    const webF = n.kind==="vm" && !exp ? (n.vm.forwards||[]) : [];
    const httpsIdx = webF.findIndex(f=>isWebf(f) && webURL(f).startsWith("https"));
    const webIdx = httpsIdx>=0 ? httpsIdx : webF.findIndex(isWebf);
    if (webIdx>=0){
      const live=isLive(n.vm.state), f=n.vm.forwards[webIdx], bx=n.w-(sshIdx>=0?142:84), by=n.h-9;
      const more=(n.vm.forwards||[]).filter(isWebf).length-1;
      g += `<g data-webbtn="${esc(n.vm.uuid)}|${webIdx}" style="cursor:${live?"pointer":"not-allowed"}"><title>${live?(more?`Tiene ${more+1} webs reenviadas: pulsa para elegir cuál abrir`:`Abrir ${esc(webURL(f))} en el navegador (puerto ${f.guestPort} de la máquina)`):"Arranca la máquina para abrir su web"}</title>`+
           `<rect x="${bx}" y="${by}" width="52" height="18" rx="9" fill="${live?"#7C3AED":"#fff"}" stroke="${live?"#fff":"#CBD5E1"}" stroke-width="${live?2:1.2}"/>`+
           `<text x="${bx+26}" y="${by+12.5}" text-anchor="middle" font-family="${MONO}" font-size="10.5" font-weight="700" fill="${live?"#fff":"#94A3B8"}">${more?"WEB ▾":"↗ WEB"}</text></g>`;
    }
    // Botón «⇄ PUERTOS» para el resto de reenvíos (los que no son SSH ni web), p. ej. 8445 de IRIS
    const otherF = n.kind==="vm" && !exp ? (n.vm.forwards||[]).filter(f=>!isSSHf(f) && !isWebf(f)) : [];
    if (otherF.length){
      const live=isLive(n.vm.state), by=n.h-9, bx=n.w-26-(sshIdx>=0?58:0)-(webIdx>=0?58:0)-58;
      const lab = otherF.length===1 ? "⇄ "+otherF[0].hostPort : "⇄ "+otherF.length+" más";
      g += `<g data-portbtn="${esc(n.vm.uuid)}" style="cursor:pointer"><title>${otherF.length===1?`Reenvío «${esc(otherF[0].name)}»: puerto ${otherF[0].hostPort} del PC → ${otherF[0].guestPort} de la máquina`:`${otherF.length} reenvíos más (${otherF.map(f=>f.hostPort).join(", ")})`}. Pulsa para abrirlo o copiar la dirección${live?"":" (la máquina está apagada)"}</title>`+
           `<rect x="${bx}" y="${by}" width="52" height="18" rx="9" fill="${live?"#0369A1":"#fff"}" stroke="${live?"#fff":"#CBD5E1"}" stroke-width="${live?2:1.2}"/>`+
           `<text x="${bx+26}" y="${by+12.5}" text-anchor="middle" font-family="${MONO}" font-size="10" font-weight="700" fill="${live?"#fff":"#94A3B8"}">${esc(lab)}</text></g>`;
    }
    if (n.kind==="vm" && !canWrite(n.vm)){
      g += `<g transform="translate(${n.w-22},${n.h-24})"><title>Solo lectura para tu usuario</title><path d="M3 8 V5.5 a4 4 0 0 1 8 0 V8" fill="none" stroke="#B91C1C" stroke-width="1.8"/><rect x="1" y="8" width="12" height="9" rx="2" fill="#B91C1C"/></g>`;
    }
    if (prob){ const c = prob==="error"?"#DC2626":"#D97706";
      g += `<circle cx="${n.w-4}" cy="4" r="9" fill="${c}" stroke="#fff" stroke-width="2"/><text x="${n.w-4}" y="8.5" text-anchor="middle" font-family="${FONT}" font-size="12" font-weight="800" fill="#fff">!</text>`; }
    Nd += g + "</g>";
  }
  const gf = groupFrames(exp);
  return gf.back + E + Nd + L + gf.front; // marcos detrás, nombres de grupo encima de todo
}
function renderGraph(){ $("#vp").innerHTML = svgContent(); applyView(); renderLegend(); }
let legendOpen = ls.get("mv.legend", true);
// Tarjetas instaladas pero «No conectadas»: pastillas discontinuas bajo la máquina, que se arrastran a una red.
function unattachedNics(vm){ return (vm.nics||[]).filter(x=>x.type==="null"); }
function stubRows(k){ return k ? Math.ceil(k/(k>2?3:2)) : 0; }
function stubsSVG(n, exp){
  const list = unattachedNics(n.vm); if (!list.length) return "";
  const vm = n.vm, can = canWrite(vm) && (isOff(vm.state)||isLive(vm.state));
  // Las pastillas van dentro de la caja (que crece) para no chocar con los enlaces ni sus etiquetas.
  const per = list.length>2 ? 3 : 2, w = per===3 ? 56 : 92, gap = 6;
  let s = "";
  list.forEach((nic, i)=>{
    const row = Math.floor(i/per), inRow = Math.min(per, list.length-row*per), col = i%per;
    const x0 = n.w/2 - (inRow*w + (inRow-1)*gap)/2, x = x0 + col*(w+gap), y = 70 + row*22;
    const id = vm.uuid+":"+nic.slot, on = selEdge===id;
    // Con la máquina seleccionada, las tarjetas libres se resaltan: se pueden pulsar o arrastrar para conectarlas.
    const hot = can && sel===n.id && !exp;
    const tip = can ? (hot ? `Adaptador ${nic.slot} sin conectar: púlsalo para elegir a qué red conectarlo, o arrástralo hasta una red (o a un hueco para crear una nueva) · Supr para eliminarlo`
                           : `Adaptador ${nic.slot} sin conectar: arrástralo a una red para conectarlo (o a un hueco para elegir la red). Clic para seleccionar la máquina · Supr para eliminarlo`)
                : canWrite(vm) ? "Espera a que la máquina termine de cambiar de estado" : "Solo lectura para tu usuario";
    const stroke = hot ? "#2563EB" : on ? "#475569" : "#94A3B8", fill = hot ? (on ? "#DBEAFE" : "#EFF6FF") : on ? "#E2E8F0" : "#F8FAFC";
    s += `<g data-stub="${id}" class="${hot?"stubhot":""}" style="cursor:${can?(hot?"pointer":"grab"):"not-allowed"}"><title>${tip}</title>`+
      (hot ? `<rect class="stubhalo" x="${x-3}" y="${y-3}" width="${w+6}" height="24" rx="12" fill="#2563EB" fill-opacity=".16"/>` : "")+
      `<rect x="${x}" y="${y}" width="${w}" height="18" rx="9" fill="${fill}" stroke="${stroke}" stroke-width="${hot||on?2:1.3}"${hot?"":` stroke-dasharray="4 3"`}/>`+
      (hot ? `<path d="M${x+6} ${y+9}h8M${x+10} ${y+5}v8" stroke="#2563EB" stroke-width="1.8" stroke-linecap="round"/>`
           : `<circle cx="${x+10}" cy="${y+9}" r="3.2" fill="none" stroke="#64748B" stroke-width="1.5"/>`)+
      `<text x="${x+18}" y="${y+12.5}" font-family="${MONO}" font-size="10" fill="${hot?"#1E3A8A":"#334155"}"${hot?' font-weight="700"':""}>${per===3?nic.slot+(hot?" conectar":" libre"):"Adap. "+nic.slot+(hot?" · conectar":" · libre")}</text></g>`;
  });
  return s;
}
function renderLegend(){
  const L = $("#legend"); L.classList.toggle("closed", !legendOpen);
  if (!legendOpen){ L.innerHTML = `<button class="legbtn" id="legToggle" title="Mostrar la leyenda">${I("map")}Leyenda</button>`; return; }
  const used = new Set(edges.map(e=>e.nic.type));
  const list = used.size ? [...used] : ["intnet","natnetwork","nat","bridged","hostonly"];
  L.innerHTML = list.map(t=>`<div><i style="border-color:${T[t].color}"></i>${T[t].label}</div>`).join("") +
    `<div><i style="border-color:#64748B;border-top-style:dashed"></i>Cable desconectado</div>`+
    (data.vms.some(v=>unattachedNics(v).length) ? `<div><b class="legstub">Adap. · libre</b>Tarjeta sin conectar (arrástrala)</div>` : "") +
    (vmList.some(v=>(v.groups||[]).length) ? `<label class="leggrp"><input type="checkbox" id="legGroups" ${showGroups?"checked":""}> Grupos de VirtualBox</label>` : "") +
    `<button class="legx" id="legToggle" title="Ocultar la leyenda">${I("x")}</button>`;
}
function renderEmpty(err){
  const el=$("#empty");
  const btn = `<br><button class="btn pri" style="pointer-events:auto;margin-top:12px" onclick="openSettings()">${I("sliders")}Indicar la ruta de VBoxManage</button>`;
  if (err){ el.innerHTML = `<div><b>No puedo hablar con VirtualBox</b>${esc(err)}${btn}</div>`; return; }
  if (!vboxOK){ el.innerHTML = `<div><b>No encuentro VBoxManage</b>VirtualBox puede estar instalado en otra carpeta o no estar en el PATH del sistema. Indica dónde está su VBoxManage.${btn}</div>`; return; }
  if (!vmList.length){ el.innerHTML = `<div><b>No hay máquinas virtuales${me?" para «"+esc(me.name)+"»":""}</b>Crea o importa alguna en VirtualBox y pulsa «Actualizar».<br><br><span style="font-size:12.5px">Las máquinas son de cada usuario de Windows: si las registró otro usuario (por ejemplo, el administrador), con este usuario no aparecen. Hay que importarlas o añadirlas (Máquina → Añadir) con tu usuario.${me&&me.elevated?" <b>Estás ejecutando MapaVBox como administrador</b>: así VirtualBox muestra las máquinas del administrador, no las tuyas. Ábrelo con doble clic normal.":""}</span></div>`; return; }
  if (!selected.size && isAuto()){ el.innerHTML = `<div><b>No hay máquinas encendidas</b>Cuando arranques alguna aparecerá aquí automáticamente.</div>`; return; }
  if (!selected.size){ el.innerHTML = `<div><b>Elige qué máquinas ver</b>Márcalas en la lista de la izquierda: aparecerán aquí con sus tarjetas de red.</div>`; return; }
  el.innerHTML = "";
}

/* ---------- Grupos de VirtualBox en el mapa ----------
   Un marco discontinuo alrededor de las máquinas del mismo grupo (el primero de cada una),
   con el nombre arriba. Se puede ocultar desde la leyenda. */
let showGroups = ls.get("mv.showGroups", true);
function vmGroupOf(uuid){ const v = vmList.find(x=>x.uuid===uuid) || data.vms.find(x=>x.uuid===uuid); return v && (v.groups||[])[0]; }
function groupFrames(exp){
  if (!showGroups) return {back:"", front:""};
  const by = new Map();
  for (const n of nodes){ if (n.kind!=="vm") continue; const g = vmGroupOf(n.vm.uuid); if (!g) continue; if (!by.has(g)) by.set(g, []); by.get(g).push(n); }
  let h = "", f = "", k = 0;
  const pal = ["#0EA5E9","#A855F7","#F59E0B","#10B981","#EC4899","#64748B"];
  for (const [g, ns] of [...by.entries()].sort((a,b)=>a[0].localeCompare(b[0]))){
    let x0=Infinity, y0=Infinity, x1=-Infinity, y1=-Infinity;
    for (const n of ns){ const p = pos[n.id]; if (!p) continue; x0=Math.min(x0,p.x-n.w/2); y0=Math.min(y0,p.y-n.h/2); x1=Math.max(x1,p.x+n.w/2); y1=Math.max(y1,p.y+n.h/2); }
    if (!isFinite(x0)) continue;
    const pad = 22, c = pal[k++ % pal.length], name = g.split("/").filter(Boolean).join(" › ");
    const w = name.length*6.6 + 20;
    h += `<g class="vgframe" pointer-events="none"><rect x="${x0-pad}" y="${y0-pad-12}" width="${x1-x0+pad*2}" height="${y1-y0+pad*2+12}" rx="18" fill="${c}" fill-opacity=".045" stroke="${c}" stroke-opacity=".55" stroke-width="1.5" stroke-dasharray="6 5"/><title>${esc(name)}</title></g>`;
    f += `<g class="vgname" pointer-events="none"><rect x="${x0-pad+12}" y="${y0-pad-22}" width="${w}" height="20" rx="10" fill="#fff" stroke="${c}" stroke-opacity=".7"/>`+
         `<text x="${x0-pad+12+w/2}" y="${y0-pad-8}" text-anchor="middle" font-family="${FONT}" font-size="11" font-weight="700" fill="${c}">${esc(name)}</text></g>`;
  }
  return {back:h, front:f};
}

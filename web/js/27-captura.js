// MapaVBox · Capturar el tráfico de una tarjeta (.pcap con tamaño máximo) y verlo en Wireshark.
"use strict";

/* ---------- Captura de tráfico ---------- */
let capState = {active:[], files:[], dir:"", wireshark:""};
const capOf = (uuid, slot) => capState.active.find(c=>c.uuid===uuid && c.slot===slot);
const fmtMB = b => (b/1048576).toLocaleString("es-ES", {maximumFractionDigits: b<10485760?1:0});

async function loadCaptures(){ const j = await apiSafe("/api/capture"); if (j.ok){ capState = j; capRefresh(); } }
function capRefresh(){
  renderGraph();
  // en el panel solo se actualizan las filas de captura (para no cortar lo que se esté escribiendo)
  document.querySelectorAll("[data-caprow]").forEach(el=>{ const [u,s]=el.dataset.caprow.split("|"); el.outerHTML = capRow(data.vms.find(v=>v.uuid===u), +s); });
  const fl = $("#capFiles"); if (fl){ const vm = data.vms.find(v=>v.uuid===fl.dataset.uuid); if (vm) fl.outerHTML = capFilesSection(vm); }
}
// Fila de captura dentro de la tarjeta de red del panel
function capRow(vm, slot){
  if (!vm) return "";
  const c = capOf(vm.uuid, slot), nic = (vm.nics||[]).find(n=>n.slot===slot);
  if (!nic || nic.type==="none") return "";
  if (c){
    const pct = Math.min(100, Math.round(c.size*100/c.maxBytes));
    return `<div class="caprow on" data-caprow="${vm.uuid}|${slot}"><span class="recdot"></span><div class="capinfo"><b>Grabando tráfico</b> ${c.size?`${fmtSize(c.size)} de ${fmtMB(c.maxBytes)} MB`:(isLive(vm.state)?"esperando paquetes…":"empezará al encender la máquina")}<i style="--p:${pct}%"></i></div>
      <button class="btn sm" data-capws="${esc(c.file)}" ${capState.wireshark?"":'disabled title="No encuentro Wireshark en este PC"'}>${I("eye")}Wireshark en vivo</button><button class="btn sm dan" data-capstop="${vm.uuid}|${slot}">${I("stop")}Parar</button></div>`;
  }
  if (nic.trace) return `<div class="caprow" data-caprow="${vm.uuid}|${slot}"><span class="hint" style="margin:0;flex:1">Tiene una captura activada fuera de MapaVBox.</span><button class="btn sm dan" data-capstop="${vm.uuid}|${slot}">${I("stop")}Desactivar</button></div>`;
  const can = canWrite(vm) && (isOff(vm.state)||isLive(vm.state)||vm.state==="saved");
  return `<div class="caprow" data-caprow="${vm.uuid}|${slot}"><button class="btn sm" data-capstart="${vm.uuid}|${slot}" ${can?"":`disabled title="${canWrite(vm)?"Espera a que la máquina termine de cambiar de estado":"Solo lectura para tu usuario"}"`}>${I("eye")}Capturar tráfico</button></div>`;
}
// Capturas guardadas de esta máquina
function capFilesSection(vm){
  const pre = vm.name.replace(/[^\p{L}\p{N}_.-]+/gu, "_").replace(/^[_.]+|[_.]+$/g, "") + "-adap";
  const L = capState.files.filter(f=>f.name.startsWith(pre) && !f.active).slice(0, 6);
  if (!L.length) return `<div id="capFiles" data-uuid="${vm.uuid}"></div>`;
  return `<div id="capFiles" data-uuid="${vm.uuid}"><div class="sect">Capturas guardadas</div>` + L.map(f=>`<div class="capfile"><span class="mono">${esc(f.name.slice(pre.length-4))}</span><small>${fmtSize(f.size)} · ${esc(new Date(f.modTime).toLocaleString("es-ES",{day:"2-digit",month:"2-digit",hour:"2-digit",minute:"2-digit"}))}</small>
      <button class="btn sm" data-capws="${esc(f.path)}" ${capState.wireshark?"":'disabled title="No encuentro Wireshark en este PC"'}>Abrir en Wireshark</button></div>`).join("") +
    `<button class="btn sm" id="capFolder" style="margin-top:6px">${I("folder")}Abrir la carpeta de capturas</button></div>`;
}

async function openCaptureDialog(vm, slot){
  const nic = (vm.nics||[]).find(n=>n.slot===slot); if (!nic) return;
  const where = (T[nic.type]||{label:nic.type}).label + (nic.network&&nic.type!=="nat" ? ` «${nic.network}»` : "");
  const ws = !!capState.wireshark, live = isLive(vm.state);
  const md = openModal("capDlg", `<form class="body" id="capForm">
      <h3 style="margin:0 0 4px;display:flex;gap:8px;align-items:center">${I("eye")}Capturar el tráfico del adaptador ${slot} de «${esc(vm.name)}»</h3>
      <div class="sub" style="margin-bottom:12px">Conectado a ${esc(where)}. VirtualBox guarda en un archivo .pcap cada paquete que entra o sale de esta tarjeta.</div>
      <div class="ed nicdlg">
        <label>Tamaño máximo del archivo<select id="capMax">${[10,50,100,250,500,1000].map(m=>`<option value="${m}" ${m===50?"selected":""}>${m} MB</option>`).join("")}</select><span class="hint">Al llegar a ese tamaño la captura se para sola. También se para al apagar la máquina.</span></label>
        <label class="ck"><input type="checkbox" id="capWs" ${ws?"checked":"disabled"}> Abrir Wireshark y ver los paquetes en vivo</label>
        ${ws?"":`<div class="hint" style="margin-top:-6px">No encuentro Wireshark en este PC: la captura se guardará y podrás abrir el archivo después en otro equipo.</div>`}
      </div>
      ${live?"":`<div class="note blue" style="margin:10px 0 0">La máquina está apagada: empezará a grabar en cuanto la enciendas (así verás también el DHCP del arranque).</div>`}
      ${promiscBlock(nic)}
      <div class="hint" style="margin:12px 0 4px">Se ejecutará:</div><div class="cmd" id="capPrev">…</div>
      <div class="row" style="margin-top:14px;justify-content:flex-end"><button type="button" class="btn" id="capNo">Cancelar</button><button type="submit" class="btn pri" id="capYes" disabled>${I("play")}Empezar a capturar</button></div>
    </form>`, 'style="max-width:540px"');
  if (!md) return;
  const curP = nic.promisc || "deny";
  const body = dry => { const r = md.el.querySelector("input[name=capProm]:checked"), p = r ? r.value : curP, rs = $("#capRestore");
    return {action:"start", uuid:vm.uuid, slot, maxMB:+$("#capMax").value, promisc: p!==curP ? p : "", restorePromisc: !!(rs && rs.checked), dryRun:dry}; };
  md.el.addEventListener("change", e=>{
    if (e.target.name==="capProm"){ const rr=$("#capRestoreRow"); if (rr) rr.style.display = e.target.value!==curP ? "" : "none"; prev(); }
  });
  const prev = async ()=>{ const j = await apiSafe("/api/capture", body(true)); const el=$("#capPrev"); if (!el) return;
    el.textContent = j.ok ? j.commands.map(c=>c.cmd).join("\n") : j.error; el.style.color = j.ok?"":"#FCA5A5"; $("#capYes").disabled = !j.ok; };
  prev();
  md.el.addEventListener("click", e=>{ if (e.target.closest("#capNo")) md.close(); });
  $("#capForm").onsubmit = async e=>{
    e.preventDefault(); if ($("#capYes").disabled) return; $("#capYes").disabled = true;
    const wantWs = $("#capWs").checked;
    const j = await apiSafe("/api/capture", body(false)); logCommands(j); renderDock();
    if (!j.ok){ toast(j.error, true); $("#capYes").disabled = false; return; }
    md.close(); await loadDetails(); await loadCaptures();
    toast(`Capturando el adaptador ${slot} de «${vm.name}» · copia de seguridad guardada`);
    const c = capOf(vm.uuid, slot);
    if (wantWs && c) openInWireshark(c.file);
  };
}
// Explicación y elección del modo promiscuo (solo donde tiene sentido: no en NAT)
const PROMISC_LABEL = {"deny":"Denegar", "allow-vms":"Permitir máquinas virtuales", "allow-all":"Permitir todo"};
function promiscBlock(nic){
  if (!["intnet","natnetwork","hostonly","bridged","generic"].includes(nic.type)) return "";
  const cur = nic.promisc || "deny", shared = nic.type==="intnet" || nic.type==="natnetwork";
  const opt = (v, t, d) => `<label class="choice"><span style="display:flex;gap:8px;align-items:center;color:var(--ink)"><input type="radio" name="capProm" value="${v}" ${v===cur?"checked":""}><b>${t}</b>${v===cur?' <span class="chip" style="font-size:10.5px;padding:0 6px">ahora</span>':""}</span><span>${d}</span></label>`;
  return `<div class="sect" style="margin-top:12px">¿Ver también el tráfico de las demás máquinas?</div>
    <div class="hint" style="margin-top:0">VirtualBox conecta las máquinas como un <b>switch</b>: cada tarjeta solo recibe los paquetes dirigidos a ella y los de difusión (ARP, DHCP…). Para ver lo que se dicen otras máquinas entre sí (por ejemplo, un cliente y un servidor), la tarjeta tiene que estar en <b>modo promiscuo</b>, como si estuviera conectada a un hub o a un puerto espejo del switch.</div>
    <div class="choices" style="margin-top:8px">
      ${opt("deny", "No, solo su tráfico", "«Denegar»: ve sus propios paquetes y los de difusión.")}
      ${shared ? opt("allow-all", "Sí, modo promiscuo", `«Permitir todo»: ve también los paquetes entre las demás máquinas de esta red.`)
        : opt("allow-vms", "Sí, el de las máquinas virtuales", "«Permitir máquinas virtuales»: ve también los paquetes entre las otras máquinas virtuales de esta red.") +
          opt("allow-all", "Sí, todo", nic.type==="bridged" ? "«Permitir todo»: además, el tráfico de la red real del aula que llegue a la tarjeta del PC. Muchas tarjetas Wi-Fi no lo admiten." : "«Permitir todo»: además, el tráfico del propio PC en esa red.")}
    </div>
    <label class="ck" id="capRestoreRow" style="display:none;margin-top:8px"><input type="checkbox" id="capRestore" checked> Volver a «${PROMISC_LABEL[cur]||cur}» al parar la captura</label>
    <div class="hint">El modo promiscuo también lo aprovecha el sistema de la máquina (por ejemplo, un sniffer instalado dentro): actívalo solo mientras lo necesites.</div>`;
}
async function openInWireshark(file){
  const j = await apiSafe("/api/capture", {action:"wireshark", file});
  if (!j.ok){ toast(j.error, true); return; }
  toast(j.live ? "Abriendo Wireshark en vivo: los paquetes irán apareciendo" : "Abriendo la captura en Wireshark");
}
async function stopCapture(uuid, slot){
  const vm = data.vms.find(v=>v.uuid===uuid);
  const j = await apiSafe("/api/capture", {action:"stop", uuid, slot}); logCommands(j); renderDock();
  if (!j.ok){ toast(j.error, true); return; }
  await loadDetails(); await loadCaptures(); toast(`Captura parada${vm?` («${vm.name}», adaptador ${slot})`:""}: el archivo queda guardado`);
}
$("#insp").addEventListener("click", e=>{
  const b = e.target.closest("[data-capstart],[data-capstop],[data-capws],#capFolder"); if (!b || b.disabled) return;
  if (b.id==="capFolder"){ apiSafe("/api/capture", {action:"folder"}); return; }
  if (b.dataset.capws) return openInWireshark(b.dataset.capws);
  const [u,s] = (b.dataset.capstart||b.dataset.capstop).split("|");
  if (b.dataset.capstop) return stopCapture(u, +s);
  const vm = data.vms.find(v=>v.uuid===u); if (vm) openCaptureDialog(vm, +s);
});
// Avisos del servidor: tamaño de las capturas y paradas automáticas
function onCaptureEvent(m){
  if (m.status) capState = m.status;
  if (m.stopped) toast(`Captura de «${m.stopped.vmName}» (adaptador ${m.stopped.slot}) parada: ${m.stopped.reason}. El archivo queda guardado.`);
  capRefresh();
}
loadCaptures();

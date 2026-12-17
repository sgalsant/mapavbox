// MapaVBox · Archivos: gestor de dos paneles (al estilo WinSCP) entre «Este PC» y las
// máquinas con SSH reenviado. El servidor usa ssh/scp de Windows (files.go).
"use strict";

const FM = {panes:[null, null], jobs:[], info:null, md:null, focus:0, drag:null};

// Orígenes posibles: el PC y cada regla SSH (TCP) de cada máquina.
function fmSources(){
  const out = [{key:"pc", label:"Este PC", side:{kind:"pc"}}];
  for (const v of data.vms) (v.forwards||[]).forEach((f,i)=>{
    if (f.proto!=="tcp" || !isSSHf(f)) return;
    out.push({key:`vm:${v.uuid}:${i}`, label: v.name + (isLive(v.state) ? "" : " (apagada)"), side:{kind:"vm", uuid:v.uuid, fwd:i}, vm:v, f, off:!isLive(v.state)});
  });
  return out;
}
const fmKey = s => s.kind==="pc" ? "pc" : `vm:${s.uuid}:${s.fwd}`;
const fmSep = p => p.side.kind==="pc" ? (FM.info && FM.info.sep || "\\") : "/";
function fmJoin(p, name){ const s = fmSep(p); return p.path.endsWith(s) ? p.path + name : p.path + s + name; }
function fmName(p){ const s = fmSources().find(x=>x.key===fmKey(p.side)); return s ? s.label.replace(/ \(apagada\)$/,"") : "?"; }
function fmDate(t){ if (!t) return ""; const d = new Date(t*1000), two=n=>String(n).padStart(2,"0"); return `${two(d.getDate())}/${two(d.getMonth()+1)}/${d.getFullYear()} ${two(d.getHours())}:${two(d.getMinutes())}`; }
const fmSize = b => b==null ? "" : b<1024 ? b+" B" : fmtSize(b);

async function openFiles(left, right){
  if (FM.md) return;
  FM.info = await apiSafe("/api/files");
  if (!FM.info.ok){ toast(FM.info.error, true); return; }
  if (!FM.info.ssh || !FM.info.scp){
    toast("No está instalado el cliente SSH de Windows (ssh.exe y scp.exe): Configuración → Aplicaciones → Características opcionales → «Cliente OpenSSH»", true); return;
  }
  const src = fmSources();
  if (!right){ const v = src.find(s=>s.side.kind==="vm" && !s.off) || src.find(s=>s.side.kind==="vm"); right = v ? v.side : {kind:"pc"}; }
  FM.jobs = FM.info.jobs || [];
  const md = openModal("filesDlg", `<div class="fmwrap">
      <div class="fmhead"><h3>${I("folder")}Archivos <span class="sub">copiar por SCP entre este PC y las máquinas con SSH</span></h3><span class="sp"></span><button class="btn sm ico" id="fmClose" title="Cerrar (Esc)">${I("x")}</button></div>
      <div class="fm"><div class="fmp" id="fmp0"></div>
        <div class="fmmid"><button class="btn sm" id="fmToR" title="Copiar lo elegido a la derecha (F5)">Copiar ${I("down")}</button><button class="btn sm" id="fmToL" title="Copiar lo elegido a la izquierda (F5)">${I("up")} Copiar</button></div>
        <div class="fmp" id="fmp1"></div></div>
      <div class="fmjobs" id="fmJobs"></div>
      <div class="fmkeys">Doble clic o Intro: abrir carpeta · Retroceso: subir · F5: copiar al otro lado · F2: renombrar · F7: carpeta nueva · Supr: borrar · también puedes arrastrar de un lado al otro</div>
    </div>`, 'style="max-width:1180px;width:96vw" role="dialog" aria-label="Archivos"', ()=>{ FM.md = null; });
  if (!md) return;
  FM.md = md;
  FM.panes = [fmPane(left || {kind:"pc"}), fmPane(right)];
  md.el.addEventListener("click", fmClick);
  md.el.addEventListener("change", fmChange);
  md.el.addEventListener("keydown", fmKey2);
  md.el.addEventListener("dragstart", fmDragStart);
  md.el.addEventListener("dragover", fmDragOver);
  md.el.addEventListener("dragleave", e=>{ const r=e.target.closest(".fmlist,.fmrow"); if (r) r.classList.remove("drop"); });
  md.el.addEventListener("drop", fmDrop);
  md.el.addEventListener("submit", fmSubmit);
  renderJobs();
  fmLoad(0, ""); fmLoad(1, "");
}
function fmPane(side){ return {side, path:"", entries:[], sel:new Set(), last:-1, loading:false, error:"", need:"", hidden:false, user:""}; }

async function fmLoad(i, path){
  const p = FM.panes[i]; if (!p) return;
  p.loading = true; p.error = ""; p.need = ""; renderPane(i);
  const j = await apiSafe("/api/files", {action:"ls", side:p.side, path});
  if (FM.panes[i]!==p) return;
  p.loading = false;
  if (!j.ok){ p.error = j.error; p.need = j.need||""; if (j.need!=="login") p.entries = []; renderPane(i); return; }
  if (p.path!==j.path){ p.sel.clear(); p.last=-1; }
  p.path = j.path; p.parent = j.parent; p.entries = j.entries||[]; p.user = j.user||"";
  // la selección solo conserva lo que sigue existiendo
  for (const n of [...p.sel]) if (!p.entries.some(e=>e.name===n)) p.sel.delete(n);
  renderPane(i);
}
function fmVisible(p){ return p.entries.filter(e=>p.hidden || !e.hidden); }

function renderPane(i){
  const p = FM.panes[i], el = $("#fmp"+i); if (!p || !el) return;
  const src = fmSources(), key = fmKey(p.side), cur = src.find(s=>s.key===key);
  const isPC = p.side.kind==="pc";
  const drives = isPC && FM.info.drives && FM.info.drives.length>1 ? `<select data-drive="${i}" title="Unidad">${FM.info.drives.map(d=>`<option ${p.path.toUpperCase().startsWith(d.toUpperCase())?"selected":""}>${esc(d)}</option>`).join("")}</select>` : "";
  let body;
  if (p.need==="login") body = fmLoginForm(i, cur);
  else if (p.loading && !p.entries.length) body = `<div class="fmmsg">${I("refresh")}Leyendo…</div>`;
  else if (p.error && !p.entries.length) body = `<div class="fmmsg err">${I("alert")}<span>${esc(p.error)}</span>${p.need==="hostkey"?`<button class="btn sm" data-hostkey="${i}">${I("key")}Borrar la huella guardada</button>`:""}<button class="btn sm" data-retry="${i}">${I("refresh")}Reintentar</button></div>`;
  else {
    const ents = fmVisible(p);
    body = `<div class="fmrow fmhdr"><span></span><span>Nombre</span><span>Tamaño</span><span>Modificado</span></div>` +
      (p.parent ? `<div class="fmrow up" data-row="${i}" data-name=".." >${I("up")}<span>..</span><span></span><span></span></div>` : "") +
      ents.map(e=>`<div class="fmrow${p.sel.has(e.name)?" sel":""}${e.hidden?" hid":""}" data-row="${i}" data-name="${esc(e.name)}" draggable="true" title="${esc(e.name)}${e.mode?" · "+esc(e.mode):""}">
        ${I(e.dir?"folder":"doc")}<span class="nm">${esc(e.name)}${e.link?` <span class="lk">→</span>`:""}</span><span class="sz">${e.dir?"":fmSize(e.size)}</span><span class="dt">${fmDate(e.mtime)}</span></div>`).join("") +
      (ents.length ? "" : `<div class="fmmsg">Carpeta vacía${p.entries.length?` (hay ${p.entries.length} ocultos)`:""}</div>`);
    if (p.error) body = `<div class="fmmsg err sm">${I("alert")}<span>${esc(p.error)}</span></div>` + body;
  }
  const n = p.sel.size, selSize = p.entries.filter(e=>p.sel.has(e.name) && !e.dir).reduce((a,e)=>a+e.size,0);
  el.innerHTML = `<div class="fmtop">
      <select data-src="${i}" title="Qué se ve en este lado">${src.map(s=>`<option value="${esc(s.key)}" ${s.key===key?"selected":""}>${esc(s.label)}</option>`).join("")}</select>
      ${drives}
      <button class="btn sm ico" data-up="${i}" title="Subir a la carpeta de arriba (Retroceso)" ${p.parent?"":"disabled"}>${I("up")}</button>
      <button class="btn sm ico" data-home="${i}" title="Carpeta personal">${I("user")}</button>
      <button class="btn sm ico" data-reload="${i}" title="Volver a leer">${I("refresh")}</button>
    </div>
    <form class="fmpath" data-pathform="${i}"><input type="text" data-path="${i}" value="${esc(p.path)}" spellcheck="false" aria-label="Carpeta"></form>
    <div class="fmtools">
      <button class="btn sm" data-mkdir="${i}" title="Carpeta nueva (F7)" ${p.need?"disabled":""}>${I("plus")}Carpeta</button>
      <button class="btn sm" data-rename="${i}" title="Renombrar (F2)" ${n===1?"":"disabled"}>${I("pencil")}</button>
      <button class="btn sm dan" data-rm="${i}" title="Borrar (Supr)" ${n?"":"disabled"}>${I("trash")}</button>
      <label class="ck" title="Archivos que empiezan por punto o con el atributo oculto"><input type="checkbox" data-hidden="${i}" ${p.hidden?"checked":""}> Ocultos</label>
      <span class="sp"></span><span class="fmcount">${n?`${n} elegido${n>1?"s":""}${selSize?" · "+fmSize(selSize):""}`:`${fmVisible(p).length} elementos`}</span>
      ${!isPC && p.user ? `<span class="fmuser" title="Usuario con el que se entra por SSH">${I("user")}${esc(p.user)} <a href="#" data-logout="${i}">cambiar</a></span>` : ""}
    </div>
    <div class="fmlist${FM.focus===i?" focus":""}" data-list="${i}" tabindex="0">${body}</div>`;
  $("#fmToR") && ($("#fmToR").disabled = !FM.panes[0] || !FM.panes[0].sel.size || !!(FM.panes[1]&&FM.panes[1].need));
  $("#fmToL") && ($("#fmToL").disabled = !FM.panes[1] || !FM.panes[1].sel.size || !!(FM.panes[0]&&FM.panes[0].need));
}

function fmLoginForm(i, cur){
  const vm = cur && cur.vm, f = cur && cur.f;
  return `<form class="fmlogin" data-login="${i}" autocomplete="off">
    <div style="display:flex;gap:8px;align-items:center;font-weight:700">${I("lock")}Entrar en «${esc(vm?vm.name:"")}» por SSH</div>
    <div class="hint" style="margin:0">${esc(FM.panes[i].error)} · <span class="mono">127.0.0.1:${f?f.hostPort:""}</span> → puerto ${f?f.guestPort:22} de la máquina</div>
    <label>Usuario<input type="text" name="user" value="${esc(FM.panes[i].user||"")}" spellcheck="false" autocapitalize="off" required></label>
    <label>Contraseña<input type="password" name="pass"></label>
    <label class="ck"><input type="checkbox" name="remember" checked> Recordarla en este PC (cifrada para tu usuario de Windows)</label>
    <div class="row"><button class="btn pri" type="submit">${I("key")}Entrar</button><span class="hint" style="margin:0">Si entras con clave SSH, deja la contraseña vacía.</span></div>
  </form>`;
}

function fmPaneOf(el){ const x = el && el.closest("[id^=fmp]"); return x ? +x.id.slice(3) : -1; }
function fmEntry(i, name){ return FM.panes[i].entries.find(e=>e.name===name); }

function fmClick(e){
  const t = e.target;
  if (t.closest("#fmClose")){ FM.md.close(); return; }
  const pi = fmPaneOf(t); if (pi>=0 && FM.focus!==pi){ FM.focus = pi; $("#fmp0 .fmlist")?.classList.toggle("focus", pi===0); $("#fmp1 .fmlist")?.classList.toggle("focus", pi===1); }
  let b;
  if (t.closest("#fmToR")) return fmCopy(0, 1);
  if (t.closest("#fmToL")) return fmCopy(1, 0);
  if ((b=t.closest("[data-up]"))) return fmUp(+b.dataset.up);
  if ((b=t.closest("[data-home]"))) return fmLoad(+b.dataset.home, "");
  if ((b=t.closest("[data-reload]"))) return fmLoad(+b.dataset.reload, FM.panes[+b.dataset.reload].path);
  if ((b=t.closest("[data-retry]"))) return fmLoad(+b.dataset.retry, FM.panes[+b.dataset.retry].path);
  if ((b=t.closest("[data-mkdir]"))) return fmMkdir(+b.dataset.mkdir);
  if ((b=t.closest("[data-rename]"))) return fmRename(+b.dataset.rename);
  if ((b=t.closest("[data-rm]"))) return fmRm(+b.dataset.rm);
  if ((b=t.closest("[data-hostkey]"))) return fmHostKey(+b.dataset.hostkey);
  if ((b=t.closest("[data-logout]"))){ e.preventDefault(); return fmLogout(+b.dataset.logout); }
  if ((b=t.closest("[data-jobcancel]"))) return apiSafe("/api/files", {action:"cancel", job:b.dataset.jobcancel});
  if ((b=t.closest("[data-jobdismiss]"))) return apiSafe("/api/files", {action:"dismiss", job:b.dataset.jobdismiss});
  if ((b=t.closest("[data-jobcmd]"))){ const j = FM.jobs.find(x=>x.id===b.dataset.jobcmd); if (j) copy(j.cmd); return; }
  const row = t.closest(".fmrow[data-name]");
  if (row){
    const i = +row.dataset.row, p = FM.panes[i], name = row.dataset.name;
    // Doble clic hecho a mano: el primer clic vuelve a dibujar la lista y el navegador
    // ya no ve los dos clics sobre el mismo elemento, así que «dblclick» no llega.
    const now = Date.now(), lc = FM.lastClick;
    FM.lastClick = {i, name, t:now};
    if (!e.shiftKey && !e.ctrlKey && !e.metaKey && lc && lc.i===i && lc.name===name && now-lc.t < 500){ FM.lastClick = null; fmOpenEntry(i, name); return; }
    if (name==="..") return;
    const vis = fmVisible(p), idx = vis.findIndex(x=>x.name===name);
    if (e.shiftKey && p.last>=0){ const [a,z] = [Math.min(p.last,idx), Math.max(p.last,idx)]; if (!e.ctrlKey) p.sel.clear(); vis.slice(a,z+1).forEach(x=>p.sel.add(x.name)); }
    else if (e.ctrlKey || e.metaKey){ p.sel.has(name) ? p.sel.delete(name) : p.sel.add(name); p.last = idx; }
    else { p.sel.clear(); p.sel.add(name); p.last = idx; }
    renderPane(i); $("#fmp"+i+" .fmlist").focus({preventScroll:true});
    return;
  }
  if (t.closest(".fmlist") && !t.closest(".fmrow,.fmmsg,form")){ const i = fmPaneOf(t); FM.panes[i].sel.clear(); renderPane(i); }
}
function fmOpenEntry(i, name){
  const p = FM.panes[i];
  if (name==="..") return fmUp(i);
  const en = fmEntry(i, name);
  if (en && en.dir) fmLoad(i, fmJoin(p, name));
}
function fmUp(i){ const p = FM.panes[i]; if (p.parent) fmLoad(i, p.parent); }
function fmChange(e){
  const t = e.target;
  if (t.dataset.src!=null){
    const i = +t.dataset.src, s = fmSources().find(x=>x.key===t.value); if (!s) return;
    FM.panes[i] = fmPane(s.side); fmLoad(i, ""); return;
  }
  if (t.dataset.drive!=null){ fmLoad(+t.dataset.drive, t.value); return; }
  if (t.dataset.hidden!=null){ const i=+t.dataset.hidden; FM.panes[i].hidden = t.checked; renderPane(i); }
}
async function fmSubmit(e){
  e.preventDefault();
  const f = e.target;
  if (f.dataset.pathform!=null){ const i=+f.dataset.pathform; fmLoad(i, f.querySelector("input").value.trim()); return; }
  if (f.dataset.login!=null){
    const i = +f.dataset.login, p = FM.panes[i], btn = f.querySelector("button[type=submit]");
    btn.disabled = true; btn.innerHTML = I("refresh")+"Comprobando…";
    const j = await apiSafe("/api/files", {action:"login", side:p.side, user:f.user.value.trim(), pass:f.pass.value, remember:f.remember.checked});
    if (!j.ok){ p.error = j.error; p.user = f.user.value.trim(); renderPane(i); const pw = $(`#fmp${i} input[name=pass]`); if (pw) pw.focus(); return; }
    toast(`Has entrado en «${fmName(p)}» como ${j.user}`);
    // el otro lado puede ser la misma máquina esperando usuario
    for (const k of [0,1]) if (k!==i && fmKey(FM.panes[k].side)===fmKey(p.side) && FM.panes[k].need==="login") fmLoad(k, "");
    fmLoad(i, "");
  }
}
function fmKey2(e){
  if (e.target.matches("input,select,textarea")) return;
  const i = FM.focus, p = FM.panes[i]; if (!p) return;
  const vis = fmVisible(p);
  if (e.key==="F5"){ e.preventDefault(); fmCopy(i, 1-i); }
  else if (e.key==="F2"){ e.preventDefault(); fmRename(i); }
  else if (e.key==="F7"){ e.preventDefault(); fmMkdir(i); }
  else if (e.key==="Delete"){ e.preventDefault(); fmRm(i); }
  else if (e.key==="Backspace"){ e.preventDefault(); fmUp(i); }
  else if (e.key==="Tab"){ e.preventDefault(); FM.focus = 1-i; renderPane(0); renderPane(1); $("#fmp"+FM.focus+" .fmlist").focus(); }
  else if (e.key==="Enter"){ const en = vis[p.last]; if (en && en.dir){ e.preventDefault(); fmLoad(i, fmJoin(p, en.name)); } }
  else if ((e.ctrlKey||e.metaKey) && e.key.toLowerCase()==="a"){ e.preventDefault(); vis.forEach(x=>p.sel.add(x.name)); renderPane(i); }
  else if (e.key==="ArrowDown" || e.key==="ArrowUp"){
    e.preventDefault(); if (!vis.length) return;
    let k = p.last + (e.key==="ArrowDown"?1:-1); k = Math.max(0, Math.min(vis.length-1, k));
    if (!e.shiftKey) p.sel.clear(); p.sel.add(vis[k].name); p.last = k; renderPane(i);
    const r = $(`#fmp${i} .fmrow[data-name="${CSS.escape(vis[k].name)}"]`); if (r) r.scrollIntoView({block:"nearest"});
    $("#fmp"+i+" .fmlist").focus({preventScroll:true});
  }
}

// ---------- Arrastrar ----------
function fmDragStart(e){
  const row = e.target.closest(".fmrow[data-name]"); if (!row || row.dataset.name==="..") return;
  const i = +row.dataset.row, p = FM.panes[i];
  if (!p.sel.has(row.dataset.name)){ p.sel.clear(); p.sel.add(row.dataset.name); renderPane(i); }
  FM.drag = {from:i};
  e.dataTransfer.effectAllowed = "copy";
  e.dataTransfer.setData("text/plain", [...p.sel].join("\n"));
}
function fmDragOver(e){
  if (!FM.drag) return;
  const i = fmPaneOf(e.target); if (i<0 || i===FM.drag.from || FM.panes[i].need) return;
  e.preventDefault(); e.dataTransfer.dropEffect = "copy";
  document.querySelectorAll(".fmrow.drop,.fmlist.drop").forEach(x=>x.classList.remove("drop"));
  const row = e.target.closest(".fmrow[data-name]"), en = row && row.dataset.name!==".." && fmEntry(i, row.dataset.name);
  (en && en.dir ? row : $("#fmp"+i+" .fmlist")).classList.add("drop");
}
function fmDrop(e){
  if (!FM.drag) return;
  const from = FM.drag.from; FM.drag = null;
  document.querySelectorAll(".fmrow.drop,.fmlist.drop").forEach(x=>x.classList.remove("drop"));
  const i = fmPaneOf(e.target); if (i<0 || i===from) return;
  e.preventDefault();
  const row = e.target.closest(".fmrow[data-name]"), en = row && row.dataset.name!==".." && fmEntry(i, row.dataset.name);
  fmCopy(from, i, en && en.dir ? fmJoin(FM.panes[i], en.name) : null);
}
document.addEventListener("dragend", ()=>{ FM.drag = null; document.querySelectorAll(".fmrow.drop,.fmlist.drop").forEach(x=>x.classList.remove("drop")); });

// ---------- Operaciones ----------
async function fmCopy(a, b, intoDir){
  const A = FM.panes[a], B = FM.panes[b]; if (!A || !B) return;
  if (!A.sel.size){ toast("Elige primero qué copiar (clic; Ctrl o Mayús para varios)", true); return; }
  if (B.need || (!B.path && !intoDir)){ toast("Abre primero la carpeta de destino", true); return; }
  const names = [...A.sel], dest = intoDir || B.path;
  if (!intoDir){
    const clash = names.filter(n=>B.entries.some(e=>e.name===n));
    if (clash.length && !await askConfirm(`En «${fmName(B)}» ya existe${clash.length>1?"n":""}: ${clash.slice(0,6).join(", ")}${clash.length>6?"…":""}.\nSe reemplazará${clash.length>1?"n":""} por lo que copias.`, {title:"¿Reemplazar?", ok:"Reemplazar", danger:true})) return;
  }
  const total = A.entries.filter(e=>A.sel.has(e.name) && !e.dir).reduce((s,e)=>s+e.size,0);
  const j = await apiSafe("/api/files", {action:"copy", from:A.side, to:B.side, paths:names.map(n=>fmJoin(A,n)), toDir:dest, total});
  if (!j.ok){ toast(j.error, true); if (j.need==="login") [a,b].forEach(k=>{ if (FM.panes[k].side.kind==="vm") fmLoad(k, FM.panes[k].path); }); return; }
  logCommands({commands:[{cmd:j.cmd, ok:true, output:""}]});
  toast(j.text + "…");
}
async function fmMkdir(i){
  const p = FM.panes[i]; if (!p.path || p.need) return;
  const n = await askText("Carpeta nueva", `Nombre de la carpeta en «${fmName(p)}»`, "nueva carpeta", {ok:"Crear", validate:v=>!v.trim()?"Escribe un nombre":/[\/\\]/.test(v)?"Sin / ni \\":""});
  if (!n) return;
  const j = await apiSafe("/api/files", {action:"mkdir", side:p.side, path:p.path, new:n.trim()});
  if (j.cmd) logCommands({commands:[{cmd:j.cmd, ok:j.ok, output:j.ok?"":j.error}]});
  if (!j.ok){ toast(j.error, true); return; }
  p.sel = new Set([n.trim()]); fmLoad(i, p.path);
}
async function fmRename(i){
  const p = FM.panes[i]; if (p.sel.size!==1) return;
  const old = [...p.sel][0];
  const n = await askText("Renombrar", `Nuevo nombre de «${old}»`, old, {ok:"Renombrar", validate:v=>!v.trim()?"Escribe un nombre":/[\/\\]/.test(v)?"Sin / ni \\":""});
  if (!n || n.trim()===old) return;
  const j = await apiSafe("/api/files", {action:"rename", side:p.side, path:fmJoin(p, old), new:n.trim()});
  if (j.cmd) logCommands({commands:[{cmd:j.cmd, ok:j.ok, output:j.ok?"":j.error}]});
  if (!j.ok){ toast(j.error, true); return; }
  p.sel = new Set([n.trim()]); fmLoad(i, p.path);
}
async function fmRm(i){
  const p = FM.panes[i]; if (!p.sel.size) return;
  const names = [...p.sel], dirs = names.filter(n=>{ const e=fmEntry(i,n); return e && e.dir; }).length;
  const where = p.side.kind==="pc" ? "de este PC (no van a la Papelera)" : `de «${fmName(p)}»`;
  if (!await askConfirm(`Se borrará${names.length>1?"n":""} para siempre ${where}:\n${names.slice(0,8).join("\n")}${names.length>8?`\n… y ${names.length-8} más`:""}${dirs?`\n\nLas carpetas se borran con todo lo que tienen dentro.`:""}`, {title:`¿Borrar ${names.length>1?names.length+" elementos":"«"+names[0]+"»"}?`, ok:"Borrar", danger:true})) return;
  const j = await apiSafe("/api/files", {action:"rm", side:p.side, paths:names.map(n=>fmJoin(p,n))});
  if (j.cmd) logCommands({commands:[{cmd:j.cmd, ok:j.ok, output:j.ok?"":j.error}]});
  if (!j.ok){ toast(j.error, true); return; }
  p.sel.clear(); toast(`Borrado${names.length>1?"s "+names.length+" elementos":" «"+names[0]+"»"}`); fmLoad(i, p.path);
}
async function fmLogout(i){
  const p = FM.panes[i];
  await apiSafe("/api/files", {action:"logout", side:p.side});
  p.need = "login"; p.error = `Entra con otro usuario en «${fmName(p)}»`; renderPane(i);
}
async function fmHostKey(i){
  const p = FM.panes[i], s = fmSources().find(x=>x.key===fmKey(p.side)); if (!s) return;
  const host = fwdHost(s.f), info = await apiSafe(`/api/ssh?uuid=${s.vm.uuid}&host=${encodeURIComponent(host)}&port=${s.f.hostPort}`);
  if (!info.ok || !info.known){ toast(info.error||"No hay huella guardada", true); return; }
  await forgetHostKey(s.vm.uuid, host, s.f.hostPort, info.known);
  fmLoad(i, p.path);
}

// ---------- Cola de copias ----------
function jobView(j){
  const pct = j.total>0 ? Math.min(100, Math.round(j.done*100/j.total)) : -1;
  const secs = Math.max(0, (j.ended||Math.floor(Date.now()/1000)) - j.started);
  const st = j.state==="running" ? (pct>=0 ? `${pct}% · ${fmSize(j.done)} de ${fmSize(j.total)}` : `${secs} s${j.total?" · "+fmSize(j.total):""}`) :
             j.state==="done" ? `Terminada en ${secs} s` : j.state==="cancelled" ? "Cancelada" : (j.error||"Error");
  return {st, width: j.state==="done" ? 100 : pct<0 ? 30 : pct, ind: pct<0 && j.state==="running"};
}
// Mientras hay copias en marcha la lista se refresca cada segundo: si solo cambian el progreso
// y el tiempo, se actualizan en su sitio para no cambiar los botones bajo el ratón
// (un botón que se vuelve a dibujar entre pulsar y soltar no recibe el clic).
function renderJobs(){
  const el = $("#fmJobs"); if (!el) return;
  const js = FM.jobs.slice().reverse();
  const key = js.map(j=>j.id+":"+j.state+":"+j.text).join("|");
  if (key && el.dataset.key===key){
    for (const j of js){
      const row = el.querySelector(`[data-job="${j.id}"]`); if (!row) continue;
      const v = jobView(j);
      row.querySelector(".tx span").textContent = v.st;
      row.querySelector(".bar i").style.width = v.width+"%";
    }
    return;
  }
  el.dataset.key = key;
  if (!js.length){ el.innerHTML = `<div class="fmmsg sm">Las copias aparecerán aquí. Se hacen en segundo plano: puedes seguir trabajando.</div>`; return; }
  el.innerHTML = js.map(j=>{
    const v = jobView(j);
    return `<div class="fmjob ${j.state}" data-job="${j.id}">
      <span class="ic">${I(j.state==="done"?"check":j.state==="running"?"refresh":"alert")}</span>
      <div class="tx"><b>${esc(j.text)}</b><span>${esc(v.st)}</span>
        <div class="bar ${v.ind?"ind":""}"><i style="width:${v.width}%"></i></div></div>
      <button class="btn sm ico" data-jobcmd="${j.id}" title="Copiar el comando equivalente:\n${esc(j.cmd)}">${I("terminal")}</button>
      ${j.state==="running"?`<button class="btn sm" data-jobcancel="${j.id}">Cancelar</button>`:`<button class="btn sm ico" data-jobdismiss="${j.id}" title="Quitar de la lista">${I("x")}</button>`}
    </div>`;
  }).join("");
}
function onFilesEvent(m){
  const before = new Map(FM.jobs.map(j=>[j.id, j.state]));
  FM.jobs = m.jobs || [];
  renderJobs();
  for (const j of FM.jobs){
    const was = before.get(j.id);
    if (was==="running" && j.state!=="running"){
      if (j.state==="done") toast("Hecho: " + j.text);
      else if (j.state==="error") toast(j.text + ": " + j.error, true);
      // volver a leer el lado de destino si es el que se está viendo
      FM.panes.forEach((p,i)=>{ if (p && ((j.toKind==="pc" && p.side.kind==="pc") || (j.toKind==="vm" && p.side.uuid===j.toUUID)) && p.path===j.toDir) fmLoad(i, p.path); });
    }
  }
}
setInterval(()=>{ if (FM.md && FM.jobs.some(j=>j.state==="running")) renderJobs(); }, 1000);

// Botón de cabecera y accesos desde la máquina
$("#bFiles")?.addEventListener("click", ()=>openFiles());
$("#insp").addEventListener("click", e=>{ const b = e.target.closest("[data-files]"); if (!b) return; const [u,i] = b.dataset.files.split("|"); openFiles({kind:"pc"}, {kind:"vm", uuid:u, fwd:+i}); });

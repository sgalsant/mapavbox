// MapaVBox · Constantes, estado global, utilidades y llamadas a la API.
"use strict";

// Datos que inyecta el servidor en index.html
const TOKEN = window.MV.token;
const VERSION = window.MV.version;
const I = n => `<svg class="i"><use href="#i-${n}"/></svg>`;

/* ---------- Tipos de conexión ---------- */
const T = {
  nat:        {label:"NAT", color:"#EA7A2C", short:"NAT",
               desc:"La VM sale a Internet a través del PC anfitrión, pero queda aislada: ninguna otra VM puede llegar a ella. Cada tarjeta NAT es una red privada distinta (aunque todas den IPs 10.0.2.x)."},
  natnetwork: {label:"Red NAT", color:"#8B5CF6", short:"RED NAT",
               desc:"Como NAT, pero compartida: las VMs conectadas a la misma Red NAT se ven entre sí y además salen a Internet. Tiene DHCP propio."},
  intnet:     {label:"Red interna", color:"#2563EB", short:"RED INTERNA",
               desc:"Un switch virtual sin salida al exterior. Solo se comunican las VMs con exactamente el mismo nombre de red (distingue mayúsculas y espacios). No hay DHCP: IPs a mano o monta tu propio servidor DHCP."},
  bridged:    {label:"Adaptador puente", color:"#16A34A", short:"PUENTE · RED FÍSICA",
               desc:"La VM se conecta a la red física del aula como un equipo más: recibe IP del DHCP real y la ven los demás PCs de la red."},
  hostonly:   {label:"Solo-anfitrión", color:"#0D9488", short:"SOLO-ANFITRIÓN",
               desc:"Red privada entre las VMs y el propio PC anfitrión, sin salida a Internet. VirtualBox suele dar IPs 192.168.56.x por DHCP."},
  hostonlynetwork:{label:"Red solo-anfitrión", color:"#0D9488", short:"RED SOLO-ANFITRIÓN",
               desc:"Red privada entre las VMs y el anfitrión (variante de VirtualBox 7)."},
  generic:    {label:"Controlador genérico", color:"#64748B", short:"GENÉRICO", desc:"Conexión mediante un controlador genérico (UDP tunnel, VDE…)."},
  null:       {label:"No conectado", color:"#94A3B8", short:"NO CONECTADO",
               desc:"La tarjeta existe, pero no está enchufada a ninguna red."}
};
const EDIT_TYPES = ["intnet","natnetwork","nat","bridged","hostonly","null"];
const NIC_MODELS = [
  ["82540EM","Intel PRO/1000 MT Desktop (82540EM)"],
  ["82545EM","Intel PRO/1000 MT Server (82545EM)"],
  ["82543GC","Intel PRO/1000 T Server (82543GC)"],
  ["Am79C973","PCnet-FAST III (Am79C973)"],
  ["Am79C970A","PCnet-PCI II (Am79C970A)"],
  ["virtio","Red paravirtualizada (virtio-net)"]
];
const STATE = {running:["Encendida","#16A34A"], poweroff:["Apagada","#94A3B8"], saved:["Estado guardado","#D97706"],
  paused:["En pausa","#D97706"], aborted:["Abortada","#DC2626"], "aborted-saved":["Abortada","#DC2626"],
  starting:["Arrancando","#2563EB"], stopping:["Apagándose","#2563EB"], saving:["Guardando","#D97706"], restoring:["Restaurando","#2563EB"]};

/* ---------- Estado ---------- */
const ls = {
  get(k,d){ try{ const v = localStorage.getItem(k); return v==null? d : JSON.parse(v);}catch(e){return d;} },
  set(k,v){ try{ localStorage.setItem(k, JSON.stringify(v)); }catch(e){} }
};
let vmList = [], vboxOK = true;
let selected = new Set();
let mapsDoc = null, freshMaps = false, needFit = false;
const AUTO = "__auto__";
const isAuto = () => mapsDoc && mapsDoc.current===AUTO;
const runningIds = () => vmList.filter(v=>v.state==="running").map(v=>v.uuid);
let hwDraft = null, hostStats = null, hostRunning = null;
let me = null; // usuario de Windows
let infoEdit = null; // edición de nombre y descripción
let fwdDraft = null; // nueva regla de reenvío de puertos
// Tarjetas recién añadidas: se resaltan unos segundos en el mapa y en el panel
// para llevar la atención del alumno a lo que acaba de cambiar.
let fresh = {ids:new Set(), cards:new Set(), until:0, scrolled:false};
function markFresh(vm, slot, netId){
  if (Date.now() > fresh.until) fresh = {ids:new Set(), cards:new Set(), until:0, scrolled:false};
  fresh.ids.add("vm:"+vm.uuid); fresh.ids.add(vm.uuid+":"+slot); if (netId) fresh.ids.add(netId);
  fresh.cards.add(vm.uuid+":"+slot);
  fresh.until = Date.now()+6000; fresh.scrolled = false;
  clearTimeout(markFresh.t);
  markFresh.t = setTimeout(()=>{ document.querySelectorAll(".fresh").forEach(e=>e.classList.remove("fresh")); document.querySelectorAll(".freshchip").forEach(e=>e.remove()); }, 6100);
}
const isFresh = id => Date.now() < fresh.until && fresh.ids.has(id);
const isFreshCard = (uuid, slot) => Date.now() < fresh.until && fresh.cards.has(uuid+":"+slot);
const canWrite = vm => vm.writable !== false;
let data = {vms:[], host:{bridged:[],hostonly:[],natnets:[],intnets:[]}};
let nodes = [], edges = [], nodeById = new Map();
let pos = {};
let view = {x:0, y:0, k:1};
let sel = null;          // id de nodo seleccionado
let editing = null;      // {uuid, slot, isNew, prefill}
let warnings = [];
let logs = [];
let showIPs = ls.get("mv.ips", true);
let dockTab = "review";
let busy = false;

const $ = s => document.querySelector(s);
const esc = s => String(s ?? "").replace(/[&<>"']/g, c => ({"&":"&amp;","<":"&lt;",">":"&gt;",'"':"&quot;","'":"&#39;"}[c]));
const trunc = (s,n) => (s=String(s||"")).length>n ? s.slice(0,n-1)+"…" : s;
const fmtMAC = m => m ? m.replace(/(..)(?=.)/g,"$1:") : "—";
const osShort = o => (o||"").replace(/\s*\((32|64)-bit\)/,"").replace(/_64$/,"").replace(/^Windows(\d)/,"Windows $1").replace(/_/g," ").trim();
const stLabel = s => (STATE[s]||[s||"?"])[0];
const stColor = s => (STATE[s]||[0,"#94A3B8"])[1];
const isOff = s => s==="poweroff" || s==="aborted" || s==="aborted-saved";
const isLive = s => s==="running" || s==="paused";
const isSSHf = f => f.proto==="tcp" && (f.guestPort===22 || /ssh/i.test(f.name));
const isWebf = f => f.proto==="tcp" && !isSSHf(f) && ([80,443,8080,8443].includes(f.guestPort) || /https?|web/i.test(f.name));
const fwdHost = f => (f.hostIP && f.hostIP!=="0.0.0.0") ? f.hostIP : "127.0.0.1";
const webURL = f => ([443,8443].includes(f.guestPort) || /https/i.test(f.name) ? "https" : "http") + "://" + fwdHost(f) + ":" + f.hostPort + "/";
function openWeb(uuid, idx){
  const vm = data.vms.find(v=>v.uuid===uuid), f = vm && (vm.forwards||[])[idx]; if (!f) return;
  if (!isLive(vm.state)){ toast(`«${vm.name}» está ${stLabel(vm.state).toLowerCase()}: arráncala para abrir su web`); return; }
  window.open(webURL(f), "_blank", "noopener");
  toast("Abriendo " + webURL(f) + (webURL(f).startsWith("https") ? " · si el certificado es autofirmado, el navegador avisará" : ""));
}
const fmtMem = mb => !mb ? "?" : mb>=1024 ? (mb/1024).toFixed(mb%1024?1:0).replace(".",",")+" GB" : mb+" MB";

/* ---------- API ---------- */
async function api(path, body){
  const opt = {headers:{"X-Token":TOKEN}};
  if (body){ opt.method="POST"; opt.body=JSON.stringify(body); opt.headers["Content-Type"]="application/json"; }
  const r = await fetch(path, opt);
  if (r.status===403){ staleBanner(); throw new Error("token"); }
  let j; try{ j = await r.json(); }catch(e){ throw new Error("Respuesta no válida del servidor ("+r.status+")"); }
  return j;
}
function staleBanner(){
  if ($("#stale")) return;
  const d=document.createElement("div"); d.id="stale";
  d.style.cssText="position:fixed;inset:0;background:#0F172ACC;z-index:20;display:flex;align-items:center;justify-content:center";
  d.innerHTML=`<div style="background:#fff;border-radius:14px;padding:22px 26px;max-width:420px;text-align:center"><b style="font-size:17px">MapaVBox se ha reiniciado</b><p style="color:#475569">Esta pestaña es de una sesión anterior.</p><button class="btn pri" onclick="location.reload()">Recargar</button></div>`;
  document.body.appendChild(d);
}
function toast(msg, bad){
  const t = $("#toast"); t.textContent = msg; t.className = "toast show" + (bad?" bad":"");
  clearTimeout(toast._t); toast._t = setTimeout(()=>t.className="toast", bad?5000:2600);
}

/* ---------- Utilidades comunes ---------- */
const stamp = () => new Date().toLocaleTimeString("es-ES");

// Como api(), pero nunca lanza: si se pierde la conexión devuelve {ok:false, error}.
async function apiSafe(path, body){
  try{ return await api(path, body); }
  catch(e){ return {ok:false, error: e.message==="token" ? "MapaVBox se ha reiniciado: recarga la página" : "Sin conexión con MapaVBox"}; }
}

// Añade al registro (pestaña «Comandos») los comandos de una respuesta del servidor.
function logCommands(j){
  for (const c of (j.commands||[])) logs.push({time:stamp(), cmd:c.cmd, ok:c.ok, out:c.output});
  renderDock();
}

// Ventana modal: se cierra con Esc o pulsando fuera. Devuelve {el, close} o null si ya está abierta.
// onClose (opcional) se llama al cerrarla de cualquier forma: botón, Esc o clic fuera.
function openModal(id, inner, boxAttrs = "", onClose = null){
  if ($("#"+id)) return null;
  const el = document.createElement("div"); el.className = "modal"; el.id = id;
  el.innerHTML = `<div class="box" ${boxAttrs}>${inner}</div>`;
  document.body.appendChild(el);
  // Esc funciona aunque el foco se haya ido fuera de la ventana (p. ej. tras desactivar un botón)
  const onKey = e=>{ if (e.key==="Escape" && document.querySelector(".modal:last-of-type")===el){ e.stopImmediatePropagation(); close(); } };
  const close = ()=>{ if (!el.isConnected) return; el.remove(); document.removeEventListener("keydown", onKey, true); if (onClose) onClose(); };
  el.addEventListener("click", e=>{ if (e.target===el) close(); });
  document.addEventListener("keydown", onKey, true);
  return {el, close};
}

// Ejecuta fn cuando dejen de llegar llamadas durante ms milisegundos.
function debounce(fn, ms){ let t; return (...a)=>{ clearTimeout(t); t = setTimeout(()=>fn(...a), ms); }; }


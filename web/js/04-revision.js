// MapaVBox · Revisión de errores típicos de configuración de red.
"use strict";

/* ---------- Comprobaciones ---------- */
function isMissing(n){
  const h=data.host||{};
  if (n.type==="natnetwork") return !(h.natnets||[]).some(x=>x.name===n.name);
  if (n.type==="bridged") return (h.bridged||[]).length>0 && !(h.bridged||[]).some(x=>x.name===n.name);
  if (n.type==="hostonly") return !(h.hostonly||[]).some(x=>x.name===n.name);
  return false;
}
function ipToInt(ip){ const p=(ip||"").split(".").map(Number); if (p.length!==4||p.some(x=>isNaN(x)||x<0||x>255)) return null; return ((p[0]<<24)>>>0)+(p[1]<<16)+(p[2]<<8)+p[3]; }
function computeWarnings(){
  const W=[], vmName = id => (nodeById.get(id)||{}).vm?.name;
  const push = (level,text,nodesIds,fixes)=>W.push({level,text,nodes:nodesIds||[],fixes:fixes||[]});
  // MAC duplicadas
  const macs = {};
  for (const vm of data.vms) for (const n of vm.nics||[]) if (n.type!=="none" && n.mac) (macs[n.mac]=macs[n.mac]||[]).push({vm,n});
  for (const m in macs){ const L=macs[m]; if (L.length<2) continue;
    const sameNet = new Set(L.map(x=>netIdOf(x.vm,x.n))).size < L.length;
    push(sameNet?"error":"warn",
      `MAC repetida ${fmtMAC(m)} en ${L.map(x=>`«${x.vm.name}» (adap. ${x.n.slot})`).join(" y ")}. Suele pasar al clonar sin «Generar nuevas MAC»: ${sameNet?"están en la misma red y chocarán":"si llegan a coincidir en una red, chocarán"}.`,
      L.map(x=>"vm:"+x.vm.uuid),
      L.slice(1).map(x=>({label:`Nueva MAC en ${x.vm.name}`, uuid:x.vm.uuid, slot:x.n.slot, kind:"mac", off:isOff(x.vm.state) && canWrite(x.vm)})));
  }
  // Redes internas con nombres casi iguales
  const byNorm = {};
  for (const e of edges) if (e.nic.type==="intnet"){ const k=e.nic.network.toLowerCase().replace(/[\s_\-]/g,""); (byNorm[k]=byNorm[k]||new Set()).add(e.nic.network); }
  for (const k in byNorm){ const s=[...byNorm[k]]; if (s.length>1)
    push("error", `Redes internas con nombres casi iguales: ${s.map(x=>"«"+x+"»").join(", ")}. Para VirtualBox son redes DISTINTAS: esas máquinas no se verán entre sí.`, s.map(x=>"intnet:"+x)); }
  // Redes con un único miembro, recursos inexistentes
  for (const n of nodes) if (n.kind==="net"){
    const conn = edges.filter(e=>e.b===n.id);
    const vmsIn = new Set(conn.map(e=>e.vm.uuid));
    if ((n.type==="intnet"||n.type==="natnetwork") && vmsIn.size===1)
      push("info", `En la ${T[n.type].label.toLowerCase()} «${n.name}» solo está «${conn[0].vm.name}» (de las máquinas que estás viendo). ¿Falta conectar otra?`, [n.id]);
    if (isMissing(n)){
      if (n.type==="natnetwork") push("error", `La Red NAT «${n.name}» no existe en este PC. Créala o cambia la tarjeta de ${[...new Set(conn.map(e=>"«"+e.vm.name+"»"))].join(", ")}.`, [n.id]);
      if (n.type==="bridged") push("error", `El adaptador puente «${n.name}» no existe en este PC (la máquina viene de otro equipo). Elige una de las tarjetas reales de este ordenador.`, [n.id]);
      if (n.type==="hostonly") push("error", `El adaptador solo-anfitrión «${n.name}» no existe en este PC. Crearlo requiere administrador (VirtualBox → Archivo → Herramientas → Red); si no lo eres, elige otro tipo de red o pídeselo al profesor.`, [n.id]);
    }
    if (n.type==="natnetwork"){ const nn=(data.host.natnets||[]).find(x=>x.name===n.name); if (nn && !nn.enabled) push("warn", `La Red NAT «${n.name}» está deshabilitada.`, [n.id]); }
    // IPs del invitado dentro de la misma red
    if (n.type!=="nat"){
      const ips = conn.filter(e=>e.nic.guestIP).map(e=>({e, ip:e.nic.guestIP, ipi:ipToInt(e.nic.guestIP), mk:ipToInt(e.nic.guestMask)}));
      const seen = {};
      for (const x of ips){ if (seen[x.ip]) push("error", `IP repetida ${x.ip} en «${n.name}»: «${seen[x.ip].e.vm.name}» y «${x.e.vm.name}».`, [n.id,"vm:"+x.e.vm.uuid,"vm:"+seen[x.ip].e.vm.uuid]); else seen[x.ip]=x; }
      const subnets = new Map();
      for (const x of ips){ if (x.ipi==null||x.mk==null||x.ip.startsWith("169.254.")) continue; const net=((x.ipi & x.mk)>>>0)+"/"+x.mk; if(!subnets.has(net)) subnets.set(net,[]); subnets.get(net).push(x); }
      if (subnets.size>1) push("warn", `En «${n.name}» hay máquinas en subredes distintas (${[...subnets.values()].map(l=>l.map(x=>x.e.vm.name+" "+x.ip).join(", ")).join(" | ")}). No se verán sin un router o sin corregir las IPs/máscaras.`, [n.id]);
    }
  }
  for (const vm of data.vms){
    if (!vm.name) continue;
    const id0="vm:"+vm.uuid;
    if (!canWrite(vm)) push("warn", `«${vm.name}» es de solo lectura para tu usuario${me?" «"+me.name+"»":""}: ${vm.readOnlyWhy||"sin permiso de escritura"}. Podrás verla, pero no cambiar su red ni su hardware.`, [id0]);
    if ((vm.disksBlocked||[]).length) push("error", `«${vm.name}» no podrá arrancar con tu usuario: no tienes permiso de escritura en su disco (${vm.disksBlocked[0]}).`, [id0]);
    if ((vm.disksMissing||[]).length) push("error", `A «${vm.name}» le falta el disco ${vm.disksMissing[0]}: no arrancará.`, [id0]);
  }
  for (const vm of data.vms){
    if (!vm.name) continue;
    const id="vm:"+vm.uuid, act=(vm.nics||[]).filter(n=>n.type!=="none");
    if (!act.length) push("info", `«${vm.name}» no tiene ninguna tarjeta de red habilitada.`, [id]);
    for (const n of act){
      if (n.type==="null") push("info", `Adaptador ${n.slot} de «${vm.name}» está «No conectado» a ninguna red.`, [id]);
      else if (!n.cable) push("warn", `Adaptador ${n.slot} de «${vm.name}» tiene el cable desconectado.`, [id], [{label:"Conectar cable", uuid:vm.uuid, slot:n.slot, kind:"cable", off:canWrite(vm)}]);
      if (n.guestIP && n.guestIP.startsWith("169.254.")) push("warn", `«${vm.name}» (adap. ${n.slot}) tiene ${n.guestIP}: no ha recibido IP por DHCP.`, [id]);
    }
  }
  // Un mismo puerto del PC reenviado a varias máquinas: solo funciona en una
  const byPort = {};
  for (const vm of data.vms) for (const f of vm.forwards||[]) (byPort[f.proto+":"+f.hostPort] = byPort[f.proto+":"+f.hostPort] || []).push({vm, f});
  for (const k in byPort){
    const L = byPort[k], vms = [...new Map(L.map(x=>[x.vm.uuid, x.vm])).values()];
    if (L.length < 2) continue;
    const [proto, port] = k.split(":");
    push("error", vms.length>1
      ? `El puerto ${port} (${proto.toUpperCase()}) del PC está reenviado a la vez a ${vms.map(v=>"«"+v.name+"»").join(" y ")}. Solo funcionará en la primera que arranque: cambia el puerto del PC en una de ellas.`
      : `«${vms[0].name}» tiene ${L.length} reglas con el mismo puerto ${port} (${proto.toUpperCase()}) del PC (${L.map(x=>"«"+x.f.name+"»").join(", ")}): solo funcionará una. Cambia el puerto en las demás.`,
      vms.map(v=>"vm:"+v.uuid));
  }
  for (const v of vmList) if (v.inaccessible) push("error", `«${v.name}» está inaccesible: VirtualBox no puede leer su archivo .vbox (dañado o movido). Puedes restaurar una copia de seguridad.`, [], [{label:"Ver copias", uuid:v.uuid, kind:"bak", off:true}]);
  const order={error:0,warn:1,info:2}; W.sort((a,b)=>order[a.level]-order[b.level]);
  return W;
}

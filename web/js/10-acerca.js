// MapaVBox · Ventana «Acerca de» (autor, licencia, versión).
"use strict";

/* ---------- Léeme / Acerca de ---------- */
function openAbout(){
  const vb = ($("#vver").textContent||"").trim();
  const md = openModal("about", `
   <div class="top">
     <svg width="46" height="46" viewBox="0 0 28 28"><rect x="1" y="1" width="26" height="26" rx="7" fill="#2563EB"/><circle cx="8" cy="9" r="3" fill="#fff"/><circle cx="20" cy="9" r="3" fill="#fff"/><rect x="9" y="17" width="10" height="5" rx="2.5" fill="#fff"/><path d="M8 12v3.5h6V17M20 12v3.5h-6" stroke="#fff" stroke-width="1.6" fill="none"/></svg>
     <div><h2 id="abTitle">MapaVBox</h2><div class="v">Versión ${esc(VERSION)}${vb?" · "+esc(vb):""}</div></div>
     <button class="x" id="abClose" title="Cerrar (Esc)">${I("x")}</button>
   </div>
   <div class="body">
     <p style="margin-top:0">Herramienta para ver y configurar, de forma visual, la red de las máquinas virtuales de VirtualBox. Pensada para que el alumnado entienda cómo se conectan sus máquinas y no se líe con la configuración de red.</p>
     <div class="card"><b>Autor:</b> Santiago Galván Sánchez</div>
     <div class="card"><b>Licencia:</b> <a href="https://creativecommons.org/licenses/by-nc/4.0/deed.es" target="_blank" rel="noopener"><b>Creative Commons Reconocimiento-NoComercial 4.0 Internacional (CC BY-NC 4.0)</b></a>.
       <ul style="margin:8px 0 4px">
         <li><b>Puedes</b> usar, copiar, distribuir y adaptar la herramienta.</li>
         <li><b>Reconocimiento (BY):</b> debes citar al autor, enlazar la licencia e indicar si has hecho cambios.</li>
         <li><b>No comercial (NC):</b> no puedes usarla con fines comerciales sin permiso expreso del autor.</li>
       </ul>
       <span style="color:var(--mute);font-size:13px">© 2026 Santiago Galván Sánchez. Se proporciona «tal cual», sin garantía de ningún tipo. Texto legal completo: <span class="mono">creativecommons.org/licenses/by-nc/4.0/legalcode.es</span></span></div>
     <div class="card"><b>Desarrollada con inteligencia artificial:</b> el código se ha creado con ayuda de IA (Claude, de Anthropic), bajo la dirección y revisión del autor.</div>
     <h4>Qué hace</h4>
     <ul>
       <li>Mapas con nombre de tus máquinas y sus redes (NAT, Red NAT, red interna, puente, solo-anfitrión), y un mapa automático con las encendidas.</li>
       <li>Añadir y configurar tarjetas de red, procesadores, RAM, nombre y descripción, mostrando siempre el comando VBoxManage equivalente.</li>
       <li>Encender, apagar, pausar y traer al frente la ventana de cada máquina (doble clic; si está apagada, ofrece iniciarla).</li>
       <li>Revisión de errores típicos: MAC duplicadas, redes con nombres casi iguales, IPs en subredes distintas, puentes a tarjetas que no existen…</li>
       <li>Copia de seguridad del .vbox antes de cada cambio y restauración.</li>
       <li>Uso de CPU y RAM del PC, y control de permisos para cuentas sin administrador.</li>
     </ul>
     <h4>Dónde guarda sus datos</h4>
     <p style="margin:0">En la carpeta del usuario: <span class="mono">%AppData%\\MapaVBox</span> (mapas, ajustes y copias de seguridad). No envía nada a Internet: solo funciona en este equipo (127.0.0.1).</p>
     <div style="margin-top:20px;text-align:right"><button class="btn pri" id="abOk">Entendido</button></div>
   </div>`, 'role="dialog" aria-modal="true" aria-labelledby="abTitle"');
  if (!md) return;
  md.el.addEventListener("click", e=>{ if (e.target.closest("#abClose,#abOk")) md.close(); });
  $("#abOk").focus({preventScroll:true});
}
$("#bAbout").onclick = openAbout;

// MapaVBox · «Examinar…»: elegir archivos y carpetas (ventana de Windows o explorador propio).
"use strict";

/* ---------- Elegir archivo o carpeta ---------- */
// Resuelve la ruta elegida o null si se cancela.
async function pickPath({kind="file", what="", title="", initial=""} = {}){
  const j = await apiSafe("/api/pick", {kind, what, title, initial});
  if (j.ok && j.native) return j.cancelled ? null : j.path;
  return browsePath({kind, what, title, initial});
}

// Explorador propio (fuera de Windows, o si la ventana de Windows no se puede abrir).
function browsePath({kind, what, title, initial}){
  return new Promise(resolve=>{
    let answer = null, cur = null, chosen = "";
    const md = openModal("fbDlg", `<div class="body fb">
        <h3 style="margin:0 0 10px;display:flex;gap:8px;align-items:center">${I("folder")}${esc(title || (kind==="folder"?"Elegir carpeta":"Elegir archivo"))}</h3>
        <div class="fb-bar"><button type="button" class="btn sm ico" id="fbUp" title="Subir a la carpeta superior">${I("up")}</button><input type="text" id="fbPath" spellcheck="false" autocomplete="off"><button type="button" class="btn sm" id="fbGo">Ir</button></div>
        <div class="fb-main"><div class="fb-places" id="fbPlaces"></div><div class="fb-list" id="fbList"><span class="sub">Cargando…</span></div></div>
        <div class="hint" id="fbSel" style="min-height:18px"></div>
        <div class="row" style="margin-top:10px;justify-content:flex-end"><button type="button" class="btn" id="fbNo">Cancelar</button><button type="button" class="btn pri" id="fbOk" ${kind==="folder"?"":"disabled"}>${kind==="folder"?"Elegir esta carpeta":"Elegir"}</button></div>
      </div>`, 'role="dialog" aria-modal="true" style="max-width:720px"', ()=>resolve(answer));
    if (!md){ resolve(null); return; }
    const child = n => cur.path + (cur.path.endsWith(cur.sep) ? "" : cur.sep) + n;
    const sel = p => { chosen = p; $("#fbSel").textContent = p ? "Elegido: " + p : ""; if (kind!=="folder") $("#fbOk").disabled = !p;
      md.el.querySelectorAll("[data-fbfile]").forEach(x=>x.classList.toggle("on", child(x.dataset.fbfile)===p)); };
    const go = async p => {
      const j = await apiSafe("/api/browse", {path:p, what, kind});
      if (!md.el.isConnected) return;
      if (!j.ok){ toast(j.error, true); return; }
      cur = j; $("#fbPath").value = j.path; $("#fbUp").disabled = !j.parent;
      $("#fbPlaces").innerHTML = j.places.map(pl=>`<button type="button" data-fbgo="${esc(pl.path)}" class="${j.path===pl.path?"on":""}">${I(pl.label.startsWith("Unidad")?"save":"folder")}${esc(pl.label)}</button>`).join("");
      $("#fbList").innerHTML = (j.dirs.map(d=>`<button type="button" data-fbdir="${esc(d.name)}">${I("folder")}<span>${esc(d.name)}</span></button>`).join("") +
        j.files.map(f=>`<button type="button" data-fbfile="${esc(f.name)}">${I("doc")}<span>${esc(f.name)}</span><small>${esc(fmtSize(f.size||0))}</small></button>`).join(""))
        || `<span class="sub" style="padding:8px">${kind==="folder"?"No hay subcarpetas.":"No hay carpetas ni archivos que se puedan elegir aquí."}</span>`;
      if (kind==="folder") sel(j.path); else sel(chosen && chosen.startsWith(j.path) ? chosen : "");
    };
    md.el.addEventListener("click", e=>{
      const b = e.target.closest("button"); if (!b) return;
      if (b.id==="fbNo") return md.close();
      if (b.id==="fbOk"){ if (chosen){ answer = chosen; md.close(); } return; }
      if (b.id==="fbUp" && cur && cur.parent) return go(cur.parent);
      if (b.id==="fbGo") return go($("#fbPath").value);
      if (b.dataset.fbgo) return go(b.dataset.fbgo);
      if (b.dataset.fbdir) return go(child(b.dataset.fbdir));
      if (b.dataset.fbfile) sel(child(b.dataset.fbfile));
    });
    md.el.addEventListener("dblclick", e=>{ const b = e.target.closest("[data-fbfile]"); if (b){ answer = child(b.dataset.fbfile); md.close(); } });
    md.el.addEventListener("keydown", e=>{ if (e.target.id==="fbPath" && e.key==="Enter"){ e.preventDefault(); go(e.target.value); } });
    go(initial);
  });
}

// Botones «Examinar…» junto a un campo: data-browse="idDelCampo" data-kind data-what data-title
document.addEventListener("click", async e=>{
  const b = e.target.closest("[data-browse]"); if (!b || b.disabled) return;
  e.preventDefault();
  const inp = document.getElementById(b.dataset.browse); if (!inp) return;
  b.disabled = true;
  const p = await pickPath({kind:b.dataset.kind||"file", what:b.dataset.what||"", title:b.dataset.title||"", initial:inp.value});
  b.disabled = false;
  if (p===null || !inp.isConnected) return;
  inp.value = p; inp.dispatchEvent(new Event("input", {bubbles:true})); inp.dispatchEvent(new Event("change", {bubbles:true}));
});
const browseBtn = (id, kind, what, title) => `<button type="button" class="btn sm" data-browse="${id}" data-kind="${kind}" data-what="${what||""}" data-title="${esc(title||"")}">${I("folder")}Examinar…</button>`;

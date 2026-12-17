import asyncio, subprocess
from playwright.async_api import async_playwright
VB=["runuser","-u","nobody","--","env","FAKEVBOX_STATE=/tmp/fk/state.json","/tmp/fk/vb/VBoxManage"]
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        print("sin grupos: cabeceras", await pg.locator(".vgrp").count())
        # grupos en VirtualBox (máquinas apagadas)
        subprocess.run(VB+["modifyvm","44444444-4444-4444-4444-444444444444","--groups","/Clase/SMR"])
        subprocess.run(VB+["modifyvm","55555555-5555-5555-5555-555555555555","--groups","/Clase/SMR"])
        subprocess.run(VB+["discardstate","66666666-6666-6666-6666-666666666666"])
        subprocess.run(VB+["modifyvm","66666666-6666-6666-6666-666666666666","--groups","/Clase/ASIR"])
        await pg.evaluate("fetch('/api/vms?refresh=1',{headers:{'X-Token':MV.token}})")
        await pg.wait_for_timeout(21000); await pg.reload(); await pg.wait_for_timeout(3000)
        print("cabeceras:", await pg.evaluate("[...document.querySelectorAll('.vgrp')].map(g=>g.textContent.trim().replace(/\\s+/g,' '))"))
        print("grupos en la lista:", await pg.evaluate("vmList.filter(v=>v.groups).map(v=>v.name+':'+v.groups.join(','))"))
        print("marcos en el mapa:", await pg.evaluate("[...document.querySelectorAll('.vgname text')].map(t=>t.textContent)"))
        # plegar «Clase»
        await pg.click('[data-gtoggle="/Clase"]'); await pg.wait_for_timeout(300)
        print("plegado Clase:", await pg.evaluate("[...document.querySelectorAll('.vgrp')].map(g=>g.querySelector('.vgnm').textContent)"))
        await pg.click('[data-gtoggle="/Clase"]'); await pg.wait_for_timeout(300)
        # quitar del mapa todo SMR
        await pg.uncheck('[data-gsel="/Clase/SMR"]'); await pg.wait_for_timeout(1500)
        print("tras quitar SMR, en el mapa:", await pg.evaluate("[...selected].length"), "| marcos:", await pg.evaluate("[...document.querySelectorAll('.vgname text')].map(t=>t.textContent)"))
        await pg.check('[data-gsel="/Clase"]'); await pg.wait_for_timeout(1500)
        print("tras poner Clase:", await pg.evaluate("[...selected].length"), "| Clase marcada:", await pg.is_checked('[data-gsel="/Clase"]'))
        await pg.hover('[data-group="/Clase/SMR"]'); await pg.click('[data-gjoin="/Clase/SMR"]'); await pg.wait_for_timeout(500)
        inside = await pg.evaluate("""(()=>{const f=[...document.querySelectorAll('.vgframe')].find(g=>g.textContent.includes('SMR')); const r=f.querySelector('rect').getBBox();
          return nodes.filter(n=>n.kind==='vm' && pos[n.id].x>r.x && pos[n.id].x<r.x+r.width && pos[n.id].y>r.y && pos[n.id].y<r.y+r.height).map(n=>n.vm.name)})()""")
        print("dentro del marco SMR tras juntar:", inside)
        await pg.screenshot(path="/home/claude/shots/39-grupos.png")
        await pg.uncheck("#legGroups"); await pg.wait_for_timeout(300)
        print("sin marcos:", await pg.locator(".vgframe").count())
        await pg.click('[data-node="vm:55555555-5555-5555-5555-555555555555"] rect', force=True); await pg.wait_for_timeout(700)
        print("panel:", await pg.inner_text("#insp .grpchip"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        # un enlace de una máquina apagada y editable
        eid = await pg.evaluate("(edges.find(e=>e.nic && e.vm && isOff(e.vm.state) && canWrite(e.vm) && e.nic.type!=='null')||{}).id")
        print("enlace:", eid)
        lab = f'[data-elabel="{eid}"]'
        await pg.dblclick(lab, force=True); await pg.wait_for_timeout(800)
        print("diálogo:", await pg.locator("#nicEditDlg").count(), "|", await pg.inner_text("#nicEditDlg h3"))
        print("datos:", (await pg.inner_text("#nicEditDlg .nefacts")).replace("\n"," "))
        await pg.screenshot(path="/home/claude/shots/38-editar-enlace.png")
        # cambiar a otra red interna nueva
        await pg.select_option('#nicEditDlg [data-f="type"]', "intnet"); await pg.wait_for_timeout(300)
        await pg.select_option('#nicEditDlg [data-f="intsel"]', "__new"); await pg.fill('#nicEditDlg [data-f="net"]', "lan-nueva"); await pg.wait_for_timeout(700)
        print("vista previa:", await pg.inner_text("#nePrev"))
        await pg.click("#neYes"); await pg.wait_for_timeout(1800)
        vm = await pg.evaluate(f"(()=>{{const e=edges.find(x=>x.vm && x.nic && x.id); return null}})()")
        print("cerrado:", await pg.locator("#nicEditDlg").count()==0)
        print("redes ahora:", await pg.evaluate("data.vms.flatMap(v=>v.nics.filter(n=>n.network==='lan-nueva').map(n=>v.name+' adap.'+n.slot))"))
        # doble clic en la línea (no la etiqueta) de un enlace de máquina encendida
        eid2 = await pg.evaluate("(edges.find(e=>e.nic && e.vm && isLive(e.vm.state) && e.nic.type!=='null')||{}).id")
        line = await pg.evaluate(f"""(()=>{{const g=document.querySelector('[data-edge="{eid2}"]'); const p=g.querySelector('path,line'); const L=p.getTotalLength? p.getTotalLength():0; const pt=p.getPointAtLength(L*0.3); const m=p.getScreenCTM(); return [pt.x*m.a+pt.y*m.c+m.e, pt.x*m.b+pt.y*m.d+m.f]}})()""")
        await pg.mouse.dblclick(line[0], line[1]); await pg.wait_for_timeout(800)
        print("encendida:", await pg.locator("#nicEditDlg").count(), "| aviso:", (await pg.inner_text("#nicEditDlg .note"))[:60] if await pg.locator("#nicEditDlg .note").count() else None,
              "| modelo bloqueado:", await pg.is_disabled('#nicEditDlg [data-f="model"]') if await pg.locator('#nicEditDlg [data-f="model"]').count() else None)
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300)
        ro = await pg.evaluate("(edges.find(e=>e.vm && !canWrite(e.vm))||{}).id")
        await pg.dblclick(f'[data-elabel="{ro}"]', force=True); await pg.wait_for_timeout(700)
        print("solo lectura:", await pg.inner_text("#nicEditDlg .note"), "| botón aplicar:", await pg.locator("#neYes").count())
        print("errors", errs)
        await b.close()
asyncio.run(main())

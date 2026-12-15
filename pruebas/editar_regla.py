import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        u = await pg.evaluate("data.vms.find(v=>(v.forwards||[]).length && canWrite(v)).uuid")
        await pg.click(f'[data-node="vm:{u}"] rect', force=True); await pg.wait_for_timeout(800)
        rules = lambda: pg.evaluate(f"data.vms.find(v=>v.uuid==='{u}').forwards.map(f=>f.name+' '+f.proto+' '+f.hostPort+'->'+f.guestPort)")
        print("antes:", await rules())
        await pg.click(f'[data-fwdedit="{u}|0"]'); await pg.wait_for_timeout(500)
        print("formulario:", await pg.inner_text("#fwdForm div >> nth=0"), "| botón:", await pg.inner_text("#fwSave"))
        await pg.fill("#fwHost", "18080"); await pg.fill("#fwName", "web-nueva"); await pg.wait_for_timeout(700)
        print("vista previa:", await pg.inner_text("#fwPrev"))
        await pg.screenshot(path="/home/claude/shots/34-editar.png")
        await pg.click("#fwSave"); await pg.wait_for_timeout(1500)
        print("después:", await rules())
        await pg.keyboard.press("Control+z"); await pg.wait_for_timeout(1800)
        print("deshecho:", await rules())
        # mismo puerto, solo nombre
        await pg.click(f'[data-fwdedit="{u}|0"]'); await pg.wait_for_timeout(400)
        await pg.fill("#fwName", "solo-nombre"); await pg.wait_for_timeout(700)
        print("mismo puerto:", await pg.inner_text("#fwPrev"), "| aviso ocupado visible:", await pg.is_visible("#fwWarn"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

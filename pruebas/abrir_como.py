import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        print("reglas:", await pg.evaluate("data.vms.flatMap(v=>(v.forwards||[]).map(f=>v.name+' '+f.name+' '+f.hostPort+'->'+f.guestPort+' '+fwdAs(f)))"))
        # se fuerza una regla «iris» 8445->8445 en memoria para probar la interfaz
        u = await pg.evaluate("""(()=>{const v=data.vms.find(v=>(v.forwards||[]).length);
          v.forwards.push({name:'iris',proto:'tcp',hostIP:'',hostPort:8445,guestIP:'',guestPort:8445,slot:v.forwards[0].slot,via:v.forwards[0].via});
          v.state='running'; return v.uuid})()""")
        await pg.click(f'[data-node="vm:{u}"] rect', force=True); await pg.wait_for_timeout(600)
        idx = await pg.evaluate(f"data.vms.find(v=>v.uuid==='{u}').forwards.length-1")
        sel = f'[data-fwdas="{u}|{idx}"]'
        print("antes:", await pg.inner_text(sel), "| botón web:", await pg.locator(f'[data-web="{u}|{idx}"]').count())
        await pg.click(sel); await pg.wait_for_timeout(400)
        await pg.check('input[name="fwas"][value="https"]'); await pg.fill("#fwasPath", "login"); await pg.wait_for_timeout(200)
        print("vista previa:", await pg.inner_text("#fwasURL"))
        await pg.screenshot(path="/home/claude/shots/30-abrircomo.png")
        await pg.click('#fwdAsForm button[type="submit"]'); await pg.wait_for_timeout(500)
        print("después:", await pg.inner_text(sel), "| botón web:", await pg.locator(f'[data-web="{u}|{idx}"]').count(),
              "| url:", await pg.evaluate(f"webURL(data.vms.find(v=>v.uuid==='{u}').forwards[{idx}])"))
        print("guardado:", await pg.evaluate("localStorage.getItem('mv.fwdOpen')"))
        await pg.click(sel); await pg.wait_for_timeout(300)
        await pg.check('input[name="fwas"][value="auto"]'); await pg.click('#fwdAsForm button[type="submit"]'); await pg.wait_for_timeout(400)
        print("auto de nuevo:", await pg.inner_text(sel), "| guardado:", await pg.evaluate("localStorage.getItem('mv.fwdOpen')"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

import asyncio, json
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"
def vm(u): return next(v for v in json.load(open("/tmp/fk/state.json"))["vms"] if v["uuid"]==u)
def nics(u): return {k:(n["type"],n.get("net"),n.get("mac")) for k,n in vm(u)["nics"].items() if n["type"]!="none"}
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        # Router encendido, adaptador 3 (DMZ): seleccionar enlace y Supr
        await pg.click(f'[data-elabel="{R}:3"]'); await pg.wait_for_timeout(500)
        print("pista en panel:", await pg.locator("#insp kbd:has-text('Supr')").count())
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(400)
        print("título:", await pg.inner_text("#dlgChoice h3"))
        print("opciones:", await pg.eval_on_selector_all("#dlgChoice [data-choice]","l=>l.map(x=>x.dataset.choice+(x.disabled?'(x)':'')+': '+x.innerText.replace(/\\n/g,' | '))"))
        await pg.screenshot(path="/home/claude/shots/9-supr.png")
        await pg.click("#dlgNo"); await pg.wait_for_timeout(300)
        print("cancelar no cambia:", nics(R)["3"][0])
        await pg.click(f'[data-elabel="{R}:3"]'); await pg.wait_for_timeout(400)
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(400)
        await pg.click('#dlgChoice [data-choice="null"]'); await pg.wait_for_timeout(2200)
        print("solo conexión:", nics(R)["3"], "| log:", (await pg.inner_text("#cntL")))
        print("enlace DMZ en mapa:", await pg.locator(f'[data-elabel="{R}:3"]').count())
        print("panel muestra no conectado:", "No conectado" in await pg.inner_text("#insp"))
        await pg.keyboard.press("Control+z"); await pg.wait_for_timeout(2200)
        print("tras deshacer:", nics(R)["3"])
        # Windows 10 apagada: eliminar tarjeta 2
        await pg.click(f'[data-elabel="{W}:2"]'); await pg.wait_for_timeout(400)
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(400)
        print("opciones W:", await pg.eval_on_selector_all("#dlgChoice [data-choice]","l=>l.map(x=>x.dataset.choice+(x.disabled?'(x)':''))"))
        await pg.click('#dlgChoice [data-choice="none"]'); await pg.wait_for_timeout(2200)
        print("W tras eliminar:", nics(W))
        # Supr sin enlace seleccionado no hace nada
        await pg.keyboard.press("Escape"); await pg.keyboard.press("Delete"); await pg.wait_for_timeout(300)
        print("sin diálogo:", await pg.locator("#dlgChoice").count()==0)
        print("errors", errs)
        await b.close()
asyncio.run(main())

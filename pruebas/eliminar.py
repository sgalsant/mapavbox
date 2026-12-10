import asyncio, json
from playwright.async_api import async_playwright
W="55555555-5555-5555-5555-555555555555"; C2="44444444-4444-4444-4444-444444444444"; R="11111111-1111-1111-1111-111111111111"
def st(): return json.load(open("/tmp/fk/state.json"))
def reg(u): return [v.get("registered", True) for v in st()["vms"] if v["uuid"]==u]
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click(f'[data-node="vm:{R}"] text >> nth=0'); await pg.wait_for_timeout(400)
        print("encendida bloqueada:", await pg.is_disabled("#removeBtn"))
        await pg.click(f'[data-node="vm:{W}"] text >> nth=0'); await pg.wait_for_timeout(400)
        await pg.click("#removeBtn"); await pg.wait_for_timeout(300)
        print("opciones:", await pg.eval_on_selector_all("#dlgChoice [data-choice]","l=>l.map(x=>x.dataset.choice+(x.disabled?'(x)':''))"), "| foco:", await pg.evaluate("document.activeElement.id"))
        await pg.click('#dlgChoice [data-choice="unregister"]'); await pg.wait_for_timeout(2200)
        print("quitada:", reg(W), "| en mapa:", await pg.locator(f'[data-node="vm:{W}"]').count(), "| aviso:", (await pg.inner_text("#toast"))[:40])
        await pg.keyboard.press("Control+z"); await pg.wait_for_timeout(2500)
        print("deshecho:", reg(W), "| en mapa:", await pg.locator(f'[data-node="vm:{W}"]').count())
        # borrar con discos: nombre mal y bien
        bb = await pg.locator(f'[data-node="vm:{W}"] rect').first.bounding_box()
        await pg.mouse.click(bb["x"]+30, bb["y"]+30, button="right"); await pg.wait_for_timeout(300)
        await pg.click("#ctxmenu button:has-text('Quitar o borrar')"); await pg.wait_for_timeout(300)
        await pg.click('#dlgChoice [data-choice="delete"]'); await pg.wait_for_timeout(300)
        await pg.fill("#dlgInput", "windows 10"); await pg.click("#dlgOk"); await pg.wait_for_timeout(300)
        print("nombre mal:", await pg.inner_text("#dlgErr"))
        await pg.fill("#dlgInput", "Windows 10"); await pg.click("#dlgOk"); await pg.wait_for_timeout(2200)
        print("borrada:", reg(W), "| deshacer ofrecido:", "Deshacer" in await pg.inner_text("#toast"))
        # la de solo lectura: borrar desactivado
        await pg.click(f'[data-node="vm:{C2}"] text >> nth=0'); await pg.wait_for_timeout(400)
        await pg.click("#removeBtn"); await pg.wait_for_timeout(300)
        print("solo lectura:", await pg.eval_on_selector_all("#dlgChoice [data-choice]","l=>l.map(x=>x.dataset.choice+(x.disabled?'(x)':''))"))
        await pg.click("#dlgNo")
        print("errors", errs)
        await b.close()
asyncio.run(main())

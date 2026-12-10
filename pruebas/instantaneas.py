import asyncio, json
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"
def vm(u): return next(v for v in json.load(open("/tmp/fk/state.json"))["vms"] if v["uuid"]==u)
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click(f'[data-node="vm:{W}"] text >> nth=0'); await pg.wait_for_timeout(500)
        print("sección:", await pg.locator("#insp .sect:has-text('Instantáneas')").count())
        await pg.click("#snapTake"); await pg.wait_for_timeout(300)
        print("nombre propuesto:", (await pg.input_value("#dlgInput"))[:12])
        await pg.fill("#dlgInput", "Antes de la práctica"); await pg.click("#dlgOk"); await pg.wait_for_timeout(2000)
        await pg.click("#snapTake"); await pg.wait_for_timeout(300)
        await pg.fill("#dlgInput", "antes de la práctica"); await pg.wait_for_timeout(200)
        print("duplicado:", await pg.inner_text("#dlgErr"))
        await pg.fill("#dlgInput", "Con DHCP"); await pg.click("#dlgOk"); await pg.wait_for_timeout(2000)
        print("árbol:", await pg.eval_on_selector_all("#insp .snap","l=>l.map(x=>x.style.getPropertyValue('--d')+':'+x.querySelector('.sn').innerText.replace(/\\n/g,' '))"))
        print("log:", (await pg.eval_on_selector_all("#dockbody .cmd","l=>l.map(x=>x.textContent)")) if False else await pg.inner_text("#cntL"))
        await pg.screenshot(path="/home/claude/shots/11-snap.png")
        # volver a la primera
        await pg.click("#insp .snap >> nth=0 >> [data-snaprestore]"); await pg.wait_for_timeout(300)
        print("confirmar:", await pg.inner_text("#dlgConfirm h3")); await pg.click("#dlgOk"); await pg.wait_for_timeout(2000)
        print("actual:", await pg.eval_on_selector_all("#insp .snap .snow","l=>l.length"), vm(W).get("cur")==vm(W)["snaps"][0]["uuid"])
        # borrar la segunda
        await pg.click("#insp .snap >> nth=1 >> [data-snapdel]"); await pg.wait_for_timeout(300)
        await pg.click("#dlgOk"); await pg.wait_for_timeout(2000)
        print("quedan:", [s["name"] for s in vm(W)["snaps"]])
        # encendida: volver desactivado, tomar permitido
        await pg.click(f'[data-node="vm:{R}"] text >> nth=0'); await pg.wait_for_timeout(500)
        await pg.click("#snapTake"); await pg.wait_for_timeout(300); await pg.click("#dlgOk"); await pg.wait_for_timeout(2000)
        print("router volver desactivado:", await pg.is_disabled("#insp [data-snaprestore]"))
        # menú contextual
        bb = await pg.locator(f'[data-node="vm:{W}"] rect').first.bounding_box()
        await pg.mouse.click(bb["x"]+30, bb["y"]+30, button="right"); await pg.wait_for_timeout(300)
        print("menú tiene instantánea:", await pg.locator("#ctxmenu button:has-text('Tomar instantánea')").count())
        print("errors", errs)
        await b.close()
asyncio.run(main())

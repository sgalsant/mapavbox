import asyncio
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"
async def rclick(pg,u):
    bb = await pg.locator(f'[data-node="vm:{u}"] rect').first.bounding_box()
    await pg.mouse.click(bb["x"]+30, bb["y"]+bb["height"]/2, button="right")
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        # zoom
        p0 = await pg.inner_text("#zPct"); await pg.click("#zIn"); await pg.wait_for_timeout(200)
        p1 = await pg.inner_text("#zPct"); await pg.keyboard.press("-"); await pg.wait_for_timeout(200)
        p2 = await pg.inner_text("#zPct"); await pg.click("#zPct"); await pg.wait_for_timeout(200)
        print("zoom:", p0, p1, p2, await pg.inner_text("#zPct"))
        # menú contextual
        await rclick(pg, R); await pg.wait_for_timeout(300)
        print("menú:", await pg.eval_on_selector_all("#ctxmenu button","l=>l.map(x=>x.textContent+(x.disabled?'(x)':''))"))
        await pg.screenshot(path="/home/claude/shots/8-menu.png")
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(200)
        print("cerrado con Esc:", await pg.locator("#ctxmenu").count()==0)
        await rclick(pg, W); await pg.wait_for_timeout(300)
        await pg.click("#ctxmenu button:has-text('Nombre y descripción')"); await pg.wait_for_timeout(500)
        print("formulario nombre abierto:", await pg.locator("#infName").count(), "foco:", await pg.evaluate("document.activeElement.id"))
        await pg.click("#infCancel"); await pg.wait_for_timeout(300)
        await rclick(pg, W); await pg.wait_for_timeout(300)
        print("menú W:", await pg.eval_on_selector_all("#ctxmenu button","l=>l.map(x=>x.textContent+(x.disabled?'(x)':''))"))
        await pg.keyboard.press("Escape")
        # redimensionar panel inferior
        g = await pg.locator("#dockGrip").bounding_box(); y=g["y"]+5
        h0 = (await pg.locator("#dock").bounding_box())["height"]
        await pg.mouse.move(700,y); await pg.mouse.down(); await pg.mouse.move(700,y+60,steps=5); await pg.mouse.up(); await pg.wait_for_timeout(200)
        h1 = (await pg.locator("#dock").bounding_box())["height"]
        await pg.reload(); await pg.wait_for_timeout(2200)
        h2 = (await pg.locator("#dock").bounding_box())["height"]
        print("dock:", h0, h1, "tras recargar:", h2)
        print("errors", errs)
        await b.close()
asyncio.run(main())

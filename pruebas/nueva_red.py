import asyncio
from playwright.async_api import async_playwright
W="55555555-5555-5555-5555-555555555555"; S="22222222-2222-2222-2222-222222222222"
async def center(pg, sel):
    bb = await pg.locator(sel).first.bounding_box(); return bb["x"]+bb["width"]/2, bb["y"]+bb["height"]/2
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        a = await center(pg, f'[data-port="vm:{W}"] circle')
        await pg.mouse.move(*a); await pg.mouse.down()
        icon = lambda: pg.locator("#tmp text:has-text('Nueva red')").count()
        # hueco
        await pg.mouse.move(330, 650, steps=10); await pg.wait_for_timeout(200)
        print("hueco: icono", await icon())
        await pg.screenshot(path="/home/claude/shots/25-nuevared.png")
        # sobre una red
        await pg.mouse.move(*(await center(pg, '[data-node="intnet:LAN"] rect')), steps=10); await pg.wait_for_timeout(200)
        print("sobre red: icono", await icon(), "| pista:", (await pg.inner_text("#dragHint"))[:50])
        # sobre una máquina
        await pg.mouse.move(*(await center(pg, f'[data-node="vm:{S}"] rect')), steps=10); await pg.wait_for_timeout(200)
        print("sobre máquina: icono", await icon())
        # vuelta al hueco y soltar
        await pg.mouse.move(330, 650, steps=10); await pg.wait_for_timeout(200)
        print("hueco otra vez: icono", await icon())
        await pg.mouse.up(); await pg.wait_for_timeout(800)
        print("diálogo:", await pg.inner_text("#nicDlg h3"), "| tipos primero:", await pg.is_visible("#ndStep1"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

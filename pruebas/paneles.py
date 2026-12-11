import asyncio
from playwright.async_api import async_playwright
W="55555555-5555-5555-5555-555555555555"
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        w = lambda s: pg.evaluate(f"document.querySelector('{s}').getBoundingClientRect().width")
        print("inicio: izq", await w("aside.left"), "der", await w("aside.right"), "lienzo", await w("#cv"))
        await pg.click("#togL"); await pg.wait_for_timeout(400)
        print("sin izq:", await w("aside.left"), "lienzo", await w("#cv"), "| título:", await pg.get_attribute("#togL","title"))
        await pg.keyboard.press("]"); await pg.wait_for_timeout(400)
        print("sin der (tecla ]):", await w("aside.right"), "lienzo", await w("#cv"))
        await pg.click(f'[data-node="vm:{W}"] rect', force=True); await pg.wait_for_timeout(500)
        print("aviso de selección:", await pg.locator("#togR .badge").count())
        await pg.screenshot(path="/home/claude/shots/26-sinpaneles.png")
        await pg.reload(); await pg.wait_for_timeout(2600)
        print("tras recargar: izq", await w("aside.left"), "der", await w("aside.right"))
        await pg.keyboard.down("Control"); await pg.keyboard.down("Alt"); await pg.keyboard.press("["); await pg.keyboard.up("Alt"); await pg.keyboard.up("Control")
        await pg.click("#togR"); await pg.wait_for_timeout(400)
        print("vuelven (AltGr+[ y botón): izq", await w("aside.left"), "der", await w("aside.right"), "aviso", await pg.locator("#togR .badge").count())
        print("errors", errs)
        await b.close()
asyncio.run(main())

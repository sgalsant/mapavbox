import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        w = lambda s: pg.evaluate(f"Math.round(document.querySelector('{s}').getBoundingClientRect().width)")
        print("inicio: izq", await w("aside.left"), "der", await w("aside.right"))
        bb = await pg.locator("#splitL").bounding_box(); x=bb["x"]+bb["width"]/2; y=bb["y"]+300
        await pg.mouse.move(x,y); await pg.mouse.down(); await pg.mouse.move(x+150,y,steps=8); await pg.mouse.up(); await pg.wait_for_timeout(300)
        print("izq tras arrastrar +150:", await w("aside.left"), "| lienzo:", await w("#cv"))
        await pg.mouse.move(x+150,y); await pg.mouse.down(); await pg.mouse.move(x-400,y,steps=8); await pg.mouse.up(); await pg.wait_for_timeout(300)
        print("izq al mínimo:", await w("aside.left"))
        bb = await pg.locator("#splitR").bounding_box(); x=bb["x"]+bb["width"]/2
        await pg.mouse.move(x,y); await pg.mouse.down(); await pg.mouse.move(x-100,y,steps=8); await pg.mouse.up(); await pg.wait_for_timeout(300)
        print("der tras arrastrar -100:", await w("aside.right"))
        await pg.reload(); await pg.wait_for_timeout(2500)
        print("tras recargar: izq", await w("aside.left"), "der", await w("aside.right"))
        await pg.dblclick("#splitL"); await pg.wait_for_timeout(400)
        print("doble clic: izq", await w("aside.left"))
        await pg.focus("#splitL"); await pg.keyboard.press("Shift+ArrowRight"); await pg.wait_for_timeout(200)
        print("teclado: izq", await w("aside.left"))
        await pg.click("#togL"); await pg.wait_for_timeout(400)
        print("oculto: separador visible", await pg.is_visible("#splitL"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

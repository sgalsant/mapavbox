import asyncio
from playwright.async_api import async_playwright
U="11111111-1111-1111-1111-111111111111"
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click(f'[data-node="vm:{U}"] rect', force=True); await pg.wait_for_timeout(1500)
        print("avisos:", await pg.evaluate("[...document.querySelectorAll('.fwc:not([hidden])')].map(e=>e.className+' | '+e.textContent)"))
        await pg.screenshot(path="/home/claude/shots/36-conflicto.png")
        # al añadir una regla con un puerto ocupado por un programa
        await pg.click("#fwdAdd"); await pg.wait_for_timeout(500)
        await pg.fill("#fwHost", "2222"); await pg.fill("#fwName", "prueba"); await pg.wait_for_timeout(800)
        print("vista previa:", await pg.inner_text("#fwPrev"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

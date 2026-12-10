import asyncio, sys
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"
OUT=sys.argv[1] if len(sys.argv)>1 else "/home/claude/shots"
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.screenshot(path=f"{OUT}/1-inicio.png")
        await pg.click(f'[data-node="vm:{R}"]'); await pg.wait_for_timeout(500)
        await pg.screenshot(path=f"{OUT}/2-vm.png")
        await pg.click(f'[data-node="vm:{R}"]'); await pg.wait_for_timeout(300)
        await pg.click('#insp [data-edit]') if await pg.locator('#insp [data-edit]').count() else None
        await pg.wait_for_timeout(500); await pg.screenshot(path=f"{OUT}/3-edit.png")
        await pg.click(f'[data-node="intnet:LAN"]'); await pg.wait_for_timeout(400)
        await pg.screenshot(path=f"{OUT}/4-red.png")
        await pg.set_viewport_size({"width":1024,"height":700}); await pg.wait_for_timeout(500)
        await pg.screenshot(path=f"{OUT}/5-estrecha.png")
        await pg.set_viewport_size({"width":1440,"height":900}); await pg.wait_for_timeout(400)
        a = await pg.locator(f'[data-port="vm:{W}"] circle').first.bounding_box()
        x,y=a["x"]+a["width"]/2,a["y"]+a["height"]/2
        await pg.mouse.move(x,y); await pg.mouse.down()
        for i in range(1,13): await pg.mouse.move(x+(330-x)*i/12, y+(650-y)*i/12); await pg.wait_for_timeout(15)
        await pg.mouse.up(); await pg.wait_for_timeout(800)
        await pg.screenshot(path=f"{OUT}/6-dialogo.png")
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300)
        await pg.click("#bAbout") if await pg.locator("#bAbout").count() else None
        await pg.wait_for_timeout(400); await pg.screenshot(path=f"{OUT}/7-acerca.png")
        await pg.keyboard.press("Escape")
        print("errors", errs)
        await b.close()
asyncio.run(main())

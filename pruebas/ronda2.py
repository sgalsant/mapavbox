import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        ctx = await b.new_context(viewport={"width":1440,"height":900})
        pg = await ctx.new_page()
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        # atajo F: tras desplazar el mapa, F lo reencuadra
        vb0 = await pg.get_attribute("#vp","transform")
        await pg.mouse.move(700,450); await pg.mouse.wheel(0,600); await pg.wait_for_timeout(300)
        vb1 = await pg.get_attribute("#vp","transform")
        await pg.mouse.click(1000,850); await pg.keyboard.press("f"); await pg.wait_for_timeout(400)
        vb2 = await pg.get_attribute("#vp","transform")
        print("F reencuadra:", vb1!=vb0, vb2==vb0)
        async with ctx.expect_page() as np:
            await pg.click("#bReport")
        rp = await np.value; await rp.wait_for_load_state(); await rp.wait_for_timeout(500)
        rerrs=[]; rp.on("pageerror", lambda e: rerrs.append(str(e)))
        print("título:", await rp.title())
        print("h2:", await rp.eval_on_selector_all("h2","l=>l.map(x=>x.textContent)"))
        print("máquinas:", await rp.eval_on_selector_all("section.vm h3","l=>l.map(x=>x.textContent)"))
        print("redes:", await rp.eval_on_selector_all("ul:not(.warn) li","l=>l.map(x=>x.textContent)")[:3] if False else (await rp.eval_on_selector_all("ul:not(.warn) li","l=>l.map(x=>x.textContent)"))[:3])
        print("svg:", await rp.eval_on_selector(".map svg","s=>s.getBBox().width>100"))
        await rp.set_viewport_size({"width":1100,"height":1400})
        await rp.screenshot(path="/home/claude/test/informe.png", full_page=True)
        await rp.emulate_media(media="print"); await rp.pdf(path="/home/claude/test/informe.pdf")
        print("errors", errs, rerrs)
        await b.close()
asyncio.run(main())

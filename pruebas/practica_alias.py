import asyncio, json
from playwright.async_api import async_playwright
S="22222222-2222-2222-2222-222222222222"
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        ctx = await b.new_context(viewport={"width":1440,"height":900}, accept_downloads=True)
        pg = await ctx.new_page()
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click('.tab[data-tab="task"]'); await pg.click("#tkMake"); await pg.wait_for_timeout(300)
        async with pg.expect_download() as dl: await pg.click("#tkForm button[type=submit]")
        path="/tmp/enun2.json"; await (await dl.value).save_as(path)
        t=json.load(open(path))
        for m in t["maquinas"]:
            if m["nombre"]=="Servidor-Web": m["nombre"]="Servidor DMZ"
        json.dump(t, open(path,"w"))
        await pg.click("#tkDel"); await pg.click("#dlgOk"); await pg.wait_for_timeout(300)
        async with pg.expect_file_chooser() as fc: await pg.click("#tkLoad")
        await (await fc.value).set_files(path); await pg.wait_for_timeout(800)
        print("contador:", await pg.inner_text("#cntT"), "| mis máquinas abierto:", await pg.eval_on_selector("details.tk-map","d=>d.open"))
        print("fallo:", await pg.eval_on_selector_all(".rv.tk:has(.lvl.error) .tx","l=>l.map(x=>x.innerText.replace(/\\n/g,' | '))"))
        await pg.select_option('select[data-alias="Servidor DMZ"]', S); await pg.wait_for_timeout(1500)
        print("tras asociar:", await pg.inner_text("#cntT"), "| texto:", [x for x in await pg.eval_on_selector_all(".rv.tk .tx","l=>l.map(x=>x.innerText.split('\\n')[0])") if "Servidor DMZ" in x][:1])
        await pg.screenshot(path="/home/claude/shots/16-alias.png")
        await pg.reload(); await pg.wait_for_timeout(2600); await pg.click('.tab[data-tab="task"]'); await pg.wait_for_timeout(300)
        print("tras recargar:", await pg.inner_text("#cntT"), "| select:", await pg.eval_on_selector('select[data-alias="Servidor DMZ"]',"s=>s.options[s.selectedIndex].text"))
        await pg.click("details.tk-map summary"); await pg.select_option('select[data-alias="Servidor DMZ"]', ""); await pg.wait_for_timeout(800)
        print("desasociar:", await pg.inner_text("#cntT"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

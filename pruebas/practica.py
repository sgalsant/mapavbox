import asyncio, json
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        ctx = await b.new_context(viewport={"width":1440,"height":900}, accept_downloads=True)
        pg = await ctx.new_page()
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click('.tab[data-tab="task"]'); await pg.wait_for_timeout(300)
        print("vacío:", (await pg.inner_text("#dockbody"))[:40])
        await pg.click("#tkMake"); await pg.wait_for_timeout(400)
        await pg.fill("#tkTitle", "Práctica 3 · Router"); await pg.check("#tkIPs"); await pg.check("#tkStrict")
        async with pg.expect_download() as dl:
            await pg.click("#tkForm button[type=submit]")
        d = await dl.value; path = "/tmp/enunciado.json"; await d.save_as(path)
        t = json.load(open(path)); print("archivo:", d.suggested_filename, "| máquinas:", len(t["maquinas"]), "| router:", t["maquinas"][[m["nombre"] for m in t["maquinas"]].index("Router-Ubuntu")]["adaptadores"])
        await pg.wait_for_timeout(500)
        print("fallos0:", await pg.eval_on_selector_all(".rv.tk:has(.lvl.error) .tx, .rv.tk:has(.lvl.info) .tx", "l=>l.map(x=>x.innerText)"))
        print("contador:", await pg.inner_text("#cntT"), "| cabecera:", (await pg.inner_text(".tk-head")).replace("\n"," ")[:60])
        # romper algo: mover router adap 3 de DMZ a LAN
        await pg.click(f'[data-elabel="{R}:3"]'); await pg.wait_for_timeout(400)
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(300); await pg.click('#dlgChoice [data-choice="null"]'); await pg.wait_for_timeout(2400)
        print("contador tras romper:", await pg.inner_text("#cntT"))
        print("fallos:", await pg.eval_on_selector_all(".rv.tk:has(.lvl.error) .tx","l=>l.map(x=>x.innerText.replace(/\\n/g,' | '))"))
        await pg.screenshot(path="/home/claude/shots/14-practica.png")
        # alumno: quitar y cargar el archivo
        await pg.click("#tkDel"); await pg.wait_for_timeout(200); await pg.click("#dlgOk"); await pg.wait_for_timeout(300)
        async with pg.expect_file_chooser() as fc:
            await pg.click("#tkLoad")
        await (await fc.value).set_files(path); await pg.wait_for_timeout(700)
        print("cargado:", await pg.inner_text("#cntT"))
        await pg.keyboard.press("Control+z"); await pg.wait_for_timeout(2500)
        print("tras arreglar:", await pg.inner_text("#cntT"), "| todo bien:", await pg.locator(".tk-done").count())
        # informe incluye comprobación
        async with ctx.expect_page() as np:
            await pg.click("#bReport")
        rp = await np.value; await rp.wait_for_load_state()
        print("informe:", [h for h in await rp.eval_on_selector_all("h2","l=>l.map(x=>x.textContent)") if "Comprobación" in h])
        print("errors", errs)
        await b.close()
asyncio.run(main())

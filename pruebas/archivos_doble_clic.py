import asyncio, os, shutil, subprocess
from playwright.async_api import async_playwright
U="11111111-1111-1111-1111-111111111111"
async def main():
    shutil.rmtree("/tmp/fakehome", ignore_errors=True); os.makedirs("/tmp/fakehome/docs/sub")
    open("/tmp/fakehome/docs/sub/a.txt","w").write("x")
    shutil.rmtree("/tmp/pcfiles", ignore_errors=True); os.makedirs("/tmp/pcfiles/carpeta")
    for d in ("/tmp/fakehome","/tmp/pcfiles"): subprocess.run(["chown","-R","nobody",d])
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click("#bFiles"); await pg.wait_for_timeout(1200)
        await pg.fill("#fmp1 input[name=user]", "alumno"); await pg.fill("#fmp1 input[name=pass]", "alumno123"); await pg.click("#fmp1 form.fmlogin button[type=submit]"); await pg.wait_for_timeout(1200)
        await pg.dblclick('#fmp1 .fmrow[data-name="docs"]'); await pg.wait_for_timeout(900)
        print("máquina, doble clic en docs:", await pg.input_value("#fmp1 [data-path]"))
        await pg.dblclick('#fmp1 .fmrow[data-name="sub"]'); await pg.wait_for_timeout(900)
        print("doble clic en sub:", await pg.input_value("#fmp1 [data-path]"))
        await pg.dblclick('#fmp1 .fmrow[data-name=".."]'); await pg.wait_for_timeout(900)
        print("doble clic en ..:", await pg.input_value("#fmp1 [data-path]"))
        await pg.fill("#fmp0 [data-path]", "/tmp/pcfiles"); await pg.press("#fmp0 [data-path]", "Enter"); await pg.wait_for_timeout(700)
        await pg.dblclick('#fmp0 .fmrow[data-name="carpeta"]'); await pg.wait_for_timeout(700)
        print("PC, doble clic en carpeta:", await pg.input_value("#fmp0 [data-path]"))
        # dos clics lentos = seleccionar, no abrir
        await pg.click('#fmp1 .fmrow[data-name="sub"]'); await pg.wait_for_timeout(700); await pg.click('#fmp1 .fmrow[data-name="sub"]'); await pg.wait_for_timeout(700)
        print("dos clics lentos (no abre):", await pg.input_value("#fmp1 [data-path]"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

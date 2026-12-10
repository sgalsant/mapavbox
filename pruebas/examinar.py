import asyncio, os
from playwright.async_api import async_playwright
os.makedirs("/tmp/ovas/sub", exist_ok=True)
for f in ("/tmp/ovas/Ubuntu_Server_24.ova", "/tmp/ovas/sub/Debian_DHCP.ova", "/tmp/ovas/notas.txt"): open(f, "a").close()
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click("#ovaBtn"); await pg.wait_for_timeout(800)
        await pg.fill("#ovPath", "/tmp/ovas"); await pg.wait_for_timeout(500)
        await pg.click('[data-browse="ovPath"]'); await pg.wait_for_timeout(800)
        print("explorador:", await pg.input_value("#fbPath"), "| entradas:", await pg.eval_on_selector_all("#fbList button span","l=>l.map(x=>x.textContent)"))
        print("lugares:", (await pg.eval_on_selector_all("#fbPlaces button","l=>l.map(x=>x.textContent)"))[:3], "| elegir desactivado:", await pg.is_disabled("#fbOk"))
        await pg.screenshot(path="/home/claude/shots/17-examinar.png")
        await pg.click('[data-fbdir="sub"]'); await pg.wait_for_timeout(500)
        await pg.click('[data-fbfile="Debian_DHCP.ova"]'); await pg.wait_for_timeout(200)
        print("seleccionado:", await pg.inner_text("#fbSel"))
        await pg.click("#fbOk"); await pg.wait_for_timeout(1500)
        print("ruta:", await pg.input_value("#ovPath"), "| nombre:", await pg.input_value("#ovName"))
        # carpeta de destino
        await pg.click('[data-browse="ovFolder"]'); await pg.wait_for_timeout(700)
        await pg.click("#fbUp"); await pg.wait_for_timeout(400)
        await pg.fill("#fbPath", "/tmp/ovas"); await pg.keyboard.press("Enter"); await pg.wait_for_timeout(400)
        print("modo carpeta, archivos ocultos:", await pg.locator("[data-fbfile]").count(), "| botón:", await pg.inner_text("#fbOk"))
        await pg.click("#fbOk"); await pg.wait_for_timeout(800)
        print("carpeta:", await pg.input_value("#ovFolder"), "| preview:", await pg.inner_text("#ovPrev"))
        # Esc cierra solo el explorador
        await pg.click('[data-browse="ovFolder"]'); await pg.wait_for_timeout(500); await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300)
        print("tras Esc: explorador", await pg.locator("#fbDlg").count(), "| diálogo OVA", await pg.locator("#ovaDlg").count())
        await pg.keyboard.press("Escape")
        # ajustes
        await pg.click("#bSettings"); await pg.wait_for_timeout(700)
        print("ajustes examinar:", await pg.locator('[data-browse="vbPath"]').count(), await pg.locator('[data-browse="srFolder"]').count())
        print("errors", errs)
        await b.close()
asyncio.run(main())

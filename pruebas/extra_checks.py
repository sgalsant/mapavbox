import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2500)
        # editar tarjeta: vista previa del comando
        await pg.click('[data-node="vm:11111111-1111-1111-1111-111111111111"]'); await pg.wait_for_timeout(400)
        await pg.click('[data-edit="2"]'); await pg.wait_for_timeout(300)
        await pg.select_option('#edFields [data-f="intsel"]', '__new'); await pg.fill('#edFields [data-f="net"]','LAN2'); await pg.wait_for_timeout(700)
        print("preview nic:", await pg.inner_text('#preview'))
        await pg.click('#fCancel')
        # modal SSH: abrir, Esc cierra
        await pg.click('[data-ssh]'); await pg.wait_for_timeout(500)
        print("ssh abierto:", await pg.query_selector('#sshModal') is not None)
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(200)
        print("ssh cerrado con Esc:", await pg.query_selector('#sshModal') is None)
        await pg.click('[data-ssh]'); await pg.wait_for_timeout(400)
        await pg.fill('#sshUser','alumno'); await pg.fill('#sshPass','x'); await pg.click('#sshGo'); await pg.wait_for_timeout(800)
        print("toast ssh:", await pg.inner_text("#toast")); await pg.keyboard.press("Escape")
        # acerca de: clic fuera y botón
        await pg.click('#bAbout'); await pg.wait_for_timeout(300)
        await pg.mouse.click(10, 450); await pg.wait_for_timeout(200)
        print("acerca cerrado al pulsar fuera:", await pg.query_selector('#about') is None)
        await pg.click('#bAbout'); await pg.wait_for_timeout(300); await pg.click('#abOk'); await pg.wait_for_timeout(200)
        print("acerca cerrado con Entendido:", await pg.query_selector('#about') is None)
        # hw preview
        await pg.click('[data-node="vm:55555555-5555-5555-5555-555555555555"]'); await pg.wait_for_timeout(400)
        await pg.click('[data-step="cpus:-1"]'); await pg.wait_for_timeout(600)
        print("preview hw:", await pg.inner_text('#hwPreview'))
        # exportar PNG
        async with pg.expect_download() as d: await pg.click('#bPng')
        print("png:", (await d.value).suggested_filename)
        print("errors", errs)
        await b.close()
asyncio.run(main())

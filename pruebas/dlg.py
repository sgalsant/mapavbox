import asyncio, json
from playwright.async_api import async_playwright
W="55555555-5555-5555-5555-555555555555"; C2="44444444-4444-4444-4444-444444444444"
def vm(u): return next(v for v in json.load(open("/tmp/fk/state.json"))["vms"] if v["uuid"]==u)
async def center(pg, sel):
    b = await pg.locator(sel).first.bounding_box(); return b["x"]+b["width"]/2, b["y"]+b["height"]/2
async def drag(pg, a, b):
    await pg.mouse.move(*a); await pg.mouse.down()
    for i in range(1,13): await pg.mouse.move(a[0]+(b[0]-a[0])*i/12, a[1]+(b[1]-a[1])*i/12); await pg.wait_for_timeout(15)
    await pg.mouse.up()
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        # 1) soltar en vacío -> diálogo
        a = await center(pg, f'[data-port="vm:{W}"] circle')
        await drag(pg, a, (330, 620)); await pg.wait_for_timeout(900)
        await pg.click('[data-ntype="intnet"]'); await pg.wait_for_timeout(500)
        print("titulo:", await pg.inner_text('#nicDlg h3'))
        print("preview:", await pg.inner_text('#ndPrev'))
        await pg.screenshot(path="/home/claude/test/dlg1.png")
        # escribir nombre casi igual a uno existente -> aviso
        await pg.fill('#nicDlg [data-f="net"]', 'lan'); await pg.wait_for_timeout(500)
        print("aviso:", await pg.inner_text('#nicDlg [data-f="netwarn"]'))
        # cambiar a Red NAT
        await pg.select_option('#nicDlg [data-f="type"]', 'natnetwork'); await pg.wait_for_timeout(700)
        print("preview natnet:", await pg.inner_text('#ndPrev'))
        await pg.screenshot(path="/home/claude/test/dlg2.png")
        # volver a red interna con nombre nuevo y conectar
        await pg.select_option('#nicDlg [data-f="type"]', 'intnet'); await pg.wait_for_timeout(300)
        await pg.fill('#nicDlg [data-f="net"]', 'aula'); await pg.wait_for_timeout(600)
        await pg.click('#ndYes'); await pg.wait_for_timeout(2000)
        print("nics W:", {k:(n["type"],n["net"]) for k,n in vm(W)["nics"].items() if n["type"]!="none"})
        print("nodo aula existe:", await pg.locator('[data-node="intnet:aula"]').count())
        # 2) máquina sobre máquina -> diálogo para unir
        a = await center(pg, f'[data-port="vm:{W}"] circle'); t = await center(pg, f'[data-node="vm:{C2}"] rect')
        await drag(pg, a, t); await pg.wait_for_timeout(900)
        print("titulo2:", await pg.inner_text('#nicDlg h3'))
        print("tipos:", await pg.eval_on_selector_all('#nicDlg [data-f="type"] option','e=>e.map(x=>x.value)'))
        print("preview2:", await pg.inner_text('#ndPrev'))
        await pg.screenshot(path="/home/claude/test/dlg3.png")
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(200)
        print("cerrado:", await pg.query_selector('#nicDlg') is None)
        # 3) editar tarjeta desde el panel (componente compartido) y quitarla con el diálogo propio
        await pg.click(f'[data-node="vm:{W}"]'); await pg.wait_for_timeout(400)
        await pg.click('[data-edit="3"]'); await pg.wait_for_timeout(600)
        print("preview panel:", await pg.inner_text('#preview'))
        await pg.click('#fRemove'); await pg.wait_for_timeout(300)
        print("confirm:", await pg.inner_text('#dlgConfirm h3'))
        await pg.click('#dlgOk'); await pg.wait_for_timeout(1500)
        print("nics W tras quitar:", [k for k,n in vm(W)["nics"].items() if n["type"]!="none"])
        # 4) mapa nuevo con diálogo de texto (repetido -> error)
        await pg.click('#mapNew'); await pg.wait_for_timeout(300)
        await pg.fill('#dlgInput','Mi mapa'); await pg.click('#dlgOk'); await pg.wait_for_timeout(200)
        print("error nombre:", await pg.inner_text('#dlgErr'))
        await pg.fill('#dlgInput','Práctica DHCP'); await pg.click('#dlgOk'); await pg.wait_for_timeout(600)
        print("mapas:", await pg.eval_on_selector_all('#mapSel option','e=>e.map(x=>x.textContent)'))
        print("errors", errs)
        await b.close()
asyncio.run(main())

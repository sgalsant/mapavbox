import asyncio, json
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"; S="22222222-2222-2222-2222-222222222222"
def vm(u): return next(v for v in json.load(open("/tmp/fk/state.json"))["vms"] if v["uuid"]==u)
def nics(u): return {k:(n["type"],n.get("net")) for k,n in vm(u)["nics"].items() if n["type"]!="none"}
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
        # dejar sin conectar el adaptador 3 del router (encendido)
        await pg.click(f'[data-elabel="{R}:3"]'); await pg.wait_for_timeout(400)
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(400)
        await pg.click('#dlgChoice [data-choice="null"]'); await pg.wait_for_timeout(2400)
        print("marca visible:", await pg.locator(f'[data-stub="{R}:3"]').count(), "| leyenda:", "sin conectar" in (await pg.inner_text("#legend")))
        await pg.screenshot(path="/home/claude/shots/10-stub.png")
        # arrastrar la marca a la red LAN
        a = await center(pg, f'[data-stub="{R}:3"] rect'); t = await center(pg, '[data-node="intnet:LAN"] rect')
        await drag(pg, a, t); await pg.wait_for_timeout(700)
        print("confirmación:", await pg.inner_text("#wireModal h3"))
        print("comando:", await pg.inner_text("#wireModal .cmd"))
        await pg.click("#wmYes"); await pg.wait_for_timeout(2400)
        print("router adap3:", nics(R)["3"], "| marca:", await pg.locator(f'[data-stub="{R}:3"]').count())
        await pg.keyboard.press("Control+z"); await pg.wait_for_timeout(2400)
        print("tras deshacer:", nics(R)["3"])
        # soltar en un hueco -> diálogo para elegir red
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300)
        a = await center(pg, f'[data-stub="{R}:3"] rect')
        await drag(pg, a, (330, 640)); await pg.wait_for_timeout(800)
        await pg.click('[data-ntype="intnet"]'); await pg.wait_for_timeout(500)
        print("diálogo:", await pg.inner_text("#nicDlg h3"), "|", await pg.inner_text("#nicDlg .sub"))
        await pg.fill('#nicDlg [data-f="net"]', 'pruebas'); await pg.wait_for_timeout(700)
        print("preview:", await pg.inner_text("#ndPrev"))
        await pg.click("#ndYes"); await pg.wait_for_timeout(2400)
        print("router adap3:", nics(R)["3"])
        # clic en marca + Supr en máquina apagada: Windows 10 adap 2 -> null y eliminar
        await pg.click(f'[data-elabel="{W}:2"]'); await pg.wait_for_timeout(400)
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(400)
        await pg.click('#dlgChoice [data-choice="null"]'); await pg.wait_for_timeout(2400)
        a = await center(pg, f'[data-stub="{W}:2"] rect'); await pg.mouse.click(*a); await pg.wait_for_timeout(500)
        print("diálogo al pulsar la tarjeta resaltada:", await pg.locator("#nicDlg").count(), "| editor:", await pg.locator("#edForm").count())
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300)
        await pg.keyboard.press("Delete"); await pg.wait_for_timeout(400)
        print("diálogo eliminar:", await pg.inner_text("#dlgChoice h3"), await pg.eval_on_selector_all("#dlgChoice [data-choice]","l=>l.map(x=>x.dataset.choice)"))
        await pg.click('#dlgChoice [data-choice="none"]'); await pg.wait_for_timeout(2400)
        print("W:", nics(W))
        print("errors", errs)
        await b.close()
asyncio.run(main())

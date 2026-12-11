import asyncio, json
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; C1="33333333-3333-3333-3333-333333333333"
def setstate(u, s):
    d=json.load(open("/tmp/fk/state.json"))
    for v in d["vms"]:
        if v["uuid"]==u: v["state"]=s
    json.dump(d, open("/tmp/fk/state.json","w"))
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.select_option("#mapSel", "__auto__"); await pg.wait_for_timeout(1500)
        vms = lambda: pg.eval_on_selector_all("[data-node^='vm:']", "l=>l.map(x=>x.dataset.node.slice(3,11))")
        print("encendidas:", await vms())
        # apagar Cliente-1 desde fuera
        setstate(C1, "poweroff"); await pg.click("#bRefresh"); await pg.wait_for_timeout(1800)
        print("tras apagar:", await vms(), "| aviso:", await pg.locator(f'[data-linger="{C1}"]').text_content())
        print("clase:", await pg.get_attribute(f'[data-node="vm:{C1}"]', "class"))
        await pg.screenshot(path="/home/claude/shots/19-apagada.png")
        # seleccionarla y editar: se queda aunque pasen más de 30 s
        await pg.click(f'[data-node="vm:{C1}"] text >> nth=1'); await pg.wait_for_timeout(500)
        print("aviso seleccionada:", await pg.locator(f'[data-linger="{C1}"]').text_content(), "| panel:", await pg.inner_text("#insp h3"))
        await pg.wait_for_timeout(33000)
        print("tras 33 s seleccionada:", C1[:8] in await vms())
        # deseleccionar: sigue 30 s y luego se va
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300); await pg.keyboard.press("Escape"); await pg.wait_for_timeout(1500)
        print("deseleccionada:", C1[:8] in await vms(), await pg.locator(f'[data-linger="{C1}"]').text_content())
        await pg.wait_for_timeout(31000)
        print("tras 31 s:", C1[:8] in await vms())
        # apagar y volver a encender: vuelve a ser normal
        setstate(R, "poweroff"); await pg.click("#bRefresh"); await pg.wait_for_timeout(1500)
        setstate(R, "running"); await pg.click("#bRefresh"); await pg.wait_for_timeout(1500)
        print("router reencendido normal:", await pg.locator(f'[data-linger="{R}"]').count()==0, R[:8] in await vms())
        print("errors", errs)
        await b.close()
asyncio.run(main())

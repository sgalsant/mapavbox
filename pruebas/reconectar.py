import asyncio, json
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"
def st(): return json.load(open("/tmp/fk/state.json"))
def nic(u,k): return next(v for v in st()["vms"] if v["uuid"]==u)["nics"][k]
async def drag(pg, a, b, esc=False):
    await pg.mouse.move(*a); await pg.mouse.down()
    for i in range(1,15): await pg.mouse.move(a[0]+(b[0]-a[0])*i/14, a[1]+(b[1]-a[1])*i/14); await pg.wait_for_timeout(15)
    if esc:
        await pg.screenshot(path="/home/claude/shots/20-arrastre.png")
        hint = await pg.inner_text("#dragHint"); await pg.keyboard.press("Escape"); await pg.mouse.up(); return hint
    await pg.mouse.up()
async def center(pg, sel):
    bb = await pg.locator(sel).first.bounding_box(); return bb["x"]+bb["width"]/2, bb["y"]+bb["height"]/2
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click(f'[data-node="vm:{W}"] text >> nth=0'); await pg.wait_for_timeout(500)
        print("etiquetas resaltadas:", await pg.locator("[data-elabel].grab").count(), "| pista panel:", await pg.locator("#insp .hint:has-text('Nueva red')").count())
        cv = await pg.locator("#cv").bounding_box(); spot = (cv["x"]+cv["width"]/2, cv["y"]+cv["height"]-120)
        lab = await center(pg, f'[data-elabel="{W}:1"] text')
        before = nic(W,"1")
        hint = await drag(pg, lab, spot, esc=True); await pg.wait_for_timeout(400)
        print("pista sobre Nueva red:", hint)
        print("Esc cancela:", nic(W,"1")==before, "| diálogo:", await pg.locator("#nicDlg").count(), "| destino borrado:", await pg.inner_html("#tmp")=="")
        lab = await center(pg, f'[data-elabel="{W}:1"] text')
        await drag(pg, lab, spot); await pg.wait_for_timeout(800)
        print("título:", await pg.inner_text("#nicDlg h3"), "|", await pg.inner_text("#nicDlg .sub"))
        print("tipos:", await pg.eval_on_selector_all("[data-ntype]", "l=>l.map(x=>x.dataset.ntype)"))
        await pg.screenshot(path="/home/claude/shots/21-tipo.png")
        await pg.click('[data-ntype="intnet"]'); await pg.wait_for_timeout(600)
        print("redes:", await pg.eval_on_selector_all('#nicDlg [data-f="intsel"] option', "l=>l.map(o=>o.textContent)"))
        await pg.select_option('#nicDlg [data-f="intsel"]', "LAN"); await pg.wait_for_timeout(700)
        print("preview:", await pg.inner_text("#ndPrev"))
        await pg.click("#ndYes"); await pg.wait_for_timeout(2500)
        n = nic(W,"1"); print("ahora:", n["type"], n.get("net"), "| misma MAC:", n["mac"]==before["mac"])
        # desde el «+»: Nueva red con NAT
        a = await center(pg, f'[data-port="vm:{W}"] circle')
        await drag(pg, a, spot); await pg.wait_for_timeout(800)
        await pg.click('[data-ntype="nat"]'); await pg.wait_for_timeout(700)
        print("preview NAT:", await pg.inner_text("#ndPrev"))
        await pg.click("#ndBack"); await pg.wait_for_timeout(200); print("volver a tipos visible:", await pg.is_visible("#ndStep1"))
        await pg.keyboard.press("Escape")
        # máquina encendida: también se puede cambiar en caliente
        await pg.click(f'[data-node="vm:{R}"] text >> nth=0'); await pg.wait_for_timeout(400)
        lab = await center(pg, f'[data-elabel="{R}:3"] text'); await drag(pg, lab, spot); await pg.wait_for_timeout(800)
        await pg.click('[data-ntype="intnet"]'); await pg.wait_for_timeout(600)
        print("encendida, preview:", await pg.inner_text("#ndPrev"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

import asyncio, json, os, glob
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"
def nic(u,k): return next(v for v in json.load(open("/tmp/fk/state.json"))["vms"] if v["uuid"]==u)["nics"][k]
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click(f'[data-node="vm:{R}"] text >> nth=0'); await pg.wait_for_timeout(500)
        # NAT: no pregunta
        await pg.click(f'[data-capstart="{R}|1"]'); await pg.wait_for_timeout(700)
        print("NAT pregunta:", await pg.locator("input[name=capProm]").count()); await pg.click("#capNo"); await pg.wait_for_timeout(300)
        await pg.click(f'[data-capstart="{R}|2"]'); await pg.wait_for_timeout(700)
        print("opciones:", await pg.eval_on_selector_all("input[name=capProm]","l=>l.map(x=>x.value+(x.checked?'*':''))"), "| volver visible:", await pg.is_visible("#capRestoreRow"))
        await pg.check("input[name=capProm][value=allow-all]"); await pg.wait_for_timeout(600)
        print("volver visible:", await pg.is_visible("#capRestoreRow"), "| preview:", (await pg.inner_text("#capPrev")).replace("\n"," ; "))
        await pg.screenshot(path="/home/claude/shots/24-promiscuo.png")
        await pg.uncheck("#capWs"); await pg.click("#capYes"); await pg.wait_for_timeout(2000)
        print("durante:", nic(R,"2").get("promisc"), "| panel:", await pg.locator("#insp dt:has-text('Promiscuo')").count())
        await pg.click(f'[data-capstop="{R}|2"]'); await pg.wait_for_timeout(2000)
        print("al parar:", nic(R,"2").get("promisc"), nic(R,"2").get("trace"), "| log:", await pg.inner_text("#cntL"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

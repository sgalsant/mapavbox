import asyncio, json, socket
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"; S="22222222-2222-2222-2222-222222222222"; C2="44444444-4444-4444-4444-444444444444"
def st(): return json.load(open("/tmp/fk/state.json"))
async def main():
    busy = socket.socket(); busy.bind(("127.0.0.1", 8090)); busy.listen(1)   # un «programa» ocupando el 8090
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        ctx = await b.new_context(viewport={"width":1440,"height":900})
        pg = await ctx.new_page()
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        print("botones SSH:", await pg.locator("[data-sshbtn]").count(), "| WEB:", await pg.locator("[data-webbtn]").count())
        # web reenviada: abre pestaña
        if await pg.locator("[data-webbtn]").count():
            async with ctx.expect_page() as np:
                await pg.locator("[data-webbtn] text").first.click()
            print("web abierta:", (await np.value).url)
        # doble clic en máquina apagada (Cliente-2 es de solo lectura -> aviso; Windows 10 tiene disco bloqueado -> aviso)
        bb = await pg.locator(f'[data-node="vm:{W}"] rect').first.bounding_box()
        await pg.mouse.dblclick(bb["x"]+40, bb["y"]+30); await pg.wait_for_timeout(500)
        print("dblclick bloqueada:", (await pg.inner_text("#toast"))[:70])
        # regla en puerto ocupado por un programa
        await pg.click(f'[data-node="vm:{R}"] text >> nth=0'); await pg.wait_for_timeout(500)
        await pg.click("#fwdAdd"); await pg.wait_for_timeout(1500)
        print("puerto propuesto:", await pg.input_value("#fwHost"))
        await pg.fill("#fwHost", "8090"); await pg.dispatch_event("#fwHost", "input"); await pg.wait_for_timeout(900)
        print("ocupado:", (await pg.inner_text("#fwPrev"))[:110], "| guardar desactivado:", await pg.is_disabled("#fwSave"))
        await pg.fill("#fwHost", "2299"); await pg.dispatch_event("#fwHost", "input"); await pg.wait_for_timeout(900)
        print("libre:", await pg.inner_text("#fwPrev"))
        await pg.click("#fwCancel")
        # unir dos máquinas con una red interna existente desde el desplegable
        s = st(); 
        for v in s["vms"]:
            if v["uuid"]==S: v["state"]="poweroff"
        json.dump(s, open("/tmp/fk/state.json","w")); await pg.click("#bRefresh"); await pg.wait_for_timeout(1800)
        a = await pg.locator(f'[data-port="vm:{W}"] circle').first.bounding_box(); t = await pg.locator(f'[data-node="vm:{S}"] rect').first.bounding_box()
        x,y=a["x"]+a["width"]/2,a["y"]+a["height"]/2; tx,ty=t["x"]+40,t["y"]+30
        await pg.mouse.move(x,y); await pg.mouse.down()
        for i in range(1,13): await pg.mouse.move(x+(tx-x)*i/12, y+(ty-y)*i/12); await pg.wait_for_timeout(15)
        await pg.mouse.up(); await pg.wait_for_timeout(900)
        print("opciones red:", await pg.eval_on_selector_all('#nicDlg [data-f="intsel"] option', "l=>l.map(o=>o.textContent)"))
        await pg.select_option('#nicDlg [data-f="intsel"]', "DMZ"); await pg.wait_for_timeout(700)
        print("campo nombre oculto:", await pg.eval_on_selector('#nicDlg [data-f="net"]', "e=>e.style.display"), "| preview:", (await pg.inner_text("#ndPrev")).replace("\n"," ; ")[:160])
        await pg.click("#ndYes"); await pg.wait_for_timeout(2600)
        print("W en DMZ:", [k for k,n in next(v for v in st()["vms"] if v["uuid"]==W)["nics"].items() if n.get("net")=="DMZ"])
        print("resaltada:", await pg.locator("#vp g.fresh").count(), "| chip:", await pg.locator(".freshchip").count())
        await pg.screenshot(path="/home/claude/shots/18-unir.png")
        print("errors", errs)
        await b.close()
    busy.close()
asyncio.run(main())

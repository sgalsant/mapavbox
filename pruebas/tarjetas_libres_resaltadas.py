import asyncio, subprocess
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        subprocess.run(["runuser","-u","nobody","--","env","FAKEVBOX_STATE=/tmp/fk/state.json","/tmp/fk/vb/VBoxManage","modifyvm","55555555-5555-5555-5555-555555555555","--nic3","null"], check=True)
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        # máquina apagada y editable sin tarjeta libre: se le añade una tarjeta sin conectar vía API
        ids = await pg.evaluate("data.vms.filter(v=>isOff(v.state)&&canWrite(v)).map(v=>v.uuid+'|'+v.name+'|'+(v.nics||[]).map(n=>n.slot+':'+n.type).join(','))")
        print("candidatas:", ids)
        stubs = await pg.evaluate("[...document.querySelectorAll('[data-stub]')].map(e=>e.dataset.stub)")
        print("tarjetas libres en el mapa:", stubs)
        if not stubs: print("SIN TARJETAS LIBRES"); return
        sid = None
        for s in stubs:
            u = s.rsplit(":",1)[0]
            if await pg.evaluate(f"(()=>{{const v=data.vms.find(v=>v.uuid==='{u}');return isOff(v.state)&&canWrite(v)}})()"): sid=s; break
        if not sid: print("ninguna editable"); return
        u = sid.rsplit(":",1)[0]
        print("antes: resaltada", await pg.locator(f'[data-stub="{sid}"].stubhot').count())
        await pg.click(f'[data-node="vm:{u}"] rect', force=True); await pg.wait_for_timeout(500)
        print("máquina seleccionada: resaltada", await pg.locator(f'[data-stub="{sid}"].stubhot').count(), "| texto:", await pg.text_content(f'[data-stub="{sid}"] text'))
        await pg.screenshot(path="/home/claude/shots/27-libre.png")
        bb = await pg.locator(f'[data-stub="{sid}"] rect:not(.stubhalo)').bounding_box()
        await pg.mouse.click(bb["x"]+bb["width"]/2, bb["y"]+bb["height"]/2); await pg.wait_for_timeout(700)
        print("clic: diálogo", await pg.inner_text("#nicDlg h3") if await pg.query_selector("#nicDlg") else None, "| tipos primero:", await pg.is_visible("#ndStep1") if await pg.query_selector("#ndStep1") else None)
        await pg.keyboard.press("Escape"); await pg.wait_for_timeout(300)
        await pg.click("#cv", position={"x":60,"y":120}); await pg.wait_for_timeout(400)
        print("deseleccionada: resaltada", await pg.locator(f'[data-stub="{sid}"].stubhot').count())
        print("errors", errs)
        await b.close()
asyncio.run(main())

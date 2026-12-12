import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        u = await pg.evaluate("""(()=>{window.__open=[]; window.open=(u)=>{window.__open.push(u)};
          const v=data.vms.find(v=>(v.forwards||[]).some(isWebf)); const f=v.forwards[0];
          v.forwards.push({name:'iris',proto:'tcp',hostIP:'',hostPort:8445,guestIP:'',guestPort:8445,slot:f.slot,via:f.via});
          v.state='running'; renderGraph(); return v.uuid})()""")
        btn = f'[data-portbtn="{u}"]'
        print("botón:", await pg.text_content(f'{btn} text'))
        bbs = await pg.evaluate(f"""['[data-portbtn=\"{u}\"]','[data-webbtn^=\"{u}\"]','[data-sshbtn^=\"{u}\"]'].map(s=>{{const r=document.querySelector(s+' rect').getBoundingClientRect();return [Math.round(r.left),Math.round(r.right)]}})""")
        print("posiciones (⇄, WEB, SSH):", bbs)
        await pg.click(f'{btn} rect', force=True); await pg.wait_for_timeout(400)
        print("menú:", await pg.evaluate("[...document.querySelectorAll('#ctxmenu .pm')].map(e=>e.querySelector('.mono').textContent+' | '+[...e.querySelectorAll('button')].map(b=>b.textContent).join('/'))"))
        await pg.screenshot(path="/home/claude/shots/33-puertos.png")
        await pg.click('#ctxmenu button[data-a="https"]'); await pg.wait_for_timeout(500)
        print("abierta:", await pg.evaluate("window.__open"), "| ⇄ sigue:", await pg.locator(btn).count(),
              "| WEB ahora:", await pg.text_content(f'[data-webbtn^="{u}"] text'))
        await pg.click(f'[data-node="vm:{u}"] rect', button="right", force=True); await pg.wait_for_timeout(300)
        print("clic derecho webs:", await pg.evaluate("[...document.querySelectorAll('#ctxmenu button')].map(e=>e.textContent).filter(t=>t.includes('Abrir http'))"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

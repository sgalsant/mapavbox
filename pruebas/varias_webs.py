import asyncio
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        u = await pg.evaluate("""(()=>{window.__open=[]; window.open=(u)=>{window.__open.push(u)};
          const v=data.vms.find(v=>(v.forwards||[]).some(isWebf)); const f=v.forwards.find(isWebf);
          v.forwards.push({name:'https',proto:'tcp',hostIP:'',hostPort:8443,guestIP:'',guestPort:443,slot:f.slot,via:f.via});
          v.state='running'; renderGraph(); return v.uuid})()""")
        btn = f'[data-webbtn^="{u}|"]'
        print("etiqueta:", await pg.text_content(f'{btn} text'), "| título:", await pg.text_content(f'{btn} title'))
        await pg.click(f'{btn} rect', force=True); await pg.wait_for_timeout(400)
        print("menú:", await pg.evaluate("[...document.querySelectorAll('#ctxmenu button .mono')].map(e=>e.textContent)"))
        await pg.screenshot(path="/home/claude/shots/31-webs.png")
        await pg.click("#ctxmenu button:nth-of-type(2)"); await pg.wait_for_timeout(300)
        print("abierta:", await pg.evaluate("window.__open"), "| menú cerrado:", await pg.locator("#ctxmenu").count()==0)
        await pg.click(f'[data-node="vm:{u}"] rect', button="right", force=True); await pg.wait_for_timeout(300)
        print("clic derecho:", await pg.evaluate("[...document.querySelectorAll('#ctxmenu button')].map(e=>e.textContent).filter(t=>t.includes('Abrir'))"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

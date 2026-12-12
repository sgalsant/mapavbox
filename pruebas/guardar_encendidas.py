import asyncio, json
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        print("normal: guardar visible", await pg.is_visible("#mapSave"), "| renombrar", await pg.is_visible("#mapRen"))
        await pg.select_option("#mapSel", "__auto__"); await pg.wait_for_timeout(1200)
        print("encendidas: guardar visible", await pg.is_visible("#mapSave"), "| renombrar", await pg.is_visible("#mapRen"))
        before = await pg.evaluate("[...selected].length")
        await pg.click("#mapSave"); await pg.wait_for_timeout(400)
        await pg.screenshot(path="/home/claude/shots/32-guardar.png")
        print("diálogo:", await pg.inner_text(".modal h3"))
        await pg.fill(".modal input", "Laboratorio DMZ"); await pg.keyboard.press("Enter"); await pg.wait_for_timeout(1500)
        print("mapa actual:", await pg.evaluate("mapsDoc.current"), "| máquinas", await pg.evaluate("curMap().vms.length"), "de", before,
              "| posiciones", await pg.evaluate("Object.keys(curMap().pos).length"))
        doc = await pg.evaluate("fetch('/api/maps',{headers:{'X-Token':TOKEN}}).then(r=>r.json())")
        print("guardado en disco:", [ (m['name'], len(m['vms'])) for m in doc['doc']['maps']])
        await pg.click("#mapSave", force=True) if await pg.is_visible("#mapSave") else None
        print("errors", errs)
        await b.close()
asyncio.run(main())

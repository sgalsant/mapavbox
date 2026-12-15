import asyncio, os, subprocess, time
from playwright.async_api import async_playwright
APP="/tmp/upd/app/MapaVBox.exe"
async def main():
    env=dict(os.environ, MAPAVBOX_UPDATE_URL="http://127.0.0.1:8765/latest.json", MAPAVBOX_MAPAS="/tmp/upd/data/mapas.json",
             VBOX_USER_HOME="/tmp/fk/vbhome", FAKEVBOX_STATE="/tmp/upd/data/state.json", PATH="/tmp/fakessh:/usr/bin:/bin")
    open("/tmp/upd/data/config.json","w").write('{"vboxmanage":"/tmp/fk/vb/VBoxManage"}')
    p0 = subprocess.Popen([APP, "-no-browser", "-port", "47900"], env=env, stdout=open("/tmp/upd/old.log","w"), stderr=subprocess.STDOUT)
    time.sleep(1.5)
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1300,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47900/"); await pg.wait_for_timeout(3500)
        print("versión:", await pg.evaluate("MV.version"), "| aviso:", await pg.locator("#updDlg").count())
        if await pg.locator("#updDlg").count():
            print("texto:", (await pg.inner_text("#updDlg .sub")), "| notas:", await pg.inner_text("#updDlg .updnotes"))
            await pg.screenshot(path="/home/claude/shots/37-actualizar.png")
            await pg.click("#updGo")
            for i in range(40):
                await pg.wait_for_timeout(500)
                try:
                    v = await pg.evaluate("window.MV && MV.version")
                    if v == "4.9": break
                except Exception: pass
            print("tras actualizar:", await pg.evaluate("MV.version"), "| viejo terminado:", p0.poll() is not None)
            await pg.wait_for_timeout(2500)
            print("archivos:", sorted(os.listdir("/tmp/upd/app")))
            print("nuevo es 4.9:", subprocess.run(["sh","-c","pgrep -ax MapaVBox.exe"],capture_output=True,text=True).stdout.strip()[:120])
        print("errors", errs)
        await b.close()
    print("log viejo:", open("/tmp/upd/old.log").read()[-200:])
    subprocess.run(["pkill","-x","MapaVBox.exe"])
asyncio.run(main())

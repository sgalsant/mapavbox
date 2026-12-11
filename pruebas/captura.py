import asyncio, json, os, glob, time, subprocess
from playwright.async_api import async_playwright
R="11111111-1111-1111-1111-111111111111"; W="55555555-5555-5555-5555-555555555555"; C1="33333333-3333-3333-3333-333333333333"
for f in glob.glob("/tmp/ws/*"): os.remove(f)
def st(): return json.load(open("/tmp/fk/state.json"))
def nic(u,k): return next(v for v in st()["vms"] if v["uuid"]==u)["nics"][k]
def setstate(u, s):
    d=st()
    for v in d["vms"]:
        if v["uuid"]==u: v["state"]=s
    json.dump(d, open("/tmp/fk/state.json","w"))
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        await pg.click(f'[data-node="vm:{R}"] text >> nth=0'); await pg.wait_for_timeout(500)
        await pg.click(f'[data-capstart="{R}|2"]'); await pg.wait_for_timeout(800)
        print("preview:", (await pg.inner_text("#capPrev")).replace("\n"," ; "))
        print("límites:", await pg.eval_on_selector_all("#capMax option","l=>l.map(o=>o.value).join(',')"), "| wireshark marcado:", await pg.is_checked("#capWs"))
        await pg.screenshot(path="/home/claude/shots/23-captura.png")
        await pg.select_option("#capMax", "10"); await pg.click("#capYes"); await pg.wait_for_timeout(2500)
        n = nic(R,"2"); f = n.get("tracefile",""); print("traza:", n.get("trace"), os.path.basename(f), os.path.getsize(f) if f else None)
        print("fila grabando:", await pg.locator(f'[data-caprow="{R}|2"].on').count(), "| punto rojo mapa:", await pg.locator(".recmap").count())
        print("wireshark llamado:", open("/tmp/ws/args").read().strip() if os.path.exists("/tmp/ws/args") else None)
        with open(f, "ab") as fh: fh.write(b"\x00"*5000)
        await pg.wait_for_timeout(2500)
        print("en vivo recibido:", os.path.getsize("/tmp/ws/stdin.pcap") if os.path.exists("/tmp/ws/stdin.pcap") else 0, "| texto:", (await pg.inner_text(f'[data-caprow="{R}|2"]'))[:60].replace("\n"," "))
        with open(f, "ab") as fh: fh.write(b"\x00"*(11<<20))
        await pg.wait_for_timeout(4000)
        print("límite: traza", nic(R,"2").get("trace"), "| aviso:", (await pg.inner_text("#toast"))[:90])
        await pg.wait_for_timeout(1500)
        print("wireshark recibió todo:", os.path.getsize("/tmp/ws/stdin.pcap") == os.path.getsize(f), os.path.getsize(f)>>20, "MB")
        print("guardadas:", await pg.locator("#capFiles .capfile").count())
        await pg.click("#capFiles [data-capws]"); await pg.wait_for_timeout(800)
        print("abrir archivo:", open("/tmp/ws/args").read().strip().splitlines()[-1].startswith("/tmp/fk/capturas/"))
        # máquina apagada: se configura y luego se desactiva
        await pg.click(f'[data-node="vm:{W}"] text >> nth=0'); await pg.wait_for_timeout(500)
        await pg.click(f'[data-capstart="{W}|1"]'); await pg.wait_for_timeout(800)
        print("apagada preview:", await pg.inner_text("#capPrev"), "| aviso:", await pg.locator("#capDlg .note").count())
        await pg.uncheck("#capWs"); await pg.click("#capYes"); await pg.wait_for_timeout(2000)
        print("apagada traza:", nic(W,"1").get("trace"), "| fila:", (await pg.inner_text(f'[data-caprow="{W}|1"]'))[:60].replace("\n"," "))
        await pg.click(f'[data-capstop="{W}|1"]'); await pg.wait_for_timeout(2000)
        print("parada:", nic(W,"1").get("trace"))
        # encendida que se apaga: se para sola
        await pg.click(f'[data-node="vm:{C1}"] text >> nth=0'); await pg.wait_for_timeout(500)
        await pg.click(f'[data-capstart="{C1}|1"]'); await pg.wait_for_timeout(800); await pg.uncheck("#capWs"); await pg.click("#capYes"); await pg.wait_for_timeout(1500)
        setstate(C1, "poweroff"); await pg.wait_for_timeout(5000)
        print("al apagar: traza", nic(C1,"1").get("trace"), "| aviso:", (await pg.inner_text("#toast"))[:80])
        print("errors", errs)
        await b.close()
asyncio.run(main())

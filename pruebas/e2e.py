"""Prueba de regresión de MapaVBox: recorre las funciones principales y escribe un
resumen determinista (comparable antes y después del refactor)."""
import asyncio, json, os, subprocess, sys, time, urllib.request, urllib.error
from playwright.async_api import async_playwright

BIN = sys.argv[1] if len(sys.argv) > 1 else "/tmp/mapavbox"
OUT = sys.argv[2] if len(sys.argv) > 2 else "/tmp/e2e.txt"
FK = "/tmp/fk"
W = "55555555-5555-5555-5555-555555555555"
lines = []
def log(*a): lines.append(" ".join(str(x) for x in a))
def state(): return json.load(open(f"{FK}/state.json"))
def vm(uuid): return next(v for v in state()["vms"] if v["uuid"] == uuid)

def start_server():
    subprocess.run("pkill -f mapavbox-e2e; true", shell=True)
    for f in ["state.json", "mapas.json"]:
        try: os.remove(f"{FK}/{f}")
        except FileNotFoundError: pass
    subprocess.run(f"rm -rf {FK}/copias {FK}/ssh; cp {BIN} /tmp/mapavbox-e2e; chmod 755 /tmp/mapavbox-e2e", shell=True)
    env = dict(VBOX_USER_HOME=f"{FK}/vbhome", PATH="/tmp/fakessh:/usr/bin:/bin", FAKEVBOX_STATE=f"{FK}/state.json", MAPAVBOX_MAPAS=f"{FK}/mapas.json")
    args = ["runuser", "-u", "nobody", "--", "env"] + [f"{k}={v}" for k, v in env.items()] + ["/tmp/mapavbox-e2e", "-no-browser"]
    p = subprocess.Popen(args, stdout=open("/tmp/e2e-srv.log", "w"), stderr=subprocess.STDOUT)
    time.sleep(1.3)
    return p

async def center(pg, sel):
    b = await pg.locator(sel).first.bounding_box(); return b["x"] + b["width"] / 2, b["y"] + b["height"] / 2

async def drag(pg, a, b):
    await pg.mouse.move(*a); await pg.mouse.down()
    for i in range(1, 13):
        await pg.mouse.move(a[0] + (b[0] - a[0]) * i / 12, a[1] + (b[1] - a[1]) * i / 12); await pg.wait_for_timeout(15)
    await pg.mouse.up()

async def main():
    srv = start_server()
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width": 1440, "height": 900})
        errs = []; pg.on("pageerror", lambda e: errs.append(str(e)))
        prompts = []
        def on_dialog(d):
            prompts.append(d.type)
            asyncio.ensure_future(d.accept(next_prompt.pop(0) if d.type == "prompt" and next_prompt else None) if d.type == "prompt" else d.accept())
        next_prompt = []
        pg.on("dialog", on_dialog)
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2800)
        token = await pg.evaluate("TOKEN")
        def api(path, body=None):
            req = urllib.request.Request("http://127.0.0.1:47815" + path, data=json.dumps(body).encode() if body else None,
                                         headers={"X-Token": token, "Content-Type": "application/json"})
            try: return json.load(urllib.request.urlopen(req))
            except urllib.error.HTTPError as e: return json.load(e)

        log("1 nodos-vm", await pg.locator('#vp [data-node^="vm:"]').count(), "redes", await pg.locator('#vp [data-node]:not([data-node^="vm:"])').count())
        log("1 avisos", await pg.inner_text("#cntR"), "| pie:", (await pg.inner_text("#sidefoot")).replace("\n", " "))
        log("1 usuario", (await pg.inner_text("#userChip")).replace("\n", " "))
        # panel de máquina encendida
        await pg.click('[data-node="vm:11111111-1111-1111-1111-111111111111"]'); await pg.wait_for_timeout(500)
        log("2 encendido", [t.strip() for t in await pg.locator(".pw .btn").all_inner_texts()])
        log("2 reenvios", await pg.locator("[data-ssh]").count(), "| nodo NAT:", (await pg.text_content('[data-node="nat:11111111-1111-1111-1111-111111111111:1"]')).strip())
        # hardware
        await pg.click(f'[data-node="vm:{W}"]'); await pg.wait_for_timeout(400)
        await pg.fill("#hwMem", "1536"); await pg.dispatch_event("#hwMem", "input"); await pg.wait_for_timeout(700)
        log("3 preview-hw", await pg.inner_text("#hwPreview"))
        await pg.click("#hwSave"); await pg.wait_for_timeout(1500)
        log("3 memoria", vm(W)["memory"])
        # conectar arrastrando
        a = await center(pg, f'[data-port="vm:{W}"] circle'); t = await center(pg, '[data-node="intnet:LAN"] rect')
        await drag(pg, a, t); await pg.wait_for_timeout(900)
        log("4 modal", await pg.inner_text("#wireModal h3"), "|", await pg.inner_text("#wireModal .cmd"))
        await pg.click("#wmYes"); await pg.wait_for_timeout(1800)
        log("4 nics", {k: (n["type"], n["net"]) for k, n in vm(W)["nics"].items() if n["type"] != "none"})
        # renombrar
        await pg.click(f'[data-node="vm:{W}"]'); await pg.wait_for_timeout(400)
        await pg.click("#infoEditBtn"); await pg.fill("#infName", "Win10 Pro"); await pg.fill("#infDesc", "Linea 1\nLinea 2")
        await pg.wait_for_timeout(700); log("5 preview-info", await pg.inner_text("#infPreview"))
        await pg.click("#infSave"); await pg.wait_for_timeout(1600)
        log("5 nombre", vm(W)["name"], repr(vm(W).get("description")))
        # copias y restaurar la más antigua
        bk = api(f"/api/backups?uuid={W}")["backups"]
        log("6 copias", [x["action"] for x in bk])
        await pg.click(f'[data-node="vm:{W}"]'); await pg.wait_for_timeout(900)
        await pg.locator("[data-restore]").last.click(); await pg.wait_for_timeout(400)
        if await pg.query_selector("#dlgOk"): await pg.click("#dlgOk")
        await pg.wait_for_timeout(2500)
        log("6 restaurada", vm(W)["name"], vm(W)["memory"], len([n for n in vm(W)["nics"].values() if n["type"] != "none"]))
        # comandos registrados
        await pg.click('[data-tab="log"]'); await pg.wait_for_timeout(300)
        log("7 comandos", await pg.inner_text("#cntL"))
        # mapa automático
        await pg.select_option("#mapSel", "__auto__"); await pg.wait_for_timeout(1500)
        log("8 auto-vms", await pg.locator('#vp [data-node^="vm:"]').count())
        # mapa nuevo
        next_prompt.append("Practica X")
        await pg.click("#mapNew"); await pg.wait_for_timeout(500)
        if await pg.query_selector("#dlgInput"):
            await pg.fill("#dlgInput", "Practica X"); await pg.click("#dlgOk")
        await pg.wait_for_timeout(800)
        await pg.click('input[data-vm="11111111-1111-1111-1111-111111111111"]'); await pg.wait_for_timeout(1200)
        log("9 mapas", await pg.eval_on_selector_all("#mapSel option", "e=>e.map(x=>x.textContent)"), "vms:", await pg.locator('#vp [data-node^="vm:"]').count())
        # ajustes y acerca de
        await pg.click("#bSettings"); await pg.wait_for_timeout(900)
        log("10 ajustes", "Funcionando" in await pg.inner_text("#insp"))
        await pg.click("#bAbout"); await pg.wait_for_timeout(300)
        txt = await pg.inner_text("#about")
        log("10 acerca", "Santiago Galván Sánchez" in txt, "CC BY-NC 4.0" in txt, "Versión" in txt)
        await pg.keyboard.press("Escape")
        # SSH (simulación)
        r = api("/api/ssh", {"uuid": "11111111-1111-1111-1111-111111111111", "port": 2222, "guestPort": 22, "user": "alumno", "password": "x", "remember": True, "dryRun": True})
        log("11 ssh", r["ok"], r.get("askpass"), "| líneas:", len(r["script"].splitlines()))
        # permisos
        r = api("/api/nic", {"uuid": "44444444-4444-4444-4444-444444444444", "slot": 1, "type": "intnet", "network": "LAN", "nicType": "", "cable": True, "dryRun": True})
        log("12 solo-lectura", r["ok"], r.get("error", "")[:60])
        # en vivo: arranque externo
        await pg.select_option("#mapSel", "Mi mapa"); await pg.wait_for_timeout(1200)
        subprocess.run(["runuser", "-u", "nobody", "--", "env", f"FAKEVBOX_STATE={FK}/state.json", f"{FK}/vb/VBoxManage", "startvm", W, "--type", "headless"], check=True, capture_output=True)
        ok = False
        for i in range(40):
            if "Encendida" in (await pg.text_content(f'[data-node="vm:{W}"]') or ""): ok = True; break
            await pg.wait_for_timeout(250)
        log("13 en-vivo", ok, await pg.inner_text(".livepill"))
        # host
        await pg.click("#hostw"); await pg.wait_for_timeout(2500)
        log("14 anfitrion", "máquinas encendidas" in (await pg.inner_text("#insp")).lower())
        await pg.screenshot(path=OUT.replace(".txt", ".png"))
        log("errores-js", errs)
        await b.close()
    srv.terminate()
    open(OUT, "w").write("\n".join(lines) + "\n")
    print("\n".join(lines))

asyncio.run(main())

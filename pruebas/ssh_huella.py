import asyncio, os, subprocess, json, urllib.request
from playwright.async_api import async_playwright
async def main():
    async with async_playwright() as p:
        b = await p.chromium.launch(executable_path="/opt/pw-browsers/chromium-1243/chrome-linux64/chrome")
        pg = await b.new_page(viewport={"width":1440,"height":900})
        errs=[]; pg.on("pageerror", lambda e: errs.append(str(e)))
        await pg.goto("http://127.0.0.1:47815/"); await pg.wait_for_timeout(2600)
        vm = await pg.evaluate("(()=>{const v=data.vms.find(v=>(v.forwards||[]).some(f=>f.guestPort==22));const i=v.forwards.findIndex(f=>f.guestPort==22);return [v.uuid,v.name,i,v.forwards[i].hostPort]})()")
        print("máquina:", vm[1], "puerto", vm[3])
        kh = f"/tmp/fk/ssh/known_hosts_{vm[0][:8]}"
        subprocess.run(["runuser","-u","nobody","--","sh","-c",f"mkdir -p /tmp/fk/ssh && echo '[127.0.0.1]:{vm[3]} ssh-ed25519 AAAAvieja' > {kh}"], check=True)
        await pg.evaluate(f"openSSH('{vm[0]}', {vm[2]})"); await pg.wait_for_timeout(700)
        print("aviso de huella:", await pg.locator("#sshKeyRow").count())
        await pg.screenshot(path="/home/claude/shots/28-ssh.png")
        await pg.click("#sshKey"); await pg.wait_for_timeout(400)
        print("confirmación:", await pg.inner_text("#dlgConfirm h3"))
        await pg.screenshot(path="/home/claude/shots/29-confirm.png")
        await pg.click("#dlgOk"); await pg.wait_for_timeout(700)
        print("archivo:", os.path.exists(kh), "| .old:", os.path.exists(kh+".old"), "| aviso:", await pg.locator("#sshKeyRow").count())
        print("comando en el registro:", await pg.evaluate("logs.map(l=>l.cmd).filter(c=>c.includes('keygen'))")); print("script ps:", [l for l in sc.splitlines() if "Read-Host" in l or "Move-Item" in l] if False else "")
        tok = await pg.evaluate("TOKEN")
        req = urllib.request.Request("http://127.0.0.1:47815/api/ssh", data=json.dumps({"uuid":vm[0],"host":"127.0.0.1","port":vm[3],"user":"alumno","dryRun":True}).encode(), headers={"X-Token":tok,"Content-Type":"application/json"})
        sc = json.load(urllib.request.urlopen(req))["script"]
        print("script con reintento:", "LASTEXITCODE -eq 255" in sc, sc.count("StrictHostKeyChecking"))
        print("errors", errs)
        await b.close()
asyncio.run(main())

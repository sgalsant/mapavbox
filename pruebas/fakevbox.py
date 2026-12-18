#!/usr/bin/env python3
"""VBoxManage simulado para probar MapaVBox sin VirtualBox."""
import json, os, sys, re, random

STATE = os.environ.get("FAKEVBOX_STATE", os.path.join(os.path.dirname(__file__), "state.json"))

def default():
    def vm(name, uuid, state, os_, nics):
        n = {}
        for i in range(1, 9):
            n[str(i)] = {"type": "none", "mac": "", "nictype": "82540EM", "cable": "on", "net": ""}
        for i, d in nics.items():
            n[str(i)].update(d)
        return {"name": name, "uuid": uuid, "state": state, "ostype": os_, "nics": n, "guest": {}, "cpus": 2, "memory": 2048, "vram": 16}
    vms = [
        vm("Router-Ubuntu", "11111111-1111-1111-1111-111111111111", "running", "Ubuntu (64-bit)",
           {1: {"type": "nat", "mac": "080027AA0001", "fwd": ["ssh,tcp,,2222,,22", "web,tcp,127.0.0.1,8080,,80"]}, 2: {"type": "intnet", "net": "LAN", "mac": "080027AA0002"},
            3: {"type": "intnet", "net": "DMZ", "mac": "080027AA0003"}}),
        vm("Servidor-Web", "22222222-2222-2222-2222-222222222222", "running", "Ubuntu (64-bit)",
           {1: {"type": "intnet", "net": "DMZ", "mac": "080027BB0001"}}),
        vm("Cliente-1", "33333333-3333-3333-3333-333333333333", "running", "Ubuntu (64-bit)",
           {1: {"type": "intnet", "net": "LAN", "mac": "080027CC0001"}}),
        vm("Cliente-2 (clon)", "44444444-4444-4444-4444-444444444444", "poweroff", "Ubuntu (64-bit)",
           {1: {"type": "intnet", "net": "lan", "mac": "080027CC0001"}}),
        vm("Windows 10", "55555555-5555-5555-5555-555555555555", "poweroff", "Windows10_64",
           {1: {"type": "bridged", "net": "Realtek PCIe GbE Family Controller", "mac": "080027DD0001"},
            2: {"type": "natnetwork", "net": "NatNetwork", "mac": "080027DD0002", "cable": "off"}}),
        vm("Kali", "66666666-6666-6666-6666-666666666666", "saved", "Debian (64-bit)",
           {1: {"type": "natnetwork", "net": "NatNetwork", "mac": "080027EE0001"}}),
    ]
    vms[0]["guest"] = {"080027AA0001": ["10.0.2.15", "255.255.255.0"], "080027AA0002": ["192.168.10.1", "255.255.255.0"],
                       "080027AA0003": ["172.16.0.1", "255.255.0.0"]}
    vms[1]["guest"] = {"080027BB0001": ["172.16.0.10", "255.255.0.0"]}
    vms[2]["guest"] = {"080027CC0001": ["192.168.1.20", "255.255.255.0"]}
    return {"vms": vms,
            "natnets": [{"name": "NatNetwork", "cidr": "10.0.2.0/24", "dhcp": True}],
            "bridged": ["Intel(R) Ethernet Connection I219-V", "Intel(R) Wi-Fi 6 AX201"],
            "hostonly": ["VirtualBox Host-Only Ethernet Adapter"],
            "dhcp": [{"network": "HostInterfaceNetworking-VirtualBox Host-Only Ethernet Adapter", "ip": "192.168.56.100", "mask": "255.255.255.0", "lower": "192.168.56.101", "upper": "192.168.56.254", "enabled": True}]}

def load():
    if os.path.exists(STATE):
        return json.load(open(STATE))
    s = default(); save(s); return s

def cfg(v): return f"/tmp/vms/{v['uuid'][:8]}/vm.vbox"

def save(s):
    json.dump(s, open(STATE, "w"), indent=1)
    for v in s["vms"]:
        if v.get("registered", True) and not v.get("inaccessible"):
            try: json.dump({k: x for k, x in v.items() if k not in ("state", "guest")}, open(cfg(v), "w"))
            except OSError: pass

def find(s, ref, any_=False):
    for v in s["vms"]:
        if (v["uuid"] == ref.lower() or v["name"] == ref) and (any_ or v.get("registered", True)):
            if v.get("inaccessible") and not any_:
                print("VBoxManage: error: The machine is inaccessible", file=sys.stderr); sys.exit(1)
            return v
    print(f"VBoxManage: error: Could not find a registered machine named '{ref}'", file=sys.stderr); sys.exit(1)

def main(a):
    s = load()
    if a == ["--version"]:
        print("7.0.20r163906"); return
    if a[:2] == ["list", "vms"]:
        for v in s["vms"]:
            if v.get("registered", True): print(f'"{"<inaccessible>" if v.get("inaccessible") else v["name"]}" {{{v["uuid"]}}}')
        return
    if a[0] == "unregistervm":
        v = find(s, a[1], True)
        if v["state"] in ("running", "paused"): print("VBoxManage: error: Cannot unregister the machine 'x' while it is locked", file=sys.stderr); sys.exit(1)
        if "--delete" in a:
            import shutil; shutil.rmtree(os.path.dirname(cfg(v)), ignore_errors=True); s["vms"].remove(v); save(s); print("0%...100%"); return
        v["registered"] = False; save(s); return
    if a[0] == "registervm":
        try: d = json.load(open(a[1]))
        except Exception as e:
            print(f"VBoxManage: error: Could not load the settings file {a[1]}: {e}", file=sys.stderr); sys.exit(1)
        v = find(s, d["uuid"], True); v.update(d); v["registered"] = True; v["inaccessible"] = False; v["state"] = "poweroff"; save(s); return
    if a[0] == "list" and a[-1] == "vms" and ("--long" in a or "-l" in a):
        for v in s["vms"]:
            if not v.get("registered", True): continue
            print(f'Name:                        {v["name"]}\nEncryption:                  disabled\nGroups:                      {v.get("groups","/")}\nGuest OS:                    Linux\nUUID:                        {v["uuid"]}\nConfig file:                 /tmp/vms/{v["uuid"][:8]}/vm.vbox\nMemory size:                 1024MB\n')
        return
    if a[:2] == ["list", "runningvms"]:
        for v in s["vms"]:
            if v["state"] == "running": print(f'"{v["name"]}" {{{v["uuid"]}}}')
        return
    if a[:2] == ["list", "bridgedifs"]:
        for i, b in enumerate(s["bridged"]):
            print(f"Name:            {b}\nGUID:            x\nDHCP:            Enabled\nIPAddress:       192.168.1.{50+i}\nNetworkMask:     255.255.255.0\nStatus:          {'Up' if i==0 else 'Down'}\nWireless:        {'Yes' if 'Wi-Fi' in b else 'No'}\n")
        return
    if a[:2] == ["list", "hostonlyifs"]:
        for b in s["hostonly"]:
            print(f"Name:            {b}\nGUID:            y\nDHCP:            Disabled\nIPAddress:       192.168.56.1\nNetworkMask:     255.255.255.0\nStatus:          Up\nVBoxNetworkName: HostInterfaceNetworking-{b}\n")
        return
    if a[:2] == ["list", "natnetworks"]:
        for n in s["natnets"]:
            print(f"Name:         {n['name']}\nNetwork:      {n['cidr']}\nGateway:      {n['cidr'].rsplit('.',1)[0]}.1\nDHCP Server:  {'Yes' if n['dhcp'] else 'No'}\nIPv6:         No\nEnabled:      {'Yes' if n.get('enabled', True) else 'No'}")
            rules = n.get("rules", ["ssh-kali:tcp:[]:2223:[10.0.2.4]:22"] if n["name"] == "NatNetwork" else [])
            if rules: print("Port-forwarding (ipv4)\n" + "\n".join("        " + r for r in rules))
            print()
        return
    if a[:2] == ["list", "systemproperties"]:
        print("API version:                     7_0\nDefault machine folder:          /tmp/vms\nDefault hard disk format:        VDI"); return
    if a[0] == "import":
        p = a[1]
        if not os.path.exists(p): print(f"VBoxManage: error: Appliance read failed: {p}", file=sys.stderr); sys.exit(1)
        stem = os.path.splitext(os.path.basename(p))[0].replace("_", " ")
        if "--dry-run" in a or "-n" in a:
            print(f'Interpreting {p}...\nOK.\nVirtual system 0:\n 0: Suggested OS type: "Ubuntu_64"\n 1: Suggested VM name "{stem}"\n    (change with "--vsys 0 --vmname <name>")\n 2: Number of CPUs: 1\n 3: Guest memory: 1024 MB'); return
        name = a[a.index("--vmname")+1]
        if any(x["name"] == name for x in s["vms"] if x.get("registered", True)):
            print(f"VBoxManage: error: Machine '{name}' already exists", file=sys.stderr); sys.exit(1)
        k = len(s["vms"]) + 1; u = "%08d-0000-0000-0000-%012d" % (70000000 + k, k)
        nics = {str(i): {"type": "none", "mac": "", "nictype": "82540EM", "cable": "on", "net": ""} for i in range(1, 9)}
        nics["1"].update(type="nat", mac="080027%06X" % random.randint(0, 0xFFFFFF))
        s["vms"].append({"name": name, "uuid": u, "state": "poweroff", "ostype": "Ubuntu (64-bit)", "nics": nics, "guest": {}, "cpus": 1, "memory": 1024, "vram": 16})
        d = f"/tmp/vms/{u[:8]}"; os.makedirs(d, exist_ok=True); open(d + "/disk.vdi", "w").close()
        save(s); print("0%...10%...100%\nSuccessfully imported the appliance."); return
    if a[0] == "clonevm":
        v = find(s, a[1]); name = a[a.index("--name")+1]
        if any(x["name"] == name for x in s["vms"] if x.get("registered", True)):
            print(f"VBoxManage: error: Machine settings file '{name}.vbox' already exists", file=sys.stderr); sys.exit(1)
        if "--snapshot" in a and not any(x["uuid"] == a[a.index("--snapshot")+1] or x["name"] == a[a.index("--snapshot")+1] for x in v.get("snaps", [])):
            print("VBoxManage: error: Could not find a snapshot", file=sys.stderr); sys.exit(1)
        import copy
        n = copy.deepcopy(v); k = sum(1 for x in s["vms"]) + 1
        n.update(name=name, uuid="%08d-0000-0000-0000-%012d" % (70000000 + k, k), state="poweroff", guest={}, snaps=[], cur=None, description=v.get("description", ""))
        for i, nic in n["nics"].items():
            if nic["type"] != "none": nic["mac"] = "080027%06X" % random.randint(0, 0xFFFFFF)
        d = f"/tmp/vms/{n['uuid'][:8]}"; os.makedirs(d, exist_ok=True); open(d + "/disk.vdi", "w").close()
        s["vms"].append(n); save(s)
        print("0%...10%...100%\nMachine has been successfully cloned as \"" + name + "\""); return
    if a[:2] == ["list", "dhcpservers"]:
        for d in s.get("dhcp", []):
            print(f"NetworkName:    {d['network']}\nDhcpd IP:       {d['ip']}\nLowerIPAddress: {d['lower']}\nUpperIPAddress: {d['upper']}\nNetworkMask:    {d['mask']}\nEnabled:        {'Yes' if d['enabled'] else 'No'}\nGlobal Configuration:\n    minLeaseTime:     default\n        1/legacy: {d['mask']}")
            if d.get("gw"): print(f"        3/user: {d['gw']}")
            print()
        return
    if a[0] == "dhcpserver":
        op = a[1]; o = {}; i = 2
        while i < len(a):
            k, _, v = a[i].partition("=")
            if k == "--set-opt": o["gw"] = a[i+1]; i += 2; continue
            o[k] = v; i += 1
        L = s.setdefault("dhcp", []); cur = next((d for d in L if d["network"] == o.get("--network")), None)
        if op == "remove":
            if not cur: print("VBoxManage: error: DHCP server does not exist", file=sys.stderr); sys.exit(1)
            L.remove(cur); save(s); return
        if op == "add" and cur: print("VBoxManage: error: DHCP server already exists", file=sys.stderr); sys.exit(1)
        if op == "modify" and not cur: print("VBoxManage: error: DHCP server does not exist", file=sys.stderr); sys.exit(1)
        d = cur or {"network": o["--network"]}
        d.update(ip=o["--server-ip"], mask=o["--netmask"], lower=o["--lower-ip"], upper=o["--upper-ip"], enabled="--enable" in o)
        if "gw" in o: d["gw"] = o["gw"]
        if "--del-opt" in o: d.pop("gw", None)
        if not cur: L.append(d)
        save(s); return
    if a[:2] == ["list", "intnets"]:
        names = sorted({n["net"] for v in s["vms"] for n in v["nics"].values() if n["type"] == "intnet"})
        for x in names: print(f"Name:        {x}\n")
        return
    if a[0] == "showvminfo":
        v = find(s, a[1])
        d = v.get("description", "").replace("\\", "\\\\").replace('"', '\\"').replace("\n", "\\n")
        print(f'description="{d}"')
        print(f'name="{v["name"]}"\ngroups="{v.get("groups","/")}"\nostype="{v["ostype"]}"\nUUID="{v["uuid"]}"\nchipset="piix3"\nmemory={v.get("memory",2048)}\nvram={v.get("vram",16)}\ncpus={v.get("cpus",1)}\nVMState="{v["state"]}"\nCfgFile="/tmp/vms/{v["uuid"][:8]}/vm.vbox"\n"SATA-0-0"="/tmp/vms/{v["uuid"][:8]}/disk.vdi"\n"SATA-ImageUUID-0-0"="abc"')
        snaps = v.get("snaps", [])
        def walk(parent, key):
            kids = [x for x in snaps if x["parent"] == parent]
            for k, x in enumerate(kids):
                kk = key if parent is None else f"{key}-{k+1}"
                print(f'SnapshotName{kk}="{x["name"]}"\nSnapshotUUID{kk}="{x["uuid"]}"')
                if x["desc"]: print(f'SnapshotDescription{kk}="{x["desc"]}"')
                walk(x["uuid"], kk)
        walk(None, "")
        if v.get("cur"):
            c = next(x for x in snaps if x["uuid"] == v["cur"])
            print(f'CurrentSnapshotName="{c["name"]}"\nCurrentSnapshotUUID="{c["uuid"]}"')
        for i in range(1, 9):
            n = v["nics"][str(i)]
            print(f'nic{i}="{n["type"]}"')
            if n["type"] == "none": continue
            print(f'nictype{i}="{n["nictype"]}"\nnicspeed{i}="0"\nmacaddress{i}="{n["mac"]}"\ncableconnected{i}="{n["cable"]}"')
            print(f'nicpromisc{i}="{n.get("promisc","deny")}"')
            print(f'nictrace{i}="{n.get("trace","off")}"' + (f'\nnictracefile{i}="{n["tracefile"]}"' if n.get("tracefile") else ""))
            key = {"intnet": "intnet", "bridged": "bridgeadapter", "hostonly": "hostonlyadapter", "natnetwork": "nat-network"}.get(n["type"])
            if key: print(f'{key}{i}="{n["net"]}"')
            if n["type"] == "nat":
                print(f'natnet{i}="nat"')
                for k, r in enumerate(n.get("fwd", [])): print(f'Forwarding({k})="{r}"')
        return
    if a[0] == "snapshot":
        v = find(s, a[1]); snaps = v.setdefault("snaps", []); op = a[2]
        if op == "take":
            if any(x["name"] == a[3] for x in snaps) and False: pass
            d = a[a.index("--description")+1] if "--description" in a else ""
            u = "5a%06d-0000-0000-0000-%012d" % (random.randint(0, 999999), len(snaps)+1)
            snaps.append({"uuid": u, "name": a[3], "desc": d, "parent": v.get("cur")}); v["cur"] = u
            print("0%...10%...100%"); save(s); return
        x = next((x for x in snaps if x["uuid"] == a[3].lower() or x["name"] == a[3]), None)
        if not x: print("VBoxManage: error: Could not find a snapshot", file=sys.stderr); sys.exit(1)
        if op == "restore":
            if v["state"] in ("running", "paused"):
                print("VBoxManage: error: The machine is locked for a session", file=sys.stderr); sys.exit(1)
            v["cur"] = x["uuid"]; v["state"] = "poweroff"; save(s); return
        if op == "delete":
            for y in snaps:
                if y["parent"] == x["uuid"]: y["parent"] = x["parent"]
            snaps.remove(x)
            if v.get("cur") == x["uuid"]: v["cur"] = x["parent"]
            save(s); return
    if a[:2] == ["guestproperty", "enumerate"]:
        v = find(s, a[2])
        for idx, (mac, (ip, mask)) in enumerate(v.get("guest", {}).items()):
            print(f"/VirtualBox/GuestInfo/Net/{idx}/MAC = '{mac}' @ 2026-12-06T06:00:00Z")
            print(f"/VirtualBox/GuestInfo/Net/{idx}/V4/IP = '{ip}' @ 2026-12-06T06:00:00Z")
            print(f"/VirtualBox/GuestInfo/Net/{idx}/V4/Netmask = '{mask}' @ 2026-12-06T06:00:00Z")
            print(f"/VirtualBox/GuestInfo/Net/{idx}/Status = 'Up' @ 2026-12-06T06:00:00Z")
        return
    if a[0] == "modifyvm":
        v = find(s, a[1])
        if v["state"] not in ("poweroff", "aborted"):
            print("VBoxManage: error: The machine is locked for a session", file=sys.stderr); sys.exit(1)
        i = 2
        while i < len(a):
            if a[i] == "--groups":
                v["groups"] = a[i+1] or "/"; i += 2; continue
            mm = re.match(r"--natpf(\d)$", a[i])
            if mm:
                n = v["nics"][mm.group(1)]
                if a[i+1] == "delete":
                    n["fwd"] = [r for r in n.get("fwd", []) if r.split(",")[0] != a[i+2]]; i += 3
                else:
                    n.setdefault("fwd", []).append(a[i+1]); i += 2
                continue
            if a[i] in ("--name", "--description"):
                v[a[i][2:]] = a[i+1]; i += 2; continue
            if a[i] == "--ioapic":
                i += 2; continue
            if a[i] in ("--cpus", "--memory"):
                v[a[i][2:]] = int(a[i+1]); i += 2; continue
            m = re.match(r"--([a-z-]+?)(\d+)$", a[i]); val = a[i+1]; i += 2
            k, n = m.group(1), v["nics"][m.group(2)]
            if k == "nic": n["type"] = val
            elif k in ("intnet", "bridgeadapter", "hostonlyadapter", "nat-network"): n["net"] = val
            elif k == "nictype": n["nictype"] = val
            elif k == "cableconnected": n["cable"] = val
            elif k == "nictrace": n["trace"] = val
            elif k == "nicpromisc": n["promisc"] = val
            elif k == "nictracefile": n["tracefile"] = val
            elif k == "macaddress": n["mac"] = val if val != "auto" else "080027" + "".join(random.choice("0123456789ABCDEF") for _ in range(6))
            else: print("bad opt " + k, file=sys.stderr); sys.exit(1)
        save(s); return
    if a[0] == "startvm":
        v = find(s, a[1])
        if v["state"] not in ("poweroff", "aborted", "saved"):
            print("VBoxManage: error: The machine is already locked", file=sys.stderr); sys.exit(1)
        for n in v["nics"].values():
            if n.get("trace") == "on": pcap_start(n)
        v["state"] = "running"; save(s); print(f'Waiting for VM "{v["name"]}" to power on...\nVM "{v["name"]}" has been successfully started.'); return
    if a[0] == "discardstate":
        v = find(s, a[1]); v["state"] = "poweroff"; save(s); return
    if a[0] == "controlvm" and a[2] in ("acpipowerbutton", "poweroff", "pause", "resume", "savestate", "reset"):
        v = find(s, a[1])
        if v["state"] not in ("running", "paused"):
            print("VBoxManage: error: Machine is not currently running", file=sys.stderr); sys.exit(1)
        v["state"] = {"acpipowerbutton": "poweroff", "poweroff": "poweroff", "pause": "paused", "resume": "running", "savestate": "saved", "reset": "running"}[a[2]]
        save(s); return
    if a[0] == "controlvm" and re.match(r"natpf\d$", a[2]):
        v = find(s, a[1]); n = v["nics"][a[2][5:]]
        if a[3] == "delete": n["fwd"] = [r for r in n.get("fwd", []) if r.split(",")[0] != a[4]]
        else: n.setdefault("fwd", []).append(a[3])
        save(s); return
    if a[:2] == ["natnetwork", "modify"]:
        d = a[2:]; name = d[d.index("--netname")+1]
        nn = next(x for x in s["natnets"] if x["name"] == name)
        if "NatNetwork" == name and "rules" not in nn: nn["rules"] = ["ssh-kali:tcp:[]:2223:[10.0.2.4]:22"]
        if "--port-forward-4" in d:
            k = d.index("--port-forward-4")
            if d[k+1] == "delete": nn["rules"] = [r for r in nn.get("rules", []) if r.split(":")[0] != d[k+2]]
            else: nn.setdefault("rules", []).append(d[k+1])
        if "--dhcp" in d: nn["dhcp"] = d[d.index("--dhcp")+1] == "on"
        if "--network" in d: nn["cidr"] = d[d.index("--network")+1]
        if "--enable" in d: nn["enabled"] = True
        if "--disable" in d: nn["enabled"] = False
        save(s); return
    if a[:2] == ["natnetwork", "remove"]:
        name = a[a.index("--netname")+1]
        s["natnets"] = [x for x in s["natnets"] if x["name"] != name]; save(s); return
    if a[0] == "controlvm" and re.match(r"nicpromisc\d+$", a[2]):
        v = find(s, a[1]); v["nics"][a[2][10:]]["promisc"] = a[3]; save(s); return
    if a[0] == "controlvm" and re.match(r"nictrace(file)?\d+$", a[2]):
        v = find(s, a[1]); m = re.match(r"nictrace(file)?(\d+)$", a[2]); n = v["nics"][m.group(2)]
        if m.group(1): n["tracefile"] = a[3]
        else:
            n["trace"] = a[3]
            if a[3] == "on": pcap_start(n)
        save(s); return
    if a[0] == "controlvm":
        v = find(s, a[1])
        m = re.match(r"(nic|setlinkstate)(\d+)$", a[2]); n = v["nics"][m.group(2)]
        if m.group(1) == "nic":
            n["type"] = a[3]; n["net"] = a[4] if len(a) > 4 else n["net"]
        else:
            n["cable"] = a[3]
        save(s); return
    if a[:2] == ["natnetwork", "add"]:
        d = {}; i = 2
        while i < len(a):  # --enable/--disable no llevan valor
            if a[i] in ("--enable", "--disable"): d[a[i]] = True; i += 1
            else: d[a[i]] = a[i+1] if i+1 < len(a) else ""; i += 2
        s["natnets"].append({"name": d["--netname"], "cidr": d["--network"], "dhcp": d.get("--dhcp") == "on", "enabled": "--disable" not in a, "rules": []})
        save(s); return
    print("VBoxManage: unknown " + " ".join(a), file=sys.stderr); sys.exit(1)

def pcap_start(n):
    # VirtualBox crea el .pcap con su cabecera global al activar la captura
    if n.get("tracefile"):
        import struct
        with open(n["tracefile"], "wb") as fh: fh.write(struct.pack("<IHHiIII", 0xa1b2c3d4, 2, 4, 0, 0, 65535, 1))

main(sys.argv[1:])

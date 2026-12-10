#!/bin/bash
# Ejecuta todas las pruebas de interfaz; imprime la última línea de cada una
cd /home/claude/mapavbox && go vet ./... && GOOS=windows go vet ./... && go test ./... | tail -1 && go build -o /tmp/mapavbox . || exit 1
fix(){ for d in 11111111 22222222 33333333 55555555; do mkdir -p /tmp/vms/$d; chown nobody /tmp/vms/$d; [ -f /tmp/vms/$d/disk.vdi ] || { touch /tmp/vms/$d/disk.vdi; [ $d = 55555555 ] || chown nobody /tmp/vms/$d/disk.vdi; }; done; }
start(){ fix; pkill -x mapavbox; for i in $(seq 30); do pgrep -x mapavbox >/dev/null || break; sleep .1; done; rm -f /tmp/fk/state.json /tmp/fk/mapas.json; rm -rf /tmp/fk/copias /tmp/vms/7*; (runuser -u nobody -- env VBOX_USER_HOME=/tmp/fk/vbhome PATH=/tmp/fakessh:/usr/bin:/bin FAKEVBOX_STATE=/tmp/fk/state.json MAPAVBOX_MAPAS=/tmp/fk/mapas.json MAPAVBOX_OVA_DIRS=/tmp/ovas /tmp/mapavbox -no-browser > /tmp/srv.log 2>&1 &); sleep 1.2; }
F='agent-proxy\|accounts.google\|Allowed\|README\|If you need'
chown -R nobody /tmp/vms/44444444; start; timeout 200 python3 /home/claude/test/dlg.py > /tmp/out-dlg.txt 2>&1; echo "== dlg: $(grep -v "$F" /tmp/out-dlg.txt | tail -1)"; chown -R root /tmp/vms/44444444
for t in e2e extra_checks r1 r2 r3 r4 r5 $EXTRA; do start; timeout 200 python3 /home/claude/test/$t.py > /tmp/out-$t.txt 2>&1; echo "== $t: $(grep -v "$F" /tmp/out-$t.txt | tail -1)"; done
diff <(grep -v '^\s*$' /tmp/e2e-base.txt) <(grep -v "^\s*$\|$F" /tmp/out-e2e.txt) | head -5

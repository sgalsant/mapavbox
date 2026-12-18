# MapaVBox — contexto para Claude Code

Herramienta de Santiago Galván Sánchez (profesor de redes, IES Ana Luisa Benítez) para que el alumnado de SMR/ASIR vea y configure visualmente la red de sus máquinas de VirtualBox. Licencia CC BY-NC 4.0. Versión actual: **4.9.6** (`var version` en `main.go`).

## Qué es
- Un único `.exe` de Windows escrito en **Go sin dependencias externas** (solo biblioteca estándar).
- Arranca un servidor en `127.0.0.1:47815` y abre el navegador; la interfaz web va embebida (`//go:embed web`).
- Todo lo hace llamando a **VBoxManage** (nunca a la API COM).
- Se usa habitualmente con **cuentas de alumno sin administrador**: toda función nueva debe comprobar permisos (ver `perms.go`) y explicar en castellano lo que el usuario no puede hacer.

## Compilar y probar
```bash
go vet ./... && GOOS=windows go vet ./...
go test ./...                                   # intérpretes de VBoxManage, texto, rutas, SSH…
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o MapaVBox.exe .
```
Prueba de regresión en navegador (Linux, Playwright + VBoxManage simulado): `pruebas/e2e.py` y `pruebas/extra_checks.py` con `pruebas/fakevbox.py`. Compara su salida antes y después de cada cambio grande.

## Estructura
- `main.go` arranque · `server.go` rutas (`routes()`), token, `readJSON`, `vmID`, `guard`
- `vbox.go` ejecutar VBoxManage + `friendly()` (errores en castellano) · `parse.go`, `text.go` (CP850/1252→UTF-8)
- `vm.go` modelo `VM`/`NIC`, `vmInfo`, `handleVMs`, `handleDetails` · `host.go` redes del PC (con caché 20 s)
- `nic.go` tarjetas de red · `vmedit.go` nombre/descripción/CPU/RAM · `power.go` encendido y ventana al frente
- `plan.go` `runPlan`/`runPlanBackup` (copia del .vbox antes de cada cambio; si no hay copia, no hay cambio)
- `backup.go` copias y restauración (unregister → copiar → register, con vuelta atrás)
- `forwards.go` reenvío de puertos: lectura y `/api/fwd` (añadir/quitar regla en NAT con `--natpfN`/`controlvm natpfN`, y en Red NAT con `natnetwork modify --port-forward-4`) · `ssh.go` (+`_windows`) SSH con DPAPI, Windows Terminal, SSH_ASKPASS
- `maps.go` mapas (`appDir()` = %AppData%\MapaVBox) · `config.go` ruta de VBoxManage · `search.go` búsqueda en disco
- `events.go` avisos en vivo (SSE; vigila mtime de VirtualBox.xml y .vbox) · `hoststats.go` CPU/RAM
- `*_windows.go` / `*_other.go`: código específico de cada sistema
- `web/index.html` (marcado + iconos SVG) · `web/app.css` · `web/js/01-core.js … 18-arranque.js` (scripts clásicos, en orden; comparten variables globales)
- `01-core.js`: utilidades comunes (`api`/`apiSafe`, `openModal`, `askConfirm`, `askText`, `logCommands`, `debounce`). No usar `prompt()`/`confirm()` del navegador.
- `05-paneles.js`: pila de **Deshacer** (`pushUndo(label, paso)`, `withUndoGroup`, `offerUndo`, `undoLast`; botón de cabecera y Ctrl+Z). Todo cambio nuevo debe apilar su paso inverso. `applyNic` ya lo hace (guarda tipo, red, modelo, cable y MAC).
- `09-cabecera.js`: imagen PNG (`mapSVG`/`exportPNG`) e **Informe** imprimible (`reportHTML`/`openReport`). Atajos: F encuadra, +/− zoom, Ctrl+Z deshace, Supr quita la conexión seleccionada (`selEdge` + `deleteEdge` en `08-lienzo.js`, diálogo `askChoice` de `01-core.js`).
- Tarjetas «No conectadas» (tipo `null`): `unattachedNics`/`stubsSVG` en `03-mapa.js` (pastillas `data-stub` dentro de la caja, que crece), `stubEdge` y arrastre `rewire` con `stub:true` en `08-lienzo.js`; `openNicDialog({fixed})` configura ese adaptador en vez de añadir uno.
- `snapshots.go` + `19-instantaneas.js`: instantáneas (`/api/snapshot`, acciones take/restore/delete; el árbol sale de `showvminfo` con `parseSnapshots`). `vbox()` da 20 min a `snapshot`/`clonevm`.
- `dhcp.go` + `20-dhcp.js`: DHCP de redes internas y solo-anfitrión (`/api/dhcp` set/remove, `validDHCP`, `checkHostOnlyDHCP` contra la IP del PC; la lista llega en `host.dhcp` desde `list dhcpservers`, formatos 6.0 y 6.1+; `oldDHCPSyntax` usa --netname/--ip antes de la 6.1). Solo-anfitrión: `HostIf.Network` (VBoxNetworkName) = nombre de su DHCP; frontend `dhcpKey`/`dhcpOfNode`.
- `clone.go` + `21-clonar.js`: clonar (`/api/clone`, modos full/linked; el enlazado toma «Base para clones» si no hay instantánea actual). `host.vmFolder` = carpeta por defecto de VirtualBox.
- `22-practica.js`: enunciados (`tipo:"MapaVBox-enunciado"`, guardados en `map.task` dentro de mapas.json); `map.taskAlias` = {nombre del enunciado: uuid del alumno} (alias, ver `taskVM`); `taskChecks` da la lista ✔/✘/? que usan la pestaña «Práctica» y el informe.
- `ova.go` + `23-importar.js`: importar OVA (`GET /api/ova` lista los .ova de las carpetas habituales o de `MAPAVBOX_OVA_DIRS`; `POST` con `info` usa `import --dry-run` para el nombre, `import` importa).
- `vmdelete.go` + `24-eliminar.js`: `/api/vmreg` (unregister, delete = `unregistervm --delete`, register para deshacer).
- `pick.go` (+`_windows`: GetOpenFileNameW / SHBrowseForFolderW en un hilo COM propio) + `25-examinar.js`: `pickPath()` y botones `browseBtn(id, kind, what, título)`; fuera de Windows usa el explorador propio (`/api/browse`).
- `portfwd.go`: `/api/forward` suggest/check/startcheck (puerto del PC libre de verdad: reglas de todas las máquinas y Redes NAT, programas y reservas de Windows); `planFwd` lo usa para rechazar puertos ocupados.
- Mapa automático: `autoSelection()`/`linger` en `01-core.js` mantienen 30 s (`LINGER_MS`) las recién apagadas; un temporizador en `18-arranque.js` actualiza la cuenta atrás (`data-linger`) y las retira.
- Arrastre: `overNewNet` (puntero sobre zona vacía → icono «Nueva red» bajo el cursor, `newNetSVG(at, ok)`) en `08-lienzo.js`; `openNicDialog({typeFirst})` muestra primero los tipos (`.ntile`) y con `fixed` de una tarjeta conectada la cambia.
- `mcp.go` + `mcp_stdio.go` + `26-mcp.js`: MCP en `POST /mcp` (clave propia `mcpToken`, modo `mcp` en config.json: ""/read/write) y puente `-mcp` por stdio. Las herramientas llaman a los mismos manejadores de /api/ con `callHandler`; los cambios se anuncian por SSE (`type:"mcp"`).
- `capture.go` + `27-captura.js`: captura con `nictrace`/`nictracefile` (modifyvm o controlvm) y, si se pide, `nicpromisc` (vuelve al modo anterior al parar: `capture.Restore`), vigilante de tamaño cada 250 ms y de apagado, `cleanupCaptures` al arrancar; «Wireshark en vivo» = `wireshark -k -i -` alimentado con `tailTo` del .pcap. Carpeta: `captureDir()` (o `MAPAVBOX_CAPTURAS`); Wireshark: `findWireshark()` (o `MAPAVBOX_WIRESHARK`).
- `10-encendido.js`: `powerActions(vm)` es la única lista de acciones de encendido; la usan el panel y el menú contextual (`openVMMenu`, clic derecho en el mapa).
- `13-ssh.js`: sección de reenvíos con editor (plantillas SSH/HTTP/HTTPS/RDP/FTP/DNS, puerto libre del PC, nombre de regla único, vista previa del comando).
- `06-nicform.js`: formulario único de tarjeta de red (`mountNicForm`, `nicFormValue`, `previewChanges`) y diálogo «Nueva conexión» (`openNicDialog`). Cualquier sitio que configure una tarjeta debe usarlo.

## Convenciones
- Interfaz y mensajes **en castellano**, pensados para alumnos. Mostrar siempre el comando VBoxManage equivalente (dryRun → vista previa).
- Antes de modificar una máquina: comprobar estado (apagada/encendida), permisos y hacer copia (`runPlanBackup`).
- Nada de dependencias nuevas: Go stdlib y JS sin frameworks ni CDN (el aula puede no tener Internet).
- Iconos: `I("nombre")` en JS, símbolos en el sprite de `index.html`. No usar emojis.
- Al terminar cada cambio: `go vet` (Linux y Windows), `go test`, actualizar «Novedades» en `LEEME.txt` y subir `version`.

## Pendiente / ideas
vista previa de la red nueva en el diálogo, exportar OVA, modo examen, panel del profesor.

Pruebas de interfaz (Playwright + VBoxManage simulado) en `pruebas/` (`e2e.py`, `dlg.py`, `ronda1.py`, `ronda2.py`, `ronda3.py`, `suprimir.py`; `capturas.py` saca capturas de cada pantalla).

Sin probar aún en Windows real: ventanas «Examinar…» de Windows, reglas de reenvío con VirtualBox real, traer ventana al frente, DPAPI, Windows Terminal, búsqueda en el registro y unidades.

- Paneles laterales: `setPanel`/`togglePanel`/`panelBadge` en `05-paneles.js` (clases `hideL`/`hideR` en `body`, variables CSS `--lw`/`--rw`, se guarda en `mv.panelL`/`mv.panelR`; teclas [ y ] en `09-cabecera.js`).
- Tarjetas libres: con la máquina seleccionada, `stubsSVG(n, exp)` las pinta con clase `stubhot`; el clic sin arrastrar en `08-lienzo.js` abre `openNicDialog({fixed:[slot], typeFirst:true})`.
- Huellas SSH: `knownhosts.go` (`khName`, `khFilter` entiende entradas cifradas |1|, `knownHostState`, `forgetHostKey`); `/api/ssh` GET con `host`/`port` devuelve `known`, POST `forgetHostKey:true`; el script de PowerShell ofrece borrar y reintentar si ssh sale con 255. Frontend: `forgetHostKey()` en `13-ssh.js`.
- «Abrir como» de los reenvíos: `fwdOpen` en `01-core.js` (localStorage `mv.fwdOpen`, clave `proto:puertoPC` → {as: http|https|ssh|none, path}); `isSSHf`/`isWebf`/`webURL` lo consultan antes de la detección automática (`autoAs`). Diálogo `openFwdAs` en `13-ssh.js`.
- Varias webs: `openWebFromMap` en `10-encendido.js` (menú `#ctxmenu` para elegir); `openVMMenu` lista todas las webs. «Guardar como mapa» (`#mapSave`, solo en `isAuto()`) en `09-cabecera.js` copia `selected` y `pos` a un mapa nuevo.
- Otros puertos: botón `data-portbtn` («⇄») en `03-mapa.js` para los reenvíos que no son SSH ni web; `openPortsMenu` en `10-encendido.js` (abrir https/http guarda la preferencia con `setFwdPref`, copiar, «Más…» → `openFwdAs`).
- Archivos (SCP): `files.go` (`/api/files`: ls/mkdir/rm/rename/copy/login/logout/cancel/dismiss; `resolveRemote` toma usuario y contraseña de `credenciales.json` o de `fsPass` en memoria; `runSSH`/`runSCP` con SSH_ASKPASS de un solo uso; VM→VM pasa por una carpeta temporal del PC; trabajos `fsJob` anunciados por SSE `type:"files"`) + `web/js/28-archivos.js` (`openFiles(izq, der)`, paneles `FM.panes`, cola `renderJobs`). Pruebas con `pruebas/ssh_simulado/` (ssh y scp falsos).
- Editar reglas: `/api/fwd` acción `edit` (`planFwdEdit`: quitar la vieja + añadir la nueva; `samePort`/`skipName`). Frontend: `editFwd` en `13-ssh.js`.
- Conflictos de puertos: `portowner_windows.go` (`tcpListeners` con GetExtendedTcpTable, `processName`, `reservedTCPRanges` con netsh) y `portfwd.go` (`holderOf`, `busyWhy`, `forwardConflicts`; `/api/forward` acción `conflicts`). Fuera de Windows se simula con `MAPAVBOX_PORTOWNER` y `MAPAVBOX_PORTRESERVED`. Frontend: `.fwc` bajo cada regla (`refreshFwdConflicts`).
- Releases: `.github/workflows/release.yml` publica la release al subir una etiqueta `vN.N` (la etiqueta debe coincidir con `const version`). Compila `MapaVBox.exe` y usa como notas `release-notes/vN.N.md` si existe o, si no, la sección «Novedades N.N» de `LEEME.txt`. Para publicar: `git tag v4.9 && git push origin v4.9`, o en GitHub: Actions → «Release» → «Run workflow» (publica la versión de main.go si aún no existe; si ya existe, termina en verde sin hacer nada).
- Actualizaciones: `update.go` (`/api/update` GET = comparar con la release «latest» de GitHub, o `MAPAVBOX_UPDATE_URL`; POST install/skip/check; `installUpdate` descarga, comprueba tamaño, «MZ» y `MapaVBox.exe.sha256`, renombra el actual a `.old` y `restartInto` arranca el nuevo con `-updated-from PID -port N`; si no contesta en 25 s vuelve atrás y `relisten`). El nuevo espera al puerto (`listenAfterUpdate`) y borra el `.old`. Frontend: `29-actualizar.js` (aviso al arrancar, progreso por SSE `type:"update"`, recarga al cambiar `MV.version`; sección en Ajustes). `version` es `var` para probar con `-ldflags "-X main.version=4.9"` (ver `pruebas/actualizar.py`).
- Ancho de paneles: separadores `#splitL`/`#splitR` (en `main`, posición absoluta según `--lw`/`--rw`) y `setPanelWidth` en `05-paneles.js` (se guarda en `mv.panelLW`/`mv.panelRW`; doble clic = ancho normal; flechas con el teclado).
- Editar un enlace: doble clic en `[data-edge]`/`[data-elabel]` (detección propia con `lastClick` «edge:id» en `08-lienzo.js`) → `openNicEditDialog(uuid, slot)` en `06-nicform.js` (usa `mountNicForm`, `previewChanges` y `applyNic`).
- Grupos de VirtualBox: `vmGroups`/`parseLongGroups` en `vm.go` (de `list --long vms`, en caché; `invalidateGroups` al detectar cambios en `events.go`); `VMListItem.Groups` y `VM.Groups` (de `groups` en showvminfo). Frontend: `groupedList` y `joinGroup` en `05-paneles.js` (plegado en `mv.groupsClosed`), `groupFrames` en `03-mapa.js` (marcos detrás, nombres delante; `mv.showGroups`, casilla en la leyenda).
- Redes NAT: `/api/natnetwork` en `nic.go` con acciones add (por defecto), modify (CIDR/DHCP/habilitada; `natNetUsers` impide cambiar la red o deshabilitarla con máquinas encendidas), remove (solo si nadie la usa), restore (deshacer un remove, con reglas), rule-add/rule-delete. `NatNet.Gateway` (Gateway o IP). `parseNatNetRules` ignora «Port-forwarding (ipv6)». Frontend: `30-rednat.js` (`natNetSection` en el panel de la red; `nnDraft`, `nnRule`).

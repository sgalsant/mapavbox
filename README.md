# MapaVBox — mapa de red visual de VirtualBox

MapaVBox dibuja la red de tus máquinas virtuales de VirtualBox y te deja configurarla con el ratón. Está pensada para el alumnado de los ciclos de **SMR y ASIR**: cada cambio muestra el comando `VBoxManage` equivalente, así se aprende lo que hay detrás de cada clic.

Es un único `.exe` para Windows, sin instalación ni dependencias, que funciona **con cuentas de alumno sin permisos de administrador** y sin conexión a Internet.

## Uso rápido

1. Instala [VirtualBox](https://www.virtualbox.org/) (MapaVBox usa su `VBoxManage`).
2. Descarga **[MapaVBox.exe](https://github.com/sgalsant/mapavbox/releases/latest/download/MapaVBox.exe)** (última versión; todas en [Releases](https://github.com/sgalsant/mapavbox/releases)) y ejecútalo. Se abre el navegador con el mapa.
3. Marca a la izquierda las máquinas que quieres ver. Pulsa una para ver y editar sus tarjetas de red.
4. Deja abierta la ventana negra mientras lo uses; ciérrala para salir.

> La primera vez, Windows puede mostrar el aviso de SmartScreen (el programa no está firmado): «Más información» → «Ejecutar de todas formas».

## Qué permite hacer

| Área | Qué hace |
|------|----------|
| **Mapa de red** | Cada máquina, cada tarjeta (Adaptador 1, 2…) y la red a la que va: NAT, Red NAT, red interna, adaptador puente o solo-anfitrión. Muestra las IP si la máquina tiene Guest Additions. Se actualiza solo al encender, apagar o cambiar algo. |
| **Configurar la red** | Añadir, cambiar y quitar tarjetas (Supr sobre un enlace); arrastrar el «+» de una máquina hasta una red para conectarla; tarjetas sin conectar visibles y arrastrables; crear Redes NAT; servidor DHCP de VirtualBox en redes internas. Deshacer con Ctrl+Z. |
| **Revisión** | Detecta errores típicos: MAC repetidas al clonar, redes internas con nombres casi iguales («LAN»/«lan»), cables desconectados, IP repetidas o en subredes distintas, 169.254.x.x (sin DHCP)… |
| **Reenvío de puertos** | Crear y quitar reglas (SSH, HTTP, HTTPS, RDP, FTP, DNS u otras), en NAT y en Redes NAT. Sugiere un puerto libre del PC y comprueba que no lo use otra máquina, otro programa ni una reserva de Windows (Hyper-V, WSL, Docker). |
| **Capturar tráfico** | Graba en `.pcap` (con tamaño máximo) los paquetes de una tarjeta y los muestra en vivo en Wireshark. |
| **SSH y web** | Botones «>_ SSH» y «↗ WEB» en la caja de cada máquina: abren la sesión SSH en Windows Terminal o la web reenviada en el navegador. |
| **Máquinas** | Encender, apagar, pausar, guardar estado (también con clic derecho); cambiar nombre, descripción, procesadores y memoria; instantáneas; clonar (enlazado o completo, con MAC nuevas); importar `.ova`; quitar o borrar. |
| **Prácticas** | El profesor guarda un enunciado desde su mapa; el alumno lo carga y ve qué está bien y qué no (✔/✘ con pistas). Informe imprimible de la práctica. |
| **Copias de seguridad** | Antes de cada cambio guarda una copia del archivo `.vbox`. Si no puede hacer la copia, no cambia nada. Se restaura con un clic. |

## Usarla desde un asistente de IA (MCP)

En **Ajustes → «Asistentes de IA (MCP)»** elige «Solo consultar» o «Consultar y cambiar». Después, en **Claude Desktop** añade a `claude_desktop_config.json` (menú Configuración → Desarrollador → Editar configuración):

```json
{ "mcpServers": { "mapavbox": { "command": "C:\\ruta\\MapaVBox.exe", "args": ["-mcp"] } } }
```

o en **Claude Code**: `claude mcp add mapavbox -- "C:\ruta\MapaVBox.exe" -mcp`. Ajustes muestra los textos con la ruta real, listos para copiar.

## Pensada para el aula

- **Sin administrador.** Comprueba los permisos del usuario sobre cada máquina y explica en castellano lo que no puede hacer y por qué.
- **Solo en este PC.** El servidor escucha en `127.0.0.1:47815` y los reenvíos que crea, también en `127.0.0.1`: nadie más del aula puede entrar.
- **Sin Internet.** La interfaz va dentro del `.exe`: no usa CDN ni servicios externos.
- **Contraseñas SSH cifradas** con DPAPI de Windows: solo las puede leer el mismo usuario de Windows.

## Compilar desde el código

Requiere [Go](https://go.dev/) 1.22 o superior. No hay dependencias externas: solo la biblioteca estándar.

```bash
go build -trimpath -ldflags "-s -w" -o MapaVBox.exe .
```

Desde Linux o macOS, añade `GOOS=windows GOARCH=amd64` delante.

Pruebas:

```bash
go vet ./...
go test ./...
```

Opciones al ejecutar: `-port 8080` (por defecto 47815) y `-no-browser`.

## Más información

- [`LEEME.txt`](LEEME.txt): novedades de cada versión, notas de uso y estructura del código.
- [`LICENCIA.txt`](LICENCIA.txt): texto de la licencia.

## Autor y licencia

Santiago Galván Sánchez (© 2026), profesor de redes en el IES Ana Luisa Benítez.

Desarrollada con inteligencia artificial (Claude, de Anthropic), bajo la dirección y revisión del autor.

Licencia [Creative Commons Reconocimiento-NoComercial 4.0 Internacional (CC BY-NC 4.0)](https://creativecommons.org/licenses/by-nc/4.0/deed.es): puedes usarla, copiarla, distribuirla y adaptarla citando al autor, pero **no para uso comercial** sin su permiso. Se proporciona «tal cual», sin garantía de ningún tipo.

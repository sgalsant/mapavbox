// MapaVBox: mapa visual de la red de máquinas virtuales de VirtualBox.
// © 2026 Santiago Galván Sánchez. Licencia Creative Commons BY-NC 4.0:
// https://creativecommons.org/licenses/by-nc/4.0/deed.es
// Desarrollada con ayuda de inteligencia artificial (Claude, de Anthropic).
//
// Este archivo solo contiene el arranque; cada función está en su archivo:
//
//	server.go (rutas y HTTP) · vbox.go (VBoxManage) · vm.go (máquinas) · host.go (redes del PC)
//	nic.go · vmedit.go · power.go · plan.go · backup.go · perms.go · ssh.go · forwards.go
//	maps.go · config.go · search.go · events.go · hoststats.go · text.go · parse.go
package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// version es var para poder probar actualizaciones con -ldflags "-X main.version=…".
var version = "4.9.3"

func main() {
	if tok := os.Getenv("MAPAVBOX_ASKPASS"); tok != "" && len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		askpassMain(tok) // ssh nos llama como SSH_ASKPASS
		return
	}
	port := flag.Int("port", 47815, "puerto local (0 = automático)")
	noBrowser := flag.Bool("no-browser", false, "no abrir el navegador")
	mcpStdio := flag.Bool("mcp", false, "modo MCP por la entrada/salida estándar (para asistentes de IA)")
	updatedFrom := flag.Int("updated-from", 0, "uso interno: PID del MapaVBox que se acaba de actualizar")
	flag.Parse()
	if *mcpStdio {
		mcpStdioMain()
		return
	}

	printBanner()
	startSampler()
	startWatcher()
	go cleanupCaptures()

	b := make([]byte, 16)
	_, _ = rand.Read(b)
	token = hex.EncodeToString(b)

	var ln net.Listener
	if *updatedFrom > 0 { // arrancado por una actualización: el viejo está soltando el puerto
		l, err := listenAfterUpdate(*port)
		if err != nil {
			fmt.Println("No se puede abrir el puerto tras actualizar:", err)
			pause()
			os.Exit(1)
		}
		ln = l
		fmt.Println("Actualizado a la versión", version)
		go cleanupOldExe()
	} else {
		l, ok := listen(*port, *noBrowser)
		if !ok {
			return
		}
		ln = l
	}
	if ta, ok := ln.Addr().(*net.TCPAddr); ok {
		listenOn = ta.Port
	}
	addr := ln.Addr().String()
	serverAddr = addr
	if c := loadConfig(); c.Addr != addr {
		c.Addr = addr
		_ = saveConfig(c)
	}
	url := "http://" + addr + "/"
	fmt.Println("Abierto en:", url)
	fmt.Println("Deja esta ventana abierta mientras uses MapaVBox. Ciérrala para salir.")
	if !*noBrowser {
		go func() {
			time.Sleep(300 * time.Millisecond)
			openBrowser(url)
		}()
	}
	srv := &http.Server{Handler: guard(addr, routes()), ReadHeaderTimeout: 10 * time.Second}
	httpSrv = srv
	if err := srv.Serve(ln); err != nil {
		if errors.Is(err, http.ErrServerClosed) {
			select {} // actualizando: restartInto decide si termina o vuelve a escuchar
		}
		fmt.Println("Error:", err)
		pause()
	}
}

// printBanner muestra en la consola la versión, la licencia y la configuración detectada.
func printBanner() {
	fmt.Printf("MapaVBox %s — mapa de red de VirtualBox\n", version)
	fmt.Println("© 2026 Santiago Galván Sánchez · Licencia CC BY-NC 4.0 (https://creativecommons.org/licenses/by-nc/4.0/deed.es) · Desarrollada con IA")
	resolveVBox()
	if getVBox() == "" {
		fmt.Println("AVISO: no se encuentra VBoxManage. Indica su ruta en MapaVBox → Ajustes.")
	} else {
		fmt.Println("VBoxManage:", getVBox(), "("+vboxSource+")")
	}
	fmt.Println("Mapas guardados en:", mapsFile())
	if u := currentUser(); u.Name != "" {
		tipo := "usuario estándar"
		if u.Elevated {
			tipo = "administrador"
		}
		fmt.Printf("Usuario: %s (%s)\n", u.Name, tipo)
	}
}

// listen abre el puerto local. Si ya hay un MapaVBox escuchando, lo muestra en el
// navegador y devuelve ok=false para que este proceso termine.
func listen(port int, noBrowser bool) (net.Listener, bool) {
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil && port != 0 && alreadyRunning(port) {
		fmt.Println("MapaVBox ya está abierto: lo muestro en el navegador.")
		if !noBrowser {
			openBrowser(fmt.Sprintf("http://127.0.0.1:%d/", port))
			time.Sleep(time.Second)
		}
		return nil, false
	}
	if err != nil && port != 0 {
		fmt.Printf("El puerto %d está ocupado. Uso otro.\n", port)
		ln, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		fmt.Println("No se puede abrir el puerto:", err)
		pause()
		os.Exit(1)
	}
	return ln, true
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func pause() {
	fmt.Println("Pulsa Intro para salir…")
	var s string
	_, _ = fmt.Scanln(&s)
}

// alreadyRunning comprueba si en ese puerto responde otro MapaVBox.
func alreadyRunning(port int) bool {
	c := http.Client{Timeout: 800 * time.Millisecond}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/ping", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b := make([]byte, 16)
	n, _ := resp.Body.Read(b)
	return string(b[:n]) == "MapaVBox"
}

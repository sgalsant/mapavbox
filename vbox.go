// Localizar y ejecutar VBoxManage, y traducir sus errores más habituales.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

var vboxPath string // ruta de VBoxManage en uso (ver config.go: getVBox/setVBox)

func findVBoxManage() string {
	if c := candidates(); len(c) > 0 {
		return c[0]
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func vbox(args ...string) (string, error) {
	limit := 90 * time.Second
	if len(args) > 0 && (args[0] == "snapshot" || args[0] == "clonevm" || args[0] == "import" && !contains(args, "--dry-run")) {
		limit = 20 * time.Minute // copian discos o memoria: pueden tardar
	}
	return vboxT(limit, args...)
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func vboxT(limit time.Duration, args ...string) (string, error) {
	vp := getVBox()
	if vp == "" {
		return "", errors.New("no se encuentra VBoxManage: indica su ruta en Ajustes")
	}
	// límite de tiempo: si VirtualBox se cuelga, la interfaz no se queda esperando para siempre
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, vp, args...)
	hideWindow(cmd)
	var out, errb bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	o := strings.ReplaceAll(toUTF8(out.Bytes()), "\r\n", "\n")
	if err != nil {
		msg := strings.TrimSpace(toUTF8(errb.Bytes()))
		if msg == "" {
			msg = strings.TrimSpace(o)
		}
		if ctx.Err() != nil {
			msg = fmt.Sprintf("VirtualBox no responde (más de %d s). Prueba a cerrar y abrir VirtualBox.", int(limit.Seconds()))
		}
		if msg == "" {
			msg = err.Error()
		}
		return o, errors.New(msg)
	}
	return o, nil
}

func cmdString(args []string) string {
	parts := []string{"VBoxManage"}
	for _, a := range args {
		a = strings.ReplaceAll(a, "\n", `\n`) // descripciones de varias líneas
		if a == "" || strings.ContainsAny(a, " \t\"'()&;") {
			a = `"` + strings.ReplaceAll(a, `"`, `\"`) + `"`
		}
		parts = append(parts, a)
	}
	return strings.Join(parts, " ")
}

// friendly traduce los errores más habituales de VBoxManage.
func friendly(err error) error {
	s := err.Error()
	switch {
	case isAccessError(s):
		return fmt.Errorf("permiso denegado: tu usuario «%s» no puede modificar los archivos necesarios (la máquina o sus discos están en una carpeta sin permiso de escritura, o la configuración la hizo otro usuario). Pide ayuda al profesor. Detalle: %s", currentUser().Name, s)
	case strings.Contains(s, "is already locked") || strings.Contains(s, "locked for a session"):
		return fmt.Errorf("la máquina está en uso (¿ventana de Configuración abierta en VirtualBox?). Ciérrala y vuelve a intentarlo. Detalle: %s", s)
	case strings.Contains(s, "not currently running"):
		return fmt.Errorf("la máquina no está encendida. Detalle: %s", s)
	case strings.Contains(s, "VERR_VMX") || strings.Contains(s, "VERR_SVM") || strings.Contains(s, "AMD-V") || strings.Contains(s, "VT-x"):
		return fmt.Errorf("no se puede usar la virtualización por hardware (VT-x/AMD-V): actívala en la BIOS o desactiva Hyper-V. Detalle: %s", s)
	case strings.Contains(s, "host networking interface") || strings.Contains(s, "VERR_INTNET_FLT_IF_NOT_FOUND"):
		return fmt.Errorf("no arranca porque una tarjeta en modo puente apunta a un adaptador que no existe en este PC: cámbiala en el mapa. Detalle: %s", s)
	case strings.Contains(s, "VERR_FILE_NOT_FOUND") || strings.Contains(s, "inaccessible"):
		return fmt.Errorf("falta algún archivo de la máquina (disco o ISO movido o borrado). Revísalo en VirtualBox. Detalle: %s", s)
	case strings.Contains(s, "NS_ERROR_FAILURE") && strings.Contains(s, "memory"):
		return fmt.Errorf("no hay memoria suficiente en el PC para arrancarla. Detalle: %s", s)
	}
	return err
}

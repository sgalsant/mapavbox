package main

// Archivos: un gestor de dos paneles al estilo WinSCP entre «Este PC» y las máquinas
// virtuales que tienen SSH reenviado. No hay biblioteca SSH en Go estándar, así que se usan
// ssh.exe y scp.exe de Windows (OpenSSH), con la contraseña que MapaVBox ya guarda cifrada
// (DPAPI) y que se entrega por SSH_ASKPASS, como en «Abrir SSH».
//
// - Listar, crear carpeta, renombrar y borrar en una máquina: «ssh … 'orden'» (shell POSIX).
// - Copiar entre el PC y una máquina: scp -r.
// - Copiar entre dos máquinas: se baja a una carpeta temporal del PC y se sube a la otra
//   (funciona aunque las máquinas no se vean entre sí). Dentro de la misma máquina: cp -r.
// - Las copias van en segundo plano («trabajos») y se avisa por SSE (type:"files").

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type fsSide struct {
	Kind string `json:"kind"` // pc | vm
	UUID string `json:"uuid,omitempty"`
	Fwd  int    `json:"fwd"` // índice de la regla de reenvío (TCP) por la que se entra
}

type fsReq struct {
	Action   string   `json:"action"` // ls | mkdir | rm | rename | copy | login | logout | cancel | jobs | dismiss
	Side     fsSide   `json:"side"`
	Path     string   `json:"path"`
	Paths    []string `json:"paths"`
	New      string   `json:"new"`
	From     fsSide   `json:"from"`
	To       fsSide   `json:"to"`
	ToDir    string   `json:"toDir"`
	Total    int64    `json:"total"`
	User     string   `json:"user"`
	Pass     string   `json:"pass"`
	Remember bool     `json:"remember"`
	Job      string   `json:"job"`
	DryRun   bool     `json:"dryRun"`
}

type fsEntry struct {
	Name   string `json:"name"`
	Dir    bool   `json:"dir"`
	Link   bool   `json:"link,omitempty"`
	Size   int64  `json:"size"`
	MTime  int64  `json:"mtime"` // segundos
	Mode   string `json:"mode,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// fsNeed: error con una pista para la interfaz (login = pedir usuario/contraseña,
// hostkey = la huella del servidor ha cambiado, off = máquina apagada).
type fsNeed struct {
	need string
	msg  string
}

func (e fsNeed) Error() string { return e.msg }

func fsErr(w http.ResponseWriter, err error, cmd string) {
	m := map[string]any{"ok": false, "error": err.Error()}
	var n fsNeed
	if errors.As(err, &n) {
		m["need"] = n.need
	}
	if cmd != "" {
		m["cmd"] = cmd
	}
	writeJSON(w, 400, m)
}

// ---------- Contraseñas de esta sesión (si no se quiso recordarlas) ----------

var (
	fsPassMu sync.Mutex
	fsPass   = map[string]sshCred{} // uuid → usuario y contraseña en claro, solo en memoria
)

// ---------- Máquina remota ----------

type remote struct {
	id, name   string
	host       string
	port       int
	user, pass string
}

func (r remote) target() string { return r.user + "@" + r.host }

func resolveRemote(s fsSide) (remote, error) {
	id, ok := vmID(s.UUID)
	if !ok {
		return remote{}, errBadRequest
	}
	vm, err := vmInfo(id)
	if err != nil {
		return remote{}, err
	}
	addNatNetForwards(&vm, hostInfoCached()) // como en la lista: también las reglas de su Red NAT
	if !isLive(vm.State) {
		return remote{}, fsNeed{"off", fmt.Sprintf("«%s» está apagada: arráncala para ver sus archivos", vm.Name)}
	}
	if s.Fwd < 0 || s.Fwd >= len(vm.Forwards) || vm.Forwards[s.Fwd].Proto != "tcp" {
		return remote{}, fmt.Errorf("«%s» no tiene esa regla de reenvío TCP para entrar por SSH", vm.Name)
	}
	f := vm.Forwards[s.Fwd]
	host := f.HostIP
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	}
	r := remote{id: id, name: vm.Name, host: host, port: f.HostPort}
	fsPassMu.Lock()
	mem, inMem := fsPass[id]
	fsPassMu.Unlock()
	credMu.Lock()
	c := loadCreds()[id]
	credMu.Unlock()
	switch {
	case inMem:
		r.user, r.pass = mem.User, mem.Pass
	case c.User != "":
		r.user = c.User
		if c.Pass != "" {
			if p, err := openString(c.Pass); err == nil {
				r.pass = p
			}
		}
	}
	if r.user == "" {
		return r, fsNeed{"login", fmt.Sprintf("Indica el usuario de «%s» para entrar por SSH", vm.Name)}
	}
	return r, nil
}

// ---------- ssh / scp ----------

func findSCP() string {
	if p := os.Getenv("MAPAVBOX_SCP"); p != "" {
		return p
	}
	if s := findSSH(); s != "" {
		name := "scp"
		if runtime.GOOS == "windows" {
			name = "scp.exe"
		}
		if p := filepath.Join(filepath.Dir(s), name); fileExists(p) {
			return p
		}
	}
	if p, err := exec.LookPath("scp"); err == nil {
		return p
	}
	return ""
}

var (
	sshVerOnce sync.Once
	sshAskOK   bool
	sshMajor   int
	sshVerText string
)

func sshVersion() (askpass bool, major int, text string) {
	sshVerOnce.Do(func() {
		if s := findSSH(); s != "" {
			sshAskOK, sshVerText = sshSupportsAskpassForce(s)
			if m := reSSHVer.FindStringSubmatch(sshVerText); m != nil {
				sshMajor, _ = strconv.Atoi(m[1])
			}
		}
	})
	return sshAskOK, sshMajor, sshVerText
}

// sq pone un texto entre comillas simples para el shell de la máquina.
func sq(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// scpRemotePath: desde OpenSSH 9 scp usa SFTP y la ruta va tal cual; antes pasaba por el
// shell de la máquina y había que entrecomillarla.
func scpRemotePath(p string) string {
	if _, major, _ := sshVersion(); major > 0 && major < 9 {
		return sq(p)
	}
	return p
}

// sshCommon son las opciones de ssh/scp: huellas en el archivo propio de la máquina,
// aceptar la primera vez, no esperar eternamente y un solo intento de contraseña.
func sshCommon(r remote, portFlag string) []string {
	a := []string{portFlag, strconv.Itoa(r.port),
		"-o", "StrictHostKeyChecking=accept-new",
		"-o", "UserKnownHostsFile=" + appKnownHosts(r.id),
		"-o", "ConnectTimeout=10",
		"-o", "NumberOfPasswordPrompts=1",
		"-o", "ServerAliveInterval=15"}
	if r.pass == "" {
		a = append(a, "-o", "BatchMode=yes") // solo claves: si hace falta contraseña, que falle enseguida
	}
	return a
}

// sshEnv prepara SSH_ASKPASS con un archivo de un solo uso con la contraseña cifrada.
func sshEnv(r remote) (env []string, cleanup func(), err error) {
	cleanup = func() {}
	if r.pass == "" {
		return nil, cleanup, nil
	}
	ok, _, ver := sshVersion()
	if !ok {
		return nil, cleanup, fmt.Errorf("el cliente SSH de Windows es antiguo (%s) y no deja pasarle la contraseña. Actualiza «Cliente OpenSSH» o entra con clave en lugar de contraseña", strings.TrimSpace(ver))
	}
	dir := filepath.Join(sshDir(), "tmp")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, cleanup, err
	}
	rb := make([]byte, 12)
	_, _ = rand.Read(rb)
	tok := filepath.Join(dir, "askpass-"+hex.EncodeToString(rb)+".bin")
	enc, err := protect([]byte(r.pass))
	if err != nil {
		return nil, cleanup, err
	}
	if err := os.WriteFile(tok, enc, 0o600); err != nil {
		return nil, cleanup, err
	}
	exe, _ := os.Executable()
	env = append(os.Environ(), "SSH_ASKPASS="+exe, "SSH_ASKPASS_REQUIRE=force", "DISPLAY=mapavbox", "MAPAVBOX_ASKPASS="+tok)
	return env, func() { _ = os.Remove(tok) }, nil
}

// sshFriendly traduce los errores habituales de ssh/scp.
func sshFriendly(r remote, stderr string, err error) error {
	s := strings.ToLower(stderr)
	switch {
	case strings.Contains(s, "remote host identification has changed") || strings.Contains(s, "host key verification failed"):
		return fsNeed{"hostkey", fmt.Sprintf("La huella del servidor SSH de «%s» no coincide con la guardada (¿la has reinstalado, clonado o le has regenerado las claves?). Bórrala en «Abrir SSH» y vuelve a intentarlo", r.name)}
	case strings.Contains(s, "permission denied") || strings.Contains(s, "authentication failed") || strings.Contains(s, "too many authentication failures"):
		return fsNeed{"login", fmt.Sprintf("«%s» no ha aceptado el usuario «%s» o la contraseña", r.name, r.user)}
	case strings.Contains(s, "connection refused"):
		return fmt.Errorf("nadie contesta en %s:%d: ¿el servidor SSH de «%s» está en marcha y la regla apunta a su puerto 22?", r.host, r.port, r.name)
	case strings.Contains(s, "timed out") || strings.Contains(s, "connection reset") || strings.Contains(s, "closed by remote host") && strings.Contains(s, "kex"):
		return fmt.Errorf("«%s» no responde por SSH en %s:%d (puede que aún esté arrancando)", r.name, r.host, r.port)
	case strings.Contains(s, "no such file") || strings.Contains(s, "no existe"):
		return errors.New("no existe ese archivo o carpeta en «" + r.name + "»")
	case strings.Contains(s, "not a directory"):
		return errors.New("no es una carpeta")
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" && err != nil {
		msg = err.Error()
	}
	if i := strings.LastIndex(msg, "\n"); i > 0 && len(msg) > 300 {
		msg = msg[i+1:]
	}
	return fmt.Errorf("«%s»: %s", r.name, msg)
}

// runSSH ejecuta un guion de shell en la máquina y devuelve lo que escribe.
func runSSH(ctx context.Context, r remote, script string) (string, error) {
	ssh := findSSH()
	if ssh == "" {
		return "", errors.New("no se encuentra el cliente SSH de Windows (ssh.exe). Se instala en Configuración → Aplicaciones → Características opcionales → «Cliente OpenSSH»")
	}
	env, cleanup, err := sshEnv(r)
	if err != nil {
		return "", err
	}
	defer cleanup()
	args := append(sshCommon(r, "-p"), "-T", r.target(), script)
	cmd := exec.CommandContext(ctx, ssh, args...)
	if env != nil {
		cmd.Env = env
	}
	hideWindow(cmd)
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("«%s» tarda demasiado en responder por SSH", r.name)
		}
		return out.String(), sshFriendly(r, toUTF8([]byte(errb.String())), err)
	}
	return out.String(), nil
}

// cdScript entra en una carpeta: "" o "~" es la carpeta personal; "~/x" relativa a ella.
func cdScript(p string) string {
	switch {
	case p == "" || p == "~":
		return "cd"
	case strings.HasPrefix(p, "~/"):
		return `cd -- "$HOME"/` + sq(p[2:])
	}
	return "cd -- " + sq(p)
}

func validRemotePath(p string) error {
	if strings.ContainsAny(p, "\x00\r\n") {
		return errors.New("ruta no válida")
	}
	if p != "" && p != "~" && !strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "~/") {
		return errors.New("la ruta de la máquina debe empezar por / o por ~")
	}
	return nil
}

func validName(n string) error {
	n = strings.TrimSpace(n)
	if n == "" || n == "." || n == ".." || strings.ContainsAny(n, "/\\\x00\r\n") || len(n) > 255 {
		return errors.New("nombre no válido (sin / ni \\)")
	}
	if runtime.GOOS == "windows" && strings.ContainsAny(n, `<>:"|?*`) {
		return errors.New(`en Windows un nombre no puede llevar < > : " | ? *`)
	}
	return nil
}

func remoteLs(ctx context.Context, r remote, p string) (string, []fsEntry, error) {
	// pwd y, por cada elemento: tipo (siguiendo enlaces), tipo propio, tamaño, fecha, permisos y nombre.
	script := cdScript(p) + " || exit 3; pwd; " +
		`find . -mindepth 1 -maxdepth 1 -printf '%Y\t%y\t%s\t%T@\t%M\t%f\n' 2>/dev/null || ` +
		`{ echo 'MAPAVBOX:NOFIND' >&2; exit 4; }; exit 0`
	out, err := runSSH(ctx, r, script)
	if err != nil {
		if strings.Contains(err.Error(), "MAPAVBOX:NOFIND") {
			return "", nil, fmt.Errorf("«%s» no tiene el «find» habitual de Linux: este gestor necesita una máquina Linux", r.name)
		}
		return "", nil, err
	}
	lines := strings.Split(strings.ReplaceAll(out, "\r", ""), "\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "/") {
		return "", nil, fmt.Errorf("«%s» no ha devuelto una lista de archivos válida: ¿es una máquina Linux?", r.name)
	}
	cwd := lines[0]
	var ents []fsEntry
	for _, l := range lines[1:] {
		f := strings.SplitN(l, "\t", 6)
		if len(f) != 6 || f[5] == "" {
			continue
		}
		size, _ := strconv.ParseInt(f[2], 10, 64)
		mt, _ := strconv.ParseFloat(f[3], 64)
		e := fsEntry{Name: f[5], Dir: f[0] == "d", Link: f[1] == "l", Size: size, MTime: int64(mt), Mode: f[4], Hidden: strings.HasPrefix(f[5], ".")}
		if e.Dir {
			e.Size = 0
		}
		ents = append(ents, e)
	}
	sortEntries(ents)
	return cwd, ents, nil
}

func sortEntries(e []fsEntry) {
	sort.Slice(e, func(i, j int) bool {
		if e[i].Dir != e[j].Dir {
			return e[i].Dir
		}
		return strings.ToLower(e[i].Name) < strings.ToLower(e[j].Name)
	})
}

// ---------- Este PC ----------

func pcHome() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return string(filepath.Separator)
}

func pcLs(p string) (string, []fsEntry, error) {
	if p == "" || p == "~" {
		p = pcHome()
	}
	if !filepath.IsAbs(p) {
		return "", nil, errors.New("la ruta del PC debe ser completa (por ejemplo C:\\Users\\…)")
	}
	p = filepath.Clean(p)
	ds, err := os.ReadDir(p)
	if err != nil {
		return "", nil, pcFriendly(err)
	}
	ents := make([]fsEntry, 0, len(ds))
	for _, d := range ds {
		e := fsEntry{Name: d.Name(), Hidden: strings.HasPrefix(d.Name(), ".")}
		info, err := os.Stat(filepath.Join(p, d.Name())) // sigue enlaces
		if err != nil {
			if info, err = d.Info(); err != nil {
				continue
			}
		}
		e.Dir = info.IsDir()
		e.Link = d.Type()&fs.ModeSymlink != 0
		e.MTime = info.ModTime().Unix()
		if !e.Dir {
			e.Size = info.Size()
		}
		if isHiddenFile(filepath.Join(p, d.Name())) {
			e.Hidden = true
		}
		ents = append(ents, e)
	}
	sortEntries(ents)
	return p, ents, nil
}

func pcFriendly(err error) error {
	switch {
	case errors.Is(err, fs.ErrPermission):
		return errors.New("no tienes permiso para eso en este PC")
	case errors.Is(err, fs.ErrNotExist):
		return errors.New("no existe ese archivo o carpeta en este PC")
	case errors.Is(err, fs.ErrExist):
		return errors.New("ya existe un archivo o carpeta con ese nombre")
	}
	return err
}

// pcCopy copia archivos y carpetas dentro del PC.
func pcCopy(ctx context.Context, srcs []string, dst string) error {
	for _, s := range srcs {
		to := filepath.Join(dst, filepath.Base(s))
		if rel, err := filepath.Rel(s, to); err == nil && !strings.HasPrefix(rel, "..") {
			return fmt.Errorf("no se puede copiar «%s» dentro de sí misma", filepath.Base(s))
		}
		err := filepath.WalkDir(s, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			rel, _ := filepath.Rel(s, p)
			t := filepath.Join(to, rel)
			if d.IsDir() {
				return os.MkdirAll(t, 0o755)
			}
			return copyFile(p, t)
		})
		if err != nil {
			return pcFriendly(err)
		}
	}
	return nil
}

func copyFile(a, b string) error {
	in, err := os.Open(a)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(b)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// treeSize suma lo que ocupan unas rutas del PC (para la barra de progreso).
func treeSize(paths []string) int64 {
	var n int64
	for _, p := range paths {
		_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if i, e := d.Info(); e == nil {
					n += i.Size()
				}
			}
			return nil
		})
	}
	return n
}

// ---------- Trabajos de copia ----------

type fsJob struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	State   string `json:"state"` // running | done | error | cancelled
	Error   string `json:"error,omitempty"`
	Cmd     string `json:"cmd"`
	Done    int64  `json:"done"`
	Total   int64  `json:"total"`
	Started int64  `json:"started"`
	Ended   int64  `json:"ended,omitempty"`
	ToKind  string `json:"toKind"`
	ToUUID  string `json:"toUUID,omitempty"`
	ToDir   string `json:"toDir"`
	cancel  context.CancelFunc
}

var (
	jobsMu sync.Mutex
	jobs   []*fsJob
)

func jobsSnapshot() []fsJob {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	out := make([]fsJob, 0, len(jobs))
	for _, j := range jobs {
		out = append(out, *j)
	}
	return out
}

func broadcastJobs() {
	b, _ := json.Marshal(map[string]any{"type": "files", "jobs": jobsSnapshot()})
	broadcast(string(b))
}

func setJob(j *fsJob, f func(j *fsJob)) {
	jobsMu.Lock()
	f(j)
	jobsMu.Unlock()
	broadcastJobs()
}

// watchSize mide cada medio segundo lo que ya ha llegado a unas rutas del PC.
func watchSize(ctx context.Context, j *fsJob, paths []string) {
	t := time.NewTicker(700 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n := treeSize(paths)
			setJob(j, func(j *fsJob) { j.Done = n })
		}
	}
}

func runSCP(ctx context.Context, r remote, args []string) error {
	scp := findSCP()
	if scp == "" {
		return errors.New("no se encuentra scp.exe (viene con el «Cliente OpenSSH» de Windows)")
	}
	env, cleanup, err := sshEnv(r)
	if err != nil {
		return err
	}
	defer cleanup()
	full := append(append(sshCommon(r, "-P"), "-r", "-p"), args...)
	cmd := exec.CommandContext(ctx, scp, full...)
	if env != nil {
		cmd.Env = env
	}
	hideWindow(cmd)
	var errb strings.Builder
	cmd.Stderr = &errb
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return context.Canceled
		}
		return sshFriendly(r, toUTF8([]byte(errb.String())), err)
	}
	return nil
}

func q(s string) string { // para mostrar el comando equivalente
	if s == "" || strings.ContainsAny(s, " '\"&()") {
		return `"` + s + `"`
	}
	return s
}

func scpShown(r remote, args []string) string {
	parts := []string{"scp", "-P", strconv.Itoa(r.port), "-r"}
	for _, a := range args {
		parts = append(parts, q(a))
	}
	return strings.Join(parts, " ")
}

func remoteSpec(r remote, p string) string { return r.target() + ":" + scpRemotePath(p) }

// absRemote: ruta absoluta y válida dentro de la máquina.
func absRemote(p string) bool { return validRemotePath(p) == nil && strings.HasPrefix(p, "/") }

// remoteDir: carpeta de destino en la máquina, terminada en «/».
func remoteDir(r remote, dir string) string { return remoteSpec(r, strings.TrimSuffix(dir, "/")+"/") }

// joinAll pone cada nombre dentro de una carpeta del PC.
func joinAll(dir string, names []string) []string {
	o := make([]string, len(names))
	for i, n := range names {
		o[i] = filepath.Join(dir, n)
	}
	return o
}

// remoteSources devuelve los orígenes de scp en una máquina y cómo se muestran en el comando.
func remoteSources(r remote, paths []string) (args, shown []string) {
	for _, p := range paths {
		args = append(args, remoteSpec(r, p))
		shown = append(shown, r.target()+":"+p)
	}
	return args, shown
}

// planCopy prepara una copia y devuelve el texto, el comando equivalente y la función que la hace.
func planCopy(c fsReq) (text, shown string, total int64, run func(ctx context.Context, j *fsJob) error, err error) {
	if len(c.Paths) == 0 || len(c.Paths) > 500 {
		return "", "", 0, nil, errors.New("elige qué copiar")
	}
	names := make([]string, len(c.Paths))
	for i, p := range c.Paths {
		if c.From.Kind == "pc" {
			if !filepath.IsAbs(p) {
				return "", "", 0, nil, errBadRequest
			}
			names[i] = filepath.Base(p)
		} else {
			if !absRemote(p) {
				return "", "", 0, nil, errBadRequest
			}
			names[i] = path.Base(p)
		}
	}
	what := fmt.Sprintf("«%s»", names[0])
	if len(names) > 1 {
		what = fmt.Sprintf("%d elementos", len(names))
	}
	total = c.Total
	switch {
	case c.From.Kind == "pc" && c.To.Kind == "pc":
		if !filepath.IsAbs(c.ToDir) {
			return "", "", 0, nil, errBadRequest
		}
		total = treeSize(c.Paths)
		var cmds []string // equivalente en Windows: copy para archivos, xcopy para carpetas
		for i, p := range c.Paths {
			if fi, e := os.Stat(p); e == nil && fi.IsDir() {
				cmds = append(cmds, "xcopy /e /i /y "+q(p)+" "+q(filepath.Join(c.ToDir, names[i])))
			} else {
				cmds = append(cmds, "copy /y "+q(p)+" "+q(c.ToDir))
			}
		}
		shown = strings.Join(cmds, " & ")
		return "Copiar " + what + " en este PC", shown, total, func(ctx context.Context, j *fsJob) error {
			go watchSize(ctx, j, joinAll(c.ToDir, names))
			return pcCopy(ctx, c.Paths, c.ToDir)
		}, nil

	case c.From.Kind == "pc" && c.To.Kind == "vm":
		r, err := resolveRemote(c.To)
		if err != nil {
			return "", "", 0, nil, err
		}
		if !absRemote(c.ToDir) {
			return "", "", 0, nil, errBadRequest
		}
		args := append(append([]string{}, c.Paths...), remoteDir(r, c.ToDir))
		total = treeSize(c.Paths)
		return fmt.Sprintf("Subir %s a «%s»", what, r.name), scpShown(r, append(append([]string{}, c.Paths...), r.target()+":"+c.ToDir)), total,
			func(ctx context.Context, j *fsJob) error { return runSCP(ctx, r, args) }, nil

	case c.From.Kind == "vm" && c.To.Kind == "pc":
		r, err := resolveRemote(c.From)
		if err != nil {
			return "", "", 0, nil, err
		}
		if !filepath.IsAbs(c.ToDir) {
			return "", "", 0, nil, errBadRequest
		}
		args, shownArgs := remoteSources(r, c.Paths)
		args = append(args, c.ToDir)
		shownArgs = append(shownArgs, c.ToDir)
		return fmt.Sprintf("Bajar %s de «%s»", what, r.name), scpShown(r, shownArgs), total,
			func(ctx context.Context, j *fsJob) error {
				go watchSize(ctx, j, joinAll(c.ToDir, names))
				return runSCP(ctx, r, args)
			}, nil

	case c.From.Kind == "vm" && c.To.Kind == "vm":
		a, err := resolveRemote(c.From)
		if err != nil {
			return "", "", 0, nil, err
		}
		b, err := resolveRemote(c.To)
		if err != nil {
			return "", "", 0, nil, err
		}
		if !absRemote(c.ToDir) {
			return "", "", 0, nil, errBadRequest
		}
		if a.id == b.id { // misma máquina: cp
			for _, p := range c.Paths {
				if c.ToDir == p || strings.HasPrefix(c.ToDir, strings.TrimSuffix(p, "/")+"/") {
					return "", "", 0, nil, fmt.Errorf("no se puede copiar «%s» dentro de sí misma", path.Base(p))
				}
			}
			script := "cp -r -p -- " + strings.Join(mapSQ(c.Paths), " ") + " " + sq(c.ToDir) + "/"
			return fmt.Sprintf("Copiar %s dentro de «%s»", what, a.name), fmt.Sprintf("ssh -p %d %s %s", a.port, a.target(), q(script)), total,
				func(ctx context.Context, j *fsJob) error { _, err := runSSH(ctx, a, script); return err }, nil
		}
		down, shownDown := remoteSources(a, c.Paths)
		shown = scpShown(a, append(shownDown, `%TEMP%\MapaVBox`)) + "\n" + scpShown(b, []string{`%TEMP%\MapaVBox\*`, b.target() + ":" + c.ToDir})
		text := fmt.Sprintf("Copiar %s de «%s» a «%s» (pasando por el PC)", what, a.name, b.name)
		return text, shown, total,
			func(ctx context.Context, j *fsJob) error {
				tmp, err := os.MkdirTemp("", "MapaVBox-copia-")
				if err != nil {
					return err
				}
				defer os.RemoveAll(tmp)
				dst := joinAll(tmp, names)
				wctx, stop := context.WithCancel(ctx)
				go watchSize(wctx, j, dst)
				err = runSCP(ctx, a, append(down, tmp))
				stop()
				if err != nil {
					return err
				}
				setJob(j, func(j *fsJob) { j.Text = fmt.Sprintf("Subiendo %s a «%s»", what, b.name); j.Done = j.Total })
				err = runSCP(ctx, b, append(dst, remoteDir(b, c.ToDir)))
				setJob(j, func(j *fsJob) { j.Text = text })
				return err
			}, nil
	}
	return "", "", 0, nil, errBadRequest
}

func mapQ(a []string) []string {
	o := make([]string, len(a))
	for i, s := range a {
		o[i] = q(s)
	}
	return o
}

func mapSQ(a []string) []string {
	o := make([]string, len(a))
	for i, s := range a {
		o[i] = sq(s)
	}
	return o
}

func startJob(c fsReq) (map[string]any, error) {
	text, shown, total, run, err := planCopy(c)
	if err != nil {
		return nil, err
	}
	if c.DryRun {
		return map[string]any{"ok": true, "text": text, "cmd": shown}, nil
	}
	rb := make([]byte, 6)
	_, _ = rand.Read(rb)
	ctx, cancel := context.WithCancel(context.Background())
	j := &fsJob{ID: hex.EncodeToString(rb), Text: text, State: "running", Cmd: shown, Total: total,
		Started: time.Now().Unix(), ToKind: c.To.Kind, ToUUID: c.To.UUID, ToDir: c.ToDir, cancel: cancel}
	jobsMu.Lock()
	jobs = append(jobs, j)
	if len(jobs) > 30 { // se olvidan los terminados más antiguos
		keep := jobs[:0]
		for i, x := range jobs {
			if x.State == "running" || i >= len(jobs)-30 {
				keep = append(keep, x)
			}
		}
		jobs = keep
	}
	jobsMu.Unlock()
	broadcastJobs()
	go func() {
		err := run(ctx, j)
		cancel()
		setJob(j, func(j *fsJob) {
			j.Ended = time.Now().Unix()
			switch {
			case errors.Is(err, context.Canceled):
				j.State, j.Error = "cancelled", "cancelada"
			case err != nil:
				j.State, j.Error = "error", err.Error()
			default:
				j.State = "done"
				if j.Total > 0 {
					j.Done = j.Total
				}
			}
		})
	}()
	return map[string]any{"ok": true, "job": j.ID, "text": text, "cmd": shown}, nil
}

// ---------- /api/files ----------

func handleFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{"ok": true, "jobs": jobsSnapshot(), "drives": userDrives(),
			"home": pcHome(), "sep": string(filepath.Separator), "ssh": findSSH() != "", "scp": findSCP() != ""})
		return
	}
	var c fsReq
	if !readJSON(w, r, &c) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	switch c.Action {
	case "ls":
		if c.Side.Kind == "pc" {
			p, e, err := pcLs(c.Path)
			if err != nil {
				fsErr(w, err, "")
				return
			}
			writeJSON(w, 200, map[string]any{"ok": true, "path": p, "entries": e, "parent": pcParent(p)})
			return
		}
		if err := validRemotePath(c.Path); err != nil {
			fsErr(w, err, "")
			return
		}
		rm, err := resolveRemote(c.Side)
		if err != nil {
			fsErr(w, err, "")
			return
		}
		p, e, err := remoteLs(ctx, rm, c.Path)
		if err != nil {
			fsErr(w, err, "")
			return
		}
		parent := ""
		if p != "/" {
			parent = path.Dir(p)
		}
		writeJSON(w, 200, map[string]any{"ok": true, "path": p, "entries": e, "parent": parent, "user": rm.user,
			"cmd": fmt.Sprintf("ssh -p %d %s \"ls -la %s\"", rm.port, rm.target(), p)})

	case "mkdir", "rm", "rename":
		fsChange(ctx, w, c)

	case "copy":
		res, err := startJob(c)
		if err != nil {
			fsErr(w, err, "")
			return
		}
		writeJSON(w, 200, res)

	case "login":
		fsLogin(ctx, w, c)

	case "logout":
		id, ok := vmID(c.Side.UUID)
		if !ok {
			fsErr(w, errBadRequest, "")
			return
		}
		fsPassMu.Lock()
		delete(fsPass, id)
		fsPassMu.Unlock()
		writeJSON(w, 200, map[string]any{"ok": true})

	case "cancel", "dismiss":
		jobsMu.Lock()
		for i, j := range jobs {
			if j.ID != c.Job {
				continue
			}
			if c.Action == "cancel" && j.State == "running" && j.cancel != nil {
				j.cancel()
			}
			if c.Action == "dismiss" && j.State != "running" {
				jobs = append(jobs[:i], jobs[i+1:]...)
			}
			break
		}
		jobsMu.Unlock()
		broadcastJobs()
		writeJSON(w, 200, map[string]any{"ok": true})

	default:
		fsErr(w, errBadRequest, "")
	}
}

func pcParent(p string) string {
	d := filepath.Dir(p)
	if d == p {
		return ""
	}
	return d
}

// fsChange: crear carpeta, borrar y renombrar, en el PC o en una máquina.
func fsChange(ctx context.Context, w http.ResponseWriter, c fsReq) {
	if c.Side.Kind == "pc" {
		var err error
		shown := ""
		switch c.Action {
		case "mkdir":
			if err = validName(c.New); err == nil && filepath.IsAbs(c.Path) {
				t := filepath.Join(c.Path, strings.TrimSpace(c.New))
				shown = "mkdir " + q(t)
				err = os.Mkdir(t, 0o755)
			} else if err == nil {
				err = errBadRequest
			}
		case "rename":
			if err = validName(c.New); err == nil && filepath.IsAbs(c.Path) {
				t := filepath.Join(filepath.Dir(c.Path), strings.TrimSpace(c.New))
				shown = "ren " + q(c.Path) + " " + q(filepath.Base(t))
				if _, e := os.Lstat(t); e == nil {
					err = fs.ErrExist
				} else {
					err = os.Rename(c.Path, t)
				}
			} else if err == nil {
				err = errBadRequest
			}
		case "rm":
			if len(c.Paths) == 0 {
				err = errBadRequest
			}
			for _, p := range c.Paths {
				if !filepath.IsAbs(p) || filepath.Dir(p) == p {
					err = errBadRequest
					break
				}
			}
			var cmds []string // el comando de Windows equivalente: rmdir para carpetas, del para archivos
			for _, p := range c.Paths {
				if fi, e := os.Stat(p); e == nil && fi.IsDir() {
					cmds = append(cmds, "rmdir /s /q "+q(p))
				} else {
					cmds = append(cmds, "del "+q(p))
				}
			}
			shown = strings.Join(cmds, " & ")
			if err == nil && !c.DryRun {
				for _, p := range c.Paths {
					if err = os.RemoveAll(p); err != nil {
						break
					}
				}
			}
		}
		if err != nil {
			fsErr(w, pcFriendly(err), shown)
			return
		}
		writeJSON(w, 200, map[string]any{"ok": true, "cmd": shown})
		return
	}
	rm, err := resolveRemote(c.Side)
	if err != nil {
		fsErr(w, err, "")
		return
	}
	var script string
	switch c.Action {
	case "mkdir":
		if err := validName(c.New); err != nil || !absRemote(c.Path) {
			fsErr(w, errors.New("nombre no válido (sin /) o carpeta no válida"), "")
			return
		}
		script = "mkdir -- " + sq(strings.TrimSuffix(c.Path, "/")+"/"+strings.TrimSpace(c.New))
	case "rename":
		if err := validName(c.New); err != nil || !absRemote(c.Path) || c.Path == "/" {
			fsErr(w, errors.New("nombre no válido (sin /)"), "")
			return
		}
		t := path.Join(path.Dir(c.Path), strings.TrimSpace(c.New))
		script = "[ -e " + sq(t) + " ] && { echo 'ya existe un archivo o carpeta con ese nombre' >&2; exit 1; }; mv -- " + sq(c.Path) + " " + sq(t)
	case "rm":
		if len(c.Paths) == 0 {
			fsErr(w, errBadRequest, "")
			return
		}
		for _, p := range c.Paths {
			if !absRemote(p) || path.Clean(p) == "/" {
				fsErr(w, errors.New("no se puede borrar eso"), "")
				return
			}
		}
		script = "rm -rf -- " + strings.Join(mapSQ(c.Paths), " ")
	}
	shown := fmt.Sprintf("ssh -p %d %s %s", rm.port, rm.target(), q(script))
	if c.DryRun {
		writeJSON(w, 200, map[string]any{"ok": true, "cmd": shown})
		return
	}
	if _, err := runSSH(ctx, rm, script); err != nil {
		fsErr(w, err, shown)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "cmd": shown})
}

// fsLogin prueba el usuario y la contraseña y, si funcionan, los guarda (cifrados con
// DPAPI si se pide recordarlos; si no, solo mientras MapaVBox esté abierto).
func fsLogin(ctx context.Context, w http.ResponseWriter, c fsReq) {
	id, ok := vmID(c.Side.UUID)
	user := strings.TrimSpace(c.User)
	if !ok || !reSSHUser.MatchString(user) || len(c.Pass) > 256 || strings.ContainsAny(c.Pass, "\r\n\x00") {
		fsErr(w, errors.New("usuario o contraseña no válidos"), "")
		return
	}
	rm, err := resolveRemote(c.Side)
	var n fsNeed
	if err != nil && !(errors.As(err, &n) && n.need == "login") {
		fsErr(w, err, "")
		return
	}
	rm.user, rm.pass = user, c.Pass
	if _, err := runSSH(ctx, rm, "echo ok"); err != nil {
		fsErr(w, err, "")
		return
	}
	fsPassMu.Lock()
	fsPass[id] = sshCred{User: user, Pass: c.Pass}
	fsPassMu.Unlock()
	credMu.Lock()
	creds := loadCreds()
	e := creds[id]
	e.User, e.Host, e.Port, e.When = user, rm.host, rm.port, time.Now().Format(time.RFC3339)
	if c.Remember && c.Pass != "" {
		if s, err := sealString(c.Pass); err == nil {
			e.Pass = s
		}
	} else if !c.Remember {
		e.Pass = ""
	}
	creds[id] = e
	_ = saveCreds(creds)
	credMu.Unlock()
	writeJSON(w, 200, map[string]any{"ok": true, "user": user})
}

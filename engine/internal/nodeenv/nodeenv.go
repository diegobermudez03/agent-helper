// Package nodeenv prepara el Node.js que el producto incluye (TASK-047,
// ADR-0035): el motor descarga de nodejs.org la versión LTS fijada en
// node-release.txt, comprueba su sha256 y la deja en la carpeta de datos.
// Los comandos de la IA y los servidores MCP ven primero en su PATH la
// carpeta bin/ de este paquete, con node, npm y npx, así que un servidor MCP
// que se lanza con "npx -y <paquete>" arranca en un equipo sin Node. Nunca
// toca el Node del usuario ni su terminal.
//
// Mientras no está listo, node, npm y npx son guiones que explican qué pasa
// (instalando, sin red, error) en vez de caer en otro Node del sistema.
package nodeenv

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/quarantine"
	"github.com/diegobermudez03/agent-helper/engine/internal/shim"
)

// DefaultBaseURL es de donde se descarga Node.
const DefaultBaseURL = "https://nodejs.org/dist"

// layout cambia si cambia la forma de la carpeta: obliga a rehacer.
const layout = "1"

// Topes de la descarga y de lo que se extrae (Node ocupa ~30 MB comprimido y
// ~200 MB extraído).
const (
	maxDownload = 300 << 20
	maxExtract  = 1 << 30
)

//go:embed node-release.txt
var releaseText []byte

// Release es la versión fijada de Node y el sha256 de cada archivo, por el
// final de su nombre ("darwin-arm64.tar.xz").
type Release struct {
	Version string
	Files   map[string]string
}

// Pinned es la versión que trae esta versión del motor.
func Pinned() Release {
	r, err := ParseRelease(releaseText)
	if err != nil {
		panic("nodeenv: node-release.txt: " + err.Error())
	}
	return r
}

// ParseRelease lee el formato de node-release.txt.
func ParseRelease(b []byte) (Release, error) {
	r := Release{Files: map[string]string{}}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, " ")
		v = strings.TrimSpace(v)
		if !ok || v == "" {
			return r, fmt.Errorf("bad line %q", line)
		}
		if k == "version" {
			r.Version = v
		} else {
			r.Files[k] = v
		}
	}
	if r.Version == "" || len(r.Files) == 0 {
		return r, errors.New("no version or files")
	}
	return r, nil
}

// archiveSuffix es el final del nombre del archivo de nodejs.org para el
// sistema, o "" si no se descarga Node ahí.
func archiveSuffix(goos, goarch string) string {
	arch := map[string]string{"arm64": "arm64", "amd64": "x64"}[goarch]
	if arch == "" {
		return ""
	}
	switch goos {
	case "darwin":
		// .tar.xz pesa la mitad que .tar.gz (31 frente a 58 MB) y el tar de
		// macOS lo abre.
		return "darwin-" + arch + ".tar.xz"
	case "windows":
		return "win-" + arch + ".zip"
	}
	return ""
}

// State es el estado del entorno (los mismos valores que el Python incluido).
type State string

const (
	// StateUnavailable: esta instalación no trae Node (apagado o sistema
	// sin archivo de nodejs.org).
	StateUnavailable State = "unavailable"
	StateMissing     State = "missing"
	StatePreparing   State = "preparing"
	StateReady       State = "ready"
	StateError       State = "error"
)

// Phase es el paso de la preparación.
type Phase string

const (
	PhaseDownload Phase = "download" // descargar y comprobar el hash
	PhaseExtract  Phase = "extract"  // abrir el archivo
	PhaseCheck    Phase = "check"    // comprobar que node arranca
)

var phases = []Phase{PhaseDownload, PhaseExtract, PhaseCheck}

// Status es lo que se muestra en el panel y a la IA.
type Status struct {
	State State
	Phase Phase
	Step  int
	Steps int
	// Downloaded y Total (bytes; Total 0 si no se sabe) durante la descarga.
	Downloaded int64
	Total      int64
	// Usable: node funciona ya (listo, o el de una versión anterior mientras
	// se prepara el de esta).
	Usable bool
	// Version es la versión del Node usable ("26.14.0").
	Version string
	// Error, en inglés y sin rutas. Network: parece falta de red.
	Error   string
	Network bool
	// Detail amplía el error (puede llevar rutas; solo para el registro y el
	// panel del propio equipo).
	Detail string
}

// Config configura un Env.
type Config struct {
	// Dir es la carpeta del entorno, dentro de la de datos del motor; vacía
	// = no disponible.
	Dir string
	// BaseURL es el espejo de nodejs.org/dist (por defecto, el oficial).
	BaseURL string
	// Release reemplaza la versión fijada (pruebas).
	Release *Release
	// GOOS y GOARCH reemplazan los del motor (pruebas).
	GOOS, GOARCH string
	// Client hace la descarga; por defecto uno con el proxy del entorno.
	Client *http.Client
	// Env es el entorno de partida para comprobar node (ya sin secretos).
	Env  []string
	Logf func(format string, args ...any)
	// Run ejecuta un programa y devuelve su salida combinada; las pruebas lo
	// reemplazan. Por defecto, exec.
	Run func(ctx context.Context, name string, args, env []string) ([]byte, error)
	// Timeout acota la preparación entera (por defecto 30 min).
	Timeout time.Duration
}

// Env es el Node incluido.
type Env struct {
	cfg     Config
	rel     Release
	archive string // nombre del archivo de nodejs.org
	sum     string // su sha256
	key     string

	mu      sync.Mutex
	st      Status
	usable  string // carpeta de Node a la que apuntan los guiones
	running bool
	cleared bool
	done    chan struct{}
}

type readyMark struct {
	Key     string    `json:"key"`
	Node    string    `json:"node"`
	Created time.Time `json:"created"`
}

// New mira lo que hay en Dir: si el Node de esta versión está listo, queda
// listo; si hay uno de otra versión, se usa mientras se prepara el nuevo.
// Borra los que ya no sirven y escribe los guiones de bin/.
func New(cfg Config) *Env {
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	if cfg.Run == nil {
		cfg.Run = execRun
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Minute
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if cfg.GOOS == "" {
		cfg.GOOS, cfg.GOARCH = runtime.GOOS, runtime.GOARCH
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Transport: http.DefaultTransport}
	}
	e := &Env{cfg: cfg, st: Status{State: StateUnavailable, Steps: len(phases)}}
	if cfg.Release != nil {
		e.rel = *cfg.Release
	} else {
		e.rel = Pinned()
	}
	if suffix := archiveSuffix(cfg.GOOS, cfg.GOARCH); suffix != "" && e.rel.Files[suffix] != "" {
		e.archive = "node-v" + e.rel.Version + "-" + suffix
		e.sum = e.rel.Files[suffix]
	}
	if !e.Available() {
		e.cfg.Dir = ""
		return e
	}
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n%s\n", layout, e.archive, e.sum)
	e.key = hex.EncodeToString(h.Sum(nil))[:16]

	e.st.State = StateMissing
	versions := filepath.Join(cfg.Dir, "versions")
	entries, _ := os.ReadDir(versions)
	var fallback string
	var fallbackMark readyMark
	for _, de := range entries {
		dir := filepath.Join(versions, de.Name())
		m, ok := readMark(dir)
		switch {
		case de.Name() == e.key && ok && m.Key == e.key:
			e.usable, e.st.Version = dir, m.Node
			e.st.State, e.st.Usable = StateReady, true
		case ok && de.IsDir() && de.Name() != e.key && (fallback == "" || m.Created.After(fallbackMark.Created)):
			fallback, fallbackMark = dir, m
		}
	}
	if e.usable == "" && fallback != "" {
		e.usable, e.st.Version, e.st.Usable = fallback, fallbackMark.Node, true
	}
	// Al arrancar nadie usa estas carpetas: se borra lo que no sea el usable
	// ni el de esta versión, y las descargas a medias.
	for _, de := range entries {
		dir := filepath.Join(versions, de.Name())
		if dir != e.usable && de.Name() != e.key {
			os.RemoveAll(dir)
		}
	}
	os.RemoveAll(filepath.Join(cfg.Dir, "downloads"))
	if err := e.writeShims(); err != nil {
		cfg.Logf("nodeenv: writing bin: %v", err)
	}
	return e
}

func readMark(dir string) (readyMark, bool) {
	var m readyMark
	b, err := os.ReadFile(filepath.Join(dir, "ready.json"))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

// Version es la versión de Node que trae esta versión del motor.
func (e *Env) Version() string {
	if e == nil {
		return ""
	}
	return e.rel.Version
}

// Status devuelve el estado actual. Un Env nil no está disponible.
func (e *Env) Status() Status {
	if e == nil {
		return Status{State: StateUnavailable, Steps: len(phases)}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st
}

// Available dice si esta instalación prepara Node.
func (e *Env) Available() bool { return e != nil && e.cfg.Dir != "" && e.archive != "" }

// PathDirs son las carpetas que van primero en el PATH de comandos y
// servidores MCP, en orden: los guiones (node, npm, npx) y los programas
// que instala npm install -g. Vacío si no hay entorno.
func (e *Env) PathDirs() []string {
	if !e.Available() {
		return nil
	}
	return []string{filepath.Join(e.cfg.Dir, "bin"), globalBin(filepath.Join(e.cfg.Dir, "global"))}
}

// Vars son las variables para npm y npx en los comandos y servidores MCP: su
// caché y lo que instala npm install -g quedan en la carpeta del entorno (se
// borra al desinstalar), y npx no se queda esperando una confirmación que
// nadie puede dar (no hay terminal).
func (e *Env) Vars() []string {
	if !e.Available() {
		return nil
	}
	d := e.cfg.Dir
	return []string{
		"npm_config_cache=" + filepath.Join(d, "npm-cache"),
		"npm_config_prefix=" + filepath.Join(d, "global"),
		"npm_config_yes=true",
		"npm_config_update_notifier=false",
		"npm_config_fund=false",
	}
}

// Start empieza a preparar Node en segundo plano si hace falta. ctx es la
// vida del motor: al cancelarlo se corta la preparación.
func (e *Env) Start(ctx context.Context) {
	if !e.Available() {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	// Lo escrito bajo Chrome (un motor anterior o el lanzamiento directo)
	// lleva la marca de cuarentena: binarios nativos que instale npx en la
	// caché morirían (ADR-0032).
	if !e.cleared {
		e.cleared = true
		if n, err := quarantine.Clear(e.cfg.Dir); err != nil {
			e.cfg.Logf("nodeenv: cannot clear the quarantine mark: %v", err)
		} else if n > 0 {
			e.cfg.Logf("nodeenv: cleared the quarantine mark from %d files", n)
		}
	}
	if e.running || e.st.State == StateReady {
		return
	}
	e.startLocked(ctx)
}

// Repair descarga y rehace el Node de esta versión. Si ya se está
// preparando no hace nada.
func (e *Env) Repair(ctx context.Context) error {
	if !e.Available() {
		return errors.New("this installation has no bundled Node.js")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return nil
	}
	e.startLocked(ctx)
	return nil
}

func (e *Env) startLocked(ctx context.Context) {
	e.running = true
	e.done = make(chan struct{})
	e.st.State, e.st.Phase, e.st.Step = StatePreparing, phases[0], 1
	e.st.Downloaded, e.st.Total = 0, 0
	e.st.Error, e.st.Network, e.st.Detail = "", false, ""
	if e.usable == filepath.Join(e.cfg.Dir, "versions", e.key) {
		e.usable, e.st.Usable, e.st.Version = "", false, ""
	}
	if err := e.writeShimsLocked(); err != nil {
		e.cfg.Logf("nodeenv: writing bin: %v", err)
	}
	go e.prepare(ctx, e.done)
}

// Wait espera a que termine la preparación en curso, si la hay.
func (e *Env) Wait() {
	if e == nil {
		return
	}
	e.mu.Lock()
	done := e.done
	e.mu.Unlock()
	if done != nil {
		<-done
	}
}

func (e *Env) setPhase(p Phase) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, q := range phases {
		if q == p {
			e.st.Phase, e.st.Step = p, i+1
		}
	}
}

func (e *Env) prepare(ctx context.Context, done chan struct{}) {
	defer close(done)
	ctx, cancel := context.WithTimeout(ctx, e.cfg.Timeout)
	defer cancel()
	start := time.Now()
	e.cfg.Logf("nodeenv: preparing Node.js %s", e.rel.Version)
	version, err := e.build(ctx)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.running = false
	if err != nil {
		var fe *failure
		if !errors.As(err, &fe) {
			fe = &failure{msg: err.Error()}
		}
		if ctx.Err() != nil {
			fe = interrupted(ctx, fe.detail)
		}
		e.st.State, e.st.Error, e.st.Network, e.st.Detail = StateError, fe.msg, fe.network, fe.detail
		e.st.Phase, e.st.Step, e.st.Downloaded, e.st.Total = "", 0, 0, 0
		// %q: el detalle puede llevar rutas; el informe para soporte borra
		// lo citado (ADR-0030).
		e.cfg.Logf("nodeenv: error: %s: %q", fe.msg, fe.detail)
	} else {
		e.usable = filepath.Join(e.cfg.Dir, "versions", e.key)
		e.st = Status{State: StateReady, Steps: len(phases), Usable: true, Version: version}
		e.cfg.Logf("nodeenv: Node.js %s ready in %s", version, time.Since(start).Round(time.Second))
	}
	if err := e.writeShimsLocked(); err != nil {
		e.cfg.Logf("nodeenv: writing bin: %v", err)
	}
}

// failure es un fallo de la preparación con un texto para la IA y el panel.
type failure struct {
	msg     string
	network bool
	detail  string
}

func (f *failure) Error() string { return f.msg }

func interrupted(ctx context.Context, detail string) *failure {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &failure{msg: "the download took too long", network: true, detail: detail}
	}
	return &failure{msg: "the preparation was interrupted (the engine stopped); it continues on the next start", detail: detail}
}

func (e *Env) build(ctx context.Context) (string, error) {
	dir := filepath.Join(e.cfg.Dir, "versions", e.key)
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("cannot clear the previous attempt: %w", err)
	}
	downloads := filepath.Join(e.cfg.Dir, "downloads")
	if err := os.MkdirAll(downloads, 0o755); err != nil {
		return "", fmt.Errorf("cannot create the download folder: %w", err)
	}
	defer os.RemoveAll(downloads)

	e.setPhase(PhaseDownload)
	archive := filepath.Join(downloads, e.archive)
	if err := e.download(ctx, archive); err != nil {
		return "", err
	}

	e.setPhase(PhaseExtract)
	unpack := filepath.Join(dir, "unpack")
	if err := os.MkdirAll(unpack, 0o755); err != nil {
		return "", fmt.Errorf("cannot create the Node.js folder: %w", err)
	}
	if err := extract(ctx, archive, unpack); err != nil {
		return "", &failure{msg: "failed while unpacking Node.js", detail: err.Error()}
	}
	os.Remove(archive)
	// nodejs.org mete todo en una carpeta node-v<versión>-<sistema>/.
	tops, err := os.ReadDir(unpack)
	if err != nil || len(tops) != 1 || !tops[0].IsDir() {
		return "", &failure{msg: "failed while unpacking Node.js", detail: "unexpected archive layout"}
	}
	root := filepath.Join(dir, "node")
	if err := os.Rename(filepath.Join(unpack, tops[0].Name()), root); err != nil {
		return "", fmt.Errorf("cannot move Node.js into place: %w", err)
	}
	os.Remove(unpack)
	// Las cabeceras de C (64 de los 224 MB en macOS) solo sirven para
	// compilar módulos nativos, y node-gyp las descarga si le faltan; las
	// páginas de manual y el registro de cambios no los lee nadie. LICENSE
	// se queda.
	for _, p := range []string{"include", "share", "CHANGELOG.md"} {
		os.RemoveAll(filepath.Join(root, p))
	}
	if n, err := quarantine.Clear(dir); err != nil {
		e.cfg.Logf("nodeenv: cannot clear the quarantine mark: %v", err)
	} else if n > 0 {
		e.cfg.Logf("nodeenv: cleared the quarantine mark from %d files", n)
	}

	e.setPhase(PhaseCheck)
	for _, p := range []string{npmCLI(root), npxCLI(root)} {
		if _, err := os.Stat(p); err != nil {
			return "", &failure{msg: "failed while checking Node.js: npm is missing", detail: err.Error()}
		}
	}
	out, err := e.cfg.Run(ctx, nodeExe(root), []string{"-e", "process.stdout.write(process.versions.node)"}, e.cfg.Env)
	if err != nil {
		detail := tail(string(out), 1500)
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			return "", &failure{msg: fmt.Sprintf("failed while checking Node.js (exit code %d)", ee.ExitCode()), detail: detail}
		}
		return "", &failure{msg: "failed while checking Node.js", detail: strings.TrimSpace(detail + "\n" + err.Error())}
	}
	version := strings.TrimSpace(string(out))
	if version != e.rel.Version {
		e.cfg.Logf("nodeenv: node reports version %q, expected %q", version, e.rel.Version)
	}
	b, _ := json.Marshal(readyMark{Key: e.key, Node: version, Created: time.Now().UTC()})
	tmp := filepath.Join(dir, ".ready.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return "", fmt.Errorf("cannot mark Node.js ready: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, "ready.json")); err != nil {
		return "", fmt.Errorf("cannot mark Node.js ready: %w", err)
	}
	return version, nil
}

// download baja el archivo a path y comprueba su sha256.
func (e *Env) download(ctx context.Context, path string) error {
	u := strings.TrimSuffix(e.cfg.BaseURL, "/") + "/v" + e.rel.Version + "/" + e.archive
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return &failure{msg: "failed while downloading Node.js", detail: err.Error()}
	}
	resp, err := e.cfg.Client.Do(req)
	if err != nil {
		return netFailure(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &failure{msg: fmt.Sprintf("failed while downloading Node.js (HTTP %d)", resp.StatusCode), detail: u}
	}
	if resp.ContentLength > maxDownload {
		return &failure{msg: "failed while downloading Node.js: the file is too large", detail: u}
	}
	e.mu.Lock()
	e.st.Total = max(resp.ContentLength, 0)
	e.mu.Unlock()
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("cannot write the download: %w", err)
	}
	defer f.Close()
	h := sha256.New()
	w := io.MultiWriter(f, h, progress{e})
	n, err := io.Copy(w, io.LimitReader(resp.Body, maxDownload+1))
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			return fmt.Errorf("cannot write the download: %w", err)
		}
		return netFailure(err)
	}
	if n > maxDownload {
		return &failure{msg: "failed while downloading Node.js: the file is too large", detail: u}
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("cannot write the download: %w", err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != e.sum {
		return &failure{msg: "the Node.js download is corrupted (checksum mismatch)", detail: fmt.Sprintf("%s: got %s, want %s", e.archive, got, e.sum)}
	}
	return nil
}

// progress cuenta los bytes descargados.
type progress struct{ e *Env }

func (p progress) Write(b []byte) (int, error) {
	p.e.mu.Lock()
	p.e.st.Downloaded += int64(len(b))
	p.e.mu.Unlock()
	return len(b), nil
}

// netFailure traduce un error de red de la descarga.
func netFailure(err error) error {
	var ue *url.Error
	var ne net.Error
	var de *net.DNSError
	var oe *net.OpError
	if errors.As(err, &ue) || errors.As(err, &ne) || errors.As(err, &de) || errors.As(err, &oe) ||
		errors.Is(err, io.ErrUnexpectedEOF) {
		return &failure{msg: "no internet connection while downloading Node.js", network: true, detail: err.Error()}
	}
	return &failure{msg: "failed while downloading Node.js", detail: err.Error()}
}

// extract abre el archivo de nodejs.org en dest: .tar.xz con el tar del
// sistema (macOS lo trae y rechaza rutas con .. o absolutas), .zip en Go.
func extract(ctx context.Context, archive, dest string) error {
	switch {
	case strings.HasSuffix(archive, ".tar.xz"), strings.HasSuffix(archive, ".tar.gz"):
		out, err := execRun(ctx, "tar", []string{"-xf", archive, "-C", dest}, nil)
		if err != nil {
			return fmt.Errorf("%v: %s", err, tail(string(out), 500))
		}
		return nil
	case strings.HasSuffix(archive, ".zip"):
		return extractZip(archive, dest)
	}
	return fmt.Errorf("unknown archive type: %s", filepath.Base(archive))
}

// extractZip abre un .zip sin salir de dest: rechaza rutas absolutas o con
// .., e ignora enlaces simbólicos (el .zip de Node para Windows no trae).
func extractZip(archive, dest string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	var total int64
	for _, f := range r.File {
		name := filepath.FromSlash(f.Name)
		if !filepath.IsLocal(name) {
			return fmt.Errorf("unsafe path in archive: %q", f.Name)
		}
		target := filepath.Join(dest, name)
		mode := f.Mode()
		switch {
		case mode.IsDir():
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		case !mode.IsRegular():
			continue
		}
		total += int64(f.UncompressedSize64)
		if total > maxExtract {
			return errors.New("archive too large")
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		if err := writeZipFile(f, target, mode.Perm()|0o600); err != nil {
			return err
		}
	}
	return nil
}

func writeZipFile(f *zip.File, target string, perm os.FileMode) error {
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(rc, int64(f.UncompressedSize64)+1)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// tail devuelve las últimas líneas de s, como mucho n bytes.
func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	s = s[len(s)-n:]
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return s
}

func execRun(ctx context.Context, name string, args, env []string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	cmd.WaitDelay = 5 * time.Second
	return cmd.CombinedOutput()
}

// notReadyText es lo que imprimen node, npm y npx mientras no hay Node
// usable.
func (e *Env) notReadyText() string {
	if e.st.State == StateError {
		return "agent-helper: the bundled Node.js is not available: " + e.st.Error +
			". Ask the user to open Help in the Agent Helper side panel and press Repair under Node.js."
	}
	return "agent-helper: the bundled Node.js is still being installed (the first time takes a minute or two). Wait a minute and try again; the user can follow it in Help in the Agent Helper side panel."
}

func (e *Env) writeShims() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.writeShimsLocked()
}

// writeShimsLocked escribe bin/: node, npm y npx al Node usable o, si no lo
// hay, al aviso. npm y npx se lanzan con el node del entorno, no con el que
// encuentre su primera línea (#!/usr/bin/env node).
func (e *Env) writeShimsLocked() error {
	bin := filepath.Join(e.cfg.Dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	shims := map[string]shim.Spec{}
	if e.usable != "" {
		root := filepath.Join(e.usable, "node")
		node := nodeExe(root)
		shims["node"] = shim.Spec{Target: node}
		shims["npm"] = shim.Spec{Target: node, Args: []string{npmCLI(root)}}
		shims["npx"] = shim.Spec{Target: node, Args: []string{npxCLI(root)}}
	} else {
		msg := e.notReadyText()
		for _, n := range []string{"node", "npm", "npx"} {
			shims[n] = shim.Spec{Message: msg}
		}
	}
	for name, s := range shims {
		if err := shim.Write(bin, name, s); err != nil {
			return err
		}
	}
	return nil
}

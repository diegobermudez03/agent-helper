// Package pyenv prepara el Python que el producto incluye (TASK-031,
// ADR-0031): con el uv que trae la instalación, descarga un Python propio y
// crea un entorno con un conjunto fijo de bibliotecas de documentos y datos
// (requirements.txt, con versiones y hashes), todo en la carpeta de datos del
// motor. Los comandos de la IA y los servidores MCP ven primero en su PATH la
// carpeta bin/ de este paquete: python3, python, pip y pip3 del entorno, y uv
// y uvx de la instalación. Nunca toca el Python del usuario ni su terminal.
//
// Mientras el entorno no está listo, python3 y compañía son guiones que
// explican a la IA qué pasa (preparando, sin red, error) en vez de caer en el
// /usr/bin/python3 de macOS, que sin herramientas de desarrollo abre un
// diálogo del sistema.
package pyenv

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Python es la versión que se pide a uv. Con la versión de uv fijada en la
// instalación, la versión exacta que descarga también queda fija.
const Python = "3.13"

// layout cambia si cambia la forma de la carpeta: obliga a rehacer.
const layout = "1"

//go:embed requirements.txt
var requirements []byte

// Library es una biblioteca que se describe a la IA y se comprueba al final.
type Library struct {
	Name   string // nombre del paquete
	Import string // nombre del módulo
}

// Libraries son las bibliotecas principales (las demás de requirements.txt
// son sus dependencias).
var Libraries = []Library{
	{"openpyxl", "openpyxl"},
	{"xlsxwriter", "xlsxwriter"},
	{"xlrd", "xlrd"},
	{"python-docx", "docx"},
	{"python-pptx", "pptx"},
	{"pypdf", "pypdf"},
	{"reportlab", "reportlab"},
	{"pillow", "PIL"},
	{"matplotlib", "matplotlib"},
	{"pandas", "pandas"},
	{"numpy", "numpy"},
}

// LibraryNames son los nombres de Libraries, en orden.
func LibraryNames() []string {
	out := make([]string, len(Libraries))
	for i, l := range Libraries {
		out[i] = l.Name
	}
	return out
}

// State es el estado del entorno.
type State string

const (
	// StateUnavailable: la instalación no trae uv (o está apagado).
	StateUnavailable State = "unavailable"
	// StateMissing: aún no se empezó a preparar.
	StateMissing State = "missing"
	// StatePreparing: descargando o instalando.
	StatePreparing State = "preparing"
	StateReady     State = "ready"
	StateError     State = "error"
)

// Phase es el paso de la preparación.
type Phase string

const (
	PhasePython   Phase = "python"   // descargar Python
	PhaseVenv     Phase = "venv"     // crear el entorno
	PhasePackages Phase = "packages" // descargar e instalar las bibliotecas
	PhaseCheck    Phase = "check"    // comprobar que todo importa
)

var phases = []Phase{PhasePython, PhaseVenv, PhasePackages, PhaseCheck}

// Status es lo que se muestra en el panel y a la IA.
type Status struct {
	State State
	// Phase, Step (1..Steps) mientras se prepara.
	Phase Phase
	Step  int
	Steps int
	// Usable: python3 funciona ya (listo, o un entorno anterior mientras se
	// prepara el de esta versión).
	Usable bool
	// Version es la versión exacta del Python usable ("3.13.9").
	Version string
	// Error, en inglés y sin rutas, cuando State es error. Network: el fallo
	// parece de red.
	Error   string
	Network bool
	// Detail es la cola de la salida de uv (puede llevar rutas; solo para el
	// registro y el panel del propio equipo).
	Detail string
}

// Config configura un Env.
type Config struct {
	// UV es la ruta del binario uv; vacía = no disponible. uvx va a su lado.
	UV string
	// Dir es la carpeta del entorno, dentro de la de datos del motor.
	Dir string
	// Env es el entorno de partida de uv (ya sin secretos).
	Env  []string
	Logf func(format string, args ...any)
	// Run ejecuta un programa y devuelve su salida combinada; las pruebas lo
	// reemplazan. Por defecto, exec.
	Run func(ctx context.Context, name string, args, env []string) ([]byte, error)
	// Timeout acota la preparación entera (por defecto 30 min).
	Timeout time.Duration
}

// Env es el Python incluido.
type Env struct {
	cfg Config
	key string

	mu      sync.Mutex
	st      Status
	usable  string // carpeta del entorno al que apuntan los guiones
	running bool
	// cleared dice si ya se quitó la marca de cuarentena en este arranque.
	cleared bool
	done    chan struct{}
}

// readyMark se escribe al final de una preparación correcta.
type readyMark struct {
	Key     string    `json:"key"`
	Python  string    `json:"python"`
	Created time.Time `json:"created"`
}

// Key identifica el entorno de esta versión del motor: si cambian Python, las
// bibliotecas o la forma de la carpeta, se rehace.
func Key() string {
	h := sha256.New()
	fmt.Fprintf(h, "%s\n%s\n", layout, Python)
	h.Write(requirements)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// New mira lo que hay en Dir: si el entorno de esta versión está listo, queda
// listo; si hay uno de otra versión, se usa mientras se prepara el nuevo.
// Borra los entornos que ya no sirven y escribe los guiones de bin/.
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
	e := &Env{cfg: cfg, key: Key(), st: Status{State: StateUnavailable, Steps: len(phases)}}
	if cfg.UV == "" || cfg.Dir == "" {
		return e
	}
	e.st.State = StateMissing
	envs := filepath.Join(cfg.Dir, "envs")
	entries, _ := os.ReadDir(envs)
	var fallback string
	var fallbackMark readyMark
	for _, de := range entries {
		dir := filepath.Join(envs, de.Name())
		m, ok := readMark(dir)
		switch {
		case de.Name() == e.key && ok && m.Key == e.key:
			e.usable, e.st.Version = dir, m.Python
			e.st.State, e.st.Usable = StateReady, true
		case ok && de.IsDir() && de.Name() != e.key && (fallback == "" || m.Created.After(fallbackMark.Created)):
			fallback, fallbackMark = dir, m
		}
	}
	if e.usable == "" && fallback != "" {
		e.usable, e.st.Version, e.st.Usable = fallback, fallbackMark.Python, true
	}
	// Al arrancar nadie usa los entornos: se borra lo que no sea el usable ni
	// el de esta versión (a medias se rehace igual).
	for _, de := range entries {
		dir := filepath.Join(envs, de.Name())
		if dir != e.usable && de.Name() != e.key {
			os.RemoveAll(dir)
		}
	}
	if err := e.writeShims(); err != nil {
		cfg.Logf("pyenv: writing bin: %v", err)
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

// Status devuelve el estado actual. Un Env nil no está disponible.
func (e *Env) Status() Status {
	if e == nil {
		return Status{State: StateUnavailable, Steps: len(phases)}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.st
}

// Available dice si hay uv para preparar el entorno.
func (e *Env) Available() bool { return e != nil && e.cfg.UV != "" && e.cfg.Dir != "" }

// BinDir es la carpeta que va primero en el PATH de comandos y servidores
// MCP; vacía si no hay entorno.
func (e *Env) BinDir() string {
	if !e.Available() {
		return ""
	}
	return filepath.Join(e.cfg.Dir, "bin")
}

// Vars son las variables para uv y uvx en los comandos y servidores MCP: sus
// descargas, Pythons y herramientas quedan en la carpeta del entorno (se
// borran al desinstalar), y uv nunca ejecuta un Python del sistema (en macOS,
// /usr/bin/python3 sin herramientas de desarrollo abre un diálogo).
func (e *Env) Vars() []string {
	if !e.Available() {
		return nil
	}
	d := e.cfg.Dir
	return []string{
		"UV_CACHE_DIR=" + filepath.Join(d, "cache"),
		"UV_PYTHON_INSTALL_DIR=" + filepath.Join(d, "python"),
		"UV_TOOL_DIR=" + filepath.Join(d, "tools"),
		"UV_TOOL_BIN_DIR=" + filepath.Join(d, "tools", "bin"),
		"UV_PYTHON_PREFERENCE=only-managed",
	}
}

// Start empieza a preparar el entorno en segundo plano si hace falta. ctx
// es la vida del motor: al cancelarlo se corta la preparación.
func (e *Env) Start(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.Available() {
		return
	}
	// Lo que se escribió con la marca de cuarentena (un motor anterior, hijo
	// de Chrome, o lanzado sin launchd) no se puede ejecutar: Python, las
	// bibliotecas y las herramientas de uvx de su caché (ADR-0032). Se limpia
	// en cada arranque, antes de que comandos o servidores MCP lo usen.
	if !e.cleared {
		e.cleared = true
		if n, err := clearQuarantine(e.cfg.Dir); err != nil {
			e.cfg.Logf("pyenv: cannot clear the quarantine mark: %v", err)
		} else if n > 0 {
			e.cfg.Logf("pyenv: cleared the quarantine mark from %d files", n)
		}
	}
	if e.running || e.st.State == StateReady {
		return
	}
	e.startLocked(ctx)
}

// Repair rehace el entorno de esta versión desde cero (la caché de uv se
// conserva: sin red sirve si ya se había descargado). Si ya se está
// preparando no hace nada.
func (e *Env) Repair(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.Available() {
		return errors.New("this installation has no bundled Python")
	}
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
	e.st.Error, e.st.Network, e.st.Detail = "", false, ""
	// Reparar rehace la carpeta de esta versión: python3 deja de apuntar a
	// ella mientras tanto (el entorno de otra versión sí sigue en uso).
	if e.usable == filepath.Join(e.cfg.Dir, "envs", e.key) {
		e.usable, e.st.Usable, e.st.Version = "", false, ""
	}
	if err := e.writeShimsLocked(); err != nil {
		e.cfg.Logf("pyenv: writing bin: %v", err)
	}
	go e.prepare(ctx, e.done)
}

// Wait espera a que termine la preparación en curso, si la hay.
func (e *Env) Wait() {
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
	e.cfg.Logf("pyenv: preparing Python %s with %d packages", Python, len(Libraries))
	version, err := e.build(ctx)
	e.mu.Lock()
	defer e.mu.Unlock()
	e.running = false
	if err != nil {
		var fe *failure
		if !errors.As(err, &fe) {
			fe = &failure{msg: err.Error()}
		}
		e.st.State, e.st.Error, e.st.Network, e.st.Detail = StateError, fe.msg, fe.network, fe.detail
		e.st.Phase, e.st.Step = "", 0
		// %q: la salida de uv puede llevar rutas; el informe para soporte
		// borra lo citado (ADR-0030).
		e.cfg.Logf("pyenv: error: %s: %q", fe.msg, fe.detail)
	} else {
		e.usable = filepath.Join(e.cfg.Dir, "envs", e.key)
		e.st = Status{State: StateReady, Steps: len(phases), Usable: true, Version: version}
		e.cfg.Logf("pyenv: Python %s ready in %s", version, time.Since(start).Round(time.Second))
	}
	if err := e.writeShimsLocked(); err != nil {
		e.cfg.Logf("pyenv: writing bin: %v", err)
	}
}

// failure es un fallo de la preparación con un texto para la IA y el panel.
type failure struct {
	msg     string
	network bool
	detail  string
}

func (f *failure) Error() string { return f.msg }

// networkPattern reconoce en la salida de uv un fallo de red.
var networkPattern = regexp.MustCompile(`(?i)dns error|failed to lookup address|error sending request|connection (refused|reset|closed)|tcp connect error|network is unreachable|timed out|failed to download|failed to fetch|could not connect|no route to host|offline`)

func (e *Env) build(ctx context.Context) (string, error) {
	dir := filepath.Join(e.cfg.Dir, "envs", e.key)
	if err := os.RemoveAll(dir); err != nil {
		return "", fmt.Errorf("cannot clear the previous attempt: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", fmt.Errorf("cannot create the environment folder: %w", err)
	}
	env := append(append(append([]string{}, e.cfg.Env...), e.Vars()...),
		// La preparación no lee la configuración de uv del usuario: así es
		// reproducible.
		"UV_NO_CONFIG=1", "UV_NO_PROGRESS=1", "NO_COLOR=1")
	uv := func(phase Phase, args ...string) error {
		e.setPhase(phase)
		out, err := e.cfg.Run(ctx, e.cfg.UV, args, env)
		if err == nil {
			// Lo que uv acaba de escribir (o un Python de un intento anterior)
			// no puede llevar la marca de cuarentena: macOS lo mataría.
			if n, qerr := clearQuarantine(e.cfg.Dir); qerr != nil {
				e.cfg.Logf("pyenv: cannot clear the quarantine mark: %v", qerr)
			} else if n > 0 {
				e.cfg.Logf("pyenv: cleared the quarantine mark from %d files", n)
			}
			return nil
		}
		return failed(ctx, phase, out, err)
	}
	if err := uv(PhasePython, "python", "install", Python); err != nil {
		return "", err
	}
	if err := uv(PhaseVenv, "venv", "--seed", "--python", Python, dir); err != nil {
		return "", err
	}
	req := filepath.Join(dir, "requirements.txt")
	if err := os.WriteFile(req, requirements, 0o644); err != nil {
		return "", fmt.Errorf("cannot write the package list: %w", err)
	}
	py := venvPython(dir)
	if err := uv(PhasePackages, "pip", "install", "--python", py, "--require-hashes", "--only-binary", ":all:", "-r", req); err != nil {
		return "", err
	}
	e.setPhase(PhaseCheck)
	out, err := e.cfg.Run(ctx, py, []string{"-c", checkScript()}, env)
	if err != nil {
		return "", failed(ctx, PhaseCheck, out, err)
	}
	version := strings.TrimSpace(string(out))
	if i := strings.LastIndexByte(version, '\n'); i >= 0 {
		version = strings.TrimSpace(version[i+1:])
	}
	b, _ := json.Marshal(readyMark{Key: e.key, Python: version, Created: time.Now().UTC()})
	tmp := filepath.Join(dir, ".ready.json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return "", fmt.Errorf("cannot mark the environment ready: %w", err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, "ready.json")); err != nil {
		return "", fmt.Errorf("cannot mark the environment ready: %w", err)
	}
	return version, nil
}

// checkScript importa cada biblioteca e imprime la versión de Python.
func checkScript() string {
	mods := make([]string, len(Libraries))
	for i, l := range Libraries {
		mods[i] = l.Import
	}
	return "import platform, " + strings.Join(mods, ", ") + "\nprint(platform.python_version())"
}

func failed(ctx context.Context, phase Phase, out []byte, err error) error {
	detail := tail(string(out), 1500)
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return &failure{msg: "the preparation took too long", network: true, detail: detail}
		}
		return &failure{msg: "the preparation was interrupted (the engine stopped); it continues on the next start", detail: detail}
	}
	what := map[Phase]string{
		PhasePython:   "downloading Python",
		PhaseVenv:     "creating the environment",
		PhasePackages: "installing the libraries",
		PhaseCheck:    "checking the libraries",
	}[phase]
	if networkPattern.MatchString(detail) {
		return &failure{msg: "no internet connection while " + what, network: true, detail: detail}
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return &failure{msg: fmt.Sprintf("failed while %s (exit code %d)", what, ee.ExitCode()), detail: detail}
	}
	return &failure{msg: "failed while " + what, detail: strings.TrimSpace(detail + "\n" + err.Error())}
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

// UVNextTo busca uv junto al ejecutable dado (la instalación lo pone al lado
// de agentd). Vacío si no está.
func UVNextTo(executable string) string {
	p := filepath.Join(filepath.Dir(executable), uvName)
	if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
		return p
	}
	return ""
}

// notReadyText es lo que imprime python3 mientras no hay entorno usable.
func (e *Env) notReadyText() string {
	switch e.st.State {
	case StateError:
		return "agent-helper: the bundled Python is not available: " + e.st.Error +
			". Ask the user to open Help in the Agent Helper side panel and press Repair under Python."
	default:
		return "agent-helper: the bundled Python is still being installed (the first time takes a few minutes). Wait a minute and try again; the user can follow it in Help in the Agent Helper side panel."
	}
}

func (e *Env) writeShims() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.writeShimsLocked()
}

// writeShimsLocked escribe bin/: uv y uvx siempre; python3, python, pip y
// pip3 al entorno usable o, si no lo hay, al aviso.
func (e *Env) writeShimsLocked() error {
	bin := filepath.Join(e.cfg.Dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	uvDir := filepath.Dir(e.cfg.UV)
	shims := map[string]shim{
		"uv":  {target: e.cfg.UV},
		"uvx": {target: filepath.Join(uvDir, uvxName)},
	}
	if e.usable != "" {
		py := venvPython(e.usable)
		for _, n := range []string{"python3", "python"} {
			shims[n] = shim{target: py}
		}
		for _, n := range []string{"pip3", "pip"} {
			shims[n] = shim{target: py, args: []string{"-m", "pip"}}
		}
	} else {
		msg := e.notReadyText()
		for _, n := range []string{"python3", "python", "pip3", "pip"} {
			shims[n] = shim{message: msg}
		}
	}
	for name, s := range shims {
		if err := writeShim(bin, name, s); err != nil {
			return err
		}
	}
	return nil
}

// shim es un programa de bin/: reenvía a target (con args delante) o, sin
// target, imprime message y sale con 1.
type shim struct {
	target  string
	args    []string
	message string
}

func writeShim(dir, name string, s shim) error {
	path := filepath.Join(dir, shimFile(name))
	tmp := filepath.Join(dir, "."+shimFile(name)+".tmp")
	if err := os.WriteFile(tmp, []byte(shimText(s)), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Package command expone run_command: un comando de terminal tal cual, por
// la shell del usuario (ADR-0021). Cada comando empieza en la carpeta del
// proyecto, o en su cwd: la terminal no guarda estado entre llamadas
// (TASK-051). Timeout, cancelación que mata el árbol de procesos y salida
// completa guardada fuera del proyecto, que read_more (y su alias oculto
// read_command_output) lee por líneas.
//
// Seguridad: un comando no tiene los límites de raíz de las operaciones de
// archivos; puede leer o cambiar todo lo que el usuario puede. La protección
// es la aprobación del usuario (la decide el motor, no este paquete) y un
// entorno sin variables con forma de secreto.
package command

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Nombres de las herramientas.
const (
	Tool     = "run_command"
	ReadTool = "read_command_output"
)

// Límites, verificados en el motor. El modelo no puede ampliarlos.
const (
	DefaultTimeout   = 120 * time.Second
	MaxTimeout       = 600 * time.Second
	MaxCommandBytes  = 64 << 10
	MaxStoredBytes   = 16 << 20
	MaxLineBytes     = 500 // por línea en el resultado
	HeadLines        = 40
	HeadBytes        = 4 << 10
	TailLines        = 150
	TailBytes        = 12 << 10
	ReadLines        = 400 // por lectura de una salida guardada
	ReadBytes        = 48 << 10
	ReadLineBytes    = 2000
	KeepOutputs      = 50 // salidas guardadas por proyecto; las más viejas se borran
	defaultKillWait  = 2 * time.Second
	outputIDPrefix   = "c"
	outputIDTimeForm = "20060102-150405"
)

// ErrInterrupted envuelve la cancelación del contexto cuando el comando se
// detuvo a medias: el proceso ya está muerto y la salida parcial viene en el
// resultado.
var ErrInterrupted = errors.New("command interrupted")

// Kind clasifica los errores de la herramienta.
type Kind string

const (
	KindInvalid  Kind = "invalid"
	KindNotFound Kind = "not_found"
	KindIO       Kind = "io"
)

// Error es un error de herramienta, en inglés para el modelo.
type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

func errf(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Config configura un Runner.
type Config struct {
	// Workdir es el directorio de trabajo de la ejecución: donde corre cada
	// comando sin cwd y la base de las carpetas que se muestran. Absoluto.
	Workdir string
	// Home es la carpeta personal, para mostrar rutas como ~/… y resolver
	// cwd "~". Vacío = os.UserHomeDir().
	Home string
	// OutputDir guarda las salidas completas: carpeta del motor propia de un
	// proyecto, fuera de sus raíces.
	OutputDir string
	// Shell ejecuta los comandos con "-c". Vacío: $SHELL del entorno si es
	// una shell POSIX conocida; si no, /bin/zsh o /bin/sh.
	Shell string
	// Login añade -l: la shell lee el perfil del usuario (PATH de Homebrew,
	// etc.). El motor lo lanza Chrome con un entorno mínimo; en una terminal
	// el usuario tendría ese perfil.
	Login bool
	// Env es el entorno de partida (por defecto os.Environ()). Siempre se
	// filtra con FilterEnv.
	Env []string
	// PathFirst son carpetas que van al principio del PATH (el Python
	// incluido, ADR-0031). Se anteponen dentro del guion, después de que la
	// shell lea el perfil: en macOS, path_helper de /etc/zprofile reordena el
	// PATH y las dejaría detrás de /usr/bin.
	PathFirst []string
	// Procs guarda los procesos en segundo plano de todo el motor
	// (TASK-054); RunID es la tarea dueña de los que lance este Runner.
	// Sin Procs, run_command con background da un error.
	Procs *Procs
	RunID string
	Now   func() time.Time
}

// Runner ejecuta comandos, uno a la vez.
type Runner struct {
	cfg   Config
	env   []string
	shell string
	mu    sync.Mutex

	// Ajustables en pruebas.
	killWait  time.Duration
	maxStored int64
}

// New valida la configuración y prepara el entorno filtrado.
func New(cfg Config) (*Runner, error) {
	if cfg.Workdir == "" || !filepath.IsAbs(cfg.Workdir) {
		return nil, errors.New("command: Workdir must be an absolute path")
	}
	if cfg.OutputDir == "" || !filepath.IsAbs(cfg.OutputDir) {
		return nil, errors.New("command: OutputDir must be an absolute path")
	}
	if cfg.Env == nil {
		cfg.Env = os.Environ()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Home == "" {
		cfg.Home, _ = os.UserHomeDir()
	}
	// Rutas resueltas: así una carpeta se puede mostrar relativa (en macOS,
	// /tmp es /private/tmp).
	cfg.Workdir = resolved(cfg.Workdir)
	if cfg.Home != "" {
		cfg.Home = resolved(cfg.Home)
	}
	env := FilterEnv(cfg.Env)
	shell := cfg.Shell
	if shell == "" {
		shell = pickShell(env)
	}
	if !filepath.IsAbs(shell) {
		return nil, fmt.Errorf("command: shell %q must be an absolute path", shell)
	}
	// Sin terminal: que nada espere a un paginador.
	env = setEnv(env, "PAGER", "cat")
	env = setEnv(env, "GIT_PAGER", "cat")
	return &Runner{cfg: cfg, env: env, shell: shell, killWait: defaultKillWait, maxStored: MaxStoredBytes}, nil
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// UserShell es la shell con la que ejecuta run_command: la shell POSIX del
// usuario en macOS y Linux, PowerShell en Windows (ADR-0052).
func UserShell(env []string) string { return pickShell(env) }

// ServerShell es la shell con la que se lanzan los servidores MCP; vacía si
// en ese sistema se lanzan directamente, sin shell (Windows).
func ServerShell(env []string) string { return serverShell(env) }

// Args son los argumentos de run_command.
type Args struct {
	Command        string `json:"command"`
	Cwd            string `json:"cwd"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	// Background deja el comando corriendo (TASK-054): Run vuelve tras
	// WaitSeconds (o antes, si termina) con el process_id.
	// WaitSeconds nil = DefaultStartWait; 0 = volver enseguida.
	Background  bool `json:"background"`
	WaitSeconds *int `json:"wait_seconds"`
}

// Plan es una llamada validada, lista para aprobar. Se guarda con la acción;
// Run completa los campos de después.
type Plan struct {
	Command        string `json:"command"`
	Dir            string `json:"dir"` // absoluta
	ShownDir       string `json:"shown_dir"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	// Background: queda corriendo; WaitSeconds es la espera antes de
	// devolver la primera salida (TASK-054). Sin tiempo límite: vive hasta
	// que termine, la IA o el usuario lo detengan o termine la tarea.
	Background  bool `json:"background,omitempty"`
	WaitSeconds int  `json:"wait_seconds,omitempty"`
	// Rule es la regla de confianza que lo aprobó sin preguntar (TASK-053):
	// el comando o prefijo permitido, su tipo y su alcance ("run" o
	// "chat"; "project" en los planes de antes de TASK-068). Vacío si no la hubo.
	Rule      string `json:"rule,omitempty"`
	RuleMatch string `json:"rule_match,omitempty"`
	RuleScope string `json:"rule_scope,omitempty"`

	// Después de ejecutar. ExitCode es nil si venció o se detuvo, o si
	// sigue en segundo plano (ProcessID).
	ProcessID  string `json:"process_id,omitempty"`
	OutputID   string `json:"output_id,omitempty"`
	ExitCode   *int   `json:"exit_code,omitempty"`
	TimedOut   bool   `json:"timed_out,omitempty"`
	DurationMS int64  `json:"duration_ms,omitempty"`
}

// Result son los datos del comando ejecutado para el resultado de la IA.
func (p *Plan) Result() *tools.CommandResult {
	return &tools.CommandResult{ExitCode: p.ExitCode, TimedOut: p.TimedOut, DurationMS: p.DurationMS, Cwd: p.ShownDir, OutputID: p.OutputID, ProcessID: p.ProcessID}
}

// Prepare valida los argumentos y resuelve la carpeta: cwd relativa a la
// carpeta del proyecto, absoluta o ~/…; sin cwd, la carpeta del proyecto.
func (r *Runner) Prepare(a Args) (*Plan, error) {
	if strings.TrimSpace(a.Command) == "" {
		return nil, errf(KindInvalid, "command is empty")
	}
	if len(a.Command) > MaxCommandBytes {
		return nil, errf(KindInvalid, "command is longer than %d bytes; write long content to a file with apply_patch first", MaxCommandBytes)
	}
	if strings.ContainsRune(a.Command, 0) {
		return nil, errf(KindInvalid, "command contains a NUL byte")
	}
	timeout := DefaultTimeout
	if a.TimeoutSeconds != 0 {
		timeout = time.Duration(a.TimeoutSeconds) * time.Second
	}
	if timeout <= 0 || timeout > MaxTimeout {
		return nil, errf(KindInvalid, "timeout_seconds must be between 1 and %d", int(MaxTimeout/time.Second))
	}
	dir, err := r.resolveDir(a.Cwd, r.cfg.Workdir)
	if err != nil {
		return nil, err
	}
	if a.Background {
		wait := DefaultStartWait
		if a.WaitSeconds != nil {
			wait = time.Duration(*a.WaitSeconds) * time.Second
		}
		if wait < 0 || wait > MaxWait {
			return nil, errf(KindInvalid, "wait_seconds must be between 0 and %d", int(MaxWait/time.Second))
		}
		return &Plan{Command: a.Command, Dir: dir, ShownDir: r.Shown(dir), Background: true, WaitSeconds: int(wait / time.Second)}, nil
	}
	return &Plan{Command: a.Command, Dir: dir, ShownDir: r.Shown(dir), TimeoutSeconds: int(timeout / time.Second)}, nil
}

func (r *Runner) resolveDir(cwd, cur string) (string, error) {
	var dir string
	switch {
	case cwd == "" || cwd == ".":
		dir = cur
	case cwd == "~" || strings.HasPrefix(cwd, "~/"):
		if r.cfg.Home == "" {
			return "", errf(KindNotFound, "the home folder is unknown")
		}
		dir = filepath.Join(r.cfg.Home, cwd[1:])
	case filepath.IsAbs(cwd):
		dir = filepath.Clean(cwd)
	default:
		dir = filepath.Join(cur, cwd)
	}
	fi, err := os.Stat(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", errf(KindNotFound, "folder %s does not exist", r.Shown(dir))
		}
		return "", errf(KindIO, "cannot use folder %s", r.Shown(dir))
	}
	if !fi.IsDir() {
		return "", errf(KindInvalid, "%s is not a folder", r.Shown(dir))
	}
	return dir, nil
}

// Shown es como se muestra una carpeta: relativa al directorio de trabajo si
// está dentro, con ~ si está en la carpeta personal, si no absoluta.
func (r *Runner) Shown(dir string) string {
	for _, base := range []struct{ path, prefix string }{{r.cfg.Workdir, ""}, {r.cfg.Home, "~"}} {
		if base.path == "" {
			continue
		}
		rel, err := filepath.Rel(base.path, dir)
		// En Windows el separador es "\\": comparar con "../" dejaría pasar
		// una carpeta de fuera (TASK-043).
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		switch {
		case base.prefix == "":
			return filepath.ToSlash(rel)
		case rel == ".":
			return "~"
		default:
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return dir
}

// Run ejecuta el plan y espera a que termine, venza el timeout o se cancele
// ctx. Completa OutputID, ExitCode, TimedOut y DurationMS. Si ctx se cancela,
// mata el árbol y devuelve la salida parcial con un error que envuelve
// ErrInterrupted y ctx.Err().
func (r *Runner) Run(ctx context.Context, p *Plan) (tools.Output, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if fi, err := os.Stat(p.Dir); err != nil || !fi.IsDir() {
		return tools.Output{}, errf(KindNotFound, "folder %s does not exist anymore", p.ShownDir)
	}
	if p.Background {
		return r.runBackground(ctx, p)
	}
	id, f, err := r.newOutput()
	if err != nil {
		return tools.Output{}, err
	}
	c := newCapture(f, r.maxStored)
	res, runErr := r.execute(ctx, p, c, id)
	closeErr := f.Close()
	r.prune(id)
	if runErr != nil {
		return tools.Output{}, runErr
	}
	if c.writeErr != nil || closeErr != nil {
		return tools.Output{}, errf(KindIO, "could not store the command output")
	}
	p.OutputID, p.TimedOut, p.DurationMS = id, res.timedOut, res.duration.Milliseconds()
	if !res.timedOut && !res.interrupted {
		code := res.exitCode
		p.ExitCode = &code
	}
	text, more, truncated := format(p, res, c)
	out := tools.Output{Text: text, Truncated: truncated, More: more, Command: p.Result()}
	if res.interrupted {
		return out, fmt.Errorf("%w: %w", ErrInterrupted, ctx.Err())
	}
	return out, nil
}

type result struct {
	exitCode    int
	timedOut    bool
	interrupted bool
	duration    time.Duration
}

// start lanza el plan en un grupo de procesos propio, con la salida (y los
// errores) en una tubería. Quien llama lee pr y espera a cmd.
func (r *Runner) start(p *Plan, outputID string) (*exec.Cmd, *os.File, func(), error) {
	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, nil, nil, errf(KindIO, "could not start the command")
	}
	args, cleanup, err := r.shellArgs(p.Command, outputID)
	if err != nil {
		pr.Close()
		pw.Close()
		return nil, nil, nil, err
	}
	cmd := exec.Command(r.shell, args...)
	cmd.Dir = p.Dir
	cmd.Env = setEnv(r.env, "PWD", p.Dir)
	cmd.Stdout = pw // *os.File: el hijo escribe directo, sin goroutines de exec
	cmd.Stderr = pw
	// Stdin queda vacío: un comando que pida datos recibe fin de archivo.
	newProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		cleanup()
		return nil, nil, nil, errf(KindIO, "could not start the shell: %s", sanitizeStartErr(err))
	}
	// El grupo (o el Job Object de Windows) se completa con el proceso ya
	// creado: así mueren también sus hijos.
	afterStart(cmd)
	pw.Close()
	return cmd, pr, cleanup, nil
}

func (r *Runner) execute(ctx context.Context, p *Plan, c *capture, outputID string) (result, error) {
	start := r.cfg.Now()
	cmd, pr, cleanup, err := r.start(p, outputID)
	if err != nil {
		return result{}, err
	}
	defer cleanup()

	readDone := make(chan struct{})
	go func() {
		c.readFrom(pr)
		close(readDone)
	}()
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()

	timer := time.NewTimer(time.Duration(p.TimeoutSeconds) * time.Second)
	defer timer.Stop()
	var res result
	select {
	case <-waitDone:
	case <-timer.C:
		res.timedOut = true
		r.stop(cmd, waitDone)
	case <-ctx.Done():
		res.interrupted = true
		r.stop(cmd, waitDone)
	}
	res.duration = r.cfg.Now().Sub(start)
	// El líder terminó; matar lo que quede del grupo (procesos en segundo
	// plano) para que nadie retenga la tubería.
	killGroup(cmd)
	select {
	case <-readDone:
	case <-time.After(r.killWait):
		// Un nieto que salió del grupo (setsid) aún tiene la tubería: se
		// deja de leer.
		pr.Close()
		<-readDone
	}
	pr.Close()
	c.finish()
	res.exitCode = cmd.ProcessState.ExitCode()
	return res, nil
}

// stop interrumpe el grupo, espera un poco a que limpie y luego lo mata.
// Vuelve cuando el líder terminó.
func (r *Runner) stop(cmd *exec.Cmd, waitDone <-chan error) {
	interruptGroup(cmd)
	select {
	case <-waitDone:
		return
	case <-time.After(r.killWait):
	}
	killGroup(cmd)
	<-waitDone
}

func sanitizeStartErr(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	var ee *exec.Error
	if errors.As(err, &ee) {
		return ee.Err.Error()
	}
	return "start failed"
}

// --- salidas guardadas -------------------------------------------------------

// IsOutputID indica si id tiene la forma de una salida guardada de un
// comando (read_more distingue así las salidas de los resultados).
func IsOutputID(id string) bool { return outputIDPattern.MatchString(id) }

var outputIDPattern = regexp.MustCompile(`^c[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

func (r *Runner) newOutput() (string, *os.File, error) {
	if err := os.MkdirAll(r.cfg.OutputDir, 0o700); err != nil {
		return "", nil, errf(KindIO, "could not create the output folder")
	}
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", nil, errf(KindIO, "could not create an output id")
	}
	id := outputIDPrefix + r.cfg.Now().UTC().Format(outputIDTimeForm) + "-" + hex.EncodeToString(rnd[:])
	f, err := os.OpenFile(filepath.Join(r.cfg.OutputDir, id+".log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", nil, errf(KindIO, "could not create the output file")
	}
	return id, f, nil
}

// prune deja las KeepOutputs salidas más recientes (los ids ordenan por
// fecha). Nunca borra keep.
func (r *Runner) prune(keep string) {
	entries, err := os.ReadDir(r.cfg.OutputDir)
	if err != nil {
		return
	}
	var ids []string
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".log")
		if ok && e.Type().IsRegular() && outputIDPattern.MatchString(id) {
			ids = append(ids, id)
		}
	}
	// os.ReadDir devuelve los nombres ordenados.
	live := r.cfg.Procs.liveOutputs()
	for i := 0; i < len(ids)-KeepOutputs; i++ {
		if ids[i] != keep && !live[ids[i]] {
			os.Remove(filepath.Join(r.cfg.OutputDir, ids[i]+".log"))
		}
	}
	r.pruneScripts(entries, keep, live)
}

// pruneScripts borra los guiones de comandos que dejó un motor muerto (en
// Windows cada comando escribe el suyo; su dueño lo borra al terminar).
func (r *Runner) pruneScripts(entries []os.DirEntry, keep string, live map[string]bool) {
	if scriptExt == "" {
		return
	}
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), scriptExt)
		if !ok || !e.Type().IsRegular() || !outputIDPattern.MatchString(id) || id == keep || live[id] {
			continue
		}
		if info, err := e.Info(); err == nil && r.cfg.Now().Sub(info.ModTime()) > staleScript {
			os.Remove(filepath.Join(r.cfg.OutputDir, e.Name()))
		}
	}
}

// staleScript: un guion más viejo que esto ya no puede ser de un comando en
// marcha (el límite de un comando es MaxTimeout).
const staleScript = 2 * MaxTimeout

// --- registro ------------------------------------------------------------------

// Definitions devuelve run_command y read_command_output (alias oculto: la IA
// lee las salidas con read_more, que registra el bucle). run sirve cuando el
// motor no intercepta run_command para pedir aprobación (pruebas y
// herramientas propias); en la app, el runner lo intercepta. Las
// descripciones están en inglés porque las leen los modelos.
func (r *Runner) Definitions(run tools.Handler) []tools.Definition {
	return []tools.Definition{
		{
			Name:  Tool,
			Brief: "Run a command in the user's shell (build, tests, git, linters); it starts in the project folder or cwd. Check exit_code and timed_out. background: true for a server or watcher.",
			Description: "Run a terminal command on the user's computer with their shell: pipes, redirections and && work. Every command starts in the project folder (or cwd). " +
				"Stdin is empty: avoid interactive commands. The result has exit_code (or timed_out), duration_ms, cwd and the output; long output keeps its first and last lines and \"more\" reads the rest. " +
				"background: true keeps a server or watcher running: you get process_id and the output of its first wait_seconds (default 5); it runs until process_stop or the end of the task.",
			Params: &tools.Schema{Type: "object", Required: []string{"command"}, Properties: map[string]*tools.Schema{
				"command":         {Type: "string", Description: "The command, exactly as typed in a terminal.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxCommandBytes)},
				"cwd":             {Type: "string", Description: "Folder to run in: relative to the project folder, absolute, or ~/… Default: the project folder.", MaxLength: tools.Ptr(4096)},
				"timeout_seconds": {Type: "integer", Description: "Kill the command after this many seconds. Default 120.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxTimeout / time.Second))},
				"background":      {Type: "boolean", Description: "Keep it running in the background (no timeout)."},
				"wait_seconds":    {Type: "integer", Description: "With background: seconds to wait for its first output. Default 5.", Minimum: tools.Ptr(0.0), Maximum: tools.Ptr(float64(MaxWait / time.Second))},
			}},
			SideEffects: true,
			Class:       tools.ClassCommand,
			Run:         run,
		},
		{
			Name:        ReadTool,
			Hidden:      true,
			Description: "Read lines of the full output of an earlier run_command, as numbered lines; at most 400 lines per call.",
			Params: &tools.Schema{Type: "object", Required: []string{"output_id"}, Properties: map[string]*tools.Schema{
				"output_id":  {Type: "string", Description: "The output_id shown by run_command.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
				"start_line": {Type: "integer", Description: "First line to return (1-based). Default 1.", Minimum: tools.Ptr(1.0)},
				"end_line":   {Type: "integer", Description: "Last line to return, inclusive.", Minimum: tools.Ptr(1.0)},
			}},
			Run: tools.Typed(r.ReadOutput),
		},
		{
			Name:        ProcessReadTool,
			Description: "New output of a background process and whether it still runs.",
			Params: &tools.Schema{Type: "object", Required: []string{"process_id"}, Properties: map[string]*tools.Schema{
				"process_id":   {Type: "string", Description: "The process_id from run_command.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(16)},
				"start_line":   {Type: "integer", Description: "Read from this line instead of the new output.", Minimum: tools.Ptr(1.0)},
				"wait_seconds": {Type: "integer", Description: "First wait up to this many seconds for it to end.", Minimum: tools.Ptr(0.0), Maximum: tools.Ptr(float64(MaxWait / time.Second))},
			}},
			Run: tools.Typed(r.ReadProcess),
		},
		{
			Name:        ProcessStopTool,
			Description: "Stop a background process and its children.",
			Params: &tools.Schema{Type: "object", Required: []string{"process_id"}, Properties: map[string]*tools.Schema{
				"process_id": {Type: "string", Description: "The process_id from run_command.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(16)},
			}},
			Run: tools.Typed(r.StopProcess),
		},
	}
}

// Execute prepara y ejecuta sin aprobación. Es el manejador directo de
// run_command (ver Definitions).
func (r *Runner) Execute(ctx context.Context, a Args) (tools.Output, error) {
	p, err := r.Prepare(a)
	if err != nil {
		return tools.Output{}, err
	}
	out, err := r.Run(ctx, p)
	if errors.Is(err, ErrInterrupted) {
		return tools.Output{}, ctx.Err()
	}
	return out, err
}

// Register añade las herramientas con el manejador directo de run_command.
func (r *Runner) Register(reg *tools.Registry) error {
	for _, d := range r.Definitions(tools.Typed(r.Execute)) {
		if err := reg.Register(d); err != nil {
			return err
		}
	}
	return nil
}

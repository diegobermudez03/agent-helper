// Package testrun expone la herramienta run_tests: ejecuta comandos de prueba
// de una lista permitida (hoy solo `go test`) dentro de una carpeta
// autorizada, con argumentos estructurados, timeout, salida acotada y
// cancelación que mata el árbol de procesos. La salida completa queda en una
// carpeta del motor (fuera del proyecto) y read_test_output la lee por
// ventanas.
//
// Seguridad (ADR-0006):
//
//   - Sin shell: el motor arma argv; el modelo solo elige campos tipados.
//     Los patrones de paquete empiezan siempre por "." (no pueden ser flags)
//     y se resuelven con el workspace (sin escapes ni secretos).
//   - Las pruebas ejecutan código del proyecto con los permisos del usuario.
//     La carpeta autorizada fija el destino, no es un aislamiento.
//   - El entorno del proceso se filtra con una lista permitida: lo que la
//     prueba imprima vuelve al modelo, así que no hereda tokens ni claves.
package testrun

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Límites, verificados en el motor. El modelo no puede ampliarlos.
const (
	DefaultTimeout = 120 * time.Second
	MaxTimeout     = 600 * time.Second
	MaxPackages    = 20
	MaxPatternLen  = 256
	MaxRunChars    = 256

	MaxStoredBytes = 16 << 20 // salida completa guardada por llamada
	MaxLineBytes   = 500      // por línea en el resultado (resumen y cola)
	TailLines      = 150      // últimas líneas en el resultado
	TailBytes      = 12 << 10
	SummaryLines   = 60 // líneas de fallo en el resultado
	SummaryBytes   = 6 << 10

	ReadLines       = 400 // por llamada a read_test_output
	ReadBytes       = 48 << 10
	ReadLineBytes   = 2000
	KeepOutputs     = 50 // salidas guardadas por proyecto; las más viejas se borran
	defaultKillWait = 2 * time.Second
)

// Kind clasifica los errores de la herramienta.
type Kind string

const (
	KindInvalid  Kind = "invalid"
	KindNotFound Kind = "not_found"
	KindIO       Kind = "io"
)

// Error es un error de herramienta, en inglés para el modelo y sin rutas
// absolutas del equipo.
type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

func errf(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// Dirs resuelve carpetas dentro de las raíces autorizadas.
// *workspace.Workspace lo cumple.
type Dirs interface {
	Dir(p string) (shown, abs string, err error)
}

// Config configura un Tester.
type Config struct {
	// Workspace resuelve la carpeta de trabajo y los paquetes.
	Workspace Dirs
	// OutputDir guarda las salidas completas. Debe ser una carpeta del motor
	// propia de un proyecto, fuera de sus raíces.
	OutputDir string
	// GoBin es el ejecutable de Go. Vacío: se busca "go" en el PATH filtrado.
	GoBin string
	// Env es el entorno de partida (por defecto os.Environ()). Siempre se
	// filtra con FilterEnv.
	Env []string
	Now func() time.Time
}

// Tester ejecuta pruebas. Corre una sola a la vez.
type Tester struct {
	cfg   Config
	env   []string
	goBin string
	mu    sync.Mutex

	// Ajustables en pruebas.
	killWait  time.Duration
	maxStored int64
}

// New valida la configuración y prepara el entorno filtrado.
func New(cfg Config) (*Tester, error) {
	if cfg.Workspace == nil {
		return nil, errors.New("testrun: Workspace is required")
	}
	if cfg.OutputDir == "" || !filepath.IsAbs(cfg.OutputDir) {
		return nil, errors.New("testrun: OutputDir must be an absolute path")
	}
	if cfg.Env == nil {
		cfg.Env = os.Environ()
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	t := &Tester{cfg: cfg, env: FilterEnv(cfg.Env), goBin: cfg.GoBin, killWait: defaultKillWait, maxStored: MaxStoredBytes}
	return t, nil
}

// Args son los argumentos de run_tests.
type Args struct {
	Runner         string   `json:"runner"`
	Dir            string   `json:"dir"`
	Packages       []string `json:"packages"`
	Run            string   `json:"run"`
	Verbose        bool     `json:"verbose"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}

// patternPart valida cada componente de un patrón de paquete.
var patternPart = regexp.MustCompile(`^[A-Za-z0-9_@+][A-Za-z0-9_.@+-]*$`)

// plan es una llamada ya validada.
type plan struct {
	shownDir string
	absDir   string
	argv     []string // sin el ejecutable
	timeout  time.Duration
	verbose  bool
}

func (t *Tester) prepare(a Args) (plan, error) {
	if a.Runner != "" && a.Runner != "go" {
		return plan{}, errf(KindInvalid, "runner %q is not allowed (allowed: go)", a.Runner)
	}
	dir := a.Dir
	if dir == "" {
		dir = "."
	}
	shownDir, absDir, err := t.cfg.Workspace.Dir(dir)
	if err != nil {
		return plan{}, err
	}
	timeout := DefaultTimeout
	if a.TimeoutSeconds != 0 {
		timeout = time.Duration(a.TimeoutSeconds) * time.Second
	}
	if timeout <= 0 || timeout > MaxTimeout {
		return plan{}, errf(KindInvalid, "timeout_seconds must be between 1 and %d", int(MaxTimeout/time.Second))
	}
	pkgs := a.Packages
	if len(pkgs) == 0 {
		pkgs = []string{"./..."}
	}
	if len(pkgs) > MaxPackages {
		return plan{}, errf(KindInvalid, "at most %d packages per call", MaxPackages)
	}
	for _, p := range pkgs {
		rel, err := checkPattern(p)
		if err != nil {
			return plan{}, err
		}
		// Cada paquete debe ser una carpeta autorizada (resuelve symlinks y
		// secretos con las reglas del workspace).
		if _, _, err := t.cfg.Workspace.Dir(path.Join(dir, rel)); err != nil {
			return plan{}, err
		}
	}
	if strings.ContainsAny(a.Run, "\x00\n\r") || len([]rune(a.Run)) > MaxRunChars {
		return plan{}, errf(KindInvalid, "run must be one line of at most %d characters", MaxRunChars)
	}
	// -timeout también para los binarios de prueba: si el motor muere, las
	// pruebas no quedan colgadas para siempre.
	argv := []string{"test", fmt.Sprintf("-timeout=%ds", int(timeout/time.Second))}
	if a.Verbose {
		argv = append(argv, "-v")
	}
	if a.Run != "" {
		argv = append(argv, "-run="+a.Run)
	}
	argv = append(argv, pkgs...)
	return plan{shownDir: shownDir, absDir: absDir, argv: argv, timeout: timeout, verbose: a.Verbose}, nil
}

// checkPattern acepta ".", "./...", "./a/b" y "./a/b/...". Devuelve la
// carpeta relativa que nombra.
func checkPattern(p string) (string, error) {
	bad := func(why string) error {
		return errf(KindInvalid, "package %q: %s; use patterns like ./..., ./internal/foo or ./internal/foo/...", p, why)
	}
	if len(p) > MaxPatternLen {
		return "", bad("too long")
	}
	if p != "." && !strings.HasPrefix(p, "./") {
		return "", bad("must start with ./")
	}
	rel := strings.TrimSuffix(strings.TrimPrefix(p, "."), "/...")
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" {
		return ".", nil
	}
	for _, part := range strings.Split(rel, "/") {
		if !patternPart.MatchString(part) {
			return "", bad("invalid path component " + fmt.Sprintf("%q", part))
		}
	}
	return rel, nil
}

func (t *Tester) goPath() (string, error) {
	if t.goBin != "" {
		return t.goBin, nil
	}
	for _, kv := range t.env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			for _, d := range filepath.SplitList(v) {
				if d == "" || !filepath.IsAbs(d) {
					continue
				}
				cand := filepath.Join(d, "go")
				if fi, err := os.Stat(cand); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
					return cand, nil
				}
			}
		}
	}
	return "", errf(KindNotFound, "the go command was not found in PATH; ask the user to install Go")
}

// RunTests ejecuta la llamada y espera a que termine, venza el timeout o se
// cancele ctx. Si ctx se cancela devuelve ctx.Err() después de matar el
// árbol de procesos.
func (t *Tester) RunTests(ctx context.Context, a Args) (tools.Output, error) {
	p, err := t.prepare(a)
	if err != nil {
		return tools.Output{}, err
	}
	bin, err := t.goPath()
	if err != nil {
		return tools.Output{}, err
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	id, f, err := t.newOutput()
	if err != nil {
		return tools.Output{}, err
	}
	c := newCapture(f, t.maxStored)
	res, runErr := t.execute(ctx, bin, p, c)
	closeErr := f.Close()
	t.prune(id)
	if runErr != nil {
		return tools.Output{}, runErr
	}
	if c.writeErr != nil || closeErr != nil {
		return tools.Output{}, errf(KindIO, "could not store the test output")
	}
	return tools.Output{Text: format(p, id, res, c), Truncated: c.lines > len(c.tailLines()) || c.dropped > 0}, nil
}

type result struct {
	exitCode int
	timedOut bool
	duration time.Duration
}

func (t *Tester) execute(ctx context.Context, bin string, p plan, c *capture) (result, error) {
	pr, pw, err := os.Pipe()
	if err != nil {
		return result{}, errf(KindIO, "could not start the test command")
	}
	cmd := exec.Command(bin, p.argv...)
	cmd.Dir = p.absDir
	cmd.Env = t.env
	cmd.Stdout = pw // *os.File: el hijo escribe directo, sin goroutines de exec
	cmd.Stderr = pw
	newProcessGroup(cmd)
	start := t.cfg.Now()
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return result{}, errf(KindIO, "could not start the test command: %s", sanitizeStartErr(err))
	}
	pw.Close()

	readDone := make(chan struct{})
	go func() {
		c.readFrom(pr)
		close(readDone)
	}()
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()

	timer := time.NewTimer(p.timeout)
	defer timer.Stop()
	var timedOut, cancelled bool
	select {
	case <-waitDone:
	case <-timer.C:
		timedOut = true
		t.stop(cmd, waitDone)
	case <-ctx.Done():
		cancelled = true
		t.stop(cmd, waitDone)
	}
	duration := t.cfg.Now().Sub(start)
	// El líder terminó; matar lo que quede del grupo (procesos en segundo
	// plano que dejaron las pruebas) para que nadie retenga la tubería.
	killGroup(cmd)
	select {
	case <-readDone:
	case <-time.After(t.killWait):
		// Un nieto que salió del grupo (setsid) aún tiene la tubería: se
		// deja de leer.
		pr.Close()
		<-readDone
	}
	pr.Close()
	c.finish()
	if cancelled {
		return result{}, ctx.Err()
	}
	return result{exitCode: cmd.ProcessState.ExitCode(), timedOut: timedOut, duration: duration}, nil
}

// stop interrumpe el grupo, espera un poco a que limpie y luego lo mata.
// Vuelve cuando el líder terminó.
func (t *Tester) stop(cmd *exec.Cmd, waitDone <-chan error) {
	interruptGroup(cmd)
	select {
	case <-waitDone:
		return
	case <-time.After(t.killWait):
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

var outputIDPattern = regexp.MustCompile(`^t[0-9]{8}-[0-9]{6}-[0-9a-f]{8}$`)

func (t *Tester) newOutput() (string, *os.File, error) {
	if err := os.MkdirAll(t.cfg.OutputDir, 0o700); err != nil {
		return "", nil, errf(KindIO, "could not create the output folder")
	}
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", nil, errf(KindIO, "could not create an output id")
	}
	id := "t" + t.cfg.Now().UTC().Format("20060102-150405") + "-" + hex.EncodeToString(rnd[:])
	f, err := os.OpenFile(filepath.Join(t.cfg.OutputDir, id+".log"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", nil, errf(KindIO, "could not create the output file")
	}
	return id, f, nil
}

// prune deja las KeepOutputs salidas más recientes (los ids ordenan por
// fecha). Nunca borra keep.
func (t *Tester) prune(keep string) {
	entries, err := os.ReadDir(t.cfg.OutputDir)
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
	for i := 0; i < len(ids)-KeepOutputs; i++ {
		if ids[i] != keep {
			os.Remove(filepath.Join(t.cfg.OutputDir, ids[i]+".log"))
		}
	}
}

// --- registro ------------------------------------------------------------------

// Register añade run_tests y read_test_output. Las descripciones están en
// inglés porque las leen los modelos.
func (t *Tester) Register(reg *tools.Registry) error {
	defs := []tools.Definition{
		{
			Name: "run_tests",
			Description: "Run the project's Go tests (go test) and wait for the result. Returns the exit code, the failing tests and the last lines of output; " +
				"the full output is stored and can be read with read_test_output. Packages are patterns relative to dir, like ./... or ./internal/foo. " +
				"Use run to select tests by name and keep runs small.",
			Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
				"runner":          {Type: "string", Description: "Test command. Only go is available.", Enum: []string{"go"}},
				"dir":             {Type: "string", Description: "Folder to run in (where go.mod is), relative to the project root. Default: project root.", MaxLength: tools.Ptr(1024)},
				"packages":        {Type: "array", Description: "Package patterns. Default [\"./...\"].", MaxItems: tools.Ptr(MaxPackages), Items: &tools.Schema{Type: "string", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxPatternLen)}},
				"run":             {Type: "string", Description: "Only run tests matching this regular expression (go test -run).", MaxLength: tools.Ptr(MaxRunChars)},
				"verbose":         {Type: "boolean", Description: "Print every test (go test -v). Default false."},
				"timeout_seconds": {Type: "integer", Description: "Kill the tests after this many seconds. Default 120.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxTimeout / time.Second))},
			}},
			Run: tools.Typed(t.RunTests),
		},
		{
			Name:        "read_test_output",
			Description: "Read lines of the full output of an earlier run_tests call, as numbered lines. Returns at most 400 lines per call; when output is truncated it says which start_line to use next.",
			Params: &tools.Schema{Type: "object", Required: []string{"output_id"}, Properties: map[string]*tools.Schema{
				"output_id":  {Type: "string", Description: "The output id shown by run_tests.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(64)},
				"start_line": {Type: "integer", Description: "First line to return (1-based). Default 1.", Minimum: tools.Ptr(1.0)},
				"end_line":   {Type: "integer", Description: "Last line to return, inclusive.", Minimum: tools.Ptr(1.0)},
			}},
			Run: tools.Typed(t.ReadOutput),
		},
	}
	for _, d := range defs {
		if err := reg.Register(d); err != nil {
			return err
		}
	}
	return nil
}

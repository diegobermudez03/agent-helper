// Command agentd es el proceso del motor local. "agentd serve" atiende a la
// app por un socket Unix del usuario (paquete ipc); el resto de comandos son
// un CLI de desarrollo para conducir ejecuciones.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/metrics"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/service"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Códigos de salida.
const (
	exitOK          = 0
	exitFailed      = 1 // ejecución fallida o error del motor
	exitUsage       = 2
	exitNeedsUser   = 3 // espera aprobación, pausada o indeterminada
	exitCancelled   = 4
	exitRunning     = 5 // serve: ya hay un motor en ese directorio
	exitInterrupted = 130
)

const usage = `usage:
  agentd --version
  agentd serve   [--dir <dir>] [--db <file>]
  agentd run     (--folder <dir> | --chat <id>) (--script <file> | --model ollama:<name> | --model manual) [flags] "<task>"
  agentd resume  (--script <file> | --model ollama:<name> | --model manual) [flags] <run-id>
  agentd status  [--db <file>] <run-id>
  agentd cancel  [--db <file>] <run-id>
  agentd resolve [--db <file>] --action <id> --outcome applied|not_applied <run-id>
  agentd stats   [--db <file>] [--chat <id>] [--json]

Run "agentd <command> -h" for the flags of each command.
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := (&app{stdin: os.Stdin, stdout: os.Stdout, stderr: os.Stderr}).main(ctx, os.Args[1:])
	stop()
	os.Exit(code)
}

type app struct {
	stdin          io.Reader
	stdout, stderr io.Writer
	in             *bufio.Reader
}

func (a *app) main(ctx context.Context, args []string) int {
	if len(args) == 0 {
		fmt.Fprint(a.stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "--version", "-version":
		fmt.Fprintf(a.stdout, "agentd %s (protocol %d)\n", version.Engine, protocol.Version)
		return exitOK
	case "serve":
		return a.cmdServe(ctx, args[1:])
	case "run":
		return a.cmdRun(ctx, args[1:])
	case "resume":
		return a.cmdResume(ctx, args[1:])
	case "status":
		return a.cmdStatus(ctx, args[1:])
	case "cancel":
		return a.cmdCancel(ctx, args[1:])
	case "resolve":
		return a.cmdResolve(ctx, args[1:])
	case "stats":
		return a.cmdStats(ctx, args[1:])
	case "-h", "--help", "help":
		fmt.Fprint(a.stdout, usage)
		return exitOK
	case doctext.ChildCommand:
		// Proceso hijo que saca el texto de un documento (no va en la ayuda).
		return doctext.ServeChild(args[1:], a.stdin, a.stdout)
	}
	fmt.Fprintf(a.stderr, "agentd: unknown command %q\n\n%s", args[0], usage)
	return exitUsage
}

// --- flags comunes -----------------------------------------------------------

type common struct {
	db          string
	script      string
	modelSpec   string
	ollamaURL   string
	scriptDelay time.Duration
	approve     string
	home        string
}

func (a *app) flags(name string, c *common, driving bool) *flag.FlagSet {
	fs := flag.NewFlagSet("agentd "+name, flag.ContinueOnError)
	fs.SetOutput(a.stderr)
	fs.StringVar(&c.db, "db", "", "database file (default: <user config dir>/agent-helper/agentd.db)")
	if driving {
		fs.StringVar(&c.home, "home", "", "home folder to protect (only for tests; \"-\" turns the protection off)")
		fs.StringVar(&c.script, "script", "", "scripted model: JSON array of replies")
		fs.StringVar(&c.modelSpec, "model", "", "real model: ollama:<name> (e.g. ollama:qwen3.8:27b), or manual (copy prompts to a web chat and paste replies)")
		fs.StringVar(&c.ollamaURL, "ollama-url", model.DefaultOllamaURL, "Ollama server URL")
		fs.DurationVar(&c.scriptDelay, "script-delay", 0, "simulated model latency per reply")
		fs.StringVar(&c.approve, "approve", "ask", "approval of changes and commands: ask (stdin), yes or no")
	}
	return fs
}

func (c *common) check(driving bool) error {
	if !driving {
		return nil
	}
	if (c.script == "") == (c.modelSpec == "") {
		return errors.New("give exactly one of --script (scripted model) or --model ollama:<name>|manual")
	}
	if c.modelSpec != "" && c.modelSpec != manualSpec {
		if name, ok := strings.CutPrefix(c.modelSpec, "ollama:"); !ok || name == "" {
			return fmt.Errorf("--model must look like ollama:<name> (got %q)", c.modelSpec)
		}
	}
	switch c.approve {
	case "ask", "yes", "no":
		return nil
	}
	return fmt.Errorf("--approve must be ask, yes or no (got %q)", c.approve)
}

// modelFlag reconstruye el flag de modelo para las sugerencias de reanudar.
func (c *common) modelFlag() string {
	if c.modelSpec != "" {
		return "--model " + c.modelSpec
	}
	return "--script " + c.script
}

func defaultDB() (string, error) {
	dir, err := ipc.DefaultDir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, "agentd.db"), nil
}

func (a *app) open(ctx context.Context, c *common) (*store.Store, *run.Runner, error) {
	if c.db == "" {
		db, err := defaultDB()
		if err != nil {
			return nil, nil, err
		}
		c.db = db
	}
	st, err := store.Open(ctx, c.db, store.Options{})
	if err != nil {
		return nil, nil, err
	}
	dataDir, err := filepath.Abs(filepath.Dir(c.db))
	if err != nil {
		st.Close()
		return nil, nil, err
	}
	cfg := run.Config{Store: st, OpenEnv: service.OpenEnv(dataDir, c.home, documentExtractor()), OnEvent: a.printEvent}
	if c.modelSpec == manualSpec {
		cfg.Model = &model.Manual{Exchange: &terminalExchange{a: a}}
	} else if c.modelSpec != "" {
		name, _ := strings.CutPrefix(c.modelSpec, "ollama:")
		cfg.Model = &model.Ollama{Model: name, BaseURL: c.ollamaURL}
	} else if c.script != "" {
		f, err := os.Open(c.script)
		if err != nil {
			st.Close()
			return nil, nil, err
		}
		replies, err := model.LoadScript(f)
		f.Close()
		if err != nil {
			st.Close()
			return nil, nil, err
		}
		cfg.Model = &model.Scripted{Replies: replies, Delay: c.scriptDelay}
	}
	return st, run.New(cfg), nil
}

// manualSpec elige el adaptador manual de texto (TASK-010).
const manualSpec = "manual"

// pasteEnd cierra una respuesta pegada (el texto pegado puede tener líneas
// en blanco, así que no sirve una línea vacía).
const pasteEnd = "END"

// terminalExchange muestra el prompt en la terminal y lee la respuesta pegada
// hasta una línea que sea solo END o hasta el fin de la entrada.
type terminalExchange struct{ a *app }

func (t *terminalExchange) Ask(ctx context.Context, prompt string) (string, error) {
	a := t.a
	fmt.Fprintf(a.stdout, "\n===== COPY THIS INTO YOUR WEB CHAT =====\n%s===== END OF PROMPT =====\n", strings.TrimSuffix(prompt, "\n")+"\n")
	fmt.Fprintf(a.stdout, "Paste the chat's reply, then a line with only %s: \n", pasteEnd)
	type result struct {
		text string
		err  error
	}
	done := make(chan result, 1)
	go func() {
		var b strings.Builder
		got := false
		for {
			line, ok := a.readLine()
			if !ok {
				if !got {
					done <- result{err: model.ErrNoReply}
					return
				}
				break
			}
			if strings.TrimSpace(line) == pasteEnd {
				break
			}
			got = true
			b.WriteString(line)
		}
		done <- result{text: b.String()}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case r := <-done:
		return r.text, r.err
	}
}

func (a *app) fail(err error) int {
	fmt.Fprintf(a.stderr, "agentd: %v\n", err)
	return exitFailed
}

// --- run ---------------------------------------------------------------------

func (a *app) cmdRun(ctx context.Context, args []string) int {
	var c common
	fs := a.flags("run", &c, true)
	var folder string
	fs.StringVar(&folder, "folder", "", "working folder of a new chat (required without --chat)")
	fs.StringVar(&folder, "project", "", "same as --folder (old name)")
	chat := fs.String("chat", "", "existing chat id (default: a new chat in --folder)")
	maxSteps := fs.Int("max-steps", 0, "model steps limit (default 40)")
	maxTime := fs.Duration("max-time", 0, "active time limit (default 15m)")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := c.check(true); err != nil || (folder == "" && *chat == "") || fs.NArg() != 1 {
		if err == nil {
			err = errors.New(`need --folder (or --chat) and exactly one task argument`)
		}
		fmt.Fprintf(a.stderr, "agentd run: %v\n", err)
		return exitUsage
	}
	root := ""
	if folder != "" {
		var err error
		root, err = filepath.Abs(folder)
		if err == nil {
			root, err = filepath.EvalSymlinks(root)
		}
		if err != nil {
			return a.fail(err)
		}
		if info, err := os.Stat(root); err != nil || !info.IsDir() {
			return a.fail(fmt.Errorf("%s is not a folder", folder))
		}
	}

	st, r, err := a.open(ctx, &c)
	if err != nil {
		return a.fail(err)
	}
	defer st.Close()
	var ch store.Chat
	if *chat != "" {
		ch, err = st.GetChat(ctx, *chat)
	} else {
		ch, err = st.CreateChat(ctx, store.NewChat{Title: filepath.Base(root), Transport: "cli", Workdir: root})
	}
	if err != nil {
		return a.fail(err)
	}
	limits := run.Limits{MaxSteps: *maxSteps, MaxActiveMs: maxTime.Milliseconds()}
	created, err := r.Create(ctx, run.StartRequest{ChatID: ch.ID, Workdir: root, Goal: fs.Arg(0), Limits: limits})
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.stdout, "run %s (chat %s %q, db %s)\n", created.ID, ch.ID, ch.Title, c.db)
	return a.drive(ctx, r, created.ID, &c)
}

// --- resume ------------------------------------------------------------------

func (a *app) cmdResume(ctx context.Context, args []string) int {
	var c common
	fs := a.flags("resume", &c, true)
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if err := c.check(true); err != nil || fs.NArg() != 1 {
		if err == nil {
			err = errors.New("need exactly one run id")
		}
		fmt.Fprintf(a.stderr, "agentd resume: %v\n", err)
		return exitUsage
	}
	st, r, err := a.open(ctx, &c)
	if err != nil {
		return a.fail(err)
	}
	defer st.Close()
	return a.drive(ctx, r, fs.Arg(0), &c)
}

// drive avanza la ejecución y atiende las aprobaciones hasta que termina o
// necesita algo que el CLI no puede decidir.
func (a *app) drive(ctx context.Context, r *run.Runner, runID string, c *common) int {
	for {
		got, err := r.Resume(ctx, runID)
		if err != nil {
			if ctx.Err() != nil {
				fmt.Fprintf(a.stdout, "interrupted; progress is saved. Continue with: agentd resume --db %s %s %s\n", c.db, c.modelFlag(), runID)
				return exitInterrupted
			}
			return a.fail(err)
		}
		switch got.State {
		case store.RunCompleted:
			fmt.Fprintf(a.stdout, "\nfinal answer:\n%s\n", got.FinalText)
			return exitOK
		case store.RunFailed:
			fmt.Fprintf(a.stdout, "run failed: %s\n", got.Reason)
			return exitFailed
		case store.RunCancelled:
			fmt.Fprintln(a.stdout, "run cancelled")
			return exitCancelled
		case store.RunPaused:
			fmt.Fprintf(a.stdout, "run paused: %s\nContinue with: agentd resume --db %s %s %s\n", got.Reason, c.db, c.modelFlag(), runID)
			return exitNeedsUser
		case store.RunIndeterminate:
			ind, err := r.Indeterminate(ctx, runID)
			if err != nil {
				return a.fail(err)
			}
			fmt.Fprintln(a.stdout, "the outcome of these actions is unknown; check them and confirm before continuing:")
			for _, act := range ind {
				fmt.Fprintf(a.stdout, "  %s %s %s\n", act.ID, act.Tool, oneLine(act.Args, 160))
				fmt.Fprintf(a.stdout, "  agentd resolve --db %s --action %s --outcome applied|not_applied %s\n", c.db, act.ID, runID)
			}
			return exitNeedsUser
		case store.RunAwaitingApproval:
			decided, code := a.approvals(ctx, r, runID, c)
			if !decided {
				return code
			}
		default:
			return a.fail(fmt.Errorf("run stopped in unexpected state %s", got.State))
		}
	}
}

func (a *app) approvals(ctx context.Context, r *run.Runner, runID string, c *common) (bool, int) {
	aw, err := r.Awaiting(ctx, runID)
	if err != nil {
		return false, a.fail(err)
	}
	for _, act := range aw {
		what := "apply this change"
		if g := run.GuardSources(act); len(g) > 0 {
			fmt.Fprintf(a.stdout, "\n! asking because the AI read outside content in this conversation (%s): check that this is what you asked for\n", strings.Join(g, ", "))
		}
		if cp, err := run.CommandPlanOf(act); err == nil {
			fmt.Fprintf(a.stdout, "\nproposed command in %s:\n$ %s\n", cp.Dir, cp.Command)
			what = "run this command"
		} else if e := service.EffectView(act); e != nil {
			what = describeEffect(a.stdout, e)
		} else {
			p, err := run.ProposalOf(act)
			if err != nil {
				return false, a.fail(err)
			}
			fmt.Fprintf(a.stdout, "\nproposed change to %s (+%d -%d):\n%s", p.Label(), p.Stats.Added, p.Stats.Removed, p.FullDiff())
		}
		var ok bool
		switch c.approve {
		case "yes":
			ok = true
			fmt.Fprintln(a.stdout, "approved (--approve yes)")
		case "no":
			fmt.Fprintln(a.stdout, "rejected (--approve no)")
		default:
			fmt.Fprintf(a.stdout, "%s? [y/N] ", what)
			answer, ok2 := a.readLine()
			if !ok2 {
				fmt.Fprintf(a.stdout, "\nno answer; the change is still waiting. Continue with: agentd resume --db %s %s %s\n", c.db, c.modelFlag(), runID)
				return false, exitNeedsUser
			}
			switch strings.ToLower(strings.TrimSpace(answer)) {
			case "y", "yes", "s", "si", "sí":
				ok = true
			}
		}
		if err := r.Decide(ctx, runID, act.ID, ok, ""); err != nil {
			return false, a.fail(err)
		}
	}
	return true, 0
}

func (a *app) readLine() (string, bool) {
	if a.in == nil {
		a.in = bufio.NewReader(a.stdin)
	}
	line, err := a.in.ReadString('\n')
	if err != nil && line == "" {
		return "", false
	}
	return line, true
}

// --- status, cancel, resolve -------------------------------------------------

func (a *app) oneRun(ctx context.Context, name string, args []string, extra func(*flag.FlagSet)) (*common, *flag.FlagSet, int) {
	var c common
	fs := a.flags(name, &c, false)
	if extra != nil {
		extra(fs)
	}
	if err := fs.Parse(args); err != nil {
		return nil, nil, exitUsage
	}
	if fs.NArg() != 1 {
		fmt.Fprintf(a.stderr, "agentd %s: need exactly one run id\n", name)
		return nil, nil, exitUsage
	}
	return &c, fs, -1
}

func (a *app) cmdStatus(ctx context.Context, args []string) int {
	c, fs, code := a.oneRun(ctx, "status", args, nil)
	if code >= 0 {
		return code
	}
	st, _, err := a.open(ctx, c)
	if err != nil {
		return a.fail(err)
	}
	defer st.Close()
	rn, err := st.GetRun(ctx, fs.Arg(0))
	if err != nil {
		return a.fail(err)
	}
	ch, err := st.GetChat(ctx, rn.ChatID)
	if err != nil {
		return a.fail(err)
	}
	w := a.stdout
	fmt.Fprintf(w, "run:     %s\nstate:   %s\n", rn.ID, rn.State)
	if rn.Reason != "" {
		fmt.Fprintf(w, "reason:  %s\n", rn.Reason)
	}
	fmt.Fprintf(w, "chat:    %s (%s)\nfolder:  %s\ngoal:    %s\nsteps:   %d\nactive:  %s\nlimits:  %s\n",
		ch.Title, rn.ChatID, rn.Workdir, rn.Goal, rn.StepCount, time.Duration(rn.ActiveMs)*time.Millisecond, rn.Limits)
	acts, err := st.Actions(ctx, rn.ID)
	if err != nil {
		return a.fail(err)
	}
	if len(acts) > 0 {
		fmt.Fprintln(w, "actions:")
	}
	for _, act := range acts {
		status := ""
		if act.Result != "" {
			if res := resultOf(act); res != nil {
				status = string(res.Status)
			}
		}
		fmt.Fprintf(w, "  %d.%d %-13s %-18s %-6s %s\n", act.Step, act.Idx, act.Tool, act.State, status, act.ID)
	}
	evs, err := st.Events(ctx, rn.ID)
	if err != nil {
		return a.fail(err)
	}
	fmt.Fprintln(w, "transitions:")
	for _, e := range evs {
		line := fmt.Sprintf("  %s %s", e.At.Format("15:04:05.000"), e.To)
		if e.Reason != "" {
			line += " (" + e.Reason + ")"
		}
		fmt.Fprintln(w, line)
	}
	if rn.FinalText != "" {
		fmt.Fprintf(w, "final:   %s\n", rn.FinalText)
	}
	return exitOK
}

// cmdStats imprime las métricas por tarea y por sitio y plan (TASK-048,
// ADR-0040): tablas Markdown o, con --json, el mismo resumen que metrics.get.
func (a *app) cmdStats(ctx context.Context, args []string) int {
	var c common
	fs := a.flags("stats", &c, false)
	chat := fs.String("chat", "", "only the tasks of this chat id")
	asJSON := fs.Bool("json", false, "print JSON instead of Markdown tables")
	if err := fs.Parse(args); err != nil {
		return exitUsage
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(a.stderr, "agentd stats: takes no arguments")
		return exitUsage
	}
	if c.db == "" {
		db, err := defaultDB()
		if err != nil {
			return a.fail(err)
		}
		c.db = db
	}
	if _, err := os.Stat(c.db); err != nil {
		return a.fail(fmt.Errorf("database %s: %w", c.db, err))
	}
	st, err := store.Open(ctx, c.db, store.Options{})
	if err != nil {
		return a.fail(err)
	}
	defer st.Close()
	if *chat != "" {
		if _, err := st.GetChat(ctx, *chat); err != nil {
			return a.fail(err)
		}
	}
	m, err := metrics.Collect(ctx, st, *chat)
	if err != nil {
		return a.fail(err)
	}
	if *asJSON {
		enc := json.NewEncoder(a.stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(m); err != nil {
			return a.fail(err)
		}
		return exitOK
	}
	fmt.Fprint(a.stdout, m.Text)
	return exitOK
}

func (a *app) cmdCancel(ctx context.Context, args []string) int {
	c, fs, code := a.oneRun(ctx, "cancel", args, nil)
	if code >= 0 {
		return code
	}
	st, r, err := a.open(ctx, c)
	if err != nil {
		return a.fail(err)
	}
	defer st.Close()
	if _, err := r.Cancel(ctx, fs.Arg(0)); err != nil {
		return a.fail(err)
	}
	return exitOK
}

func (a *app) cmdResolve(ctx context.Context, args []string) int {
	var action, outcome string
	c, fs, code := a.oneRun(ctx, "resolve", args, func(fs *flag.FlagSet) {
		fs.StringVar(&action, "action", "", "indeterminate action id (required)")
		fs.StringVar(&outcome, "outcome", "", "what you verified: applied or not_applied (required)")
	})
	if code >= 0 {
		return code
	}
	if action == "" || (outcome != "applied" && outcome != "not_applied") {
		fmt.Fprintln(a.stderr, "agentd resolve: need --action and --outcome applied|not_applied")
		return exitUsage
	}
	st, r, err := a.open(ctx, c)
	if err != nil {
		return a.fail(err)
	}
	defer st.Close()
	if err := r.Resolve(ctx, fs.Arg(0), action, outcome == "applied"); err != nil {
		return a.fail(err)
	}
	fmt.Fprintf(a.stdout, "recorded; continue with: agentd resume --db %s --script <file> %s\n", c.db, fs.Arg(0))
	return exitOK
}

// --- salida de progreso ------------------------------------------------------

func (a *app) printEvent(e run.Event) {
	w := a.stdout
	switch e.Kind {
	case run.EventState:
		if e.Run.State == store.RunCreated {
			return // la cabecera "run <id> …" ya lo dice
		}
		line := "state: " + string(e.Run.State)
		if e.Run.Reason != "" {
			line += " (" + e.Run.Reason + ")"
		}
		fmt.Fprintln(w, line)
	case run.EventContractError:
		fmt.Fprintf(w, "  ! invalid model reply: %s\n", oneLine(e.Text, 160))
	case run.EventAutoApproved:
		fmt.Fprintf(w, "  approved by the permission mode (%s)\n", e.Text)
	case run.EventActionStarted:
		fmt.Fprintf(w, "  > %s %s\n", e.Action.Tool, oneLine(e.Action.Args, 120))
	case run.EventActionDone:
		if e.Result == nil {
			return
		}
		text := e.Result.Output
		if e.Result.Status != protocol.ResultOK {
			text = e.Result.Error
		}
		fmt.Fprintf(w, "    %s %s: %s\n", e.Result.Status, e.Action.Tool, oneLine(text, 120))
	}
}

func resultOf(act store.Action) *protocol.ToolResult {
	var res protocol.ToolResult
	if err := json.Unmarshal([]byte(act.Result), &res); err != nil {
		return nil
	}
	return &res
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// describeEffect imprime una acción de delete_path, move_path o http_request
// por aprobar y devuelve la pregunta.
func describeEffect(w io.Writer, e *api.Effect) string {
	switch e.Kind {
	case "delete":
		fmt.Fprintf(w, "\nproposed deletion of %s %s", e.EntryKind, e.Path)
		if e.EntryKind == "dir" {
			fmt.Fprintf(w, " (%d files, %d folders, %d bytes)", e.Files, e.Dirs, e.Bytes)
		}
		fmt.Fprintln(w)
		for _, entry := range e.Entries {
			fmt.Fprintf(w, "  %s\n", entry)
		}
		if e.More > 0 {
			fmt.Fprintf(w, "  … and %d more\n", e.More)
		}
		return "delete it permanently"
	case "move":
		fmt.Fprintf(w, "\nproposed move of %s %s to %s\n", e.EntryKind, e.Path, e.To)
		return "move it"
	}
	fmt.Fprintf(w, "\nproposed HTTP request:\n%s %s\n", e.Method, e.URL)
	for _, h := range e.Headers {
		fmt.Fprintf(w, "%s: %s\n", h.Name, h.Value)
	}
	if e.Body != "" {
		fmt.Fprintf(w, "\n%s\n", e.Body)
	}
	return "send it"
}

// documentExtractor lee PDF, Word y Excel en un proceso hijo de este mismo
// binario (agentd __doctext), que se mata si tarda demasiado (ADR-0025). Si
// no se encuentra el binario, la lectura se hace en el propio proceso.
func documentExtractor() doctext.Extractor {
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	return doctext.Subprocess(exe)
}

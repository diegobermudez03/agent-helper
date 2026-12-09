package command

// Procesos en segundo plano (TASK-054): run_command con background deja el
// comando corriendo y devuelve su process_id; process_read lee la salida
// nueva y el estado; process_stop mata el árbol. Procs guarda los de todo el
// motor: los de una tarea mueren al terminar la tarea (StopRun), los de todas
// al cerrar el motor (Close), y los que dejó vivos un motor que murió de
// golpe se matan al arrancar el siguiente (Reap). Cada proceso tiene un
// registro en <dir>/<tarea>/<id>.json para eso y para que la tarea sepa
// después qué pasó.

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Nombres de las herramientas de procesos.
const (
	ProcessReadTool = "process_read"
	ProcessStopTool = "process_stop"
)

// Límites de los procesos en segundo plano.
const (
	DefaultStartWait = 5 * time.Second
	MaxWait          = 120 * time.Second
	MaxProcsPerRun   = 5
	ProcReadLines    = 200 // por lectura de process_read
	ProcReadBytes    = 16 << 10
)

// Quién detuvo un proceso (record.StoppedBy). Vacío: terminó solo.
const (
	StopByAI       = "ai"
	StopByUser     = "user"
	StopByTaskEnd  = "task_end"
	StopByEngine   = "engine_stopped"
	StopByRestart  = "engine_restarted"
	procIDPrefix   = "p"
	recordSuffix   = ".json"
	maxShownLength = 200 // del comando, en los avisos
)

var (
	procIDPattern = regexp.MustCompile(`^p[0-9a-f]{4}$`)
	runIDPattern  = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)
)

// ProcInfo describe un proceso en segundo plano para la API.
type ProcInfo struct {
	ID        string
	RunID     string
	Command   string
	Cwd       string
	StartedAt time.Time
	Running   bool
	// Tras terminar: ExitCode (nil si lo detuvieron) o StoppedBy.
	ExitCode  *int
	StoppedBy string
	EndedAt   time.Time
}

// record es lo que se guarda de cada proceso.
type record struct {
	ID         string    `json:"id"`
	RunID      string    `json:"run_id"`
	Command    string    `json:"command"`
	Cwd        string    `json:"cwd"`
	OutputID   string    `json:"output_id"`
	OutputPath string    `json:"output_path"`
	PID        int       `json:"pid"`
	ProcStart  int64     `json:"proc_start,omitempty"`
	StartedAt  time.Time `json:"started_at"`
	Ended      bool      `json:"ended,omitempty"`
	ExitCode   *int      `json:"exit_code,omitempty"`
	StoppedBy  string    `json:"stopped_by,omitempty"`
	EndedAt    time.Time `json:"ended_at,omitzero"`
	// Seen: líneas completas de la salida que ya recibió la IA.
	Seen int `json:"seen,omitempty"`
	// Reported: la IA ya sabe que terminó (se lo dijo un resultado o un
	// aviso).
	Reported bool `json:"reported,omitempty"`
}

type proc struct {
	rec      record
	done     chan struct{} // se cierra al terminar
	cmd      *exec.Cmd     // nil si es de un motor anterior
	stopping string
}

// Procs guarda los procesos en segundo plano del motor.
type Procs struct {
	dir      string
	logf     func(string, ...any)
	now      func() time.Time
	killWait time.Duration

	mu     sync.Mutex
	byID   map[string]*proc
	closed bool
	wg     sync.WaitGroup
}

// NewProcs crea el registro; dir guarda un archivo por proceso.
func NewProcs(dir string, logf func(string, ...any)) *Procs {
	if logf == nil {
		logf = func(string, ...any) {}
	}
	return &Procs{dir: dir, logf: logf, now: time.Now, killWait: defaultKillWait, byID: map[string]*proc{}}
}

func (ps *Procs) recordPath(rec *record) string {
	return filepath.Join(ps.dir, rec.RunID, rec.ID+recordSuffix)
}

// save escribe el registro; se llama con ps.mu tomado.
func (ps *Procs) save(rec *record) {
	path := ps.recordPath(rec)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		ps.logf("background process %s: cannot save its record: %v", rec.ID, err)
		return
	}
	b, _ := json.Marshal(rec)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err == nil {
		err = os.Rename(tmp, path)
		if err == nil {
			return
		}
	}
	ps.logf("background process %s: cannot save its record", rec.ID)
}

// liveOutputs son las salidas de procesos que siguen vivos: no se borran.
func (ps *Procs) liveOutputs() map[string]bool {
	if ps == nil {
		return nil
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	out := map[string]bool{}
	for _, p := range ps.byID {
		if !p.rec.Ended {
			out[p.rec.OutputID] = true
		}
	}
	return out
}

func (ps *Procs) newID() (string, error) {
	for range 20 {
		var b [2]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		id := procIDPrefix + hex.EncodeToString(b[:])
		if _, taken := ps.byID[id]; !taken {
			return id, nil
		}
	}
	return "", errors.New("no free process id")
}

// runBackground lanza el plan y vuelve tras WaitSeconds o cuando termine,
// con la salida hasta entonces. r.mu está tomado.
func (r *Runner) runBackground(ctx context.Context, p *Plan) (tools.Output, error) {
	ps := r.cfg.Procs
	if ps == nil || !runIDPattern.MatchString(r.cfg.RunID) {
		return tools.Output{}, errf(KindInvalid, "background processes are not available here; run the command without background")
	}
	ps.mu.Lock()
	if ps.closed {
		ps.mu.Unlock()
		return tools.Output{}, errf(KindIO, "the engine is stopping")
	}
	live := 0
	for _, q := range ps.byID {
		if q.rec.RunID == r.cfg.RunID && !q.rec.Ended {
			live++
		}
	}
	if live >= MaxProcsPerRun {
		ps.mu.Unlock()
		return tools.Output{}, errf(KindInvalid, "this task already has %d background processes running; stop one with process_stop first", live)
	}
	id, err := ps.newID()
	ps.mu.Unlock()
	if err != nil {
		return tools.Output{}, errf(KindIO, "could not create a process id")
	}

	outID, f, err := r.newOutput()
	if err != nil {
		return tools.Output{}, err
	}
	cmd, pr, cleanup, err := r.start(p, outID)
	if err != nil {
		f.Close()
		os.Remove(f.Name())
		return tools.Output{}, err
	}
	pc := &proc{done: make(chan struct{}), cmd: cmd, rec: record{
		ID: id, RunID: r.cfg.RunID, Command: p.Command, Cwd: p.ShownDir, OutputID: outID, OutputPath: f.Name(),
		PID: cmd.Process.Pid, StartedAt: r.cfg.Now(),
	}}
	pc.rec.ProcStart, _ = procStartTime(cmd.Process.Pid)
	ps.mu.Lock()
	ps.byID[id] = pc
	ps.save(&pc.rec)
	ps.wg.Add(1)
	ps.mu.Unlock()
	r.prune(outID)

	c := newCapture(f, r.maxStored)
	readDone := make(chan struct{})
	go func() {
		c.readFrom(pr)
		close(readDone)
	}()
	go func() {
		defer ps.wg.Done()
		defer cleanup()
		_ = cmd.Wait()
		// El líder terminó: lo que quede del grupo muere con él.
		killGroup(cmd)
		select {
		case <-readDone:
		case <-time.After(ps.killWait):
			pr.Close()
			<-readDone
		}
		pr.Close()
		c.finish()
		f.Close()
		code := cmd.ProcessState.ExitCode()
		ps.mu.Lock()
		pc.rec.Ended, pc.rec.EndedAt = true, ps.now()
		if pc.stopping != "" {
			pc.rec.StoppedBy = pc.stopping
		} else {
			pc.rec.ExitCode = &code
		}
		ps.save(&pc.rec)
		ps.mu.Unlock()
		close(pc.done)
	}()

	p.ProcessID, p.OutputID = id, outID
	wait := time.NewTimer(time.Duration(p.WaitSeconds) * time.Second)
	defer wait.Stop()
	select {
	case <-pc.done:
	case <-wait.C:
	case <-ctx.Done():
	}
	out, err := ps.output(pc, 0, true)
	if err != nil {
		return tools.Output{}, err
	}
	ps.mu.Lock()
	if pc.rec.Ended {
		p.ExitCode = pc.rec.ExitCode
		p.DurationMS = pc.rec.EndedAt.Sub(pc.rec.StartedAt).Milliseconds()
	}
	ps.mu.Unlock()
	return out, nil
}

// output arma el resultado de un proceso: estado y salida desde la línea
// start (0 = la primera que la IA no vio). Marca lo leído como visto y, si
// terminó, como informado.
func (ps *Procs) output(pc *proc, start int, first bool) (tools.Output, error) {
	ps.mu.Lock()
	rec := pc.rec
	ps.mu.Unlock()
	if start <= 0 {
		start = rec.Seen + 1
	}
	text, last, total, err := readLines(rec.OutputPath, start, ProcReadLines, ProcReadBytes, !rec.Ended)
	if err != nil {
		return tools.Output{}, errf(KindIO, "could not read the output of process %s", rec.ID)
	}
	var b strings.Builder
	now := ps.now()
	switch {
	case !rec.Ended && first:
		fmt.Fprintf(&b, "[running in the background as %s after %.1fs]\n", rec.ID, now.Sub(rec.StartedAt).Seconds())
	case !rec.Ended:
		fmt.Fprintf(&b, "[running for %s]\n", since(now.Sub(rec.StartedAt)))
	default:
		b.WriteString(endLine(&rec) + "\n")
	}
	switch {
	case text != "":
		b.WriteString(text)
	case total == 0:
		b.WriteString("(no output yet)\n")
	case start > total:
		b.WriteString("(no new output)\n")
	}
	res := &tools.CommandResult{Cwd: rec.Cwd, OutputID: rec.OutputID, ProcessID: rec.ID, Running: !rec.Ended}
	if rec.Ended {
		res.ExitCode = rec.ExitCode
		res.DurationMS = rec.EndedAt.Sub(rec.StartedAt).Milliseconds()
	}
	out := tools.Output{Text: b.String(), Command: res}
	if last > 0 && last < total {
		out.Truncated = true
		out.More = &tools.More{ID: rec.OutputID, StartLine: last + 1}
	}
	ps.mu.Lock()
	if last > pc.rec.Seen {
		pc.rec.Seen = last
	}
	if pc.rec.Ended {
		pc.rec.Reported = true
	}
	ps.save(&pc.rec)
	ps.mu.Unlock()
	return out, nil
}

// endLine dice cómo terminó un proceso, en inglés para la IA.
func endLine(rec *record) string {
	d := since(rec.EndedAt.Sub(rec.StartedAt))
	switch rec.StoppedBy {
	case StopByAI:
		return fmt.Sprintf("[stopped with process_stop after %s]", d)
	case StopByUser:
		return fmt.Sprintf("[stopped by the user after %s]", d)
	case StopByTaskEnd:
		return fmt.Sprintf("[stopped when its task ended, after %s]", d)
	case StopByEngine, StopByRestart:
		return "[stopped because the agent-helper engine restarted]"
	}
	if rec.ExitCode != nil && *rec.ExitCode < 0 {
		return fmt.Sprintf("[killed by a signal after %s]", d)
	}
	if rec.ExitCode != nil {
		return fmt.Sprintf("[exited with code %d after %s]", *rec.ExitCode, d)
	}
	return "[ended]"
}

func since(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return d.Round(time.Second).String()
}

// find busca un proceso de la tarea.
func (ps *Procs) find(runID, id string) (*proc, error) {
	if ps == nil {
		return nil, errf(KindInvalid, "background processes are not available here")
	}
	if !procIDPattern.MatchString(id) {
		return nil, errf(KindInvalid, "process_id %q is not valid; copy it from the run_command result", id)
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	pc, ok := ps.byID[id]
	if !ok || pc.rec.RunID != runID {
		return nil, errf(KindNotFound, "process %s does not exist in this task (processes end when their task ends)", id)
	}
	return pc, nil
}

// ProcessReadArgs son los argumentos de process_read.
type ProcessReadArgs struct {
	ProcessID   string `json:"process_id"`
	StartLine   int    `json:"start_line"`
	WaitSeconds int    `json:"wait_seconds"`
}

// ProcessStopArgs son los argumentos de process_stop.
type ProcessStopArgs struct {
	ProcessID string `json:"process_id"`
}

// ReadProcess es process_read: espera hasta WaitSeconds a que termine y
// devuelve la salida nueva (o desde StartLine) y el estado.
func (r *Runner) ReadProcess(ctx context.Context, a ProcessReadArgs) (tools.Output, error) {
	pc, err := r.cfg.Procs.find(r.cfg.RunID, a.ProcessID)
	if err != nil {
		return tools.Output{}, err
	}
	wait := time.Duration(a.WaitSeconds) * time.Second
	if wait < 0 || wait > MaxWait {
		return tools.Output{}, errf(KindInvalid, "wait_seconds must be between 0 and %d", int(MaxWait/time.Second))
	}
	if wait > 0 {
		t := time.NewTimer(wait)
		select {
		case <-pc.done:
		case <-t.C:
		case <-ctx.Done():
			t.Stop()
			return tools.Output{}, ctx.Err()
		}
		t.Stop()
	}
	return r.cfg.Procs.output(pc, a.StartLine, false)
}

// StopProcess es process_stop.
func (r *Runner) StopProcess(ctx context.Context, a ProcessStopArgs) (tools.Output, error) {
	pc, err := r.cfg.Procs.find(r.cfg.RunID, a.ProcessID)
	if err != nil {
		return tools.Output{}, err
	}
	r.cfg.Procs.stop(pc, StopByAI)
	return r.cfg.Procs.output(pc, 0, false)
}

// stop interrumpe el grupo (como Ctrl-C), espera un poco y lo mata. Vuelve
// cuando el proceso terminó. No hace nada si ya había terminado.
func (ps *Procs) stop(pc *proc, by string) {
	ps.mu.Lock()
	if pc.rec.Ended || pc.cmd == nil {
		ps.mu.Unlock()
		return
	}
	if pc.stopping == "" {
		pc.stopping = by
	}
	ps.mu.Unlock()
	interruptGroup(pc.cmd)
	select {
	case <-pc.done:
		return
	case <-time.After(ps.killWait):
	}
	killGroup(pc.cmd)
	<-pc.done
}

// Stop detiene un proceso a pedido del usuario (el panel).
func (ps *Procs) Stop(runID, id string) error {
	pc, err := ps.find(runID, id)
	if err != nil {
		return err
	}
	ps.stop(pc, StopByUser)
	return nil
}

// List devuelve los procesos de la tarea, del más antiguo al más nuevo.
func (ps *Procs) List(runID string) []ProcInfo {
	if ps == nil {
		return nil
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	var out []ProcInfo
	for _, pc := range ps.byID {
		if pc.rec.RunID != runID {
			continue
		}
		r := pc.rec
		out = append(out, ProcInfo{ID: r.ID, RunID: r.RunID, Command: r.Command, Cwd: r.Cwd, StartedAt: r.StartedAt,
			Running: !r.Ended, ExitCode: r.ExitCode, StoppedBy: r.StoppedBy, EndedAt: r.EndedAt})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// StopRun mata los procesos que sigan vivos de una tarea que terminó y
// olvida todos los suyos. Vuelve cuando murieron.
func (ps *Procs) StopRun(runID string) {
	if ps == nil {
		return
	}
	ps.mu.Lock()
	var mine []*proc
	for _, pc := range ps.byID {
		if pc.rec.RunID == runID {
			mine = append(mine, pc)
		}
	}
	ps.mu.Unlock()
	var wg sync.WaitGroup
	for _, pc := range mine {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ps.stop(pc, StopByTaskEnd)
		}()
	}
	wg.Wait()
	ps.mu.Lock()
	for _, pc := range mine {
		delete(ps.byID, pc.rec.ID)
	}
	ps.mu.Unlock()
	if runIDPattern.MatchString(runID) {
		os.RemoveAll(filepath.Join(ps.dir, runID))
	}
}

// Close mata todos los procesos vivos (el motor se cierra). Sus tareas lo
// sabrán al seguir, con el motor siguiente (Reap y TakeNotices).
func (ps *Procs) Close() {
	if ps == nil {
		return
	}
	ps.mu.Lock()
	ps.closed = true
	var all []*proc
	for _, pc := range ps.byID {
		all = append(all, pc)
	}
	ps.mu.Unlock()
	var wg sync.WaitGroup
	for _, pc := range all {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ps.stop(pc, StopByEngine)
		}()
	}
	wg.Wait()
	ps.wg.Wait()
}

// Reap se llama al arrancar el motor, antes de reanudar tareas: mata lo que
// dejó vivo un motor anterior (verificando que el pid sigue siendo el mismo
// proceso), olvida los procesos de tareas que ya no siguen (live da false) y
// conserva los demás como terminados, para process_read y el aviso a la
// tarea.
func (ps *Procs) Reap(live func(runID string) bool) {
	if ps == nil {
		return
	}
	runs, err := os.ReadDir(ps.dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			ps.logf("background processes: cannot read %q: %v", ps.dir, err)
		}
		return
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	for _, rd := range runs {
		runDir := filepath.Join(ps.dir, rd.Name())
		if !rd.IsDir() || !runIDPattern.MatchString(rd.Name()) {
			continue
		}
		files, _ := os.ReadDir(runDir)
		keep := live(rd.Name())
		for _, fe := range files {
			if !strings.HasSuffix(fe.Name(), recordSuffix) {
				continue
			}
			b, err := os.ReadFile(filepath.Join(runDir, fe.Name()))
			var rec record
			if err != nil || json.Unmarshal(b, &rec) != nil || !procIDPattern.MatchString(rec.ID) || rec.RunID != rd.Name() {
				continue
			}
			if !rec.Ended {
				if killOrphan(rec.PID, rec.ProcStart) {
					ps.logf("background process %s of run %s was still running: killed", rec.ID, rec.RunID)
				}
				rec.Ended, rec.EndedAt, rec.StoppedBy = true, ps.now(), StopByRestart
			}
			if !keep {
				continue
			}
			pc := &proc{rec: rec, done: make(chan struct{})}
			close(pc.done)
			ps.byID[rec.ID] = pc
			ps.save(&pc.rec)
		}
		if !keep {
			os.RemoveAll(runDir)
		}
	}
}

// TakeNotices devuelve, una sola vez, los avisos de procesos de la tarea
// que terminaron sin que la IA lo supiera: salieron solos, los detuvo el
// usuario o se cerró el motor. Vacío si no hay.
func (ps *Procs) TakeNotices(runID string) string {
	if ps == nil {
		return ""
	}
	ps.mu.Lock()
	defer ps.mu.Unlock()
	var pending []*proc
	for _, pc := range ps.byID {
		if pc.rec.RunID == runID && pc.rec.Ended && !pc.rec.Reported && pc.rec.StoppedBy != StopByAI && pc.rec.StoppedBy != StopByTaskEnd {
			pending = append(pending, pc)
		}
	}
	sort.Slice(pending, func(i, j int) bool { return pending[i].rec.StartedAt.Before(pending[j].rec.StartedAt) })
	var b strings.Builder
	for _, pc := range pending {
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		fmt.Fprintf(&b, "Background process %s (%s) is no longer running: %s.", pc.rec.ID, shortCommand(pc.rec.Command),
			strings.Trim(endLine(&pc.rec), "[]"))
		pc.rec.Reported = true
		ps.save(&pc.rec)
	}
	return b.String()
}

func shortCommand(c string) string {
	c = strings.Join(strings.Fields(c), " ")
	if len(c) > maxShownLength {
		return clipRunes(c, maxShownLength) + "…"
	}
	return c
}

// readLines lee de path hasta maxLines líneas numeradas desde start,
// sin pasar de maxBytes. Con completeOnly no cuenta una última línea sin
// salto (el proceso aún la escribe). Devuelve el texto, la última línea
// incluida (0 si ninguna) y el total de líneas.
func readLines(path string, start, maxLines, maxBytes int, completeOnly bool) (string, int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, 0, err
	}
	defer f.Close()
	br := bufio.NewReaderSize(f, 64<<10)
	var body strings.Builder
	total, last := 0, 0
	full := false
	for {
		line, cut, nl, err := readLine(br)
		if err != nil || (completeOnly && !nl) {
			break
		}
		total++
		if total < start || full {
			continue
		}
		entry := fmt.Sprintf("%d\t%s", total, line)
		if cut {
			entry += fmt.Sprintf(" … [line cut at %d bytes]", ReadLineBytes)
		}
		if total-start >= maxLines || body.Len()+len(entry)+1 > maxBytes {
			full = true
			continue
		}
		body.WriteString(entry)
		body.WriteByte('\n')
		last = total
	}
	return body.String(), last, total, nil
}

// Running describe los procesos de la tarea que siguen vivos, uno por
// elemento ("<process_id>: <comando>"), para el estado del traspaso
// (TASK-058).
func (ps *Procs) Running(runID string) []string {
	var out []string
	for _, p := range ps.List(runID) {
		if p.Running {
			out = append(out, fmt.Sprintf("%s: %s", p.ID, oneLineCommand(p.Command)))
		}
	}
	return out
}

// oneLineCommand junta las líneas de un comando y lo acota a 200 bytes.
func oneLineCommand(c string) string {
	c = strings.Join(strings.Fields(c), " ")
	if len(c) <= 200 {
		return c
	}
	cut := 200
	for cut > 0 && !utf8.RuneStart(c[cut]) {
		cut--
	}
	return c[:cut] + "…"
}

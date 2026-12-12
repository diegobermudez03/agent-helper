package command

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/command/commandtest"
)

// procShellSnips son los trozos de guion que cada shell escribe distinto en
// las pruebas de procesos en segundo plano.
type procShellSnips struct {
	Sleep           string
	SpawnThenServe  func(pidFile string) string
	EchoExit        func(s string, code int) string
	SleepEchoExit   func(sec float64, s string, code int) string
	SleepEcho       func(sec float64, s string) string
	EchoThenSleep   func(s string) string
	OwnPIDThenSleep func(pidFile string) string
	OwnPIDSpawnWait func(pidFile, childFile string) string
}

func TestMain(m *testing.M) {
	commandtest.MaybeServe()
	os.Exit(m.Run())
}

// newProcFixture es un Runner con procesos en segundo plano para la tarea
// runID, con el binario de prueba en $AH_TEST_BIN.
func newProcFixture(t *testing.T, ps *Procs, runID string) *fixture {
	t.Helper()
	f := newFixture(t, append(os.Environ(), commandtest.Bin+"="+os.Args[0]))
	f.r.cfg.Procs, f.r.cfg.RunID = ps, runID
	return f
}

func newProcs(t *testing.T) *Procs {
	t.Helper()
	ps := NewProcs(filepath.Join(t.TempDir(), "procs"), t.Logf)
	ps.killWait = 300 * time.Millisecond
	t.Cleanup(ps.Close)
	return ps
}

func (f *fixture) background(t *testing.T, command string, wait int) (*Plan, string, bool) {
	t.Helper()
	p, err := f.r.Prepare(Args{Command: command, Background: true, WaitSeconds: &wait})
	if err != nil {
		t.Fatal(err)
	}
	out, err := f.r.Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if out.Command == nil || out.Command.ProcessID != p.ProcessID || !procIDPattern.MatchString(p.ProcessID) {
		t.Fatalf("result %+v plan %+v", out.Command, p)
	}
	return p, out.Text, out.Command.Running
}

// Arrancar un servidor, pedirle por HTTP, leer su salida nueva y pararlo:
// muere con sus hijos.
func TestBackgroundServer(t *testing.T) {
	ps := newProcs(t)
	f := newProcFixture(t, ps, "run1")
	p, text, running := f.background(t, procSnips.SpawnThenServe("sleep.pid"), 2)
	if !running || p.ExitCode != nil || !strings.Contains(text, "[running in the background as "+p.ProcessID) {
		t.Fatalf("running=%v text=%q", running, text)
	}
	// El servidor puede tardar más que la espera cuando la máquina corre
	// todos los paquetes a la vez: se lee su salida hasta que anuncia su
	// dirección.
	listening := regexp.MustCompile(`listening (http://\S+)`)
	url := listening.FindStringSubmatch(text)
	for range 100 {
		if url != nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
		out, err := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID, StartLine: 1})
		if err != nil {
			t.Fatal(err)
		}
		url = listening.FindStringSubmatch(out.Text)
	}
	if url == nil {
		t.Fatalf("no url in %q", text)
	}
	resp, err := http.Get(url[1] + "/hola")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != commandtest.Body {
		t.Fatalf("body %q", body)
	}
	sleepPid := readPid(t, filepath.Join(f.root, "sleep.pid"))

	// La salida nueva: solo la línea de la petición, con su número.
	var out string
	for range 50 {
		res, err := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID})
		if err != nil {
			t.Fatal(err)
		}
		if !res.Command.Running || res.Command.ProcessID != p.ProcessID {
			t.Fatalf("read %+v", res.Command)
		}
		out += res.Text
		if strings.Contains(out, "GET /hola") {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !strings.Contains(out, "2\tGET /hola") || strings.Contains(out, "listening") {
		t.Fatalf("new output %q", out)
	}
	if res, _ := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID}); !strings.Contains(res.Text, "(no new output)") {
		t.Fatalf("second read %q", res.Text)
	}
	// Desde una línea pedida.
	if res, _ := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID, StartLine: 1}); !strings.Contains(res.Text, "1\tlistening") {
		t.Fatalf("from line 1 %q", res.Text)
	}
	if got := ps.List("run1"); len(got) != 1 || !got[0].Running || got[0].Command != p.Command {
		t.Fatalf("list %+v", got)
	}

	res, err := f.r.StopProcess(context.Background(), ProcessStopArgs{ProcessID: p.ProcessID})
	if err != nil {
		t.Fatal(err)
	}
	if res.Command.Running || res.Command.ExitCode != nil || !strings.Contains(res.Text, "[stopped with process_stop") {
		t.Fatalf("stop %+v %q", res.Command, res.Text)
	}
	waitGone(t, sleepPid)
	if _, err := http.Get(url[1]); err == nil {
		t.Fatal("the server still answers")
	}
	if got := ps.List("run1"); len(got) != 1 || got[0].Running || got[0].StoppedBy != StopByAI {
		t.Fatalf("list %+v", got)
	}
	if n := ps.TakeNotices("run1"); n != "" {
		t.Fatalf("the AI stopped it; notice %q", n)
	}
	if len(ps.liveOutputs()) != 0 {
		t.Fatal("live outputs after stop")
	}
	// Otra tarea no ve los procesos de esta.
	other := newProcFixture(t, ps, "run2")
	if _, err := other.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID}); err == nil {
		t.Fatal("another task read the process")
	}
}

// Un proceso que termina durante la espera devuelve su código, como un
// comando normal; uno que termina después deja un aviso, una sola vez.
func TestBackgroundEndsOnItsOwn(t *testing.T) {
	ps := newProcs(t)
	f := newProcFixture(t, ps, "run1")
	p, text, running := f.background(t, procSnips.EchoExit("hi", 4), 5)
	if running || p.ExitCode == nil || *p.ExitCode != 4 || !strings.Contains(text, "[exited with code 4") || !strings.Contains(text, "1\thi") {
		t.Fatalf("running=%v plan=%+v text=%q", running, p, text)
	}
	p2, text, running := f.background(t, procSnips.SleepEchoExit(0.5, "bye", 2), 0)
	if !running || !strings.Contains(text, "(no output yet)") {
		t.Fatalf("running=%v text=%q", running, text)
	}
	// Termina mientras la IA hace otra cosa: aviso en el siguiente resultado.
	deadline := time.Now().Add(5 * time.Second)
	for {
		if l := ps.List("run1"); len(l) == 2 && !l[1].Running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the process did not end")
		}
		time.Sleep(20 * time.Millisecond)
	}
	n := ps.TakeNotices("run1")
	if !strings.Contains(n, "Background process "+p2.ProcessID+" ("+procSnips.SleepEchoExit(0.5, "bye", 2)+") is no longer running: exited with code 2") || strings.Contains(n, p.ProcessID) {
		t.Fatalf("notice %q", n)
	}
	if n := ps.TakeNotices("run1"); n != "" {
		t.Fatalf("second notice %q", n)
	}
	res, err := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p2.ProcessID})
	if err != nil || res.Command.Running || *res.Command.ExitCode != 2 || !strings.Contains(res.Text, "1\tbye") {
		t.Fatalf("%v %+v %q", err, res.Command, res.Text)
	}

	// process_read con espera: vuelve en cuanto termina.
	p3, _, _ := f.background(t, procSnips.SleepEcho(0.3, "done"), 0)
	start := time.Now()
	res, err = f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p3.ProcessID, WaitSeconds: 30})
	if err != nil || res.Command.Running || time.Since(start) > 5*time.Second || !strings.Contains(res.Text, "1\tdone") {
		t.Fatalf("%v %+v %q", err, res.Command, res.Text)
	}
	if n := ps.TakeNotices("run1"); n != "" {
		t.Fatalf("process_read already said it ended; notice %q", n)
	}
}

// El usuario lo detiene desde el panel: la IA lo sabe por el aviso.
func TestBackgroundStoppedByUser(t *testing.T) {
	ps := newProcs(t)
	f := newProcFixture(t, ps, "run1")
	p, _, _ := f.background(t, procSnips.OwnPIDThenSleep("leader.pid"), 0)
	pid := readPid(t, filepath.Join(f.root, "leader.pid"))
	if err := ps.Stop("run2", p.ProcessID); err == nil {
		t.Fatal("stopped from another task")
	}
	if err := ps.Stop("run1", p.ProcessID); err != nil {
		t.Fatal(err)
	}
	waitGone(t, pid)
	if n := ps.TakeNotices("run1"); !strings.Contains(n, "stopped by the user") {
		t.Fatalf("notice %q", n)
	}
}

// Al terminar la tarea mueren sus procesos y se olvidan; el límite por
// tarea cuenta solo los vivos de esa tarea.
func TestStopRunAndLimit(t *testing.T) {
	ps := newProcs(t)
	f := newProcFixture(t, ps, "run1")
	var pids []int
	for i := range MaxProcsPerRun {
		f.background(t, procSnips.OwnPIDThenSleep(fmt.Sprintf("p%d.pid", i)), 0)
		pids = append(pids, readPid(t, filepath.Join(f.root, fmt.Sprintf("p%d.pid", i))))
	}
	p, err := f.r.Prepare(Args{Command: procSnips.Sleep, Background: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.r.Run(context.Background(), p); err == nil || !strings.Contains(err.Error(), "already has 5 background processes") {
		t.Fatalf("sixth process: %v", err)
	}
	other := newProcFixture(t, ps, "run2")
	op, _, _ := other.background(t, procSnips.OwnPIDThenSleep("o.pid"), 0)
	opid := readPid(t, filepath.Join(other.root, "o.pid"))

	ps.StopRun("run1")
	for _, pid := range pids {
		waitGone(t, pid)
	}
	if l := ps.List("run1"); len(l) != 0 {
		t.Fatalf("list after the task ended %+v", l)
	}
	if _, err := os.Stat(filepath.Join(ps.dir, "run1")); !os.IsNotExist(err) {
		t.Fatalf("records left: %v", err)
	}
	if !alive(opid) {
		t.Fatal("the other task's process died")
	}
	if l := ps.List("run2"); len(l) != 1 || l[0].ID != op.ProcessID || !l[0].Running {
		t.Fatalf("other task %+v", l)
	}
	ps.Close()
	waitGone(t, opid)
}

// Un motor que murió de golpe deja procesos vivos: el siguiente los mata al
// arrancar, avisa a su tarea y olvida los de tareas terminadas. Un pid que
// ahora es de otro programa no se toca.
func TestReapAfterEngineDied(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "procs")
	old := NewProcs(dir, t.Logf)
	old.killWait = 300 * time.Millisecond
	f := newProcFixture(t, old, "run1")
	p, _, _ := f.background(t, procSnips.OwnPIDSpawnWait("a.pid", "child.pid"), 0)
	leader, child := readPid(t, filepath.Join(f.root, "a.pid")), readPid(t, filepath.Join(f.root, "child.pid"))
	g := newProcFixture(t, old, "gone")
	g.background(t, procSnips.OwnPIDThenSleep("g.pid"), 0)
	gpid := readPid(t, filepath.Join(g.root, "g.pid"))

	// Un registro con el pid de otro programa (no es líder de su grupo).
	stranger := strangerProcess(t)
	defer func() { stranger.Process.Kill(); stranger.Wait() }()
	fake := record{ID: "pabcd", RunID: "run1", Command: "fake", PID: stranger.Process.Pid, ProcStart: 1, StartedAt: time.Now(), OutputPath: filepath.Join(t.TempDir(), "none.log")}
	b, _ := json.Marshal(fake)
	if err := os.WriteFile(filepath.Join(dir, "run1", "pabcd.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}

	// El motor viejo "muere": ya no escribe registros. El nuevo no sabe
	// nada de sus procesos salvo lo que quedó escrito.
	old.mu.Lock()
	old.dir = t.TempDir()
	old.mu.Unlock()
	fresh := NewProcs(dir, t.Logf)
	fresh.Reap(func(runID string) bool { return runID == "run1" })
	waitGone(t, leader)
	waitGone(t, child)
	waitGone(t, gpid)
	if !alive(stranger.Process.Pid) {
		t.Fatal("reap killed a process that was not ours")
	}
	if _, err := os.Stat(filepath.Join(dir, "gone")); !os.IsNotExist(err) {
		t.Fatal("records of an ended task are kept")
	}
	n := fresh.TakeNotices("run1")
	if !strings.Contains(n, "Background process "+p.ProcessID) || !strings.Contains(n, "stopped because the agent-helper engine restarted") {
		t.Fatalf("notice %q", n)
	}
	// process_read sigue respondiendo con el motor nuevo.
	nf := newProcFixture(t, fresh, "run1")
	res, err := nf.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID})
	if err != nil || res.Command.Running || !strings.Contains(res.Text, "engine restarted") {
		t.Fatalf("%v %+v %q", err, res.Command, res.Text)
	}
	old.Close()
}

// La salida de un proceso vivo no se borra al limpiar salidas viejas.
func TestLiveOutputIsNotPruned(t *testing.T) {
	ps := newProcs(t)
	f := newProcFixture(t, ps, "run1")
	p, _, _ := f.background(t, procSnips.EchoThenSleep("first"), 1)
	for i := range KeepOutputs + 3 {
		if _, _, err := f.run(t, context.Background(), Args{Command: snips.Echo(strconv.Itoa(i))}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(f.outDir, p.OutputID+".log")); err != nil {
		t.Fatalf("the live output was pruned: %v", err)
	}
	res, err := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: p.ProcessID, StartLine: 1})
	if err != nil || !strings.Contains(res.Text, "1\tfirst") {
		t.Fatalf("%v %q", err, res.Text)
	}
}

func TestBackgroundArguments(t *testing.T) {
	f := newFixture(t, nil)
	if _, err := f.r.Prepare(Args{Command: "x", Background: true, WaitSeconds: new(int(500))}); err == nil {
		t.Fatal("wait_seconds 500 accepted")
	}
	p, err := f.r.Prepare(Args{Command: "x", Background: true})
	if err != nil || p.WaitSeconds != 5 || !p.Background {
		t.Fatalf("%v %+v", err, p)
	}
	// Sin registro de procesos (CLI), segundo plano no está disponible.
	if _, err := f.r.Run(context.Background(), p); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("no procs: %v", err)
	}
	if _, err := f.r.ReadProcess(context.Background(), ProcessReadArgs{ProcessID: "p0000"}); err == nil {
		t.Fatal("read without procs")
	}
}

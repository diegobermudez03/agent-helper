package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/httpreq"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// --- guion -------------------------------------------------------------------

func call(tool string, args any) string {
	return turn(protocol.ToolCall{Tool: tool, Args: mustRaw(args)})
}

func turn(calls ...protocol.ToolCall) string {
	return mustJSON(protocol.ModelTurn{Type: protocol.TurnToolCalls, Calls: calls})
}

func tc(tool string, args any) protocol.ToolCall {
	return protocol.ToolCall{Tool: tool, Args: mustRaw(args)}
}

func final(text string) string {
	return mustJSON(protocol.ModelTurn{Type: protocol.TurnFinal, Text: text})
}

func mustRaw(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

type obj = map[string]any

// --- modelo que registra cada petición ---------------------------------------

type recorder struct {
	mu     sync.Mutex
	inner  model.Model
	reqs   []model.Request
	onCall func(n int)
}

func (r *recorder) Next(ctx context.Context, req model.Request) (model.Response, error) {
	r.mu.Lock()
	r.reqs = append(r.reqs, req)
	n := len(r.reqs)
	hook := r.onCall
	r.mu.Unlock()
	if hook != nil {
		hook(n)
	}
	return r.inner.Next(ctx, req)
}

func (r *recorder) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.reqs)
}

func (r *recorder) last() model.Request {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reqs[len(r.reqs)-1]
}

// --- arnés -------------------------------------------------------------------

type harness struct {
	t       *testing.T
	root    string
	dbPath  string
	st      *store.Store
	r       *Runner
	model   *recorder
	project store.Project
	chat    store.Chat

	reads, effects atomic.Int32 // ejecuciones de count_read y side_effect
	onEffect       func()
	events         []Event
	eventsMu       sync.Mutex
	opened         []string // raíces que recibió OpenEnv
	// procs, si no es nil, da procesos en segundo plano a run_command
	// (TASK-054).
	procs *command.Procs
}

func newHarness(t *testing.T, replies ...string) *harness {
	t.Helper()
	h := &harness{t: t, root: t.TempDir(), dbPath: filepath.Join(t.TempDir(), "agentd.db")}
	h.model = &recorder{inner: &model.Scripted{Replies: replies}}
	h.open()
	ctx := context.Background()
	var err error
	if h.project, err = h.st.EnsureProject(ctx, "demo", h.root); err != nil {
		t.Fatal(err)
	}
	if h.chat, err = h.st.CreateChat(ctx, h.project.ID, "chat", "cli"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { h.st.Close() })
	return h
}

func (h *harness) open() {
	st, err := store.Open(context.Background(), h.dbPath, store.Options{})
	if err != nil {
		h.t.Fatal(err)
	}
	h.st = st
	h.r = New(Config{Store: st, Model: h.model, OpenEnv: h.openEnv, OnEvent: func(e Event) {
		h.eventsMu.Lock()
		h.events = append(h.events, e)
		h.eventsMu.Unlock()
	}})
}

// restart simula un reinicio del proceso: todo lo que sobrevive es la base.
func (h *harness) restart() {
	h.st.Close()
	h.open()
}

func (h *harness) openEnv(_ context.Context, p store.Run) (*Env, error) {
	h.opened = append(h.opened, p.Workdir)
	ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: p.Workdir}}, workspace.Options{})
	if err != nil {
		return nil, err
	}
	reg := tools.NewRegistry()
	if err := ws.Register(reg); err != nil {
		return nil, err
	}
	empty := &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{"n": {Type: "integer"}}}
	reg.Register(tools.Definition{Name: "count_read", Description: "test", Params: empty,
		Run: func(context.Context, json.RawMessage) (tools.Output, error) {
			return tools.Output{Text: fmt.Sprintf("read #%d", h.reads.Add(1))}, nil
		}})
	reg.Register(tools.Definition{Name: "side_effect", Description: "test", Params: empty, SideEffects: true,
		Run: func(context.Context, json.RawMessage) (tools.Output, error) {
			n := h.effects.Add(1)
			if h.onEffect != nil {
				h.onEffect()
			}
			return tools.Output{Text: fmt.Sprintf("effect #%d", n)}, nil
		}})
	reg.Register(tools.Definition{Name: "big", Description: "test", Params: empty,
		Run: func(context.Context, json.RawMessage) (tools.Output, error) {
			return tools.Output{Text: strings.Repeat("ñ", 6000)}, nil
		}})
	cmds, err := command.New(command.Config{Workdir: p.Workdir, Home: h.root, OutputDir: filepath.Join(filepath.Dir(h.dbPath), "outputs"), Shell: "/bin/sh",
		Procs: h.procs, RunID: p.ID})
	if err != nil {
		return nil, err
	}
	if err := cmds.Register(reg); err != nil {
		return nil, err
	}
	if err := httpreq.New(httpreq.Config{}).Register(reg); err != nil {
		return nil, err
	}
	env := &Env{Tools: reg, Patcher: ws, Commander: cmds, Close: ws.Close}
	if h.procs != nil {
		env.Notices = func() string { return h.procs.TakeNotices(p.ID) }
		env.Background = func() []string { return h.procs.Running(p.ID) }
	}
	return env, nil
}

func (h *harness) write(name, content string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.root, name), []byte(content), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *harness) read(name string) string {
	h.t.Helper()
	b, err := os.ReadFile(filepath.Join(h.root, name))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

func (h *harness) start(l Limits) store.Run {
	h.t.Helper()
	run, err := h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "fix it", Limits: l})
	if err != nil {
		h.t.Fatalf("start: %v", err)
	}
	return run
}

func (h *harness) resume(id string) store.Run {
	h.t.Helper()
	run, err := h.r.Resume(context.Background(), id)
	if err != nil {
		h.t.Fatalf("resume: %v", err)
	}
	return run
}

func (h *harness) want(run store.Run, state store.RunState, reasonPrefix string) {
	h.t.Helper()
	if run.State != state || !strings.HasPrefix(run.Reason, reasonPrefix) {
		h.t.Fatalf("run is %s (%q), want %s (%q…)", run.State, run.Reason, state, reasonPrefix)
	}
	got, err := h.st.GetRun(context.Background(), run.ID)
	if err != nil || got.State != state {
		h.t.Fatalf("stored run is %s, %v", got.State, err)
	}
}

func (h *harness) path(id string) string {
	evs, err := h.st.Events(context.Background(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	var p []string
	for _, e := range evs {
		p = append(p, string(e.To))
	}
	return strings.Join(p, ",")
}

func (h *harness) actions(id string) []store.Action {
	acts, err := h.st.Actions(context.Background(), id)
	if err != nil {
		h.t.Fatal(err)
	}
	return acts
}

func (h *harness) approveAll(id string, ok bool) {
	h.t.Helper()
	aw, err := h.r.Awaiting(context.Background(), id)
	if err != nil || len(aw) == 0 {
		h.t.Fatalf("awaiting: %v %v", aw, err)
	}
	for _, a := range aw {
		if err := h.r.Decide(context.Background(), id, a.ID, ok, ""); err != nil {
			h.t.Fatal(err)
		}
	}
}

// crashAt hace que el driver se detenga en el n-ésimo paso por point.
func (h *harness) crashAt(point string, n int) {
	seen := 0
	h.r.hook = func(p string) error {
		if p == point {
			seen++
			if seen == n {
				return errors.New("simulated crash at " + p)
			}
		}
		return nil
	}
}

func lastResults(req model.Request) []protocol.ToolResult {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		if req.Messages[i].Role == model.RoleTool {
			return req.Messages[i].Results
		}
	}
	return nil
}

func patchArgs(h *harness, file, old, new string) obj {
	return obj{"path": file, "base_version": workspace.Version([]byte(h.read(file))),
		"edits": []obj{{"old_text": old, "new_text": new}}}
}

// --- pruebas -----------------------------------------------------------------

func TestHappyPathWithApproval(t *testing.T) {
	h := newHarness(t)
	h.write("main.go", "package main\n\nfunc add(a, b int) int { return a - b }\n")
	h.model.inner = &model.Scripted{Replies: []string{
		turn(tc("read_file", obj{"path": "main.go"}), tc("list_dir", obj{})),
		call("apply_patch", patchArgs(h, "main.go", "a - b", "a + b")),
		final("Fixed add."),
	}}

	run := h.start(Limits{})
	h.want(run, store.RunAwaitingApproval, ReasonApproval)
	if h.read("main.go") != "package main\n\nfunc add(a, b int) int { return a - b }\n" {
		t.Fatal("wrote before approval")
	}
	aw, _ := h.r.Awaiting(context.Background(), run.ID)
	p, err := ProposalOf(aw[0])
	if err != nil || !strings.Contains(p.Diff, "+func add(a, b int) int { return a + b }") {
		t.Fatalf("proposal: %+v %v", p, err)
	}
	// Reanudar sin decidir no avanza ni pregunta al modelo.
	calls := h.model.calls()
	h.want(h.resume(run.ID), store.RunAwaitingApproval, ReasonApproval)
	if h.model.calls() != calls {
		t.Fatal("model was asked while awaiting approval")
	}

	h.approveAll(run.ID, true)
	run = h.resume(run.ID)
	h.want(run, store.RunCompleted, "")
	if run.FinalText != "Fixed add." || run.StepCount != 3 || run.FinishedAt.IsZero() {
		t.Fatalf("run: %+v", run)
	}
	if !strings.Contains(h.read("main.go"), "a + b") {
		t.Fatal("patch not applied")
	}
	if got := h.path(run.ID); got != "created,running,awaiting_approval,running,completed" {
		t.Fatalf("path %s", got)
	}
	// El modelo recibió los resultados de las dos lecturas y del parche.
	req := h.model.last()
	if len(req.Messages) != 5 || req.Messages[0].Content != "fix it" || !strings.Contains(req.System, "apply_patch") {
		t.Fatalf("messages: %+v", req.Messages)
	}
	first := req.Messages[2].Results
	if len(first) != 2 || first[0].Status != protocol.ResultOK || !strings.Contains(first[0].Output, "version") || first[1].Tool != "list_dir" {
		t.Fatalf("first results: %+v", first)
	}
	res := lastResults(req)
	if len(res) != 1 || res[0].Status != protocol.ResultOK || !strings.HasPrefix(res[0].Output, "Patched main.go (+1 -1 lines)") {
		t.Fatalf("patch result: %+v", res)
	}
	for _, a := range h.actions(run.ID) {
		if a.State != store.ActionDone || !strings.HasPrefix(a.ID, "act_") {
			t.Fatalf("action %+v", a)
		}
	}
}

func TestRejectedPatch(t *testing.T) {
	h := newHarness(t)
	h.write("a.txt", "one\n")
	h.model.inner = &model.Scripted{Replies: []string{
		call("apply_patch", patchArgs(h, "a.txt", "one", "two")),
		final("ok, left it"),
	}}
	run := h.start(Limits{})
	h.approveAll(run.ID, false)
	// Decidir dos veces no vale.
	aw := h.actions(run.ID)
	if err := h.r.Decide(context.Background(), run.ID, aw[0].ID, true, ""); !errors.Is(err, ErrWrongState) {
		t.Fatalf("second decision: %v", err)
	}
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if h.read("a.txt") != "one\n" {
		t.Fatal("rejected patch was written")
	}
	res := lastResults(h.model.last())
	if res[0].Status != protocol.ResultDenied || !strings.Contains(res[0].Error, "rejected") {
		t.Fatalf("result %+v", res)
	}
}

func TestToolErrorsGoBackToModel(t *testing.T) {
	h := newHarness(t,
		turn(tc("read_file", obj{"path": "missing.go"}), tc("read_file", obj{"path": "../etc/passwd"}),
			tc("apply_patch", obj{"path": "x.go", "base_version": "abc", "edits": []obj{{"old_text": "a", "new_text": "b"}}})),
		final("could not"),
	)
	run := h.start(Limits{})
	h.want(run, store.RunCompleted, "")
	res := lastResults(h.model.last())
	if res[0].Status != protocol.ResultError || res[1].Status != protocol.ResultDenied || res[2].Status != protocol.ResultError {
		t.Fatalf("results %+v", res)
	}
}

func TestContractRetriesThenPause(t *testing.T) {
	h := newHarness(t,
		"I will read the file now.",                       // sin JSON
		`{"type":"tool_calls","calls":[]}`,                // llamadas vacías
		call("count_read", obj{}),                         // válida: reinicia el contador
		`{"type":"final"}`,                                // 1
		`{"type":"tool_calls","calls":[{"tool":"nope"}]}`, // 2
		"```json\n{\"type\":\"final\",\"text\":\"x\"",     // 3 → pausa
		final("done after resume"),
	)
	run := h.start(Limits{})
	h.want(run, store.RunPaused, ReasonContract)
	if run.StepCount != 6 || run.Retries != 3 {
		t.Fatalf("run %+v", run)
	}
	// La corrección acompaña a cada respuesta inválida.
	req := h.model.last()
	if req.Messages[2].Role != model.RoleUser || !strings.Contains(req.Messages[2].Content, "did not follow the protocol") {
		t.Fatalf("feedback: %+v", req.Messages[2])
	}
	if !strings.Contains(req.Messages[len(req.Messages)-1].Content, "unknown tool") {
		t.Fatalf("last feedback: %+v", req.Messages[len(req.Messages)-1])
	}
	run = h.resume(run.ID)
	h.want(run, store.RunCompleted, "")
	if run.Retries != 0 || h.path(run.ID) != "created,running,paused,running,completed" {
		t.Fatalf("run %+v path %s", run, h.path(run.ID))
	}
}

func TestNativeTurns(t *testing.T) {
	h := newHarness(t)
	n := 0
	h.model.inner = modelFunc(func(ctx context.Context, req model.Request) (model.Response, error) {
		n++
		switch n {
		case 1:
			return model.Response{Turn: &protocol.ModelTurn{Type: protocol.TurnToolCalls, Calls: []protocol.ToolCall{{Tool: "list_dir"}}}}, nil
		case 2:
			return model.Response{Turn: &protocol.ModelTurn{Type: protocol.TurnFinal}}, nil // texto vacío
		}
		return model.Response{Turn: &protocol.ModelTurn{Type: protocol.TurnFinal, Text: "native ok"}}, nil
	})
	run := h.start(Limits{})
	h.want(run, store.RunCompleted, "")
	acts := h.actions(run.ID)
	if len(acts) != 1 || acts[0].Args != "{}" {
		t.Fatalf("args not normalized: %+v", acts)
	}
	steps, _ := h.st.Steps(context.Background(), run.ID)
	if len(steps) != 3 || steps[1].Kind != store.StepContractError {
		t.Fatalf("steps %+v", steps)
	}
}

type modelFunc func(context.Context, model.Request) (model.Response, error)

func (f modelFunc) Next(ctx context.Context, r model.Request) (model.Response, error) {
	return f(ctx, r)
}

func TestModelErrorPauses(t *testing.T) {
	h := newHarness(t, call("count_read", obj{})) // el guion se acaba
	run := h.start(Limits{})
	h.want(run, store.RunPaused, ReasonModelError)
	if !strings.Contains(run.Reason, "no more replies") {
		t.Fatalf("reason %q", run.Reason)
	}
	h.model.inner = &model.Scripted{Replies: []string{call("count_read", obj{}), final("back")}}
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if h.reads.Load() != 1 {
		t.Fatalf("count_read ran %d times", h.reads.Load())
	}
}

func TestLimits(t *testing.T) {
	t.Run("steps", func(t *testing.T) {
		h := newHarness(t, call("count_read", obj{}), call("count_read", obj{}), call("count_read", obj{}))
		run := h.start(Limits{MaxSteps: 2})
		h.want(run, store.RunFailed, ReasonLimitSteps)
		if h.reads.Load() != 2 || h.model.calls() != 2 {
			t.Fatalf("reads %d calls %d", h.reads.Load(), h.model.calls())
		}
		// Terminada: reanudar no hace nada.
		h.want(h.resume(run.ID), store.RunFailed, ReasonLimitSteps)
	})
	t.Run("time", func(t *testing.T) {
		h := newHarness(t)
		h.model.inner = &model.Scripted{Replies: []string{final("late")}, Delay: 5 * time.Second}
		begin := time.Now()
		run := h.start(Limits{MaxActiveMs: 100})
		h.want(run, store.RunFailed, ReasonLimitTime)
		if time.Since(begin) > 3*time.Second || run.ActiveMs < 100 {
			t.Fatalf("took %v, active %d", time.Since(begin), run.ActiveMs)
		}
	})
	t.Run("time is cumulative across resumes", func(t *testing.T) {
		h := newHarness(t, final("x"))
		run, _ := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g", Limits: Limits{MaxActiveMs: 1000}})
		run.State, run.ActiveMs = store.RunPaused, 1000
		cur, _ := h.st.GetRun(context.Background(), run.ID)
		run.State = store.RunRunning
		h.st.SaveRun(context.Background(), &run, cur.State)
		run.State = store.RunPaused
		h.st.SaveRun(context.Background(), &run, store.RunRunning)
		h.want(h.resume(run.ID), store.RunFailed, ReasonLimitTime)
		if h.model.calls() != 0 {
			t.Fatal("model called after time ran out")
		}
	})
	t.Run("output size", func(t *testing.T) {
		h := newHarness(t, call("big", obj{}), final("x"))
		h.start(Limits{MaxToolOutputBytes: 1024})
		res := lastResults(h.model.last())[0]
		if !res.Truncated || len(res.Output) > 1200 || !strings.Contains(res.Output, "[output truncated") || !utf8Valid(res.Output) {
			t.Fatalf("result %d bytes truncated=%v", len(res.Output), res.Truncated)
		}
	})
	t.Run("transcript size", func(t *testing.T) {
		h := newHarness(t, call("big", obj{}), call("big", obj{}), call("big", obj{}), final("x"))
		run := h.start(Limits{MaxTranscriptBytes: 20 << 10, MaxToolOutputBytes: 64 << 10})
		h.want(run, store.RunFailed, ReasonLimitSize)
	})
	t.Run("writes", func(t *testing.T) {
		h := newHarness(t)
		h.write("a.txt", "a\n")
		h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "a", "b")), final("x")}}
		run := h.start(Limits{MaxWrites: -1})
		h.want(run, store.RunCompleted, "")
		res := lastResults(h.model.last())[0]
		if res.Status != protocol.ResultDenied || !strings.Contains(res.Error, "limit of 0 applied patches") {
			t.Fatalf("result %+v", res)
		}
	})
	t.Run("validation", func(t *testing.T) {
		h := newHarness(t)
		for _, l := range []Limits{{MaxSteps: 501}, {MaxSteps: -3}, {MaxActiveMs: int64(5 * time.Hour / time.Millisecond)}, {MaxToolOutputBytes: 10}, {MaxContractRetries: 11}} {
			if _, err := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g", Limits: l}); err == nil {
				t.Fatalf("limits %+v accepted", l)
			}
		}
		if _, err := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "  "}); err == nil {
			t.Fatal("empty goal accepted")
		}
	})
}

func utf8Valid(s string) bool { return strings.ToValidUTF8(s, "�") == s }

func TestOneActiveRunPerChatAndPinnedProject(t *testing.T) {
	h := newHarness(t)
	h.write("a.txt", "a\n")
	h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "a", "b")), final("x")}}
	run := h.start(Limits{})
	h.want(run, store.RunAwaitingApproval, "")
	_, err := h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "other"})
	if !errors.Is(err, store.ErrChatBusy) || !strings.Contains(err.Error(), run.ID) {
		t.Fatalf("second run: %v", err)
	}
	// Otro chat del mismo proyecto no se bloquea.
	chat2, _ := h.st.CreateChat(context.Background(), h.project.ID, "otro", "cli")
	if _, err := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: chat2.ID, Goal: "g"}); err != nil {
		t.Fatal(err)
	}
	// Tras reiniciar, la ejecución abre la raíz guardada en su proyecto.
	h.restart()
	h.opened = nil
	h.approveAll(run.ID, true)
	h.want(h.resume(run.ID), store.RunCompleted, "")
	if len(h.opened) != 1 || h.opened[0] != h.root {
		t.Fatalf("opened %v", h.opened)
	}
}

func TestCancel(t *testing.T) {
	t.Run("while awaiting approval", func(t *testing.T) {
		h := newHarness(t)
		h.write("a.txt", "a\n")
		h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "a", "b"))}}
		run := h.start(Limits{})
		run, err := h.r.Cancel(context.Background(), run.ID)
		if err != nil {
			t.Fatal(err)
		}
		h.want(run, store.RunCancelled, ReasonCancelled)
		aw := h.actions(run.ID)
		if err := h.r.Decide(context.Background(), run.ID, aw[0].ID, true, ""); !errors.Is(err, ErrWrongState) {
			t.Fatalf("decide after cancel: %v", err)
		}
		h.want(h.resume(run.ID), store.RunCancelled, "")
		if _, err := h.r.Cancel(context.Background(), run.ID); !errors.Is(err, ErrFinished) {
			t.Fatalf("cancel twice: %v", err)
		}
		if h.read("a.txt") != "a\n" {
			t.Fatal("written after cancel")
		}
	})
	t.Run("during model call", func(t *testing.T) {
		h := newHarness(t)
		h.model.inner = &model.Scripted{Replies: []string{final("x")}, Delay: 10 * time.Second}
		run, _ := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
		h.model.onCall = func(int) {
			go func() {
				if _, err := h.r.Cancel(context.Background(), run.ID); err != nil {
					t.Error(err)
				}
			}()
		}
		begin := time.Now()
		got, err := h.r.Resume(context.Background(), run.ID)
		if err != nil || time.Since(begin) > 5*time.Second {
			t.Fatalf("resume: %v after %v", err, time.Since(begin))
		}
		h.want(got, store.RunCancelled, ReasonCancelled)
	})
	t.Run("from another process between actions", func(t *testing.T) {
		h := newHarness(t, turn(tc("count_read", obj{}), tc("side_effect", obj{})), final("x"))
		other, err := store.Open(context.Background(), h.dbPath, store.Options{})
		if err != nil {
			t.Fatal(err)
		}
		defer other.Close()
		otherRunner := New(Config{Store: other})
		var runID string
		h.r.hook = func(p string) error {
			if p == "tool_executed" && h.reads.Load() == 1 && runID != "" {
				if _, err := otherRunner.Cancel(context.Background(), runID); err != nil {
					t.Error(err)
				}
				h.r.hook = nil
			}
			return nil
		}
		run, _ := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
		runID = run.ID
		got, err := h.r.Resume(context.Background(), run.ID)
		if err != nil {
			t.Fatal(err)
		}
		h.want(got, store.RunCancelled, ReasonCancelled)
		// Lo ya ejecutado queda registrado; lo siguiente no se ejecuta.
		acts := h.actions(run.ID)
		if acts[0].State != store.ActionDone || acts[1].State != store.ActionPending || h.effects.Load() != 0 {
			t.Fatalf("actions %+v effects %d", acts, h.effects.Load())
		}
	})
}

func TestInterruptLeavesRunResumable(t *testing.T) {
	h := newHarness(t)
	h.model.inner = &model.Scripted{Replies: []string{call("count_read", obj{}), final("x")}, Delay: 10 * time.Second}
	run, _ := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
	ctx, cancel := context.WithCancel(context.Background())
	h.model.onCall = func(int) { cancel() }
	got, err := h.r.Resume(ctx, run.ID)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
	h.want(got, store.RunRunning, "")
	h.model.onCall = nil
	h.model.inner = &model.Scripted{Replies: []string{call("count_read", obj{}), final("x")}}
	h.want(h.resume(run.ID), store.RunCompleted, "")
}

func TestBusy(t *testing.T) {
	h := newHarness(t)
	h.model.inner = &model.Scripted{Replies: []string{final("x")}, Delay: 300 * time.Millisecond}
	run, _ := h.r.Create(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
	called := make(chan struct{})
	h.model.onCall = func(int) { close(called) }
	done := make(chan error)
	go func() { _, err := h.r.Resume(context.Background(), run.ID); done <- err }()
	<-called
	if _, err := h.r.Resume(context.Background(), run.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("second driver: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// TestCrashRecovery simula la muerte del proceso en cada punto crítico y
// reanuda con un Runner nuevo sobre la misma base.
func TestCrashRecovery(t *testing.T) {
	t.Run("confirmed actions and model turns are not repeated", func(t *testing.T) {
		h := newHarness(t, turn(tc("count_read", obj{}), tc("count_read", obj{"n": 2})), final("x"))
		h.crashAt("tool_started", 2) // muere antes de ejecutar la segunda lectura
		_, err := h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
		if err == nil || !strings.Contains(err.Error(), "simulated crash") {
			t.Fatalf("err %v", err)
		}
		runID, _ := h.st.ActiveRun(context.Background(), h.chat.ID)
		h.restart()
		h.want(h.resume(runID), store.RunCompleted, "")
		if h.reads.Load() != 2 || h.model.calls() != 2 {
			t.Fatalf("reads %d (want 2), model calls %d (want 2)", h.reads.Load(), h.model.calls())
		}
	})
	t.Run("read-only action cut mid-way is re-run", func(t *testing.T) {
		h := newHarness(t, call("count_read", obj{}), final("x"))
		h.crashAt("tool_executed", 1)
		h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
		runID, _ := h.st.ActiveRun(context.Background(), h.chat.ID)
		if a := h.actions(runID)[0]; a.State != store.ActionStarted {
			t.Fatalf("action %s", a.State)
		}
		h.restart()
		h.want(h.resume(runID), store.RunCompleted, "")
		if h.reads.Load() != 2 {
			t.Fatalf("reads %d", h.reads.Load())
		}
	})
	t.Run("side effect with unknown outcome becomes indeterminate", func(t *testing.T) {
		h := newHarness(t, turn(tc("count_read", obj{}), tc("side_effect", obj{})), final("x"))
		h.crashAt("tool_executed", 2) // el efecto ocurrió, pero no se registró
		h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
		runID, _ := h.st.ActiveRun(context.Background(), h.chat.ID)
		h.restart()
		run := h.resume(runID)
		h.want(run, store.RunIndeterminate, ReasonUnknown)
		// Reanudar otra vez no lo repite.
		h.want(h.resume(runID), store.RunIndeterminate, ReasonUnknown)
		if h.effects.Load() != 1 || h.reads.Load() != 1 {
			t.Fatalf("effects %d reads %d", h.effects.Load(), h.reads.Load())
		}
		ind, _ := h.r.Indeterminate(context.Background(), runID)
		if len(ind) != 1 || ind[0].Tool != "side_effect" {
			t.Fatalf("indeterminate %+v", ind)
		}
		if err := h.r.Resolve(context.Background(), runID, ind[0].ID, true); err != nil {
			t.Fatal(err)
		}
		h.want(h.resume(runID), store.RunCompleted, "")
		res := lastResults(h.model.last())
		if res[1].Status != protocol.ResultOK || !strings.Contains(res[1].Output, "confirmed it took effect") || h.effects.Load() != 1 {
			t.Fatalf("results %+v effects %d", res, h.effects.Load())
		}
		if got := h.path(runID); got != "created,running,indeterminate,running,completed" {
			t.Fatalf("path %s", got)
		}
	})
	t.Run("user says side effect did not happen", func(t *testing.T) {
		h := newHarness(t, call("side_effect", obj{}), final("x"))
		h.crashAt("tool_started", 1)
		h.r.Start(context.Background(), StartRequest{ProjectID: h.project.ID, ChatID: h.chat.ID, Goal: "g"})
		runID, _ := h.st.ActiveRun(context.Background(), h.chat.ID)
		h.restart()
		h.want(h.resume(runID), store.RunIndeterminate, ReasonUnknown)
		ind, _ := h.r.Indeterminate(context.Background(), runID)
		if err := h.r.Resolve(context.Background(), runID, ind[0].ID, false); err != nil {
			t.Fatal(err)
		}
		h.want(h.resume(runID), store.RunCompleted, "")
		if res := lastResults(h.model.last()); res[0].Status != protocol.ResultError || h.effects.Load() != 0 {
			t.Fatalf("results %+v effects %d", res, h.effects.Load())
		}
	})
	t.Run("patch written but not recorded", func(t *testing.T) {
		h := newHarness(t)
		h.write("a.txt", "one\n")
		h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "one", "two")), final("x")}}
		run := h.start(Limits{})
		h.approveAll(run.ID, true)
		h.crashAt("patch_applied", 1)
		if _, err := h.r.Resume(context.Background(), run.ID); err == nil {
			t.Fatal("expected crash")
		}
		if h.read("a.txt") != "two\n" || h.actions(run.ID)[0].State != store.ActionStarted {
			t.Fatal("setup: write should have happened without being recorded")
		}
		h.restart()
		h.want(h.resume(run.ID), store.RunCompleted, "")
		res := lastResults(h.model.last())
		if res[0].Status != protocol.ResultOK || !strings.Contains(res[0].Output, "Patched a.txt") || h.read("a.txt") != "two\n" {
			t.Fatalf("result %+v", res)
		}
	})
	t.Run("patch approved but not written", func(t *testing.T) {
		h := newHarness(t)
		h.write("a.txt", "one\n")
		h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "one", "two")), final("x")}}
		run := h.start(Limits{})
		h.approveAll(run.ID, true)
		h.crashAt("patch_started", 1)
		h.r.Resume(context.Background(), run.ID)
		if h.read("a.txt") != "one\n" {
			t.Fatal("setup: nothing should be written yet")
		}
		h.restart()
		h.want(h.resume(run.ID), store.RunCompleted, "")
		if h.read("a.txt") != "two\n" {
			t.Fatal("approved patch not applied after restart")
		}
		// La aprobación no se volvió a pedir.
		for _, e := range h.events {
			if e.Kind == EventApprovalNeeded && e.Run.State == store.RunRunning && e.Action != nil && e.Action.State == store.ActionStarted {
				t.Fatal("approval asked again")
			}
		}
		if got := h.path(run.ID); got != "created,running,awaiting_approval,running,completed" {
			t.Fatalf("path %s", got)
		}
	})
	t.Run("patch cut and file changed by someone else", func(t *testing.T) {
		h := newHarness(t)
		h.write("a.txt", "one\n")
		h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "one", "two")), final("x")}}
		run := h.start(Limits{})
		h.approveAll(run.ID, true)
		h.crashAt("patch_applied", 1)
		h.r.Resume(context.Background(), run.ID)
		h.write("a.txt", "edited by hand\n")
		h.restart()
		h.want(h.resume(run.ID), store.RunIndeterminate, ReasonUnknown)
		if h.read("a.txt") != "edited by hand\n" {
			t.Fatal("hand edit overwritten")
		}
		ind, _ := h.r.Indeterminate(context.Background(), run.ID)
		h.r.Resolve(context.Background(), run.ID, ind[0].ID, false)
		h.want(h.resume(run.ID), store.RunCompleted, "")
	})
	t.Run("proposal survives restart while awaiting", func(t *testing.T) {
		h := newHarness(t)
		h.write("a.txt", "one\n")
		h.model.inner = &model.Scripted{Replies: []string{call("apply_patch", patchArgs(h, "a.txt", "one", "two")), final("x")}}
		run := h.start(Limits{})
		h.restart()
		h.want(h.resume(run.ID), store.RunAwaitingApproval, ReasonApproval)
		h.approveAll(run.ID, true)
		h.restart()
		h.want(h.resume(run.ID), store.RunCompleted, "")
		if h.read("a.txt") != "two\n" {
			t.Fatal("not applied")
		}
	})
}

func TestClip(t *testing.T) {
	for _, c := range []struct {
		in   string
		n    int
		want string
	}{
		{"hello", 10, "hello"},
		{"hello", 3, "hel…"},
		{"añb", 2, "a…"}, // ñ son 2 bytes: no se parte
		{"日本", 4, "日…"},
	} {
		if got := clip(c.in, c.n, "…"); got != c.want {
			t.Errorf("clip(%q,%d) = %q, want %q", c.in, c.n, got, c.want)
		}
	}
}

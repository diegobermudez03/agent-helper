package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/connectors"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Guiones de modelo simulado.
var scripts = map[string]string{
	// Lee, propone crear notes.txt y termina.
	"patch": `[
		{"type":"tool_calls","calls":[{"tool":"list_dir","args":{"path":"."}}]},
		{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"notes.txt","base_version":"new","content":"hola\n"}}]},
		{"type":"final","text":"Listo."}
	]`,
	"final": `[{"type":"final","text":"Respuesta directa."}]`,
}

type harness struct {
	t       *testing.T
	base    string
	project string
	home    string // carpeta personal falsa (Config.Home)
	keys    *keyring.Memory
	st      *store.Store
	svc     *Service
	cancel  context.CancelFunc
	srvDone chan struct{}
	c       *ipc.Client
	// tweak cambia la configuración del servicio antes de arrancarlo.
	tweak func(*Config)
}

// newHarness levanta el servicio detrás de un socket real. Las rutas van en
// la carpeta temporal corta del sistema (/tmp en Unix): las de t.TempDir()
// en macOS no caben en sun_path.
func newHarness(t *testing.T, delay time.Duration) *harness {
	t.Helper()
	return newHarnessWith(t, delay, nil)
}

// newHarnessWith es newHarness con cambios en la configuración del servicio.
func newHarnessWith(t *testing.T, delay time.Duration, tweak func(*Config)) *harness {
	t.Helper()
	base, err := tmpdir.Make("svc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	h := &harness{t: t, base: base, project: filepath.Join(base, "proj"), home: filepath.Join(base, "home"), keys: keyring.NewMemory(), tweak: tweak}
	for _, d := range []string{h.project, h.home, filepath.Join(base, "scripts")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(h.project, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, body := range scripts {
		if err := os.WriteFile(filepath.Join(base, "scripts", name+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.start(delay)
	return h
}

func (h *harness) start(delay time.Duration) {
	t := h.t
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	st, err := store.Open(ctx, filepath.Join(h.base, "agentd.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Store:     st,
		DataDir:   h.base,
		Home:      h.home,
		Keyring:   h.keys,
		Providers: &Providers{OllamaURL: "http://127.0.0.1:1", ScriptsDir: filepath.Join(h.base, "scripts"), ScriptDelay: delay},
		// mcp_search no sale a internet en las pruebas.
		MCPRegistry: connectors.RegistryOff,
		Logf:        t.Logf,
	}
	if h.tweak != nil {
		h.tweak(&cfg)
	}
	svc := New(cfg)
	srv, err := ipc.Listen(ipc.ServerConfig{Dir: filepath.Join(h.base, "e"), Protocol: ipc.ProtocolVersion, Engine: "test", Methods: svc.Methods()})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { srv.Serve(ctx); close(done) }()
	c, err := ipc.Dial(ctx, srv.Path(), ipc.ProtocolVersion, "test")
	if err != nil {
		t.Fatal(err)
	}
	h.st, h.svc, h.cancel, h.srvDone, h.c = st, svc, cancel, done, c
	t.Cleanup(h.stop)
}

// stop apaga el motor como SIGTERM: cancela, espera a las ejecuciones y
// cierra la base.
func (h *harness) stop() {
	if h.cancel == nil {
		return
	}
	h.c.Close()
	h.cancel()
	<-h.srvDone
	h.svc.Wait()
	h.st.Close()
	h.cancel = nil
}

func (h *harness) call(method string, params, out any) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return h.c.Call(ctx, method, params, out)
}

func (h *harness) must(method string, params, out any) {
	h.t.Helper()
	if err := h.call(method, params, out); err != nil {
		h.t.Fatalf("%s: %v", method, err)
	}
}

// chat crea un chat con la carpeta de prueba. Devuelve su detalle y su
// resumen (el mismo chat), como antes devolvía proyecto y chat.
func (h *harness) chat(provider string) (api.ChatDetail, api.Chat) {
	h.t.Helper()
	var d api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Workdir: h.project, Title: "chat " + provider, Provider: provider}, &d)
	return d, d.Chat
}

func (h *harness) startRun(chatID, goal string) api.Run {
	h.t.Helper()
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: chatID, Goal: goal}, &r)
	return r
}

// waitState consulta runs.get hasta que la ejecución llega a want y el motor
// deja de avanzarla.
func (h *harness) waitState(runID, want string) api.RunDetail {
	h.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	var d api.RunDetail
	for time.Now().Before(deadline) {
		d = api.RunDetail{} // los campos omitempty no se pisan al decodificar
		h.must(api.MethodRunsGet, api.RunParams{RunID: runID}, &d)
		if d.Run.State == want && !d.Run.Driving {
			return d
		}
		time.Sleep(10 * time.Millisecond)
	}
	h.t.Fatalf("run %s: state %s (driving %v, reason %q, driver error %q), want %s", runID, d.Run.State, d.Run.Driving, d.Run.Reason, d.Run.DriverError, want)
	return d
}

func code(err error) string {
	var ie *ipc.Error
	if errors.As(err, &ie) {
		return ie.Code
	}
	return ""
}

func awaitingAction(t *testing.T, d api.RunDetail) api.Action {
	t.Helper()
	for _, a := range d.Actions {
		if a.State == api.ActionAwaitingApproval {
			return a
		}
	}
	t.Fatalf("no action awaiting approval: %+v", d.Actions)
	return api.Action{}
}

func TestApproveAndSwitchChatsDoesNotRedirect(t *testing.T) {
	h := newHarness(t, 0)
	_, chatA := h.chat("script:patch")
	_, chatB := h.chat("script:final")

	runA := h.startRun(chatA.ID, "crea notes.txt")
	d := h.waitState(runA.ID, api.RunAwaitingApproval)
	act := awaitingAction(t, d)
	if act.Tool != "apply_patch" || act.Proposal == nil || !act.Proposal.Create || act.Proposal.Path != "notes.txt" ||
		!strings.Contains(act.Proposal.Diff, "+hola") || act.Proposal.Added != 1 {
		t.Fatalf("proposal = %+v / %+v", act, act.Proposal)
	}
	if _, err := os.Stat(filepath.Join(h.project, "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("file written before approval: %v", err)
	}

	// Mientras A espera, el usuario pasa al chat B y lanza otra ejecución.
	runB := h.startRun(chatB.ID, "pregunta")
	dB := h.waitState(runB.ID, api.RunCompleted)
	if dB.Run.ChatID != chatB.ID || dB.Run.FinalText != "Respuesta directa." {
		t.Fatalf("run B = %+v", dB.Run)
	}
	// A sigue fijada a su chat, esperando, y su chat no admite otra.
	h.must(api.MethodRunsGet, api.RunParams{RunID: runA.ID}, &d)
	if d.Run.ChatID != chatA.ID || d.Run.State != api.RunAwaitingApproval {
		t.Fatalf("run A moved: %+v", d.Run)
	}
	if err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: chatA.ID, Goal: "otra"}, nil); code(err) != api.CodeChatBusy {
		t.Fatalf("second run in busy chat: %v", err)
	}
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &chats)
	byID := map[string]api.Chat{}
	for _, c := range chats.Chats {
		byID[c.ID] = c
	}
	if a, b := byID[chatA.ID], byID[chatB.ID]; len(chats.Chats) != 2 || a.ActiveRunID != runA.ID || a.ActiveRunState != api.RunAwaitingApproval || b.ActiveRunID != "" {
		t.Fatalf("chats = %+v", chats.Chats)
	}

	// Aprobar desde la "UI" aplica y la ejecución termina en su chat.
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: runA.ID, ActionID: act.ID, Approve: true}, nil)
	d = h.waitState(runA.ID, api.RunCompleted)
	if d.Run.ChatID != chatA.ID || d.Run.FinalText != "Listo." {
		t.Fatalf("run A = %+v", d.Run)
	}
	if b, err := os.ReadFile(filepath.Join(h.project, "notes.txt")); err != nil || string(b) != "hola\n" {
		t.Fatalf("notes.txt = %q, %v", b, err)
	}
	last := d.Actions[len(d.Actions)-1]
	if last.State != api.ActionDone || last.Status != string(protocol.ResultOK) || last.Proposal == nil {
		t.Fatalf("patch action = %+v", last)
	}
	var runs api.RunsResult
	h.must(api.MethodRunsList, api.RunsParams{ChatID: chatA.ID}, &runs)
	if len(runs.Runs) != 1 || runs.Runs[0].ID != runA.ID {
		t.Fatalf("runs of A = %+v", runs.Runs)
	}
	// Decidir otra vez ya no corresponde.
	if err := h.call(api.MethodRunsDecide, api.DecideParams{RunID: runA.ID, ActionID: act.ID, Approve: true}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("decide twice: %v", err)
	}
}

func TestRejectDoesNotWrite(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("script:patch")
	r := h.startRun(c.ID, "crea notes.txt")
	act := awaitingAction(t, h.waitState(r.ID, api.RunAwaitingApproval))
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: act.ID, Approve: false}, nil)
	d := h.waitState(r.ID, api.RunCompleted)
	if _, err := os.Stat(filepath.Join(h.project, "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("rejected patch was written: %v", err)
	}
	last := d.Actions[len(d.Actions)-1]
	if last.Status != string(protocol.ResultDenied) || !strings.Contains(last.Error, "reject") {
		t.Fatalf("rejected action = %+v", last)
	}
}

func TestCancelRunningRun(t *testing.T) {
	h := newHarness(t, time.Minute) // el modelo "piensa" un minuto
	_, c := h.chat("script:final")
	r := h.startRun(c.ID, "algo")
	var d api.RunDetail
	for range 500 {
		h.must(api.MethodRunsGet, api.RunParams{RunID: r.ID}, &d)
		if d.Run.State == api.RunRunning {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if d.Run.State != api.RunRunning || !d.Run.Driving {
		t.Fatalf("run = %+v", d.Run)
	}
	start := time.Now()
	var got api.Run
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, &got)
	if got.State != api.RunCancelled {
		t.Fatalf("cancel = %+v", got)
	}
	d = h.waitState(r.ID, api.RunCancelled)
	if time.Since(start) > 5*time.Second || d.Run.DriverError != "" {
		t.Fatalf("cancel took %s, driver error %q", time.Since(start), d.Run.DriverError)
	}
	// El chat queda libre y cancelar otra vez no corresponde.
	if err := h.call(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("cancel twice: %v", err)
	}
	if err := h.call(api.MethodRunsResume, api.RunParams{RunID: r.ID}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("resume cancelled: %v", err)
	}
}

func TestCancelAwaitingApproval(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("script:patch")
	r := h.startRun(c.ID, "crea notes.txt")
	act := awaitingAction(t, h.waitState(r.ID, api.RunAwaitingApproval))
	h.must(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil)
	h.waitState(r.ID, api.RunCancelled)
	if err := h.call(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: act.ID, Approve: true}, nil); code(err) != api.CodeWrongState {
		t.Fatalf("approve after cancel: %v", err)
	}
	if _, err := os.Stat(filepath.Join(h.project, "notes.txt")); !os.IsNotExist(err) {
		t.Fatalf("cancelled patch was written: %v", err)
	}
}

func TestEngineRestartResumesRunningRun(t *testing.T) {
	h := newHarness(t, 300*time.Millisecond)
	_, c := h.chat("script:final")
	r := h.startRun(c.ID, "algo")
	time.Sleep(50 * time.Millisecond) // el modelo está "pensando"
	h.stop()                          // SIGTERM del motor
	st, err := store.Open(context.Background(), filepath.Join(h.base, "agentd.db"), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := st.GetRun(context.Background(), r.ID)
	st.Close()
	if err != nil || got.State != store.RunRunning {
		t.Fatalf("after stop: %+v, %v", got, err)
	}
	h.start(0)
	d := h.waitState(r.ID, api.RunCompleted)
	if d.Run.FinalText != "Respuesta directa." {
		t.Fatalf("resumed run = %+v", d.Run)
	}
}

func TestModelErrorPausesAndResumeRetries(t *testing.T) {
	h := newHarness(t, 0)
	_, c := h.chat("ollama:nada") // Ollama en un puerto cerrado
	r := h.startRun(c.ID, "algo")
	d := h.waitState(r.ID, api.RunPaused)
	if !strings.HasPrefix(d.Run.Reason, "model_error") {
		t.Fatalf("paused run = %+v", d.Run)
	}
	h.must(api.MethodRunsResume, api.RunParams{RunID: r.ID}, nil)
	d = h.waitState(r.ID, api.RunPaused) // vuelve a pausar: Ollama sigue sin responder
	if d.Run.StepCount != 0 {
		t.Fatalf("a failed model call counted as a step: %+v", d.Run)
	}
}

func TestValidationErrors(t *testing.T) {
	h := newHarness(t, 0)
	p, _ := h.chat("script:final")
	cases := []struct {
		method string
		params any
		want   string
	}{
		{api.MethodChatsCreate, api.CreateChatParams{Workdir: "relativo", Title: "x", Provider: "script:final"}, api.CodeInvalid},
		{api.MethodChatsCreate, api.CreateChatParams{Workdir: filepath.Join(h.project, "main.go"), Title: "x", Provider: "script:final"}, api.CodeInvalid},
		{api.MethodChatsCreate, api.CreateChatParams{Workdir: "/", Title: "x", Provider: "script:final"}, api.CodeInvalid},
		{api.MethodChatsCreate, api.CreateChatParams{Title: "x", Provider: "gpt"}, api.CodeInvalid},
		{api.MethodChatsCreate, api.CreateChatParams{Title: "x", Provider: "script:../final"}, api.CodeInvalid},
		{api.MethodChatsCreate, api.CreateChatParams{Title: "x", Provider: "script:noexiste"}, api.CodeInvalid},
		// Sin nombre vale (se llama "Chat nuevo" hasta su primer mensaje, TASK-070); sin proveedor, no.
		{api.MethodChatsCreate, api.CreateChatParams{Title: " "}, api.CodeInvalid},
		{api.MethodChatsCreate, api.CreateChatParams{Title: "x", Provider: "script:final", PermissionMode: "nunca"}, api.CodeInvalid},
		{api.MethodChatsGet, api.ChatParams{ChatID: "chat_x"}, api.CodeNotFound},
		{api.MethodChatsUpdate, api.UpdateChatParams{ChatID: p.ID, Workdir: ptr("relativo")}, api.CodeInvalid},
		{api.MethodChatsRename, api.RenameChatParams{ChatID: p.ID, Title: " "}, api.CodeInvalid},
		{api.MethodSettingsUpdate, api.UpdateSettingsParams{PermissionMode: ptr("")}, api.CodeInvalid},
		{api.MethodRunsStart, api.StartRunParams{Goal: "x"}, api.CodeInvalid},
		{api.MethodRunsStart, api.StartRunParams{ChatID: "chat_x", Goal: "x"}, api.CodeNotFound},
		{api.MethodRunsGet, api.RunParams{RunID: "run_x"}, api.CodeNotFound},
		{api.MethodRunsGet, json.RawMessage(`{"run_id":1}`), api.CodeInvalid},
	}
	for _, tc := range cases {
		if err := h.call(tc.method, tc.params, nil); code(err) != tc.want {
			t.Errorf("%s %v: err %v, want code %s", tc.method, tc.params, err, tc.want)
		}
	}
	var prov api.ProvidersResult
	h.must(api.MethodProvidersList, nil, &prov)
	if prov.Notice == "" || len(prov.Providers) != 5 || prov.Providers[0].ID != "assisted:chatgpt" || prov.Providers[3].ID != "script:final" {
		t.Fatalf("providers = %+v", prov)
	}
}

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"time"
)

// Una base creada con el esquema 1 y con datos pasa al esquema 2 sin perder
// ejecuciones ni sus filas hijas (reconstruir runs con las claves foráneas
// encendidas las borraría en cascada).
func TestMigrationFromV1KeepsData(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "v1.db")
	raw, err := sql.Open("sqlite", "file:"+file+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	v1, err := migrationFiles.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		string(v1),
		`PRAGMA user_version = 1`,
		`INSERT INTO projects VALUES ('prj_1', 'demo', '/tmp/demo', 1)`,
		`INSERT INTO chats VALUES ('chat_1', 'prj_1', 'chat', 'cli', 1)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, created_at, updated_at)
			VALUES ('run_1', 'prj_1', 'chat_1', 'goal', '{}', 'awaiting_approval', 1, 1, 1)`,
		`INSERT INTO run_events (run_id, at, from_state, to_state) VALUES ('run_1', 1, 'running', 'awaiting_approval')`,
		`INSERT INTO steps (run_id, n, kind, raw, created_at) VALUES ('run_1', 1, 'turn', '{}', 1)`,
		`INSERT INTO actions (id, run_id, step, idx, tool, args, state, created_at, updated_at)
			VALUES ('act_1', 'run_1', 1, 0, 'apply_patch', '{}', 'awaiting_approval', 1, 1)`,
	} {
		if _, err := raw.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	raw.Close()

	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v != len(mustMigrations(t)) {
		t.Fatalf("version %d", v)
	}
	r, err := s.GetRun(ctx, "run_1")
	if err != nil || r.State != RunAwaitingApproval || r.StepCount != 1 || r.PendingPrompt != "" || r.Reply != "" || r.Context != "" ||
		r.Workdir != "/tmp/demo" {
		t.Fatalf("run = %+v, %v", r, err)
	}
	if st, _ := s.Steps(ctx, "run_1"); len(st) != 1 {
		t.Fatalf("steps = %+v", st)
	}
	if a, _ := s.Actions(ctx, "run_1"); len(a) != 1 {
		t.Fatalf("actions = %+v", a)
	}
	if ev, _ := s.Events(ctx, "run_1"); len(ev) != 1 {
		t.Fatalf("events = %+v", ev)
	}
	var fk int
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d, %v", fk, err)
	}
	// El esquema nuevo conserva las reglas: una activa por chat, fijación y
	// el estado nuevo.
	if _, err := s.CreateRun(ctx, NewRun{ProjectID: "prj_1", ChatID: "chat_1", Goal: "x", Limits: "{}", Workdir: "/x"}); err == nil {
		t.Fatal("second active run in the chat was accepted")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET goal = 'other' WHERE id = 'run_1'`); err == nil {
		t.Fatal("pinned goal changed")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET context = 'other' WHERE id = 'run_1'`); err == nil {
		t.Fatal("pinned context changed")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET workdir = '/other' WHERE id = 'run_1'`); err == nil {
		t.Fatal("pinned workdir changed")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET state = 'awaiting_reply' WHERE id = 'run_1'`); err != nil {
		t.Fatalf("awaiting_reply rejected: %v", err)
	}
	// Borrar el chat sigue borrando en cascada (las claves foráneas apuntan a
	// la tabla nueva).
	if _, err := s.db.ExecContext(ctx, `DELETE FROM chats WHERE id = 'chat_1'`); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.Actions(ctx, "run_1"); len(a) != 0 {
		t.Fatalf("cascade lost: %+v", a)
	}
}

func mustMigrations(t *testing.T) []migration {
	t.Helper()
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

// rawAtVersion crea una base con las primeras n migraciones aplicadas a mano
// (como la dejaría un motor anterior) y ejecuta seed sobre ella.
func rawAtVersion(t *testing.T, n int, seed []string) string {
	t.Helper()
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "old.db")
	raw, err := sql.Open("sqlite", "file:"+file+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	for _, m := range mustMigrations(t)[:n] {
		if _, err := raw.ExecContext(ctx, m.sql); err != nil {
			t.Fatalf("%s: %v", m.name, err)
		}
	}
	for _, q := range append([]string{fmt.Sprintf("PRAGMA user_version = %d", n)}, seed...) {
		if _, err := raw.ExecContext(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return file
}

// TASK-018: una base del esquema 3 (proyecto = carpeta) pasa al 4 sin perder
// proyectos, chats, ejecuciones ni acciones. La carpeta queda como workdir
// del proyecto y fijada en cada ejecución; borrar un proyecto sigue borrando
// en cascada sus chats.
func TestMigrationFromV3SeparatesProjectAndFolder(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 3, []string{
		`INSERT INTO projects VALUES ('prj_a', 'billing', '/w/billing', 1)`,
		`INSERT INTO projects VALUES ('prj_b', 'notes', '/w/notes', 2)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1)`,
		`INSERT INTO chats VALUES ('chat_b', 'prj_b', 'b', 'script:x', 2)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, final_text, context, created_at, updated_at, finished_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'completed', 2, 'done', 'earlier', 1, 2, 2)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, created_at, updated_at)
			VALUES ('run_b', 'prj_b', 'chat_b', 'write', '{}', 'awaiting_reply', 1, 'send this', 3, 3)`,
		`INSERT INTO steps (run_id, n, kind, raw, created_at) VALUES ('run_a', 1, 'turn', '{}', 1)`,
		`INSERT INTO actions (id, run_id, step, idx, tool, args, state, result, created_at, updated_at)
			VALUES ('act_a', 'run_a', 1, 0, 'read_file', '{}', 'done', '{}', 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ps, err := s.ListProjects(ctx)
	if err != nil || len(ps) != 2 {
		t.Fatalf("projects = %+v, %v", ps, err)
	}
	if ps[0].ID != "prj_a" || ps[0].Name != "billing" || ps[0].Workdir != "/w/billing" || ps[0].Memory != "" || ps[0].MemoryRev != 0 ||
		ps[1].Workdir != "/w/notes" {
		t.Fatalf("projects = %+v", ps)
	}
	ra, err := s.GetRun(ctx, "run_a")
	if err != nil || ra.Workdir != "/w/billing" || ra.Context != "earlier" || ra.FinalText != "done" || ra.State != RunCompleted {
		t.Fatalf("run_a = %+v, %v", ra, err)
	}
	rb, err := s.GetRun(ctx, "run_b")
	if err != nil || rb.Workdir != "/w/notes" || rb.PendingPrompt != "send this" || rb.State != RunAwaitingReply {
		t.Fatalf("run_b = %+v, %v", rb, err)
	}
	if runs, _ := s.ProjectRuns(ctx, "prj_a"); len(runs) != 1 {
		t.Fatalf("project runs = %+v", runs)
	}
	if a, _ := s.Actions(ctx, "run_a"); len(a) != 1 {
		t.Fatalf("actions = %+v", a)
	}
	// La carpeta ya no identifica al proyecto: dos proyectos pueden
	// compartirla, y cambiarla no toca las ejecuciones existentes.
	if _, err := s.CreateProject(ctx, "otro", "/w/billing"); err != nil {
		t.Fatalf("second project on the same folder: %v", err)
	}
	if err := s.SetProjectWorkdir(ctx, "prj_a", ""); err != nil {
		t.Fatal(err)
	}
	if ra, _ := s.GetRun(ctx, "run_a"); ra.Workdir != "/w/billing" {
		t.Fatalf("run workdir followed the project: %q", ra.Workdir)
	}
	if _, err := s.db.ExecContext(ctx, `DELETE FROM projects WHERE id = 'prj_b'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetChat(ctx, "chat_b"); err == nil {
		t.Fatal("deleting a project no longer cascades to its chats")
	}
}

// TASK-019: una base del esquema 4 pasa al 5. Las ejecuciones existentes
// quedan con instrucciones completas, sin tope de mensaje y con la memoria
// base en 0; intro y memory_base_rev quedan fijadas; el ciclo guarda su
// memoria en la misma transacción que su paso.
func TestMigrationFromV4AddsCycleFields(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 4, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', 'm', 3, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, workdir, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_reply', 1, 'send this', '/w/billing', 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.GetRun(ctx, "run_a")
	if err != nil || r.Intro != IntroFull || r.MaxMessageBytes != 0 || r.MemoryBaseRev != 0 || r.MemorySavedRev != 0 ||
		r.PendingPrompt != "send this" {
		t.Fatalf("run_a = %+v, %v", r, err)
	}
	for _, q := range []string{`UPDATE runs SET intro = 'short'`, `UPDATE runs SET memory_base_rev = 9`} {
		if _, err := s.db.ExecContext(ctx, q); err == nil {
			t.Fatalf("%s: pinned field changed", q)
		}
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET max_message_bytes = 8000`); err != nil {
		t.Fatalf("max_message_bytes should change: %v", err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET state = 'cancelled' WHERE id = 'run_a'`); err != nil {
		t.Fatal(err)
	}
	// Una ejecución nueva toma la revisión actual de la memoria si no se
	// indica otra.
	nr, err := s.CreateRun(ctx, NewRun{ProjectID: "prj_a", ChatID: "chat_a", Goal: "x", Limits: "{}", Workdir: "/w/billing", Intro: IntroShort, MaxMessageBytes: 20000})
	if err != nil || nr.MemoryBaseRev != 3 || nr.Intro != IntroShort {
		t.Fatalf("new run = %+v, %v", nr, err)
	}
	got, _ := s.GetRun(ctx, nr.ID)
	if got.MemoryBaseRev != 3 || got.Intro != IntroShort || got.MaxMessageBytes != 20000 {
		t.Fatalf("stored run = %+v", got)
	}
}

// TASK-027: una base del esquema 5 con datos pasa al 6. Los proyectos quedan
// en Preguntar, las acciones sin marca de aprobación automática (la que
// espera, sigue esperando) y el CHECK rechaza modos desconocidos.
func TestMigrationFromV5AddsPermissionMode(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 5, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', 'm', 2, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, workdir, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_approval', 1, '/w/billing', 1, 1)`,
		`INSERT INTO steps (run_id, n, kind, raw, created_at) VALUES ('run_a', 1, 'turn', '{}', 1)`,
		`INSERT INTO actions (id, run_id, step, idx, tool, args, state, proposal, created_at, updated_at)
			VALUES ('act_a', 'run_a', 1, 0, 'run_command', '{}', 'awaiting_approval', '{"command":"ls"}', 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	p, err := s.GetProject(ctx, "prj_a")
	if err != nil || p.PermissionMode != PermissionAsk || p.Memory != "m" || p.MemoryRev != 2 || p.Workdir != "/w/billing" {
		t.Fatalf("project = %+v, %v", p, err)
	}
	a, err := s.GetAction(ctx, "act_a")
	if err != nil || a.AutoApproved || a.State != ActionAwaitingApproval || a.Proposal != `{"command":"ls"}` {
		t.Fatalf("action = %+v, %v", a, err)
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE projects SET permission_mode = 'yolo'`); err == nil {
		t.Fatal("unknown permission mode accepted")
	}
	if err := s.SetPermissionMode(ctx, "prj_a", "yolo"); err == nil {
		t.Fatal("SetPermissionMode accepted an unknown mode")
	}
	if err := s.SetPermissionMode(ctx, "prj_a", PermissionNoAsk); err != nil {
		t.Fatal(err)
	}
	if err := s.SetPermissionMode(ctx, "prj_missing", PermissionNoAsk); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project: %v", err)
	}
	a.State, a.AutoApproved = ActionApproved, true
	if err := s.SaveAction(ctx, &a, ActionAwaitingApproval); err != nil {
		t.Fatal(err)
	}
	p, _ = s.GetProject(ctx, "prj_a")
	a, _ = s.GetAction(ctx, "act_a")
	if p.PermissionMode != PermissionNoAsk || !a.AutoApproved || a.State != ActionApproved {
		t.Fatalf("after update: %+v %+v", p, a)
	}
	// Un proyecto nuevo empieza en Preguntar.
	np, err := s.CreateProject(ctx, "new", "")
	if err != nil || np.PermissionMode != PermissionAsk {
		t.Fatalf("%+v %v", np, err)
	}
	if got, _ := s.GetProject(ctx, np.ID); got.PermissionMode != PermissionAsk {
		t.Fatalf("stored %+v", got)
	}
}

// TASK-023: una base del esquema 6 con datos pasa al 7 sin perderlos y con la
// tabla de servidores MCP vacía; los nombres no distinguen mayúsculas.
func TestMigrationFromV6AddsMCPServers(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 6, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at, permission_mode) VALUES ('prj_a', 'billing', '/w/billing', 'm', 2, 1, 'no_ask')`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if p, err := s.GetProject(ctx, "prj_a"); err != nil || p.PermissionMode != PermissionNoAsk || p.Memory != "m" {
		t.Fatalf("project = %+v, %v", p, err)
	}
	if l, err := s.ListMCPServers(ctx); err != nil || len(l) != 0 {
		t.Fatalf("servers = %+v, %v", l, err)
	}
	m, err := s.SaveMCPServer(ctx, MCPServer{Name: "GitHub", Command: "npx", Args: []string{"-y", "pkg"},
		Env: map[string]string{"LOG": "1"}, SecretNames: []string{"GITHUB_TOKEN"}, Enabled: true})
	if err != nil || m.ID == "" || !m.Enabled || m.Args[1] != "pkg" || m.Env["LOG"] != "1" || m.SecretNames[0] != "GITHUB_TOKEN" {
		t.Fatalf("saved = %+v, %v", m, err)
	}
	if _, err := s.SaveMCPServer(ctx, MCPServer{Name: "github", Command: "x"}); !errors.Is(err, ErrNameTaken) {
		t.Fatalf("duplicate name: %v", err)
	}
	m.Enabled, m.Args, m.Env, m.SecretNames = false, nil, nil, nil
	m2, err := s.SaveMCPServer(ctx, m)
	if err != nil || m2.Enabled || len(m2.Args) != 0 || len(m2.Env) != 0 || len(m2.SecretNames) != 0 || m2.Name != "GitHub" {
		t.Fatalf("updated = %+v, %v", m2, err)
	}
	if _, err := s.SaveMCPServer(ctx, MCPServer{ID: "mcp_missing", Name: "x", Command: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
	if err := s.DeleteMCPServer(ctx, m.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetMCPServer(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	if err := s.DeleteMCPServer(ctx, m.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

// TASK-022: una base del esquema 7 con datos pasa al 8. El chat queda en su
// primera conversación, sin tamaño, y la ejecución sin traspaso. SetReply
// suma cada intercambio a la conversación y, si el texto era un traspaso,
// pasa el chat a la siguiente y lo registra.
func TestMigrationFromV7AddsConversations(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 7, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, workdir, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_reply', 1, 'send this', '/w/billing', 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := s.GetChat(ctx, "chat_a")
	if err != nil || c.Conversation != 1 || c.ConversationBytes != 0 {
		t.Fatalf("chat = %+v, %v", c, err)
	}
	r, err := s.GetRun(ctx, "run_a")
	if err != nil || r.HandoffStep != -1 || r.HandoffReason != "" || r.ConversationBudget != 0 || r.NewConversation() {
		t.Fatalf("run = %+v, %v", r, err)
	}
	// Intercambio normal: "send this" (9) + respuesta (5).
	if err := s.SetReply(ctx, "run_a", 1, "hello"); err != nil {
		t.Fatal(err)
	}
	if c, _ = s.GetChat(ctx, "chat_a"); c.Conversation != 1 || c.ConversationBytes != 14 {
		t.Fatalf("after reply: %+v", c)
	}
	// El texto del paso 2 es un traspaso: al responder, el chat pasa a la
	// conversación 2 y su tamaño empieza en ese intercambio.
	r, _ = s.GetRun(ctx, "run_a")
	r.Reply, r.StepCount, r.PendingPrompt, r.HandoffStep, r.HandoffReason = "", 2, "handoff text", 2, "budget"
	if err := s.SaveRun(ctx, &r, RunAwaitingReply); err != nil {
		t.Fatal(err)
	}
	if !r.NewConversation() {
		t.Fatal("NewConversation should be true")
	}
	if err := s.SetReply(ctx, "run_a", 2, "ok"); err != nil {
		t.Fatal(err)
	}
	if c, _ = s.GetChat(ctx, "chat_a"); c.Conversation != 2 || c.ConversationBytes != len("handoff text")+2 {
		t.Fatalf("after handoff: %+v", c)
	}
	hs, err := s.Handoffs(ctx, "run_a")
	if err != nil || len(hs) != 1 || hs[0].Step != 2 || hs[0].Conversation != 2 || hs[0].Reason != "budget" || hs[0].PrevBytes != 14 {
		t.Fatalf("handoffs = %+v, %v", hs, err)
	}
	// Una respuesta rechazada no cuenta.
	if err := s.SetReply(ctx, "run_a", 2, "again"); !errors.Is(err, ErrReplyRejected) {
		t.Fatalf("second reply: %v", err)
	}
	if c, _ = s.GetChat(ctx, "chat_a"); c.ConversationBytes != len("handoff text")+2 {
		t.Fatalf("rejected reply counted: %+v", c)
	}
	// Una ejecución nueva con traspaso desde el primer mensaje.
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET state = 'cancelled' WHERE id = 'run_a'`); err != nil {
		t.Fatal(err)
	}
	nr, err := s.CreateRun(ctx, NewRun{ProjectID: "prj_a", ChatID: "chat_a", Goal: "x", Limits: "{}", Workdir: "/w/billing",
		ConversationBudget: 64000, HandoffReason: "budget"})
	if err != nil || nr.HandoffStep != 0 || !nr.NewConversation() {
		t.Fatalf("new run = %+v, %v", nr, err)
	}
	if got, _ := s.GetRun(ctx, nr.ID); got.ConversationBudget != 64000 || got.HandoffStep != 0 || got.HandoffReason != "budget" {
		t.Fatalf("stored = %+v", got)
	}
}

// TASK-034: una base del esquema 8 con datos pasa al 9. La tabla steps se
// reconstruye para admitir los pasos notes y memory_reminder sin perder los
// pasos ni las acciones que los referencian; la ejecución queda sin petición
// de notas. Un traspaso con notas de la IA registra su tamaño.
func TestMigrationFromV8AddsHandoffNotes(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 8, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1, 1, 70000)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, workdir, conversation_budget, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_reply', 1, 'send this', '/w/billing', 64000, 1, 1)`,
		`INSERT INTO steps (run_id, n, kind, raw, created_at) VALUES ('run_a', 1, 'turn', '{"type":"tool_calls"}', 1)`,
		`INSERT INTO actions (id, run_id, step, idx, tool, args, state, result, created_at, updated_at)
			VALUES ('act_a', 'run_a', 1, 0, 'read_file', '{}', 'done', '{}', 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	steps, err := s.Steps(ctx, "run_a")
	if err != nil || len(steps) != 1 || steps[0].Kind != StepTurn || steps[0].Raw != `{"type":"tool_calls"}` {
		t.Fatalf("steps = %+v, %v", steps, err)
	}
	acts, err := s.Actions(ctx, "run_a")
	if err != nil || len(acts) != 1 || acts[0].ID != "act_a" {
		t.Fatalf("actions = %+v, %v", acts, err)
	}
	r, err := s.GetRun(ctx, "run_a")
	if err != nil || r.NotesStep != -1 || r.HandoffNotes != "" || r.NotesRequest() || r.NotesForHandoff() != "" {
		t.Fatalf("run = %+v, %v", r, err)
	}
	// El paso 2 pide las notas y la respuesta es un paso notes.
	if err := s.SetReply(ctx, "run_a", 1, "ok"); err != nil {
		t.Fatal(err)
	}
	r, _ = s.GetRun(ctx, "run_a")
	r.State, r.Reply, r.NotesStep = RunRunning, "", 1
	if err := s.SaveRun(ctx, &r, RunAwaitingReply); err != nil || !r.NotesRequest() {
		t.Fatalf("save: %v (%+v)", err, r)
	}
	next := r
	next.StepCount, next.HandoffNotes, next.HandoffStep, next.HandoffReason = 2, "- falta b.go", 2, "budget"
	if err := s.Update(ctx, func(tx *Tx) error {
		return tx.AppendStep(ctx, &next, RunRunning, &Step{Kind: StepNotes, Raw: "notas"}, nil)
	}); err != nil {
		t.Fatal(err)
	}
	if next.NotesForHandoff() != "- falta b.go" {
		t.Fatalf("notas del traspaso = %q", next.NotesForHandoff())
	}
	// El traspaso con notas llega a la conversación nueva.
	next.State, next.PendingPrompt = RunAwaitingReply, "handoff"
	if err := s.SaveRun(ctx, &next, RunRunning); err != nil {
		t.Fatal(err)
	}
	if err := s.SetReply(ctx, "run_a", 2, "sigo"); err != nil {
		t.Fatal(err)
	}
	hs, err := s.Handoffs(ctx, "run_a")
	if err != nil || len(hs) != 1 || hs[0].NotesBytes != len("- falta b.go") || hs[0].Step != 2 {
		t.Fatalf("handoffs = %+v, %v", hs, err)
	}
	if err := s.Update(ctx, func(tx *Tx) error {
		n := next
		n.Reply, n.StepCount = "", 3
		return tx.AppendStep(ctx, &n, RunAwaitingReply, &Step{Kind: StepMemoryReminder, Raw: "{}", Feedback: "send memory"}, nil)
	}); err != nil {
		t.Fatalf("memory_reminder: %v", err)
	}
	if v, _ := s.SchemaVersion(ctx); v < 9 {
		t.Fatalf("schema = %d", v)
	}
}

// TASK-038: una base del esquema 9 pasa al 10 con las tareas sin deshacer;
// una tarea terminada se deshace una sola vez y una en curso no.
func TestMigrationFromV9AddsUndo(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 9, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1, 1, 0)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, workdir, created_at, updated_at, finished_at)
			VALUES ('run_done', 'prj_a', 'chat_a', 'fix', '{}', 'completed', 2, '/w/billing', 1, 1, 2)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, workdir, created_at, updated_at)
			VALUES ('run_live', 'prj_a', 'chat_a', 'more', '{}', 'running', 1, '/w/billing', 3, 3)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.GetRun(ctx, "run_done")
	if err != nil || !r.UndoneAt.IsZero() || r.UndoResult != "" || r.FinishedAt.IsZero() {
		t.Fatalf("run = %+v, %v", r, err)
	}
	r, err = s.MarkUndone(ctx, "run_done", `{"undone":3}`)
	if err != nil || r.UndoneAt.IsZero() || r.UndoResult != `{"undone":3}` || r.State != RunCompleted {
		t.Fatalf("mark = %+v, %v", r, err)
	}
	if _, err := s.MarkUndone(ctx, "run_done", "{}"); !errors.Is(err, ErrAlreadyUndone) {
		t.Fatalf("second mark: %v", err)
	}
	if _, err := s.MarkUndone(ctx, "run_live", "{}"); err == nil {
		t.Fatal("a running task was marked undone")
	}
	if v, _ := s.SchemaVersion(ctx); v < 10 {
		t.Fatalf("schema = %d", v)
	}
}

// TASK-039: una base del esquema 10 pasa al 11 con las acciones sin guarda;
// la guarda se guarda y se lee con la acción.
func TestMigrationFromV10AddsGuard(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 10, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1, 1, 0)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, workdir, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'running', 1, '/w/billing', 1, 1)`,
		`INSERT INTO steps (run_id, n, kind, raw, created_at) VALUES ('run_a', 1, 'turn', '{}', 1)`,
		`INSERT INTO actions (id, run_id, step, idx, tool, args, state, created_at, updated_at)
			VALUES ('act_a', 'run_a', 1, 0, 'run_command', '{}', 'pending', 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := s.GetAction(ctx, "act_a")
	if err != nil || a.Guard != "" {
		t.Fatalf("action = %+v, %v", a, err)
	}
	a.Guard, a.State, a.Proposal = `["informe.pdf"]`, ActionAwaitingApproval, `{}`
	if err := s.SaveAction(ctx, &a, ActionPending); err != nil {
		t.Fatal(err)
	}
	if a, err = s.GetAction(ctx, "act_a"); err != nil || a.Guard != `["informe.pdf"]` {
		t.Fatalf("saved = %+v, %v", a, err)
	}
	if v, _ := s.SchemaVersion(ctx); v < 11 {
		t.Fatalf("schema = %d", v)
	}
}

// TASK-037: una base del esquema 11 pasa al 12 con la tabla de adjuntos
// vacía; los adjuntos se guardan por proyecto, con nombres únicos.
func TestMigrationFromV11AddsAttachments(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 11, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_b', 'otro', '/w/otro', '', 0, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v < 12 {
		t.Fatalf("schema = %d", v)
	}
	list, err := s.ListAttachments(ctx, "prj_a")
	if err != nil || len(list) != 0 {
		t.Fatalf("list = %v, %v", list, err)
	}
	a1, err := s.AddAttachment(ctx, "prj_a", "/u/Downloads/tesis.pdf")
	if err != nil || a1.Name != "tesis.pdf" {
		t.Fatalf("a1 = %+v, %v", a1, err)
	}
	a2, err := s.AddAttachment(ctx, "prj_a", "/u/Desktop/tesis.pdf")
	if err != nil || a2.Name != "tesis-2.pdf" {
		t.Fatalf("a2 = %+v, %v", a2, err)
	}
	again, err := s.AddAttachment(ctx, "prj_a", "/u/Downloads/tesis.pdf")
	if err != nil || again.ID != a1.ID {
		t.Fatalf("again = %+v, %v", again, err)
	}
	if b, err := s.AddAttachment(ctx, "prj_b", "/u/Downloads/tesis.pdf"); err != nil || b.Name != "tesis.pdf" {
		t.Fatalf("other project = %+v, %v", b, err)
	}
	if err := s.RemoveAttachment(ctx, "prj_b", a1.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("remove from another project: %v", err)
	}
	if err := s.RemoveAttachment(ctx, "prj_a", a1.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ = s.ListAttachments(ctx, "prj_a"); len(list) != 1 || list[0].Name != "tesis-2.pdf" {
		t.Fatalf("after remove = %+v", list)
	}
}

// TASK-040: una base del esquema 12 pasa al 13. Los traspasos y ejecuciones
// de antes no cambian de proveedor; un traspaso "switch" pasa el chat al
// otro sitio cuando ese sitio responde y lo registra.
func TestMigrationFromV12AddsProviderSwitch(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 12, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1, 1, 500)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, workdir, conversation_budget, handoff_step, handoff_reason, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_reply', 1, 'send this', '/w/billing', 64000, -1, '', 1, 1)`,
		`INSERT INTO handoffs (chat_id, run_id, step, conversation, reason, prev_bytes, notes_bytes, created_at) VALUES ('chat_a', 'run_a', 0, 1, 'budget', 9, 0, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r, err := s.GetRun(ctx, "run_a")
	if err != nil || r.HandoffProvider != "" || r.SwitchProvider() != "" {
		t.Fatalf("run = %+v, %v", r, err)
	}
	hs, err := s.Handoffs(ctx, "run_a")
	if err != nil || len(hs) != 1 || hs[0].Provider != "" || hs[0].FromProvider != "" {
		t.Fatalf("handoffs = %+v, %v", hs, err)
	}
	// El texto del paso 1 pasa a Gemini con sus topes.
	r.State, r.PendingPrompt = RunRunning, ""
	r.HandoffStep, r.HandoffReason, r.HandoffProvider, r.MaxMessageBytes, r.ConversationBudget = 1, HandoffSwitch, "assisted:gemini", 16000, 320000
	if err := s.SaveRun(ctx, &r, RunAwaitingReply); err != nil {
		t.Fatal(err)
	}
	r.State, r.PendingPrompt = RunAwaitingReply, "handoff"
	if err := s.SaveRun(ctx, &r, RunRunning); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetRun(ctx, "run_a"); got.SwitchProvider() != "assisted:gemini" || got.ConversationBudget != 320000 || got.MaxMessageBytes != 16000 {
		t.Fatalf("stored = %+v", got)
	}
	if c, _ := s.GetChat(ctx, "chat_a"); c.Transport != "assisted:chatgpt" {
		t.Fatalf("el chat cambió antes de la respuesta: %+v", c)
	}
	if err := s.SetReply(ctx, "run_a", 1, "sigo"); err != nil {
		t.Fatal(err)
	}
	c, _ := s.GetChat(ctx, "chat_a")
	hs, _ = s.Handoffs(ctx, "run_a")
	if c.Transport != "assisted:gemini" || c.Conversation != 2 || len(hs) != 2 || hs[1].Reason != HandoffSwitch ||
		hs[1].Provider != "assisted:gemini" || hs[1].FromProvider != "assisted:chatgpt" || hs[1].PrevBytes != 500 {
		t.Fatalf("chat = %+v, handoffs = %+v", c, hs)
	}
	if err := s.SetChatTransport(ctx, "chat_a", "assisted:deepseek"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChatTransport(ctx, "chat_x", "assisted:deepseek"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chat desconocido: %v", err)
	}
	if v, _ := s.SchemaVersion(ctx); v < 13 {
		t.Fatalf("schema = %d", v)
	}
}

// TASK-035: una base del esquema 13 pasa al 14. Los servidores de antes son
// locales (stdio); uno remoto guarda su URL y sus cabeceras.
func TestMigrationFromV13AddsRemoteMCP(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 13, []string{
		`INSERT INTO mcp_servers (id, name, command, args, env, secret_names, enabled, created_at, updated_at)
			VALUES ('mcp_a', 'notas', 'npx', '["-y","x"]', '{"A":"1"}', '["TOKEN"]', 1, 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v < 14 {
		t.Fatalf("schema = %d", v)
	}
	old, err := s.GetMCPServer(ctx, "mcp_a")
	if err != nil || old.Transport != "stdio" || old.URL != "" || len(old.Headers) != 0 || old.Command != "npx" || old.SecretNames[0] != "TOKEN" {
		t.Fatalf("old = %+v, %v", old, err)
	}
	r, err := s.SaveMCPServer(ctx, MCPServer{Name: "remoto", Transport: "http", URL: "https://mcp.example.com/mcp", Headers: map[string]string{"X-Team": "a"}, SecretNames: []string{"Authorization"}, Enabled: true})
	if err != nil || r.Transport != "http" || r.URL != "https://mcp.example.com/mcp" || r.Headers["X-Team"] != "a" || r.Command != "" {
		t.Fatalf("remote = %+v, %v", r, err)
	}
	r.Transport = "sse"
	if r, err = s.SaveMCPServer(ctx, r); err != nil || r.Transport != "sse" {
		t.Fatalf("update = %+v, %v", r, err)
	}
	r.Transport = "ftp"
	if _, err := s.SaveMCPServer(ctx, r); err == nil {
		t.Fatal("unknown transport accepted")
	}
}

// TASK-048: una base del esquema 14 pasa al 15. Las acciones que esperaron
// al usuario quedan como pedidas; los pasos de antes, sin código; y los
// mensajes nuevos se registran con su sitio y plan.
func TestMigrationFromV14AddsMetrics(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 14, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1, 1, 0)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, workdir, handoff_step, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_reply', 2, 'send this', '/w/billing', -1, 1, 1)`,
		`INSERT INTO steps (run_id, n, kind, raw, feedback, created_at) VALUES ('run_a', 1, 'contract_error', 'x', 'fix it', 1), ('run_a', 2, 'turn', '{}', '', 1)`,
		`INSERT INTO actions (id, run_id, step, idx, tool, args, state, proposal, result, auto_approved, created_at, updated_at)
			VALUES ('act_a', 'run_a', 2, 0, 'run_command', '{}', 'done', '{}', '{}', 0, 1, 1),
			       ('act_b', 'run_a', 2, 1, 'run_command', '{}', 'done', '{}', '{}', 1, 1, 1),
			       ('act_c', 'run_a', 2, 2, 'list_dir', '{}', 'done', NULL, '{}', 0, 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v < 15 {
		t.Fatalf("schema = %d", v)
	}
	acts, err := s.Actions(ctx, "run_a")
	if err != nil || acts[0].Approval != ApprovalAsked || acts[1].Approval != "" || acts[2].Approval != "" {
		t.Fatalf("actions = %+v, %v", acts, err)
	}
	r, err := s.GetRun(ctx, "run_a")
	if err != nil || r.PaidPlan {
		t.Fatalf("run = %+v, %v", r, err)
	}
	if err := s.SetReply(ctx, "run_a", 2, "hola"); err != nil {
		t.Fatal(err)
	}
	ex, err := s.Exchanges(ctx, "run_a")
	if err != nil || len(ex) != 1 || ex[0].Provider != "assisted:chatgpt" || ex[0].SentBytes != len("send this") || ex[0].ReplyBytes != 4 || ex[0].Outcome != ExchangeReply || ex[0].Step != 2 {
		t.Fatalf("exchanges = %+v, %v", ex, err)
	}
	m, err := s.Metrics(ctx, "prj_a")
	if err != nil || len(m) != 1 || m[0].FormatErrors[""] != 1 || m[0].ApprovalsAsked != 1 || m[0].AutoApproved != 1 || m[0].Actions != 3 ||
		m[0].Replies != 1 || m[0].Messages() != 2 || m[0].Site() != "assisted:chatgpt" {
		t.Fatalf("metrics = %+v, %v", m, err)
	}
}

func TestMigrationFromV15AddsTrustRules(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 15, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, created_at) VALUES ('prj_a', 'billing', '/w/billing', '', 0, 1)`,
		`INSERT INTO chats VALUES ('chat_a', 'prj_a', 'a', 'assisted:chatgpt', 1, 1, 0)`,
		`INSERT INTO runs (id, project_id, chat_id, goal, limits, state, step_count, pending_prompt, workdir, handoff_step, created_at, updated_at)
			VALUES ('run_a', 'prj_a', 'chat_a', 'fix', '{}', 'awaiting_approval', 1, '', '/w/billing', -1, 1, 1),
			       ('run_b', 'prj_a', 'chat_a', 'old', '{}', 'completed', 1, '', '/w/billing', -1, 1, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v < 16 {
		t.Fatalf("schema = %d", v)
	}
	p, err := s.AddTrustRule(ctx, TrustRule{ProjectID: "prj_a", Match: "prefix", Command: "go test", Dir: "/w/billing", ShownDir: "."})
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.AddTrustRule(ctx, TrustRule{ProjectID: "prj_a", Match: "prefix", Command: "go test", Dir: "/w/billing", ShownDir: "."})
	if err != nil || again.ID != p.ID {
		t.Fatalf("repetida: %+v %v", again, err)
	}
	if _, err := s.AddTrustRule(ctx, TrustRule{ProjectID: "prj_a", RunID: "run_a", Match: "exact", Command: "make", Dir: "/w/billing", ShownDir: "."}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTrustRule(ctx, TrustRule{ProjectID: "prj_a", RunID: "run_b", Match: "exact", Command: "make", Dir: "/w/billing", ShownDir: "."}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddTrustRule(ctx, TrustRule{ProjectID: "prj_a", Match: "glob", Command: "*", Dir: "/w", ShownDir: "."}); err == nil {
		t.Fatal("aceptó un tipo de regla desconocido")
	}
	list, err := s.TrustRules(ctx, "prj_a")
	if err != nil || len(list) != 2 || list[0].ID != p.ID || list[0].RunID != "" || list[1].RunID != "run_a" {
		t.Fatalf("reglas = %+v, %v", list, err)
	}
	if err := s.RemoveTrustRule(ctx, "prj_a", p.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveTrustRule(ctx, "prj_a", p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("quitar dos veces: %v", err)
	}
	if list, _ := s.TrustRules(ctx, "prj_a"); len(list) != 1 {
		t.Fatalf("tras quitar: %+v", list)
	}
}

func TestMigrationFromV16AddsMemorySectionTimes(t *testing.T) {
	ctx := context.Background()
	file := rawAtVersion(t, 16, []string{
		`INSERT INTO projects (id, name, workdir, memory, memory_rev, memory_updated_at, created_at) VALUES ('prj_a', 'billing', '/w/billing', 'notas viejas', 3, 5, 1)`,
	})
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if v, _ := s.SchemaVersion(ctx); v < 17 {
		t.Fatalf("schema = %d", v)
	}
	p, err := s.GetProject(ctx, "prj_a")
	if err != nil || p.Memory != "notas viejas" || p.MemoryRev != 3 || p.MemorySectionTimes != nil {
		t.Fatalf("proyecto migrado = %+v, %v", p, err)
	}
	if _, err := s.SetMemory(ctx, "prj_a", "notas viejas\n\n## Goal\ncobrar\n\n## Decisions\n- Go", 3); err != nil {
		t.Fatal(err)
	}
	p, _ = s.GetProject(ctx, "prj_a")
	if len(p.MemorySectionTimes) != 2 || p.MemorySectionTimes["Goal"].IsZero() || p.MemorySectionTimes["Decisions"].IsZero() {
		t.Fatalf("tiempos = %v", p.MemorySectionTimes)
	}
	first := p.MemorySectionTimes["Goal"]
	time.Sleep(5 * time.Millisecond)
	if _, err := s.SetMemory(ctx, "prj_a", "notas viejas\n\n## Goal\ncobrar\n\n## Decisions\n- Go\n- SQLite", 4); err != nil {
		t.Fatal(err)
	}
	p, _ = s.GetProject(ctx, "prj_a")
	if !p.MemorySectionTimes["Goal"].Equal(first) || !p.MemorySectionTimes["Decisions"].After(first) {
		t.Fatalf("solo Decisions debía cambiar: %v", p.MemorySectionTimes)
	}
	// Exportar e importar conserva los tiempos.
	a, err := s.ExportProject(ctx, "prj_a")
	if err != nil || len(a.Project.MemorySectionTimes) != 2 {
		t.Fatalf("export = %+v, %v", a.Project, err)
	}
	q, err := s.ImportProject(ctx, a, "copia", "/w/copia", "/w/copia")
	if err != nil || !q.MemorySectionTimes["Decisions"].Equal(p.MemorySectionTimes["Decisions"]) {
		t.Fatalf("import = %+v, %v", q, err)
	}
	if again, _ := s.GetProject(ctx, q.ID); !again.MemorySectionTimes["Goal"].Equal(first) {
		t.Fatalf("importado leído = %v", again.MemorySectionTimes)
	}
}

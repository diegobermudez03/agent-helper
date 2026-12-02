package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "a b?#%.db") // caracteres que la URI debe escapar
	s, err := Open(context.Background(), file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, file
}

func seed(t *testing.T, s *Store) (Project, Chat) {
	t.Helper()
	ctx := context.Background()
	p, err := s.EnsureProject(ctx, "demo", "/tmp/demo")
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateChat(ctx, p.ID, "chat", "cli")
	if err != nil {
		t.Fatal(err)
	}
	return p, c
}

func TestMigrations(t *testing.T) {
	ctx := context.Background()
	s, file := openTest(t)
	v, err := s.SchemaVersion(ctx)
	if err != nil || v != len(mustMigrations(t)) {
		t.Fatalf("version = %d, %v", v, err)
	}
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("perm = %v, %v", info.Mode().Perm(), err)
	}
	p, _ := seed(t, s)
	s.Close()

	// Reabrir no repite migraciones ni pierde datos.
	s2, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s2.GetProject(ctx, p.ID); err != nil || got.Workdir != "/tmp/demo" {
		t.Fatalf("reopen: %+v %v", got, err)
	}
	// Una base de una versión futura se rechaza.
	if _, err := s2.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s2.Close()
	if _, err := Open(ctx, file, Options{}); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("future schema: %v", err)
	}
}

func TestEnsureProjectIsIdempotent(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	a, _ := s.EnsureProject(ctx, "x", "/r")
	b, _ := s.EnsureProject(ctx, "y", "/r")
	if a.ID != b.ID {
		t.Fatalf("%s != %s", a.ID, b.ID)
	}
	if _, err := s.CreateChat(ctx, "prj_missing", "t", "cli"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chat in missing project: %v", err)
	}
}

func TestOneActiveRunPerChat(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p, c := seed(t, s)
	r1, err := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c.ID, Goal: "b", Limits: "{}", Workdir: "/tmp/demo"})
	if !errors.Is(err, ErrChatBusy) || !strings.Contains(err.Error(), r1.ID) {
		t.Fatalf("second run: %v", err)
	}
	if id, err := s.ActiveRun(ctx, c.ID); err != nil || id != r1.ID {
		t.Fatalf("active = %s, %v", id, err)
	}
	// Otro chat del mismo proyecto sí puede tener la suya.
	c2, _ := s.CreateChat(ctx, p.ID, "otro", "cli")
	if _, err := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c2.ID, Goal: "c", Limits: "{}", Workdir: "/tmp/demo"}); err != nil {
		t.Fatal(err)
	}
	// Al terminar la primera, el chat queda libre.
	r1.State = RunCancelled
	if err := s.SaveRun(ctx, &r1, RunCreated); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c.ID, Goal: "d", Limits: "{}", Workdir: "/tmp/demo"}); err != nil {
		t.Fatalf("after finishing: %v", err)
	}
	runs, _ := s.ListRuns(ctx, c.ID)
	if len(runs) != 2 || runs[0].ID != r1.ID || runs[0].FinishedAt.IsZero() {
		t.Fatalf("runs: %+v", runs)
	}
}

func TestRunIsPinned(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p, c := seed(t, s)
	c2, _ := s.CreateChat(ctx, p.ID, "otro", "cli")
	r, _ := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo", Context: "antes"})
	if got, err := s.GetRun(ctx, r.ID); err != nil || got.Context != "antes" {
		t.Fatalf("context = %q, %v", got.Context, err)
	}
	for _, q := range []string{
		`UPDATE runs SET chat_id = '` + c2.ID + `' WHERE id = ?`,
		`UPDATE runs SET goal = 'otro' WHERE id = ?`,
		`UPDATE runs SET limits = '{"max_steps":1}' WHERE id = ?`,
		`UPDATE runs SET context = 'otro' WHERE id = ?`,
	} {
		if _, err := s.db.Exec(q, r.ID); err == nil || !strings.Contains(err.Error(), "pinned") {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// El chat debe pertenecer al proyecto.
	other, _ := s.EnsureProject(ctx, "otro", "/tmp/otro")
	if _, err := s.CreateRun(ctx, NewRun{ProjectID: other.ID, ChatID: c2.ID, Goal: "x", Limits: "{}", Workdir: "/tmp/demo"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-project chat: %v", err)
	}
}

func TestSaveRunTransitions(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p, c := seed(t, s)
	r, _ := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo"})

	// Transición no permitida.
	r.State = RunCompleted
	if err := s.SaveRun(ctx, &r, RunCreated); err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("created→completed: %v", err)
	}
	r.State = RunRunning
	if err := s.SaveRun(ctx, &r, RunCreated); err != nil {
		t.Fatal(err)
	}
	// Otro actor cancela; el CAS del primero falla y no pisa la cancelación.
	other, _ := s.GetRun(ctx, r.ID)
	other.State, other.Reason = RunCancelled, "user"
	if err := s.SaveRun(ctx, &other, RunRunning); err != nil {
		t.Fatal(err)
	}
	r.State, r.FinalText = RunCompleted, "done"
	err := s.SaveRun(ctx, &r, RunRunning)
	sc, ok := AsStateChanged(err)
	if !ok || sc.Current != "cancelled" {
		t.Fatalf("stale save: %v", err)
	}
	got, _ := s.GetRun(ctx, r.ID)
	if got.State != RunCancelled || got.FinalText != "" {
		t.Fatalf("got %+v", got)
	}
	evs, _ := s.Events(ctx, r.ID)
	var path []string
	for _, e := range evs {
		path = append(path, string(e.To))
	}
	if strings.Join(path, ",") != "created,running,cancelled" || evs[2].Reason != "user" {
		t.Fatalf("events: %+v", evs)
	}
	for from, tos := range runTransitions {
		if from.Terminal() {
			t.Fatalf("terminal state %s has transitions %v", from, tos)
		}
	}
}

func TestStepsAndActions(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p, c := seed(t, s)
	r, _ := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo"})
	r.State = RunRunning
	if err := s.SaveRun(ctx, &r, RunCreated); err != nil {
		t.Fatal(err)
	}
	r.StepCount = 1
	acts := []*Action{{Tool: "read_file", Args: `{"path":"a"}`}, {Tool: "list_dir", Args: `{}`}}
	err := s.Update(ctx, func(tx *Tx) error {
		return tx.AppendStep(ctx, &r, RunRunning, &Step{Kind: StepTurn, Raw: "raw"}, acts)
	})
	if err != nil {
		t.Fatal(err)
	}
	// Si la transacción falla, no queda ni el paso ni la acción.
	r.StepCount = 2
	err = s.Update(ctx, func(tx *Tx) error {
		if err := tx.AppendStep(ctx, &r, RunRunning, &Step{Kind: StepTurn, Raw: "x"}, []*Action{{Tool: "t", Args: "{}"}}); err != nil {
			return err
		}
		return errors.New("boom")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	steps, _ := s.Steps(ctx, r.ID)
	all, _ := s.Actions(ctx, r.ID)
	if len(steps) != 1 || len(all) != 2 || all[0].Idx != 0 || all[1].Tool != "list_dir" || all[0].State != ActionPending {
		t.Fatalf("steps %+v actions %+v", steps, all)
	}
	got, _ := s.GetRun(ctx, r.ID)
	if got.StepCount != 1 {
		t.Fatalf("step count %d", got.StepCount)
	}

	a := all[0]
	a.State = ActionStarted
	if err := s.SaveAction(ctx, &a, ActionPending); err != nil {
		t.Fatal(err)
	}
	a.State, a.Result = ActionDone, `{"status":"ok"}`
	if err := s.SaveAction(ctx, &a, ActionPending); err == nil {
		t.Fatal("CAS on action should fail")
	}
	if err := s.SaveAction(ctx, &a, ActionStarted); err != nil {
		t.Fatal(err)
	}
	back, _ := s.GetAction(ctx, a.ID)
	if back.State != ActionDone || back.Result != `{"status":"ok"}` || back.Proposal != "" {
		t.Fatalf("back %+v", back)
	}
	if _, err := s.GetAction(ctx, "act_x"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if _, err := s.GetRun(ctx, "run_x"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	// Una acción no puede apuntar a un paso inexistente.
	if _, err := s.db.Exec(`INSERT INTO actions (id, run_id, step, idx, tool, args, state, created_at, updated_at) VALUES ('x', ?, 9, 0, 't', '{}', 'pending', 0, 0)`, r.ID); err == nil {
		t.Fatal("foreign key not enforced")
	}
	var fk int
	if err := s.db.QueryRow("PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Fatalf("foreign_keys = %d %v", fk, err)
	}
	var mode string
	if err := s.db.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %s %v", mode, err)
	}
}

func TestListProjectsChatsAndRunsInState(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p, c1 := seed(t, s)
	p2, err := s.EnsureProject(ctx, "otro", "/tmp/otro")
	if err != nil {
		t.Fatal(err)
	}
	c2, err := s.CreateChat(ctx, p.ID, "segundo", "ollama:x")
	if err != nil {
		t.Fatal(err)
	}
	ps, err := s.ListProjects(ctx)
	if err != nil || len(ps) != 2 || ps[0].ID != p.ID || ps[1].ID != p2.ID {
		t.Fatalf("projects = %+v, %v", ps, err)
	}
	r1, err := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c1.ID, Goal: "g", Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	done, err := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: c2.ID, Goal: "g", Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	done.State = RunCancelled
	if err := s.SaveRun(ctx, &done, RunCreated); err != nil {
		t.Fatal(err)
	}
	chats, err := s.ListChats(ctx, p.ID)
	if err != nil || len(chats) != 2 {
		t.Fatalf("chats = %+v, %v", chats, err)
	}
	if chats[0].ID != c1.ID || chats[0].ActiveRunID != r1.ID || chats[0].ActiveRunState != RunCreated {
		t.Fatalf("chat 1 = %+v", chats[0])
	}
	if chats[1].ID != c2.ID || chats[1].ActiveRunID != "" || chats[1].Transport != "ollama:x" {
		t.Fatalf("chat 2 = %+v", chats[1])
	}
	if other, err := s.ListChats(ctx, p2.ID); err != nil || len(other) != 0 {
		t.Fatalf("other project chats = %+v, %v", other, err)
	}
	got, err := s.RunsInState(ctx, RunCreated, RunRunning)
	if err != nil || len(got) != 1 || got[0].ID != r1.ID {
		t.Fatalf("runs in state = %+v, %v", got, err)
	}
}

// TASK-018: la memoria se reemplaza solo desde la revisión leída.
func TestProjectMemoryCompareAndSwap(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	p, err := s.CreateProject(ctx, "notas", "")
	if err != nil || p.Workdir != "" || p.MemoryRev != 0 {
		t.Fatalf("create = %+v, %v", p, err)
	}
	rev, err := s.SetMemory(ctx, p.ID, "uses pnpm", 0)
	if err != nil || rev != 1 {
		t.Fatalf("first write = %d, %v", rev, err)
	}
	// Un segundo escritor que leyó la revisión 0 no pisa la 1.
	if _, err := s.SetMemory(ctx, p.ID, "stale", 0); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("stale write = %v", err)
	}
	if rev, err = s.SetMemory(ctx, p.ID, "uses pnpm; tests in go", 1); err != nil || rev != 2 {
		t.Fatalf("second write = %d, %v", rev, err)
	}
	if _, err := s.SetMemory(ctx, "prj_missing", "x", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing project = %v", err)
	}
	// Cambiar nombre o carpeta no toca la memoria.
	if err := s.RenameProject(ctx, p.ID, "notas 2"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetProjectWorkdir(ctx, p.ID, "/w/notes"); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetProject(ctx, p.ID)
	if err != nil || got.Name != "notas 2" || got.Workdir != "/w/notes" || got.Memory != "uses pnpm; tests in go" ||
		got.MemoryRev != 2 || got.MemoryUpdatedAt.IsZero() {
		t.Fatalf("project = %+v, %v", got, err)
	}
	if err := s.RenameProject(ctx, "prj_missing", "x"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename missing = %v", err)
	}
	if _, err := s.CreateRun(ctx, NewRun{ProjectID: p.ID, ChatID: "c", Goal: "g", Limits: "{}"}); err == nil {
		t.Fatal("run without workdir accepted")
	}
}

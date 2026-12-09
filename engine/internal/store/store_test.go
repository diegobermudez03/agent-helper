package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func openTest(t *testing.T) (*Store, string) {
	t.Helper()
	// Caracteres que la URI debe escapar. "?" no se puede usar: Windows no
	// lo admite en un nombre de archivo (TASK-043).
	file := filepath.Join(t.TempDir(), "a b#%.db")
	s, err := Open(context.Background(), file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, file
}

func seed(t *testing.T, s *Store) Chat {
	t.Helper()
	c, err := s.CreateChat(context.Background(), NewChat{Title: "chat", Transport: "cli", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMigrations(t *testing.T) {
	ctx := context.Background()
	s, file := openTest(t)
	v, err := s.SchemaVersion(ctx)
	if err != nil || v != len(mustMigrations(t)) {
		t.Fatalf("version = %d, %v", v, err)
	}
	// Windows no tiene bits de permiso: la base la protege la lista de
	// control de acceso de la carpeta de datos (ADR-0052).
	if runtime.GOOS != "windows" {
		info, err := os.Stat(file)
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("perm = %v, %v", info.Mode().Perm(), err)
		}
	}
	c := seed(t, s)
	s.Close()

	// Reabrir no repite migraciones ni pierde datos.
	s2, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s2.GetChat(ctx, c.ID); err != nil || got.Workdir != "/tmp/demo" {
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

// TASK-068: un chat guarda su carpeta, su modo de permisos y quién le puso
// nombre; el modo global vale para los que no tienen uno propio.
func TestChatSettingsAndGlobalMode(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	c, err := s.CreateChat(ctx, NewChat{Title: "x", Transport: "cli"})
	if err != nil || c.TitleSource != TitleUser || c.Workdir != "" || c.PermissionMode != "" {
		t.Fatalf("chat = %+v, %v", c, err)
	}
	if _, err := s.CreateChat(ctx, NewChat{Title: "", Transport: "cli"}); err == nil {
		t.Fatal("aceptó un chat sin nombre")
	}
	if _, err := s.CreateChat(ctx, NewChat{Title: "y", Transport: "cli", PermissionMode: "yolo"}); err == nil {
		t.Fatal("aceptó un modo desconocido")
	}
	if m, err := s.GlobalPermissionMode(ctx); err != nil || m != PermissionAsk {
		t.Fatalf("global = %q, %v", m, err)
	}
	if m, _ := s.EffectivePermissionMode(ctx, c); m != PermissionAsk {
		t.Fatalf("efectivo = %q", m)
	}
	if err := s.SetGlobalPermissionMode(ctx, PermissionAcceptEdits); err != nil {
		t.Fatal(err)
	}
	if err := s.SetGlobalPermissionMode(ctx, "yolo"); err == nil {
		t.Fatal("aceptó un modo global desconocido")
	}
	if m, _ := s.EffectivePermissionMode(ctx, c); m != PermissionAcceptEdits {
		t.Fatalf("efectivo tras el global = %q", m)
	}
	if err := s.SetChatPermissionMode(ctx, c.ID, PermissionNoAsk); err != nil {
		t.Fatal(err)
	}
	c, _ = s.GetChat(ctx, c.ID)
	if m, _ := s.EffectivePermissionMode(ctx, c); m != PermissionNoAsk || c.PermissionMode != PermissionNoAsk {
		t.Fatalf("propio = %q (%q)", m, c.PermissionMode)
	}
	if err := s.SetChatPermissionMode(ctx, c.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChatPermissionMode(ctx, "chat_missing", PermissionNoAsk); !errors.Is(err, ErrNotFound) {
		t.Fatalf("chat que no existe: %v", err)
	}
	// La carpeta se fija una sola vez al primer uso.
	if ok, err := s.ClaimChatWorkdir(ctx, c.ID, "/w/a"); err != nil || !ok {
		t.Fatalf("claim = %v, %v", ok, err)
	}
	if ok, _ := s.ClaimChatWorkdir(ctx, c.ID, "/w/b"); ok {
		t.Fatal("fijó la carpeta dos veces")
	}
	if err := s.RenameChat(ctx, c.ID, "nuevo", TitleAI); err != nil {
		t.Fatal(err)
	}
	c, _ = s.GetChat(ctx, c.ID)
	if c.Workdir != "/w/a" || c.Title != "nuevo" || c.TitleSource != TitleAI || c.PermissionMode != "" {
		t.Fatalf("chat = %+v", c)
	}
	if err := s.DeleteChat(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetChat(ctx, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("borrado: %v", err)
	}
}

func TestOneActiveRunPerChat(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	c := seed(t, s)
	r1, err := s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "b", Limits: "{}", Workdir: "/tmp/demo"})
	if !errors.Is(err, ErrChatBusy) || !strings.Contains(err.Error(), r1.ID) {
		t.Fatalf("second run: %v", err)
	}
	if id, err := s.ActiveRun(ctx, c.ID); err != nil || id != r1.ID {
		t.Fatalf("active = %s, %v", id, err)
	}
	// Otro chat sí puede tener la suya.
	c2, _ := s.CreateChat(ctx, NewChat{Title: "otro", Transport: "cli"})
	if _, err := s.CreateRun(ctx, NewRun{ChatID: c2.ID, Goal: "c", Limits: "{}", Workdir: "/tmp/demo"}); err != nil {
		t.Fatal(err)
	}
	// Al terminar la primera, el chat queda libre.
	r1.State = RunCancelled
	if err := s.SaveRun(ctx, &r1, RunCreated); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "d", Limits: "{}", Workdir: "/tmp/demo"}); err != nil {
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
	c := seed(t, s)
	c2, _ := s.CreateChat(ctx, NewChat{Title: "otro", Transport: "cli"})
	r, _ := s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo", Context: "antes"})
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
	// El chat debe existir.
	if _, err := s.CreateRun(ctx, NewRun{ChatID: "chat_missing", Goal: "x", Limits: "{}", Workdir: "/tmp/demo"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing chat: %v", err)
	}
}

func TestSaveRunTransitions(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	c := seed(t, s)
	r, _ := s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo"})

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
	c := seed(t, s)
	r, _ := s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "a", Limits: "{}", Workdir: "/tmp/demo"})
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

func TestListChatsAndRunsInState(t *testing.T) {
	ctx := context.Background()
	now := int64(1000)
	s, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), Options{Now: func() time.Time { now++; return time.UnixMilli(now) }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c1 := seed(t, s)
	c2, err := s.CreateChat(ctx, NewChat{Title: "segundo", Transport: "ollama:x"})
	if err != nil {
		t.Fatal(err)
	}
	c3, err := s.CreateChat(ctx, NewChat{Title: "tercero", Transport: "cli"})
	if err != nil {
		t.Fatal(err)
	}
	done, err := s.CreateRun(ctx, NewRun{ChatID: c2.ID, Goal: "g", Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	done.State = RunCancelled
	if err := s.SaveRun(ctx, &done, RunCreated); err != nil {
		t.Fatal(err)
	}
	r1, err := s.CreateRun(ctx, NewRun{ChatID: c1.ID, Goal: "g", Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	// Del de actividad más reciente al más viejo: c1 (tarea nueva), c2
	// (tarea terminada), c3 (sin tareas, pero creado después de c1).
	chats, err := s.ListChats(ctx, 0, false)
	if err != nil || len(chats) != 3 {
		t.Fatalf("chats = %+v, %v", chats, err)
	}
	if chats[0].ID != c1.ID || chats[0].ActiveRunID != r1.ID || chats[0].ActiveRunState != RunCreated || chats[0].Runs != 1 {
		t.Fatalf("chat 1 = %+v", chats[0])
	}
	if chats[1].ID != c2.ID || chats[1].ActiveRunID != "" || chats[1].Transport != "ollama:x" || chats[1].Runs != 1 {
		t.Fatalf("chat 2 = %+v", chats[1])
	}
	if chats[2].ID != c3.ID || chats[2].Runs != 0 || !chats[2].LastActivity.Equal(c3.CreatedAt) {
		t.Fatalf("chat 3 = %+v", chats[2])
	}
	if two, _ := s.ListChats(ctx, 2, false); len(two) != 2 {
		t.Fatalf("límite: %d", len(two))
	}
	got, err := s.RunsInState(ctx, RunCreated, RunRunning)
	if err != nil || len(got) != 1 || got[0].ID != r1.ID {
		t.Fatalf("runs in state = %+v, %v", got, err)
	}
}

// TASK-018: la memoria se reemplaza solo desde la revisión leída.
func TestChatMemoryCompareAndSwap(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	c, err := s.CreateChat(ctx, NewChat{Title: "notas", Transport: "cli"})
	if err != nil || c.MemoryRev != 0 {
		t.Fatalf("create = %+v, %v", c, err)
	}
	rev, err := s.SetMemory(ctx, c.ID, "uses pnpm", 0)
	if err != nil || rev != 1 {
		t.Fatalf("first write = %d, %v", rev, err)
	}
	// Un segundo escritor que leyó la revisión 0 no pisa la 1.
	if _, err := s.SetMemory(ctx, c.ID, "stale", 0); !errors.Is(err, ErrMemoryChanged) {
		t.Fatalf("stale write = %v", err)
	}
	if rev, err = s.SetMemory(ctx, c.ID, "uses pnpm; tests in go", 1); err != nil || rev != 2 {
		t.Fatalf("second write = %d, %v", rev, err)
	}
	if _, err := s.SetMemory(ctx, "chat_missing", "x", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing chat = %v", err)
	}
	// Cambiar nombre o carpeta no toca la memoria.
	if err := s.RenameChat(ctx, c.ID, "notas 2", TitleUser); err != nil {
		t.Fatal(err)
	}
	if err := s.SetChatWorkdir(ctx, c.ID, "/w/notes"); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetChat(ctx, c.ID)
	if err != nil || got.Title != "notas 2" || got.Workdir != "/w/notes" || got.Memory != "uses pnpm; tests in go" ||
		got.MemoryRev != 2 || got.MemoryUpdatedAt.IsZero() {
		t.Fatalf("chat = %+v, %v", got, err)
	}
	if err := s.RenameChat(ctx, "chat_missing", "x", TitleUser); !errors.Is(err, ErrNotFound) {
		t.Fatalf("rename missing = %v", err)
	}
	if _, err := s.CreateRun(ctx, NewRun{ChatID: c.ID, Goal: "g", Limits: "{}"}); err == nil {
		t.Fatal("run without workdir accepted")
	}
}

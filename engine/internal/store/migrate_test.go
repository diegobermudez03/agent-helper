package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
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
	if v, _ := s.SchemaVersion(ctx); v != 3 {
		t.Fatalf("version %d", v)
	}
	r, err := s.GetRun(ctx, "run_1")
	if err != nil || r.State != RunAwaitingApproval || r.StepCount != 1 || r.PendingPrompt != "" || r.Reply != "" || r.Context != "" {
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
	if _, err := s.CreateRun(ctx, NewRun{ProjectID: "prj_1", ChatID: "chat_1", Goal: "x", Limits: "{}"}); err == nil {
		t.Fatal("second active run in the chat was accepted")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET goal = 'other' WHERE id = 'run_1'`); err == nil {
		t.Fatal("pinned goal changed")
	}
	if _, err := s.db.ExecContext(ctx, `UPDATE runs SET context = 'other' WHERE id = 'run_1'`); err == nil {
		t.Fatal("pinned context changed")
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

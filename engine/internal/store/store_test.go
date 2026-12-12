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

func newRun(t *testing.T, s *Store, goal string) Run {
	t.Helper()
	r, err := s.CreateRun(context.Background(), NewRun{Provider: "script:demo", Goal: goal, Limits: "{}", Workdir: "/tmp/demo"})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestOpenAndSchemaVersion(t *testing.T) {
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
	// Una base de una versión futura se rechaza.
	if _, err := s.db.Exec("PRAGMA user_version = 99"); err != nil {
		t.Fatal(err)
	}
	s.Close()
	if _, err := Open(ctx, file, Options{}); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("future schema: %v", err)
	}
}

// ADR-0053: los ajustes son globales, cuatro, con sus valores por defecto.
func TestSettings(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	got, err := s.Settings(ctx)
	if err != nil || got.PermissionMode != PermissionAsk || got.MessageDelaySeconds != DefaultMessageDelay ||
		!got.AutoSend || got.Workdir != "" {
		t.Fatalf("por defecto = %+v, %v", got, err)
	}
	want := Settings{Workdir: "/w/repo", AutoSend: false, PermissionMode: PermissionAcceptEdits, MessageDelaySeconds: 9}
	if err := s.SaveSettings(ctx, want); err != nil {
		t.Fatal(err)
	}
	if got, err = s.Settings(ctx); err != nil || got != want {
		t.Fatalf("guardados = %+v, %v", got, err)
	}
	if m, err := s.PermissionMode(ctx); err != nil || m != PermissionAcceptEdits {
		t.Fatalf("modo = %q, %v", m, err)
	}
	bad := want
	bad.PermissionMode = "yolo"
	if err := s.SaveSettings(ctx, bad); err == nil {
		t.Fatal("aceptó un modo desconocido")
	}
	bad = want
	bad.MessageDelaySeconds = 1
	if err := s.SaveSettings(ctx, bad); err == nil {
		t.Fatal("aceptó menos de 3 segundos entre mensajes")
	}
	// Lo que estaba guardado no cambió.
	if got, _ = s.Settings(ctx); got != want {
		t.Fatalf("tras los rechazos = %+v", got)
	}
}

// Una ejecución queda fijada a su proveedor, pedido, límites, contexto y
// carpeta (ADR-0053: ya no hay chat al que fijarla).
func TestRunIsPinned(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	r, err := s.CreateRun(ctx, NewRun{Provider: "assisted:chatgpt", Goal: "a", Limits: "{}", Workdir: "/tmp/demo", Context: "mapa"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetRun(ctx, r.ID); err != nil || got.Context != "mapa" || got.Provider != "assisted:chatgpt" {
		t.Fatalf("run = %+v, %v", got, err)
	}
	for _, q := range []string{
		`UPDATE runs SET provider = 'otro' WHERE id = ?`,
		`UPDATE runs SET goal = 'otro' WHERE id = ?`,
		`UPDATE runs SET limits = '{"max_steps":1}' WHERE id = ?`,
		`UPDATE runs SET context = 'otro' WHERE id = ?`,
		`UPDATE runs SET workdir = '/otro' WHERE id = ?`,
	} {
		if _, err := s.db.Exec(q, r.ID); err == nil || !strings.Contains(err.Error(), "pinned") {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if _, err := s.CreateRun(ctx, NewRun{Provider: "script:demo", Goal: "g", Limits: "{}"}); err == nil {
		t.Fatal("aceptó una ejecución sin carpeta")
	}
	if _, err := s.CreateRun(ctx, NewRun{Goal: "g", Limits: "{}", Workdir: "/tmp/demo"}); err == nil {
		t.Fatal("aceptó una ejecución sin proveedor")
	}
}

// Varias ejecuciones pueden convivir: sin chats no hay una sola activa.
func TestSeveralRunsCoexist(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	r1 := newRun(t, s, "a")
	r2 := newRun(t, s, "b")
	if r1.ID == r2.ID {
		t.Fatal("ids repetidos")
	}
	got, err := s.RunsInState(ctx, RunCreated)
	if err != nil || len(got) != 2 || got[0].ID != r1.ID || got[1].ID != r2.ID {
		t.Fatalf("created = %+v, %v", got, err)
	}
	r1.State = RunCancelled
	if err := s.SaveRun(ctx, &r1, RunCreated); err != nil {
		t.Fatal(err)
	}
	if got, _ = s.RunsInState(ctx, RunCreated); len(got) != 1 || got[0].ID != r2.ID {
		t.Fatalf("tras cancelar = %+v", got)
	}
	if done, _ := s.GetRun(ctx, r1.ID); done.FinishedAt.IsZero() {
		t.Fatal("sin fecha de fin")
	}
}

func TestSaveRunTransitions(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	r := newRun(t, s, "a")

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

// La respuesta del chat se acepta una sola vez y solo para el paso pendiente.
func TestSetReply(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	r := newRun(t, s, "a")
	r.State = RunRunning
	if err := s.SaveRun(ctx, &r, RunCreated); err != nil {
		t.Fatal(err)
	}
	r.State, r.PendingPrompt = RunAwaitingReply, "escribe esto"
	if err := s.SaveRun(ctx, &r, RunRunning); err != nil {
		t.Fatal(err)
	}
	if err := s.SetReply(ctx, r.ID, 1, "tarde"); !errors.Is(err, ErrReplyRejected) {
		t.Fatalf("otro paso: %v", err)
	}
	if err := s.SetReply(ctx, r.ID, 0, "la respuesta"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetReply(ctx, r.ID, 0, "otra vez"); !errors.Is(err, ErrReplyRejected) {
		t.Fatalf("repetida: %v", err)
	}
	got, _ := s.GetRun(ctx, r.ID)
	if got.Reply != "la respuesta" {
		t.Fatalf("reply = %q", got.Reply)
	}
}

func TestStepsAndActions(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	r := newRun(t, s, "a")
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
	// Solo quedan tres clases de paso (ADR-0053).
	if _, err := s.db.Exec(`INSERT INTO steps (run_id, n, kind, raw, created_at) VALUES (?, 7, 'notes', '', 0)`, r.ID); err == nil {
		t.Fatal("aceptó un paso de notas")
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
	// Borrar la ejecución borra en cascada sus pasos y acciones.
	if _, err := s.db.Exec(`DELETE FROM runs WHERE id = ?`, r.ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.Actions(ctx, r.ID); len(left) != 0 {
		t.Fatalf("cascade lost: %+v", left)
	}
}

// MarkUndone solo anota una vez y solo en tareas terminadas (ADR-0028).
func TestMarkUndone(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "x.db"), Options{Now: func() time.Time { return time.UnixMilli(1000) }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := newRun(t, s, "a")
	if _, err := s.MarkUndone(ctx, r.ID, "{}"); err == nil {
		t.Fatal("deshizo una tarea sin terminar")
	}
	r.State = RunRunning
	if err := s.SaveRun(ctx, &r, RunCreated); err != nil {
		t.Fatal(err)
	}
	r.State = RunCompleted
	if err := s.SaveRun(ctx, &r, RunRunning); err != nil {
		t.Fatal(err)
	}
	got, err := s.MarkUndone(ctx, r.ID, `{"undone":2}`)
	if err != nil || got.UndoneAt.IsZero() || got.UndoResult != `{"undone":2}` {
		t.Fatalf("undone = %+v, %v", got, err)
	}
	if _, err := s.MarkUndone(ctx, r.ID, "{}"); !errors.Is(err, ErrAlreadyUndone) {
		t.Fatalf("segunda vez = %v", err)
	}
}

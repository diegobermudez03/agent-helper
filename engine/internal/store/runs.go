package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// RunState es el estado de una ejecución.
type RunState string

const (
	RunCreated          RunState = "created"
	RunRunning          RunState = "running"
	RunAwaitingApproval RunState = "awaiting_approval"
	// RunAwaitingReply: el texto de PendingPrompt espera a que el usuario lo
	// envíe en el chat del proveedor y la respuesta llegue (sesión asistida).
	RunAwaitingReply RunState = "awaiting_reply"
	RunPaused        RunState = "paused"
	// RunIndeterminate: el resultado de una acción con efectos es desconocido
	// y el usuario debe revisarlo antes de seguir. Nunca se repite sola.
	RunIndeterminate RunState = "indeterminate"
	RunCompleted     RunState = "completed"
	RunCancelled     RunState = "cancelled"
	RunFailed        RunState = "failed"
)

// Terminal indica si la ejecución ya no puede avanzar.
func (s RunState) Terminal() bool {
	return s == RunCompleted || s == RunCancelled || s == RunFailed
}

var runTransitions = map[RunState][]RunState{
	RunCreated:          {RunRunning, RunCancelled, RunFailed},
	RunRunning:          {RunAwaitingApproval, RunAwaitingReply, RunPaused, RunIndeterminate, RunCompleted, RunCancelled, RunFailed},
	RunAwaitingApproval: {RunRunning, RunCancelled},
	RunAwaitingReply:    {RunRunning, RunCancelled},
	RunPaused:           {RunRunning, RunCancelled},
	RunIndeterminate:    {RunRunning, RunCancelled},
}

// CanTransition indica si la máquina de estados permite pasar de from a to.
func CanTransition(from, to RunState) bool {
	return slices.Contains(runTransitions[from], to)
}

// Project es una carpeta de trabajo autorizada.
type Project struct {
	ID        string
	Name      string
	RootPath  string
	CreatedAt time.Time
}

// Chat es una conversación dentro de un proyecto.
type Chat struct {
	ID        string
	ProjectID string
	Title     string
	Transport string
	CreatedAt time.Time
}

// Run es una ejecución. ProjectID, ChatID, Goal, Limits y Context no cambian
// después de crearla (la base lo impone con un trigger).
type Run struct {
	ID        string
	ProjectID string
	ChatID    string
	Goal      string
	Limits    string // JSON, lo interpreta el paquete run
	// Context es el resumen del trabajo anterior en el proyecto que acompaña
	// al objetivo en el primer mensaje (vacío si no se pidió).
	Context   string
	State     RunState
	Reason    string
	StepCount int
	Retries   int
	ActiveMs  int64
	FinalText string
	// PendingPrompt es el texto a enviar al chat mientras State es
	// awaiting_reply.
	PendingPrompt string
	// Reply es la respuesta del chat entregada y aún no procesada; el paso
	// que la consume la borra en la misma transacción.
	Reply      string
	CreatedAt  time.Time
	UpdatedAt  time.Time
	FinishedAt time.Time // cero si no terminó
}

// RunEvent es una transición registrada.
type RunEvent struct {
	At     time.Time
	From   RunState
	To     RunState
	Reason string
}

// EnsureProject devuelve el proyecto con esa raíz, creándolo si no existe.
func (s *Store) EnsureProject(ctx context.Context, name, root string) (Project, error) {
	if name == "" || root == "" {
		return Project{}, errors.New("store: project needs a name and a root")
	}
	p, err := s.projectBy(ctx, "root_path", root)
	if err == nil || !errors.Is(err, ErrNotFound) {
		return p, err
	}
	p = Project{ID: NewID("prj"), Name: name, RootPath: root, CreatedAt: time.UnixMilli(s.ms())}
	_, err = s.db.ExecContext(ctx, `INSERT INTO projects (id, name, root_path, created_at) VALUES (?, ?, ?, ?)`,
		p.ID, p.Name, p.RootPath, p.CreatedAt.UnixMilli())
	if isUniqueViolation(err) {
		return s.projectBy(ctx, "root_path", root)
	}
	return p, err
}

// GetProject busca un proyecto por id.
func (s *Store) GetProject(ctx context.Context, id string) (Project, error) {
	return s.projectBy(ctx, "id", id)
}

func (s *Store) projectBy(ctx context.Context, col, val string) (Project, error) {
	var p Project
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT id, name, root_path, created_at FROM projects WHERE `+col+` = ?`, val).
		Scan(&p.ID, &p.Name, &p.RootPath, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, fmt.Errorf("project %s: %w", val, ErrNotFound)
	}
	p.CreatedAt = time.UnixMilli(created)
	return p, err
}

// CreateChat crea una conversación en el proyecto.
func (s *Store) CreateChat(ctx context.Context, projectID, title, transport string) (Chat, error) {
	c := Chat{ID: NewID("chat"), ProjectID: projectID, Title: title, Transport: transport, CreatedAt: time.UnixMilli(s.ms())}
	_, err := s.db.ExecContext(ctx, `INSERT INTO chats (id, project_id, title, transport, created_at) VALUES (?, ?, ?, ?, ?)`,
		c.ID, c.ProjectID, c.Title, c.Transport, c.CreatedAt.UnixMilli())
	if err != nil && strings.Contains(err.Error(), "FOREIGN KEY") {
		return Chat{}, fmt.Errorf("project %s: %w", projectID, ErrNotFound)
	}
	return c, err
}

// GetChat busca una conversación por id.
func (s *Store) GetChat(ctx context.Context, id string) (Chat, error) {
	var c Chat
	var created int64
	err := s.db.QueryRowContext(ctx, `SELECT id, project_id, title, transport, created_at FROM chats WHERE id = ?`, id).
		Scan(&c.ID, &c.ProjectID, &c.Title, &c.Transport, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return Chat{}, fmt.Errorf("chat %s: %w", id, ErrNotFound)
	}
	c.CreatedAt = time.UnixMilli(created)
	return c, err
}

// NewRun son los datos con los que se crea una ejecución.
type NewRun struct {
	ProjectID string
	ChatID    string
	Goal      string
	Limits    string
	Context   string
}

// CreateRun crea una ejecución en estado created. Falla con ErrChatBusy si la
// conversación ya tiene una sin terminar, y con ErrNotFound si el chat no
// pertenece al proyecto.
func (s *Store) CreateRun(ctx context.Context, n NewRun) (Run, error) {
	now := s.ms()
	r := Run{
		ID: NewID("run"), ProjectID: n.ProjectID, ChatID: n.ChatID, Goal: n.Goal, Limits: n.Limits, Context: n.Context,
		State: RunCreated, CreatedAt: time.UnixMilli(now), UpdatedAt: time.UnixMilli(now),
	}
	err := s.Update(ctx, func(tx *Tx) error {
		var ok int
		err := tx.q.QueryRowContext(ctx, `SELECT 1 FROM chats WHERE id = ? AND project_id = ?`, n.ChatID, n.ProjectID).Scan(&ok)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("chat %s in project %s: %w", n.ChatID, n.ProjectID, ErrNotFound)
		}
		if err != nil {
			return err
		}
		_, err = tx.q.ExecContext(ctx, `INSERT INTO runs (id, project_id, chat_id, goal, limits, context, state, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.ProjectID, r.ChatID, r.Goal, r.Limits, r.Context, r.State, now, now)
		if isUniqueViolation(err) {
			active, _ := tx.activeRun(ctx, n.ChatID)
			return fmt.Errorf("%w (%s)", ErrChatBusy, active)
		}
		if err != nil {
			return err
		}
		return tx.addEvent(ctx, r.ID, "", RunCreated, "")
	})
	return r, err
}

func (tx *Tx) activeRun(ctx context.Context, chatID string) (string, error) {
	var id string
	err := tx.q.QueryRowContext(ctx, `SELECT id FROM runs WHERE chat_id = ? AND state NOT IN ('completed','cancelled','failed')`, chatID).Scan(&id)
	return id, err
}

// ActiveRun devuelve la ejecución sin terminar de la conversación, si hay.
func (s *Store) ActiveRun(ctx context.Context, chatID string) (string, error) {
	id, err := s.direct().activeRun(ctx, chatID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("active run for chat %s: %w", chatID, ErrNotFound)
	}
	return id, err
}

const runCols = `id, project_id, chat_id, goal, limits, context, state, reason, step_count, retries, active_ms, final_text, pending_prompt, reply, created_at, updated_at, finished_at`

func scanRun(row interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var created, updated int64
	var finished sql.NullInt64
	err := row.Scan(&r.ID, &r.ProjectID, &r.ChatID, &r.Goal, &r.Limits, &r.Context, &r.State, &r.Reason, &r.StepCount,
		&r.Retries, &r.ActiveMs, &r.FinalText, &r.PendingPrompt, &r.Reply, &created, &updated, &finished)
	if err != nil {
		return Run{}, err
	}
	r.CreatedAt, r.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
	if finished.Valid {
		r.FinishedAt = time.UnixMilli(finished.Int64)
	}
	return r, nil
}

// GetRun lee una ejecución.
func (s *Store) GetRun(ctx context.Context, id string) (Run, error) {
	return s.direct().GetRun(ctx, id)
}

// GetRun lee una ejecución dentro de la transacción.
func (tx *Tx) GetRun(ctx context.Context, id string) (Run, error) {
	r, err := scanRun(tx.q.QueryRowContext(ctx, `SELECT `+runCols+` FROM runs WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Run{}, fmt.Errorf("run %s: %w", id, ErrNotFound)
	}
	return r, err
}

// ListRuns devuelve las ejecuciones de una conversación, de la más vieja a la
// más nueva.
func (s *Store) ListRuns(ctx context.Context, chatID string) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM runs WHERE chat_id = ? ORDER BY created_at, rowid`, chatID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// SaveRun guarda los campos mutables de r si el estado guardado sigue siendo
// expect. Si r.State difiere de expect, la transición debe estar permitida y
// se registra en run_events. Al pasar a un estado terminal fija FinishedAt.
func (s *Store) SaveRun(ctx context.Context, r *Run, expect RunState) error {
	return s.Update(ctx, func(tx *Tx) error { return tx.SaveRun(ctx, r, expect) })
}

// SaveRun es la versión transaccional de Store.SaveRun.
func (tx *Tx) SaveRun(ctx context.Context, r *Run, expect RunState) error {
	if r.State != expect && !CanTransition(expect, r.State) {
		return fmt.Errorf("store: run %s: transition %s → %s is not allowed", r.ID, expect, r.State)
	}
	now := tx.s.ms()
	var finished sql.NullInt64
	if r.State.Terminal() {
		if r.FinishedAt.IsZero() {
			r.FinishedAt = time.UnixMilli(now)
		}
		finished = sql.NullInt64{Int64: r.FinishedAt.UnixMilli(), Valid: true}
	}
	res, err := tx.q.ExecContext(ctx, `UPDATE runs SET state = ?, reason = ?, step_count = ?, retries = ?, active_ms = ?,
		final_text = ?, pending_prompt = ?, reply = ?, updated_at = ?, finished_at = ? WHERE id = ? AND state = ?`,
		r.State, r.Reason, r.StepCount, r.Retries, r.ActiveMs, r.FinalText, r.PendingPrompt, r.Reply, now, finished, r.ID, expect)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		cur, err := tx.GetRun(ctx, r.ID)
		if err != nil {
			return err
		}
		return &StateChangedError{Entity: "run", ID: r.ID, Want: string(expect), Current: string(cur.State)}
	}
	r.UpdatedAt = time.UnixMilli(now)
	if r.State != expect {
		return tx.addEvent(ctx, r.ID, expect, r.State, r.Reason)
	}
	return nil
}

// ErrReplyRejected: la respuesta no corresponde al texto pendiente (la
// ejecución no espera respuesta, ya recibió una, o es de otro paso).
var ErrReplyRejected = errors.New("reply rejected")

// SetReply guarda la respuesta del chat a la ejecución runID solo si sigue en
// awaiting_reply, en el paso step y sin otra respuesta entregada. Así una
// respuesta repetida (por un reintento del cliente) no se toma como la del
// paso siguiente.
func (s *Store) SetReply(ctx context.Context, runID string, step int, reply string) error {
	return s.Update(ctx, func(tx *Tx) error {
		res, err := tx.q.ExecContext(ctx, `UPDATE runs SET reply = ?, updated_at = ?
			WHERE id = ? AND state = ? AND step_count = ? AND reply = ''`,
			reply, tx.s.ms(), runID, RunAwaitingReply, step)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return nil
		}
		cur, err := tx.GetRun(ctx, runID)
		switch {
		case err != nil:
			return err
		case cur.State != RunAwaitingReply:
			return fmt.Errorf("%w: run %s is %s, not %s", ErrReplyRejected, runID, cur.State, RunAwaitingReply)
		case cur.StepCount != step:
			return fmt.Errorf("%w: the pending text is for step %d, not %d", ErrReplyRejected, cur.StepCount, step)
		}
		return fmt.Errorf("%w: run %s already has a reply for step %d", ErrReplyRejected, runID, step)
	})
}

func (tx *Tx) addEvent(ctx context.Context, runID string, from, to RunState, reason string) error {
	_, err := tx.q.ExecContext(ctx, `INSERT INTO run_events (run_id, at, from_state, to_state, reason) VALUES (?, ?, ?, ?, ?)`,
		runID, tx.s.ms(), from, to, reason)
	return err
}

// Events devuelve las transiciones de una ejecución en orden.
func (s *Store) Events(ctx context.Context, runID string) ([]RunEvent, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT at, from_state, to_state, reason FROM run_events WHERE run_id = ? ORDER BY id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunEvent
	for rows.Next() {
		var e RunEvent
		var at int64
		if err := rows.Scan(&at, &e.From, &e.To, &e.Reason); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ListProjects devuelve los proyectos por fecha de creación.
func (s *Store) ListProjects(ctx context.Context) ([]Project, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, root_path, created_at FROM projects ORDER BY created_at, rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Project
	for rows.Next() {
		var p Project
		var created int64
		if err := rows.Scan(&p.ID, &p.Name, &p.RootPath, &created); err != nil {
			return nil, err
		}
		p.CreatedAt = time.UnixMilli(created)
		out = append(out, p)
	}
	return out, rows.Err()
}

// ChatSummary es un chat con su ejecución sin terminar, si la tiene.
type ChatSummary struct {
	Chat
	ActiveRunID    string
	ActiveRunState RunState
}

// ListChats devuelve los chats de un proyecto por fecha de creación, cada uno
// con su ejecución sin terminar (si hay).
func (s *Store) ListChats(ctx context.Context, projectID string) ([]ChatSummary, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id, c.project_id, c.title, c.transport, c.created_at,
			coalesce(r.id, ''), coalesce(r.state, '')
		FROM chats c
		LEFT JOIN runs r ON r.chat_id = c.id AND r.state NOT IN ('completed','cancelled','failed')
		WHERE c.project_id = ? ORDER BY c.created_at, c.rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ChatSummary
	for rows.Next() {
		var c ChatSummary
		var created int64
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Title, &c.Transport, &created, &c.ActiveRunID, &c.ActiveRunState); err != nil {
			return nil, err
		}
		c.CreatedAt = time.UnixMilli(created)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ProjectRuns devuelve las ejecuciones de un proyecto (de todos sus chats),
// de la más vieja a la más nueva.
func (s *Store) ProjectRuns(ctx context.Context, projectID string) ([]Run, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+runCols+` FROM runs WHERE project_id = ? ORDER BY created_at, rowid`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RunsInState devuelve las ejecuciones en alguno de los estados dados, de la
// más vieja a la más nueva.
func (s *Store) RunsInState(ctx context.Context, states ...RunState) ([]Run, error) {
	if len(states) == 0 {
		return nil, nil
	}
	args := make([]any, len(states))
	for i, st := range states {
		args[i] = st
	}
	q := `SELECT ` + runCols + ` FROM runs WHERE state IN (?` + strings.Repeat(",?", len(states)-1) + `) ORDER BY created_at, rowid`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		r, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

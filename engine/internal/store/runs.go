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

// PermissionMode es el modo de permisos del motor (ADR-0021).
type PermissionMode string

const (
	// PermissionAsk: cambios de archivos, comandos, red y MCP se aprueban.
	PermissionAsk PermissionMode = "ask"
	// PermissionAcceptEdits: los cambios de archivos se aplican solos.
	PermissionAcceptEdits PermissionMode = "accept_edits"
	// PermissionNoAsk: todo se ejecuta sin preguntar.
	PermissionNoAsk PermissionMode = "no_ask"
)

// Valid indica si m es un modo conocido.
func (m PermissionMode) Valid() bool {
	return m == PermissionAsk || m == PermissionAcceptEdits || m == PermissionNoAsk
}

// Run es una ejecución: un ciclo de trabajo dentro de la conversación del
// usuario (ADR-0053). Provider, Goal, Limits, Context y Workdir no cambian
// después de crearla (la base lo impone con un trigger).
type Run struct {
	ID string
	// Provider es el sitio desde el que escribe el usuario.
	Provider string
	Goal     string
	Limits   string // JSON, lo interpreta el paquete run
	// Context acompaña al pedido en el primer mensaje (hoy, el mapa de la
	// carpeta de trabajo).
	Context string
	// Workdir es la ruta absoluta de la raíz de trabajo, fijada al crear la
	// ejecución.
	Workdir   string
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
	Reply string
	// MaxMessageBytes es el tope de cada mensaje al chat web (0 = sin tope).
	MaxMessageBytes int
	// UndoneAt es cuándo el usuario deshizo los cambios de archivos de la
	// tarea (cero = no se deshizo; ADR-0028). UndoResult resume lo revertido
	// (JSON).
	UndoneAt   time.Time
	UndoResult string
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

// NewRun son los datos con los que se crea una ejecución.
type NewRun struct {
	Provider string
	Goal     string
	Limits   string
	Context  string
	// Workdir es la ruta absoluta (ya resuelta) donde trabaja la ejecución.
	Workdir         string
	MaxMessageBytes int
}

// CreateRun crea una ejecución en estado created.
func (s *Store) CreateRun(ctx context.Context, n NewRun) (Run, error) {
	now := s.ms()
	r := Run{
		ID: NewID("run"), Provider: n.Provider, Goal: n.Goal, Limits: n.Limits, Context: n.Context,
		Workdir: n.Workdir, State: RunCreated, MaxMessageBytes: n.MaxMessageBytes,
		CreatedAt: time.UnixMilli(now), UpdatedAt: time.UnixMilli(now),
	}
	if n.Workdir == "" {
		return Run{}, errors.New("store: run needs a workdir")
	}
	if n.Provider == "" {
		return Run{}, errors.New("store: run needs a provider")
	}
	if r.MaxMessageBytes < 0 {
		return Run{}, errors.New("store: negative message limit")
	}
	err := s.Update(ctx, func(tx *Tx) error {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO runs (id, provider, goal, limits, context, workdir, state, max_message_bytes, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.Provider, r.Goal, r.Limits, r.Context, r.Workdir, r.State, r.MaxMessageBytes, now, now); err != nil {
			return err
		}
		return tx.addEvent(ctx, r.ID, "", RunCreated, "")
	})
	return r, err
}

const runCols = `id, provider, goal, limits, context, workdir, state, reason, step_count, retries, active_ms, final_text, pending_prompt, reply,
	max_message_bytes, undone_at, undo_result, created_at, updated_at, finished_at`

func scanRun(row interface{ Scan(...any) error }) (Run, error) {
	var r Run
	var created, updated int64
	var finished, undone sql.NullInt64
	err := row.Scan(&r.ID, &r.Provider, &r.Goal, &r.Limits, &r.Context, &r.Workdir, &r.State, &r.Reason, &r.StepCount,
		&r.Retries, &r.ActiveMs, &r.FinalText, &r.PendingPrompt, &r.Reply,
		&r.MaxMessageBytes, &undone, &r.UndoResult, &created, &updated, &finished)
	if err != nil {
		return Run{}, err
	}
	r.CreatedAt, r.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
	if finished.Valid {
		r.FinishedAt = time.UnixMilli(finished.Int64)
	}
	if undone.Valid {
		r.UndoneAt = time.UnixMilli(undone.Int64)
	}
	return r, nil
}

// ErrAlreadyUndone: los cambios de la tarea ya se deshicieron.
var ErrAlreadyUndone = errors.New("the changes of this task were already undone")

// MarkUndone anota que el usuario deshizo los cambios de una tarea terminada,
// con el resumen result. Falla con ErrAlreadyUndone si ya estaba anotada.
func (s *Store) MarkUndone(ctx context.Context, runID, result string) (Run, error) {
	var out Run
	err := s.Update(ctx, func(tx *Tx) error {
		r, err := tx.GetRun(ctx, runID)
		if err != nil {
			return err
		}
		if !r.UndoneAt.IsZero() {
			return ErrAlreadyUndone
		}
		if !r.State.Terminal() {
			return fmt.Errorf("store: run %s is %s; only a finished task can be undone", runID, r.State)
		}
		now := tx.s.ms()
		if _, err := tx.q.ExecContext(ctx, `UPDATE runs SET undone_at = ?, undo_result = ?, updated_at = ? WHERE id = ? AND undone_at IS NULL`,
			now, result, now, runID); err != nil {
			return err
		}
		out, err = tx.GetRun(ctx, runID)
		return err
	})
	return out, err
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
		final_text = ?, pending_prompt = ?, reply = ?, max_message_bytes = ?, updated_at = ?, finished_at = ? WHERE id = ? AND state = ?`,
		r.State, r.Reason, r.StepCount, r.Retries, r.ActiveMs, r.FinalText, r.PendingPrompt, r.Reply,
		r.MaxMessageBytes, now, finished, r.ID, expect)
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

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// StepKind clasifica una respuesta del modelo.
type StepKind string

const (
	StepTurn          StepKind = "turn"           // tool_calls válido
	StepFinal         StepKind = "final"          // respuesta final
	StepContractError StepKind = "contract_error" // no cumplió el contrato
	// StepNotes: respuesta a la petición de notas para la conversación
	// siguiente (traspaso por tamaño, ADR-0026).
	StepNotes StepKind = "notes"
	// StepMemoryReminder: respuesta final sin "memory" tras cambiar archivos;
	// Feedback es el recordatorio que se le envió (ADR-0026).
	StepMemoryReminder StepKind = "memory_reminder"
)

// Step es una respuesta del modelo ya registrada. N empieza en 1.
type Step struct {
	RunID    string
	N        int
	Kind     StepKind
	Raw      string
	Feedback string // corrección o recordatorio enviado al modelo (contract_error, memory_reminder)
	// Code es el código del error de formato (protocol.Code) de un paso
	// contract_error (ADR-0040). Vacío en los demás y en los de antes.
	Code      string
	CreatedAt time.Time
}

// ActionState es el estado de una acción propuesta por el modelo.
//
//	pending → started → done                      (herramientas sin aprobación)
//	pending → awaiting_approval → approved → started → done
//	pending → awaiting_approval → done            (rechazada)
//	started → indeterminate → done                (el usuario confirma el resultado)
type ActionState string

const (
	ActionPending          ActionState = "pending"
	ActionAwaitingApproval ActionState = "awaiting_approval"
	ActionApproved         ActionState = "approved"
	// ActionStarted se guarda antes de ejecutar (write-ahead). Encontrarla así
	// al reanudar significa que el proceso se cortó durante la ejecución.
	ActionStarted       ActionState = "started"
	ActionDone          ActionState = "done"
	ActionIndeterminate ActionState = "indeterminate"
)

// Action es una llamada a herramienta. El motor asigna el id.
type Action struct {
	ID       string
	RunID    string
	Step     int
	Idx      int
	Tool     string
	Args     string
	State    ActionState
	Proposal string // JSON, vacío si no aplica
	Result   string // JSON de protocol.ToolResult, vacío hasta done
	// AutoApproved: el motor la aprobó por el modo de permisos del proyecto
	// (ADR-0021), sin pasar por awaiting_approval.
	AutoApproved bool
	// Guard: JSON con las fuentes externas leídas en la conversación cuando
	// se propuso la acción; no vacío = pidió aprobación por eso aunque el
	// modo de permisos no lo exigiera (ADR-0029).
	Guard string
	// Approval es lo que pasó con la aprobación del usuario (ADR-0040):
	// vacío si no se le pidió, ApprovalAsked mientras espera, ApprovalApproved
	// o ApprovalRejected cuando decidió.
	Approval  string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Valores de Action.Approval.
const (
	ApprovalAsked    = "asked"
	ApprovalApproved = "approved"
	ApprovalRejected = "rejected"
)

// AppendStep registra una respuesta del modelo con sus acciones (en estado
// pending) y guarda r, todo en la misma transacción. r.StepCount debe ser ya
// el número del paso nuevo.
func (tx *Tx) AppendStep(ctx context.Context, r *Run, expect RunState, st *Step, actions []*Action) error {
	now := tx.s.ms()
	st.RunID, st.N, st.CreatedAt = r.ID, r.StepCount, time.UnixMilli(now)
	if _, err := tx.q.ExecContext(ctx, `INSERT INTO steps (run_id, n, kind, raw, feedback, code, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		st.RunID, st.N, st.Kind, st.Raw, st.Feedback, st.Code, now); err != nil {
		return err
	}
	for i, a := range actions {
		a.ID, a.RunID, a.Step, a.Idx, a.State = NewID("act"), r.ID, st.N, i, ActionPending
		a.CreatedAt, a.UpdatedAt = time.UnixMilli(now), time.UnixMilli(now)
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO actions (id, run_id, step, idx, tool, args, state, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, a.ID, a.RunID, a.Step, a.Idx, a.Tool, a.Args, a.State, now, now); err != nil {
			return err
		}
	}
	return tx.SaveRun(ctx, r, expect)
}

// Steps devuelve los pasos de una ejecución en orden.
func (s *Store) Steps(ctx context.Context, runID string) ([]Step, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT run_id, n, kind, raw, feedback, code, created_at FROM steps WHERE run_id = ? ORDER BY n`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Step
	for rows.Next() {
		var st Step
		var created int64
		if err := rows.Scan(&st.RunID, &st.N, &st.Kind, &st.Raw, &st.Feedback, &st.Code, &created); err != nil {
			return nil, err
		}
		st.CreatedAt = time.UnixMilli(created)
		out = append(out, st)
	}
	return out, rows.Err()
}

const actionCols = `id, run_id, step, idx, tool, args, state, coalesce(proposal, ''), coalesce(result, ''), auto_approved, guard, approval, created_at, updated_at`

func scanAction(row interface{ Scan(...any) error }) (Action, error) {
	var a Action
	var created, updated int64
	err := row.Scan(&a.ID, &a.RunID, &a.Step, &a.Idx, &a.Tool, &a.Args, &a.State, &a.Proposal, &a.Result, &a.AutoApproved, &a.Guard, &a.Approval, &created, &updated)
	a.CreatedAt, a.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
	return a, err
}

// Actions devuelve las acciones de una ejecución en orden de paso e índice.
func (s *Store) Actions(ctx context.Context, runID string) ([]Action, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+actionCols+` FROM actions WHERE run_id = ? ORDER BY step, idx`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Action
	for rows.Next() {
		a, err := scanAction(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// GetAction lee una acción.
func (s *Store) GetAction(ctx context.Context, id string) (Action, error) {
	return s.direct().GetAction(ctx, id)
}

// GetAction lee una acción dentro de la transacción.
func (tx *Tx) GetAction(ctx context.Context, id string) (Action, error) {
	a, err := scanAction(tx.q.QueryRowContext(ctx, `SELECT `+actionCols+` FROM actions WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Action{}, fmt.Errorf("action %s: %w", id, ErrNotFound)
	}
	return a, err
}

// SaveAction guarda estado, propuesta, resultado, AutoApproved, Guard y
// Approval de a si el estado guardado sigue siendo expect.
func (s *Store) SaveAction(ctx context.Context, a *Action, expect ActionState) error {
	return s.direct().SaveAction(ctx, a, expect)
}

// SaveAction es la versión transaccional de Store.SaveAction.
func (tx *Tx) SaveAction(ctx context.Context, a *Action, expect ActionState) error {
	now := tx.s.ms()
	res, err := tx.q.ExecContext(ctx, `UPDATE actions SET state = ?, proposal = nullif(?, ''), result = nullif(?, ''), auto_approved = ?, guard = ?, approval = ?, updated_at = ?
		WHERE id = ? AND state = ?`, a.State, a.Proposal, a.Result, a.AutoApproved, a.Guard, a.Approval, now, a.ID, expect)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		cur, err := tx.GetAction(ctx, a.ID)
		if err != nil {
			return err
		}
		return &StateChangedError{Entity: "action", ID: a.ID, Want: string(expect), Current: string(cur.State)}
	}
	a.UpdatedAt = time.UnixMilli(now)
	return nil
}

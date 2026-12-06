package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// TrustRule es un comando que el usuario permitió sin preguntar en una
// carpeta (TASK-053, ADR-0021). RunID vacío = siempre en el proyecto; si no,
// solo durante esa tarea.
type TrustRule struct {
	ID        string
	ProjectID string
	RunID     string
	Match     string // trust.Exact o trust.Prefix
	Command   string // normalizado
	Dir       string // absoluta
	ShownDir  string
	CreatedAt time.Time
}

// MaxTrustRules es el tope de reglas por proyecto.
const MaxTrustRules = 200

// ErrTooManyTrustRules: el proyecto ya tiene MaxTrustRules reglas.
var ErrTooManyTrustRules = errors.New("too many command rules in the project")

const trustCols = `id, project_id, coalesce(run_id, ''), match, command, dir, shown_dir, created_at`

func scanTrustRule(row interface{ Scan(...any) error }) (TrustRule, error) {
	var r TrustRule
	var created int64
	if err := row.Scan(&r.ID, &r.ProjectID, &r.RunID, &r.Match, &r.Command, &r.Dir, &r.ShownDir, &created); err != nil {
		return TrustRule{}, err
	}
	r.CreatedAt = time.UnixMilli(created)
	return r, nil
}

// AddTrustRule guarda la regla (asigna ID y CreatedAt). Si ya hay una igual,
// devuelve esa.
func (s *Store) AddTrustRule(ctx context.Context, r TrustRule) (TrustRule, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return TrustRule{}, err
	}
	defer tx.Rollback()
	old, err := scanTrustRule(tx.QueryRowContext(ctx, `SELECT `+trustCols+` FROM trust_rules
		WHERE project_id = ? AND coalesce(run_id, '') = ? AND match = ? AND command = ? AND dir = ?`,
		r.ProjectID, r.RunID, r.Match, r.Command, r.Dir))
	if err == nil {
		return old, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return TrustRule{}, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM trust_rules WHERE project_id = ?`, r.ProjectID).Scan(&n); err != nil {
		return TrustRule{}, err
	}
	if n >= MaxTrustRules {
		return TrustRule{}, ErrTooManyTrustRules
	}
	now := s.ms()
	r.ID, r.CreatedAt = NewID("rule"), time.UnixMilli(now)
	var runID any
	if r.RunID != "" {
		runID = r.RunID
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO trust_rules (id, project_id, run_id, match, command, dir, shown_dir, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.ProjectID, runID, r.Match, r.Command, r.Dir, r.ShownDir, now); err != nil {
		return TrustRule{}, err
	}
	return r, tx.Commit()
}

// TrustRules devuelve las reglas del proyecto, de la más vieja a la más
// nueva: las de siempre y las de tareas que aún no terminaron.
func (s *Store) TrustRules(ctx context.Context, projectID string) ([]TrustRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+trustCols+` FROM trust_rules
		WHERE project_id = ? AND (run_id IS NULL OR run_id IN (SELECT id FROM runs WHERE state NOT IN (?, ?, ?)))
		ORDER BY created_at, id`, projectID, RunCompleted, RunCancelled, RunFailed)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TrustRule{}
	for rows.Next() {
		r, err := scanTrustRule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// RemoveTrustRule quita una regla del proyecto.
func (s *Store) RemoveTrustRule(ctx context.Context, projectID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM trust_rules WHERE project_id = ? AND id = ?`, projectID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("rule %s: %w", id, ErrNotFound)
	}
	return nil
}

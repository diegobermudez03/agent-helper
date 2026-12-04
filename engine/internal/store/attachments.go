package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Attachment es un archivo de fuera de la carpeta del proyecto que el usuario
// adjuntó desde el panel (TASK-037, ADR-0033). Name es como lo ve la IA
// ("@attached/<Name>") y Path, la ruta absoluta real.
type Attachment struct {
	ID        int64
	ProjectID string
	Name      string
	Path      string
	CreatedAt time.Time
}

// MaxAttachments es el tope de adjuntos de fuera de la carpeta por proyecto.
const MaxAttachments = 200

// ErrTooManyAttachments: el proyecto ya tiene MaxAttachments adjuntos.
var ErrTooManyAttachments = errors.New("too many attached files in the project")

const attachmentCols = `id, project_id, name, path, created_at`

func scanAttachment(row interface{ Scan(...any) error }) (Attachment, error) {
	var a Attachment
	var created int64
	if err := row.Scan(&a.ID, &a.ProjectID, &a.Name, &a.Path, &created); err != nil {
		return Attachment{}, err
	}
	a.CreatedAt = time.UnixMilli(created)
	return a, nil
}

// AddAttachment autoriza el archivo path (absoluto y real) en el proyecto. Si
// ya estaba, devuelve el adjunto existente. El nombre es el del archivo; si
// otro adjunto del proyecto ya lo usa, se le añade "-2", "-3"… antes de la
// extensión.
func (s *Store) AddAttachment(ctx context.Context, projectID, path string) (Attachment, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Attachment{}, err
	}
	defer tx.Rollback()
	a, err := scanAttachment(tx.QueryRowContext(ctx, `SELECT `+attachmentCols+` FROM attachments WHERE project_id = ? AND path = ?`, projectID, path))
	if err == nil {
		return a, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Attachment{}, err
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM attachments WHERE project_id = ?`, projectID).Scan(&n); err != nil {
		return Attachment{}, err
	}
	if n >= MaxAttachments {
		return Attachment{}, ErrTooManyAttachments
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	name := base
	for i := 2; ; i++ {
		var taken int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM attachments WHERE project_id = ? AND name = ?`, projectID, name).Scan(&taken); err != nil {
			return Attachment{}, err
		}
		if taken == 0 {
			break
		}
		name = fmt.Sprintf("%s-%d%s", stem, i, ext)
	}
	now := s.ms()
	res, err := tx.ExecContext(ctx, `INSERT INTO attachments (project_id, name, path, created_at) VALUES (?, ?, ?, ?)`, projectID, name, path, now)
	if err != nil {
		return Attachment{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return Attachment{}, err
	}
	if err := tx.Commit(); err != nil {
		return Attachment{}, err
	}
	return Attachment{ID: id, ProjectID: projectID, Name: name, Path: path, CreatedAt: time.UnixMilli(now)}, nil
}

// ListAttachments devuelve los adjuntos del proyecto, del más viejo al más
// nuevo.
func (s *Store) ListAttachments(ctx context.Context, projectID string) ([]Attachment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+attachmentCols+` FROM attachments WHERE project_id = ? ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// RemoveAttachment quita el adjunto id del proyecto (y con él, el permiso).
func (s *Store) RemoveAttachment(ctx context.Context, projectID string, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM attachments WHERE project_id = ? AND id = ?`, projectID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("attachment %d: %w", id, ErrNotFound)
	}
	return nil
}

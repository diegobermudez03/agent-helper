package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// Ajustes globales del motor (ADR-0053). Son cuatro y valen para toda
// ejecución: la carpeta de trabajo por defecto, el envío automático, el modo
// de permisos y los segundos entre mensajes.

const (
	settingPermissionMode = "permission_mode"
	settingWorkdir        = "workdir"
	settingAutoSend       = "auto_send"
	settingMessageDelay   = "message_delay_seconds"
)

// Topes de los segundos entre mensajes (ADR-0053: hoy 5, mínimo 3).
const (
	MinMessageDelay     = 3
	MaxMessageDelay     = 120
	DefaultMessageDelay = 5
)

// Settings son los ajustes globales del motor.
type Settings struct {
	// Workdir es la carpeta de trabajo por defecto (vacía = ninguna
	// elegida todavía; cada ejecución recibe la suya en runs.start).
	Workdir string
	// AutoSend: la extensión pulsa enviar sola (por defecto sí: el ciclo
	// avanza solo y las acciones con efectos ya piden aprobación aparte).
	AutoSend bool
	// PermissionMode es el modo de permisos (ADR-0021).
	PermissionMode PermissionMode
	// MessageDelaySeconds son los segundos entre mensajes automáticos.
	MessageDelaySeconds int
}

// Settings lee los ajustes globales, con sus valores por defecto.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	out := Settings{AutoSend: true, PermissionMode: PermissionAsk, MessageDelaySeconds: DefaultMessageDelay}
	vals, err := s.settings(ctx)
	if err != nil {
		return Settings{}, err
	}
	if v := PermissionMode(vals[settingPermissionMode]); v.Valid() {
		out.PermissionMode = v
	}
	out.Workdir = vals[settingWorkdir]
	out.AutoSend = vals[settingAutoSend] != "0"
	if n, err := strconv.Atoi(vals[settingMessageDelay]); err == nil && n >= MinMessageDelay && n <= MaxMessageDelay {
		out.MessageDelaySeconds = n
	}
	return out, nil
}

// SaveSettings guarda los ajustes globales. Valen desde la siguiente acción
// que proponga una tarea.
func (s *Store) SaveSettings(ctx context.Context, v Settings) error {
	if !v.PermissionMode.Valid() {
		return fmt.Errorf("store: unknown permission mode %q", v.PermissionMode)
	}
	if v.MessageDelaySeconds < MinMessageDelay || v.MessageDelaySeconds > MaxMessageDelay {
		return fmt.Errorf("store: message delay %d is out of range [%d, %d]", v.MessageDelaySeconds, MinMessageDelay, MaxMessageDelay)
	}
	auto := "0"
	if v.AutoSend {
		auto = "1"
	}
	return s.Update(ctx, func(tx *Tx) error {
		for key, value := range map[string]string{
			settingPermissionMode: string(v.PermissionMode),
			settingWorkdir:        v.Workdir,
			settingAutoSend:       auto,
			settingMessageDelay:   strconv.Itoa(v.MessageDelaySeconds),
		} {
			if _, err := tx.q.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
				ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value); err != nil {
				return err
			}
		}
		return nil
	})
}

// PermissionMode es el modo de permisos guardado (PermissionAsk sin ajuste).
func (s *Store) PermissionMode(ctx context.Context) (PermissionMode, error) {
	v, err := s.setting(ctx, settingPermissionMode)
	if err != nil || !PermissionMode(v).Valid() {
		return PermissionAsk, err
	}
	return PermissionMode(v), nil
}

func (s *Store) settings(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT key, value FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

func (s *Store) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

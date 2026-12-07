package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// Ajustes globales del motor (TASK-068, ADR-0043): lo que no es de un chat.

const (
	settingPermissionMode = "permission_mode"
	settingUILanguage     = "ui_language"
)

// UILanguage es el idioma de la interfaz que eligió la persona en el panel
// (ADR-0048): en, es, pt_BR o fr; vacío si nunca lo comunicó.
func (s *Store) UILanguage(ctx context.Context) (string, error) {
	return s.setting(ctx, settingUILanguage)
}

// SetUILanguage guarda el idioma de la interfaz (la validación es del
// servicio).
func (s *Store) SetUILanguage(ctx context.Context, lang string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, settingUILanguage, lang)
	return err
}

// GlobalPermissionMode es el modo de permisos de los chats sin modo propio.
// Sin ajuste guardado, PermissionAsk.
func (s *Store) GlobalPermissionMode(ctx context.Context) (PermissionMode, error) {
	v, err := s.setting(ctx, settingPermissionMode)
	if err != nil || v == "" {
		return PermissionAsk, err
	}
	return PermissionMode(v), nil
}

// SetGlobalPermissionMode cambia el modo global. Vale desde la siguiente
// acción que proponga una tarea de un chat sin modo propio.
func (s *Store) SetGlobalPermissionMode(ctx context.Context, mode PermissionMode) error {
	if !mode.Valid() {
		return fmt.Errorf("store: unknown permission mode %q", mode)
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, settingPermissionMode, string(mode))
	return err
}

func (s *Store) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

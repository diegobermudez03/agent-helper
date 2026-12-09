package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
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

// Licencia (TASK-076, ADR-0046): el inicio de la prueba y la activación
// viven en settings, junto a los demás ajustes globales.
const (
	settingTrialStarted = "license_trial_started_ms"
	settingActivatedAt  = "license_activated_ms"
	settingKeyTail      = "license_key_tail"
)

// SetSetting guarda un ajuste global.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// Setting lee un ajuste global ("" si no existe).
func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	return s.setting(ctx, key)
}

// LicenseTrialStarted devuelve el inicio de la prueba (unix ms) o 0 si aún
// no empezó.
func (s *Store) LicenseTrialStarted(ctx context.Context) (int64, error) {
	return s.settingInt(ctx, settingTrialStarted)
}

// StartLicenseTrial registra el inicio de la prueba solo si no estaba: una
// llamada repetida no la reinicia. Devuelve el inicio vigente.
func (s *Store) StartLicenseTrial(ctx context.Context, nowMs int64) (int64, error) {
	if _, err := s.db.ExecContext(ctx, `INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT (key) DO NOTHING`, settingTrialStarted, strconv.FormatInt(nowMs, 10)); err != nil {
		return 0, err
	}
	return s.LicenseTrialStarted(ctx)
}

// LicenseActivation devuelve la fecha de activación (unix ms, 0 si no hay)
// y los últimos caracteres de la clave. La clave entera no va en la base.
func (s *Store) LicenseActivation(ctx context.Context) (int64, string, error) {
	at, err := s.settingInt(ctx, settingActivatedAt)
	if err != nil {
		return 0, "", err
	}
	tail, err := s.setting(ctx, settingKeyTail)
	return at, tail, err
}

// SetLicenseActivation guarda el estado activo (lo escribe TASK-077).
func (s *Store) SetLicenseActivation(ctx context.Context, atMs int64, keyTail string) error {
	if err := s.SetSetting(ctx, settingActivatedAt, strconv.FormatInt(atMs, 10)); err != nil {
		return err
	}
	return s.SetSetting(ctx, settingKeyTail, keyTail)
}

func (s *Store) settingInt(ctx context.Context, key string) (int64, error) {
	v, err := s.setting(ctx, key)
	if err != nil || v == "" {
		return 0, err
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		return 0, nil // un valor dañado cuenta como ausente
	}
	return n, nil
}

func (s *Store) setting(ctx context.Context, key string) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

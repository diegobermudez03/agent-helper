//go:build windows

package ipc

import (
	"errors"
	"os"
	"path/filepath"
)

// defaultDir: %LOCALAPPDATA%\agent-helper (ADR-0052). No se usa
// os.UserConfigDir(), que en Windows da %APPDATA% (Roaming): la base y los
// archivos de las tareas son de este equipo y no deben viajar con un perfil
// móvil.
func defaultDir() (string, error) {
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		return filepath.Join(dir, "agent-helper"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New("%LOCALAPPDATA% is not set and the home folder is unknown")
	}
	return filepath.Join(home, "AppData", "Local", "agent-helper"), nil
}

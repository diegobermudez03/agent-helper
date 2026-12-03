package ipc

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Nombres de archivo dentro del directorio del motor.
const (
	SocketName = "agentd.sock"
	LockName   = "agentd.lock"
	LogName    = "agentd.log"
	// HostLogName es el registro del host de Chrome (agentd-host).
	HostLogName = "agentd-host.log"
)

// maxSocketPath es el límite de sun_path en macOS (104 bytes con el NUL).
const maxSocketPath = 103

// DefaultDir es el directorio del motor: <config del usuario>/agent-helper.
// En macOS, ~/Library/Application Support/agent-helper. Es el mismo directorio
// de la base por defecto de agentd.
func DefaultDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agent-helper"), nil
}

// SocketPath devuelve la ruta del socket en dir y comprueba que quepa en
// sun_path.
func SocketPath(dir string) (string, error) {
	p := filepath.Join(dir, SocketName)
	if len(p) > maxSocketPath {
		return "", fmt.Errorf("socket path %s is %d bytes; the limit is %d", p, len(p), maxSocketPath)
	}
	return p, nil
}

// prepareDir crea dir con permisos 0700, o comprueba uno existente: debe ser
// un directorio (no un enlace), del usuario actual y sin acceso para grupo u
// otros. Si es del usuario pero tiene permisos más abiertos, los cierra.
func prepareDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if uid, ok := ownerUID(info); ok && uid != os.Getuid() {
		return fmt.Errorf("%s belongs to uid %d, not to the current user", dir, uid)
	}
	if info.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(dir, 0o700); err != nil {
			return fmt.Errorf("restrict %s to the current user: %w", dir, err)
		}
	}
	return nil
}

// ErrAlreadyRunning: otro motor ya tiene el candado del directorio.
var ErrAlreadyRunning = errors.New("another agentd is already running for this directory")

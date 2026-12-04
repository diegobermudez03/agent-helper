package pyenv

import (
	"errors"
	"io/fs"
	"path/filepath"

	"golang.org/x/sys/unix"
)

// quarantineAttr es la marca que macOS pone a lo descargado. Un proceso que
// desciende de Chrome la pone a todo lo que escribe, y macOS mata con
// SIGKILL un binario firmado ad hoc que la lleve: el Python de uv
// (ADR-0032). El motor ya no corre bajo Chrome, pero un entorno preparado
// antes, o con el lanzamiento directo, puede tenerla.
const quarantineAttr = "com.apple.quarantine"

// clearQuarantine quita la marca de todo lo que hay en dir (sin seguir
// enlaces) y devuelve cuántos archivos la tenían.
func clearQuarantine(dir string) (int, error) {
	n := 0
	err := filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		switch err := unix.Lremovexattr(p, quarantineAttr); {
		case err == nil:
			n++
		case errors.Is(err, unix.ENOATTR), errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EPERM):
		default:
			return err
		}
		return nil
	})
	return n, err
}

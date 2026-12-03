package workspace

import (
	"errors"

	"golang.org/x/sys/unix"
)

// quarantineAttr es el atributo extendido con que macOS marca lo descargado.
const quarantineAttr = "com.apple.quarantine"

// hasDownloadMark indica si el archivo tiene com.apple.quarantine. No sigue
// el último enlace: la ruta ya es el destino real.
func hasDownloadMark(path string) bool {
	_, err := unix.Lgetxattr(path, quarantineAttr, nil)
	return err == nil || errors.Is(err, unix.ERANGE)
}

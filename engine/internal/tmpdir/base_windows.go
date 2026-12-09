//go:build windows

package tmpdir

import "os"

// base es la carpeta temporal del usuario; en Windows ya es corta.
func base() string { return os.TempDir() }

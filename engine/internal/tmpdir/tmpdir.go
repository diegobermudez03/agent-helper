// Package tmpdir da una carpeta temporal con ruta corta y absoluta. Lo usan
// las pruebas que levantan el motor: la ruta del socket no cabe en sun_path
// si cuelga de t.TempDir() (en macOS), y en Windows la temporal del usuario
// ya es corta pero "/tmp" no sería una ruta absoluta. En Windows la ruta
// vuelve con los nombres largos, que es como las guarda el motor.
package tmpdir

import (
	"os"
	"path/filepath"
)

// Make crea una carpeta temporal con ese prefijo y devuelve su ruta
// absoluta. Quien la crea la borra.
func Make(prefix string) (string, error) {
	dir, err := os.MkdirTemp(base(), prefix)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return longForm(dir), nil
	}
	return longForm(abs), nil
}

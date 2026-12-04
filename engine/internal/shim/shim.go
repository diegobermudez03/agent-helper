// Package shim escribe los pequeños programas de las carpetas bin/ del
// entorno incluido (ADR-0031, ADR-0035): python3, node, npx… que reenvían al
// programa real o, si aún no está, imprimen por qué y salen con 1. Son
// guiones (sh en macOS, .cmd en Windows) y no enlaces: un enlace al python de
// un venv fuera de su carpeta pierde el venv, y en Windows los enlaces piden
// permisos.
package shim

import (
	"os"
	"path/filepath"
)

// Spec es un programa de bin/: reenvía a Target (con Args delante) o, sin
// Target, imprime Message en stderr y sale con 1.
type Spec struct {
	Target  string
	Args    []string
	Message string
}

// Write escribe el programa name en dir (con la extensión del sistema) de
// forma atómica: un comando que lo esté lanzando ve el viejo o el nuevo.
func Write(dir, name string, s Spec) error {
	path := filepath.Join(dir, File(name))
	tmp := filepath.Join(dir, "."+File(name)+".tmp")
	if err := os.WriteFile(tmp, []byte(text(s)), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

//go:build windows

package nodeenv

import "path/filepath"

// Sin probar todavía: lo cierra TASK-043 en un equipo Windows.

// Rutas dentro de la carpeta de Node de nodejs.org en Windows (el .zip).
func nodeExe(root string) string { return filepath.Join(root, "node.exe") }
func npmCLI(root string) string {
	return filepath.Join(root, "node_modules", "npm", "bin", "npm-cli.js")
}
func npxCLI(root string) string {
	return filepath.Join(root, "node_modules", "npm", "bin", "npx-cli.js")
}

// globalBin: en Windows, npm install -g deja los programas en el prefijo.
func globalBin(prefix string) string { return prefix }

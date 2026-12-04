//go:build !windows

package nodeenv

import "path/filepath"

// Rutas dentro de la carpeta de Node de nodejs.org en macOS y Linux.
func nodeExe(root string) string { return filepath.Join(root, "bin", "node") }
func npmCLI(root string) string {
	return filepath.Join(root, "lib", "node_modules", "npm", "bin", "npm-cli.js")
}
func npxCLI(root string) string {
	return filepath.Join(root, "lib", "node_modules", "npm", "bin", "npx-cli.js")
}

// globalBin es donde npm install -g deja los programas con ese prefijo.
func globalBin(prefix string) string { return filepath.Join(prefix, "bin") }

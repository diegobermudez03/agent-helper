//go:build windows

package mcp

import (
	"os"
	"path/filepath"
	"testing"
)

// exeSuffix es lo que lleva al final un ejecutable en este sistema.
const exeSuffix = ".exe"

// testShell: en Windows los servidores MCP se lanzan sin shell (ADR-0052).
const testShell = ""

// baseEnv es el entorno mínimo para lanzar un servidor de prueba. Windows
// necesita SystemRoot para cargar las bibliotecas del sistema.
func baseEnv(t *testing.T) []string {
	return []string{"USERPROFILE=" + t.TempDir(), "SystemRoot=" + os.Getenv("SystemRoot")}
}

// systemPathDirs son carpetas del sistema que siempre están en el PATH.
func systemPathDirs() []string {
	root := os.Getenv("SystemRoot")
	return []string{filepath.Join(root, "System32"), root}
}

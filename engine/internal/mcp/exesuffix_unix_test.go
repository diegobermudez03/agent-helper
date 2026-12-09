//go:build !windows

package mcp

import "testing"

// exeSuffix es lo que lleva al final un ejecutable en este sistema.
const exeSuffix = ""

// testShell es la shell con la que se prueba Spec.Shell; vacía si en este
// sistema los servidores se lanzan sin shell.
const testShell = "/bin/sh"

// baseEnv es el entorno mínimo para lanzar un servidor de prueba.
func baseEnv(t *testing.T) []string { return []string{"HOME=" + t.TempDir()} }

// systemPathDirs son carpetas del sistema que siempre están en el PATH.
func systemPathDirs() []string { return []string{"/usr/bin", "/bin"} }

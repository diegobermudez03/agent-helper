//go:build !windows

package run

// testShell es una shell mínima que no depende de la configuración del
// equipo (en Windows, PowerShell; ADR-0052).
const testShell = "/bin/sh"

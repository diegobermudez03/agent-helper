package mcp

import (
	"runtime"
	"strings"
)

// envNameEqual compara nombres de variables de entorno. Windows no
// distingue mayúsculas: "Path" y "PATH" son la misma variable.
func envNameEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

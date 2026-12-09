//go:build !windows

package service

import "strings"

// pathForms son las formas en que una misma ruta puede aparecer escrita. En
// macOS, /tmp es /private/tmp: puede salir de las dos maneras.
func pathForms(p string) []string {
	if rest, ok := strings.CutPrefix(p, "/private/"); ok {
		return []string{p, "/" + rest}
	}
	return []string{p}
}

//go:build windows

package service

import (
	"golang.org/x/sys/windows"
)

// pathForms son las formas en que una misma ruta puede aparecer escrita. En
// Windows, la misma carpeta tiene un nombre largo y uno corto de 8.3
// ("C:\Users\RUNNER~1\…" y "C:\Users\runneradmin\…"): al quitar las rutas de
// un chat exportado hay que buscar las dos (TASK-043).
func pathForms(p string) []string {
	out := []string{p}
	add := func(q string, err error) {
		if err != nil || q == "" {
			return
		}
		for _, had := range out {
			if had == q {
				return
			}
		}
		out = append(out, q)
	}
	add(longPath(p))
	add(shortPath(p))
	return out
}

func longPath(p string) (string, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	return callPathFunc(windows.GetLongPathName, u)
}

func shortPath(p string) (string, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	return callPathFunc(windows.GetShortPathName, u)
}

// callPathFunc llama a una función del sistema que escribe una ruta en un
// búfer y devuelve cuánto necesita.
func callPathFunc(fn func(*uint16, *uint16, uint32) (uint32, error), in *uint16) (string, error) {
	n, err := fn(in, nil, 0)
	if err != nil || n == 0 {
		return "", err
	}
	buf := make([]uint16, n)
	n, err = fn(in, &buf[0], n)
	if err != nil || n == 0 {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}

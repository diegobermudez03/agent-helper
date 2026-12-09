//go:build windows

package tmpdir

import "golang.org/x/sys/windows"

// longForm devuelve la ruta con los nombres largos: la carpeta temporal de
// algunos equipos se escribe con nombres cortos de 8.3
// ("C:\Users\RUNNER~1\AppData\Local\Temp"), y el motor guarda las rutas ya
// resueltas, en su forma larga. Con las dos formas mezcladas, lo que compara
// rutas en las pruebas no coincide (TASK-043).
func longForm(p string) string {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	n, err := windows.GetLongPathName(u, nil, 0)
	if err != nil || n == 0 {
		return p
	}
	buf := make([]uint16, n)
	n, err = windows.GetLongPathName(u, &buf[0], n)
	if err != nil || n == 0 {
		return p
	}
	return windows.UTF16ToString(buf[:n])
}

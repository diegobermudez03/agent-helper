//go:build windows

package workspace

import (
	"path"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// reservedNames son los nombres de dispositivo de Windows: "CON" abre la
// consola, no un archivo, y vale con cualquier extensión ("con.txt").
var reservedNames = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

// checkOSPath rechaza lo que en Windows no nombra un archivo normal de la
// carpeta (ADR-0052):
//
//   - los dispositivos reservados ("CON", "nul.txt"), que escribirían en la
//     consola o en el vacío en vez de en un archivo;
//   - los flujos alternativos de datos ("notas.txt:oculto"), que esconden
//     contenido dentro de otro archivo;
//   - los nombres que terminan en espacio o punto, que Windows recorta: con
//     ellos, ".env." abriría ".env" sin que la lista de secretos lo viera.
func checkOSPath(c string) error {
	for _, part := range strings.Split(c, "/") {
		if part == "" || part == "." || part == ".." {
			continue
		}
		if strings.ContainsRune(part, ':') {
			return errf(KindInvalid, c, "alternate data streams (name:stream) are not files")
		}
		if trimmed := strings.TrimRight(part, " ."); trimmed != part {
			return errf(KindInvalid, c, "a name cannot end with a space or a dot on Windows")
		}
		base := strings.ToLower(part)
		if i := strings.IndexByte(base, '.'); i > 0 {
			base = base[:i]
		}
		if reservedNames[base] {
			return errf(KindInvalid, c, "%q is a reserved device name on Windows, not a file", part)
		}
	}
	return nil
}

// longRel devuelve rel con los nombres largos: en Windows un archivo tiene
// además un nombre corto de 8.3 ("CREDEN~1.JSO") que abriría lo mismo sin
// que la lista de secretos lo reconociera (ADR-0052).
func longRel(abs, rel string) string {
	if rel == "" || rel == "." || abs == "" {
		return rel
	}
	full := filepath.Join(abs, filepath.FromSlash(rel))
	long, err := longPathName(full)
	if err != nil {
		return rel
	}
	// La raíz también puede venir con nombres cortos (la carpeta temporal de
	// algunos equipos es `C:\Users\RUNNER~1\…`): sin pasarla a la forma
	// larga, la ruta relativa saldría con "..".
	longAbs, err := longPathName(abs)
	if err != nil {
		longAbs = abs
	}
	out, err := filepath.Rel(longAbs, long)
	if err != nil || out == ".." || strings.HasPrefix(out, ".."+string(filepath.Separator)) {
		return rel
	}
	return path.Clean(filepath.ToSlash(out))
}

func longPathName(p string) (string, error) {
	u, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return "", err
	}
	n, err := windows.GetLongPathName(u, nil, 0)
	if err != nil || n == 0 {
		return "", err
	}
	buf := make([]uint16, n)
	n, err = windows.GetLongPathName(u, &buf[0], n)
	if err != nil || n == 0 {
		return "", err
	}
	return windows.UTF16ToString(buf[:n]), nil
}

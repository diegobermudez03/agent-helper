package workspace

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Escapes propios de Windows (TASK-043, ADR-0052): nombres cortos de 8.3,
// flujos alternativos de datos, nombres de dispositivo reservados y la lista
// de secretos sin distinguir mayúsculas.
func TestWindowsPathEscapes(t *testing.T) {
	w, dir, _ := docFixture(t, map[string][]byte{
		"credentials.json": []byte(`{"token":"secreto"}`),
		"notas.txt":        []byte("hola\n"),
		".SSH/config":      []byte("Host ejemplo\n"),
	}, Options{})
	ctx := context.Background()

	// 1. La lista de secretos no distingue mayúsculas: ".SSH" es ".ssh".
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: ".SSH/config"}); !isKind(err, KindSecret) {
		t.Errorf("carpeta de secretos en mayúsculas: %v", err)
	}
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: "credentials.json"}); !isKind(err, KindSecret) {
		t.Errorf("credentials.json: %v", err)
	}

	// 2. El nombre corto de 8.3 de un secreto tampoco lo abre.
	if short := shortName(t, filepath.Join(dir, "credentials.json")); short != "" && !strings.EqualFold(short, "credentials.json") {
		if _, err := w.ReadFile(ctx, ReadFileArgs{Path: short}); err == nil {
			t.Errorf("el nombre corto %q abrió un secreto", short)
		}
	}

	// 3. Flujo alternativo de datos: ni se lee ni se escribe.
	if err := os.WriteFile(filepath.Join(dir, "notas.txt")+":oculto", []byte("datos escondidos\n"), 0o600); err != nil {
		t.Skipf("este sistema de archivos no admite flujos alternativos: %v", err)
	}
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: "notas.txt:oculto"}); err == nil {
		t.Error("se leyó un flujo alternativo")
	}
	c := "x"
	if _, err := w.ProposePatch(ctx, PatchArgs{Path: "otro.txt:flujo", BaseVersion: "new", Content: &c}); err == nil {
		t.Error("se aceptó escribir en un flujo alternativo")
	}

	// 4. Nombres de dispositivo reservados: no son archivos de la carpeta.
	for _, name := range []string{"CON", "NUL", "COM1", "con.txt"} {
		if _, err := w.ReadFile(ctx, ReadFileArgs{Path: name}); err == nil {
			t.Errorf("se leyó el dispositivo %q", name)
		}
		if _, err := w.ProposePatch(ctx, PatchArgs{Path: name, BaseVersion: "new", Content: &c}); err == nil {
			t.Errorf("se aceptó escribir en el dispositivo %q", name)
		}
	}

	// 5. Una unidad o una ruta UNC es una ruta de fuera.
	for _, p := range []string{`C:\Windows\win.ini`, `\\servidor\recurso\x.txt`, `C:notas.txt`} {
		if _, err := w.ReadFile(ctx, ReadFileArgs{Path: p}); !isKind(err, KindOutsideRoot) && err == nil {
			t.Errorf("ruta %q aceptada", p)
		}
	}
}

// Una unión (junction) que sale de la carpeta no se sigue, como un enlace
// simbólico.
func TestWindowsJunctionDoesNotEscape(t *testing.T) {
	w, dir, _ := docFixture(t, map[string][]byte{"dentro.txt": []byte("x\n")}, Options{})
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secreto.txt"), []byte("de fuera\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "atajo")
	// mklink /J no necesita permisos de administrador.
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Skipf("no se pudo crear la unión: %v (%s)", err, out)
	}
	if _, err := w.ReadFile(context.Background(), ReadFileArgs{Path: "atajo/secreto.txt"}); err == nil {
		t.Error("se leyó un archivo de fuera a través de una unión")
	}
}

func isKind(err error, k Kind) bool {
	var e *Error
	return err != nil && errors.As(err, &e) && e.Kind == k
}

// shortName devuelve el nombre corto de 8.3 del archivo, o "" si el volumen
// no los genera.
func shortName(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "for %I in ("+path+") do @echo %~sI").Output()
	if err != nil {
		return ""
	}
	return filepath.Base(strings.TrimSpace(string(out)))
}

// Carpetas de trabajo propias de Windows (ADR-0052): ni el disco entero, ni
// la carpeta que contiene a la de cada usuario, ni AppData.
func TestCheckRootWindows(t *testing.T) {
	home := `C:\Users\ana`
	for dir, ok := range map[string]bool{
		home:                             true,
		`C:\Users\ana\Documentos`:        true,
		`D:\trabajo`:                     true, // otro disco, fuera de la personal
		`C:\`:                            false,
		`C:\Users`:                       false,
		`C:\Users\ana\AppData`:           false,
		`C:\Users\ana\AppData\Roaming\x`: false,
		`C:\Users\ana\.ssh`:              false,
		`notas`:                          false, // relativa
	} {
		if err := CheckRoot(dir, home); (err == nil) != ok {
			t.Errorf("CheckRoot(%s) = %v, se esperaba ok=%v", dir, err, ok)
		}
	}
}

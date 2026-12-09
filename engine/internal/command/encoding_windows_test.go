//go:build windows

package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Un programa nativo que escribe en la página de códigos del sistema (cmd,
// muchas herramientas de Windows) no debe llegar a la IA como bytes rotos.
func TestNativeOutputEncoding(t *testing.T) {
	root := t.TempDir()
	r, err := New(Config{Workdir: root, Home: t.TempDir(), OutputDir: filepath.Join(t.TempDir(), "o"), Env: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Prepare(Args{Command: `cmd /c echo acentos: ñandú`})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Run(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("salida = %q", out.Text)
	if strings.ContainsRune(out.Text, '�') {
		t.Errorf("la salida de un programa nativo llega con bytes rotos: %q", out.Text)
	}
}

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// AGENT_HELPER_OPENER reemplaza al programa del sistema (pruebas): recibe
// --open o --reveal y la ruta.
func TestOpenerFromEnv(t *testing.T) {
	dir := t.TempDir()
	logf := filepath.Join(dir, "log")
	script := writeFakeOpener(t, dir, logf)
	t.Setenv(OpenerEnv, script)
	doc := pickedPrefix + "a b.docx"
	if err := openPath(context.Background(), doc, false); err != nil {
		t.Fatal(err)
	}
	if err := openPath(context.Background(), doc, true); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(logf)
	if f := strings.Fields(string(got)); len(f) != 6 || f[0] != "--open" || f[3] != "--reveal" ||
		f[1]+" "+f[2] != doc || f[4]+" "+f[5] != doc {
		t.Fatalf("opener log = %q", got)
	}
	// Un abridor que falla devuelve su error.
	writeFailingOpener(t, script)
	if err := openPath(context.Background(), pickedPrefix+"x", false); err == nil || !strings.Contains(err.Error(), "no puedo") {
		t.Fatalf("failing opener: %v", err)
	}
}

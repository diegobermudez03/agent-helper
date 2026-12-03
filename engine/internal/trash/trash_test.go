package trash

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

// Manda un archivo de verdad a la papelera del sistema. Solo con
// AGENTD_TEST_REAL_TRASH=1: deja el archivo en la papelera de quien la corre.
func TestRealTrash(t *testing.T) {
	if os.Getenv("AGENTD_TEST_REAL_TRASH") != "1" {
		t.Skip("set AGENTD_TEST_REAL_TRASH=1 to use the real system trash")
	}
	f := Default()
	if f == nil {
		t.Skip("no system trash here")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "agent-helper-trash-test.txt")
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := f(context.Background(), p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(p); err == nil {
		t.Fatal("still there")
	}
	if err := f(context.Background(), filepath.Join(dir, "missing")); err == nil {
		t.Fatal("trashing a missing file did not fail")
	}
}

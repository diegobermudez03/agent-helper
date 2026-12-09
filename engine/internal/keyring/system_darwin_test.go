//go:build darwin

package keyring

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
)

// TestSystem usa un llavero temporal (no entra en la lista de búsqueda ni
// toca el de inicio de sesión).
func TestSystem(t *testing.T) {
	dir, err := tmpdir.Make("ah-keyring-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	kc := filepath.Join(dir, "test.keychain-db")
	if out, err := exec.Command("security", "create-keychain", "-p", "pw", kc).CombinedOutput(); err != nil {
		t.Fatalf("create keychain: %v %s", err, out)
	}
	defer exec.Command("security", "delete-keychain", kc).Run()
	if out, err := exec.Command("security", "unlock-keychain", "-p", "pw", kc).CombinedOutput(); err != nil {
		t.Fatalf("unlock: %v %s", err, out)
	}
	k := System{Keychain: kc}
	check(t, k)
	// Un valor largo reemplazado por uno corto no deja partes sueltas.
	if err := k.Set("mcp/y", strings.Repeat("z", 9000)); err != nil {
		t.Fatal(err)
	}
	if n := k.parts("mcp/y"); n < 4 {
		t.Fatalf("parts = %d", n)
	}
	if err := k.Set("mcp/y", "corto"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.getRaw(chunkKey("mcp/y", 1)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("stale part: %v", err)
	}
	if err := k.Set("mcp/y", strings.Repeat("z", 9000)); err != nil {
		t.Fatal(err)
	}
	if err := k.Delete("mcp/y"); err != nil {
		t.Fatal(err)
	}
	if _, err := k.getRaw(chunkKey("mcp/y", 2)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("part after delete: %v", err)
	}
}

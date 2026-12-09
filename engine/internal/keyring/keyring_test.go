package keyring

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
)

func check(t *testing.T, k Keyring) {
	t.Helper()
	if _, err := k.Get("mcp/x/TOKEN"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get missing: %v", err)
	}
	// Uno largo (un token de OAuth, TASK-035) va en partes; luego uno corto
	// reemplaza al largo y borra sus partes.
	long := strings.Repeat("eyJhbGciOiJSUzI1NiJ9.ñ", 600)
	for _, v := range []string{`va lue"q`, `a\b$x\tz`, "ñandú 🔑", "", long, long + "x", "short"} {
		if err := k.Set("mcp/x/TOKEN", v); err != nil {
			t.Fatalf("set %q: %v", v, err)
		}
		if got, err := k.Get("mcp/x/TOKEN"); err != nil || got != v {
			t.Fatalf("get = %q, %v; want %q", got, err, v)
		}
	}
	if err := k.Set("mcp/x/TOKEN", "two\nlines"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("multiline: %v", err)
	}
	if err := k.Delete("mcp/x/TOKEN"); err != nil {
		t.Fatal(err)
	}
	if err := k.Delete("mcp/x/TOKEN"); err != nil {
		t.Fatalf("delete twice: %v", err)
	}
	if _, err := k.Get("mcp/x/TOKEN"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get deleted: %v", err)
	}
}

func TestMemory(t *testing.T) { check(t, NewMemory()) }

// TestSystem usa un llavero temporal (no entra en la lista de búsqueda ni
// toca el de inicio de sesión).
func TestSystem(t *testing.T) {
	if runtime.GOOS != "darwin" {
		if err := (System{}).Set("a", "b"); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("set on %s: %v", runtime.GOOS, err)
		}
		t.Skip("no keychain on this system")
	}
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

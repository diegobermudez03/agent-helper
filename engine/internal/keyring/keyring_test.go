package keyring

import (
	"errors"
	"strings"
	"testing"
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

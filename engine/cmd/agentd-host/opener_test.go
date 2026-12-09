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
	script := filepath.Join(dir, "opener.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"$1 $2\" >> "+logf+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(OpenerEnv, script)
	if err := openPath(context.Background(), "/tmp/a b.docx", false); err != nil {
		t.Fatal(err)
	}
	if err := openPath(context.Background(), "/tmp/a b.docx", true); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(logf)
	if string(got) != "--open /tmp/a b.docx\n--reveal /tmp/a b.docx\n" {
		t.Fatalf("opener log = %q", got)
	}
	// Un abridor que falla devuelve su error.
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho no puedo >&2\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := openPath(context.Background(), "/tmp/x", false); err == nil || !strings.Contains(err.Error(), "no puedo") {
		t.Fatalf("failing opener: %v", err)
	}
}

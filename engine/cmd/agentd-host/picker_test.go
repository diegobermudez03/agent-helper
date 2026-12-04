package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
)

func TestRunPicker(t *testing.T) {
	for _, tc := range []struct {
		script string
		path   string
		err    error
		msg    string
	}{
		{script: "echo /Users/x/My Folder/; echo extra", path: "/Users/x/My Folder/"},
		{script: "exit 1", err: nmhost.ErrPickCancelled},
		{script: "true", err: nmhost.ErrPickCancelled},
		{script: "echo boom >&2; exit 2", msg: "boom"},
	} {
		path, err := runPicker(exec.Command("/bin/sh", "-c", tc.script))
		switch {
		case tc.err != nil && !errors.Is(err, tc.err),
			tc.msg != "" && (err == nil || !strings.Contains(err.Error(), tc.msg)),
			tc.err == nil && tc.msg == "" && (err != nil || path != tc.path):
			t.Errorf("%q: %q, %v", tc.script, path, err)
		}
	}
}

// AGENT_HELPER_PICKER reemplaza el diálogo y recibe su texto.
func TestPickerFromEnv(t *testing.T) {
	script := filepath.Join(t.TempDir(), "picker.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"/tmp/$1\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(PickerEnv, script)
	if got, err := pickFolder(context.Background(), "elegida"); err != nil || got != "/tmp/elegida" {
		t.Fatalf("pickFolder = %q, %v", got, err)
	}
}

// El diálogo de archivos devuelve una ruta por línea; el comando de pruebas
// recibe --files y el texto.
func TestPickFilesFromEnv(t *testing.T) {
	script := filepath.Join(t.TempDir(), "picker.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\n[ \"$1\" = --files ] || exit 2\necho \"/tmp/$2 uno.pdf\"\necho\necho /tmp/dos.txt\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv(PickerEnv, script)
	got, err := pickFiles(context.Background(), "adjunto")
	if err != nil || len(got) != 2 || got[0] != "/tmp/adjunto uno.pdf" || got[1] != "/tmp/dos.txt" {
		t.Fatalf("pickFiles = %q, %v", got, err)
	}
	if _, err := runPickerLines(exec.Command("/bin/sh", "-c", "exit 1")); !errors.Is(err, nmhost.ErrPickCancelled) {
		t.Fatalf("cancel: %v", err)
	}
}

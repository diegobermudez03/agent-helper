package main

import (
	"context"
	"errors"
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
		{script: scriptEchoPath, path: echoedPath},
		{script: scriptExit1, err: nmhost.ErrPickCancelled},
		{script: scriptNoOutput, err: nmhost.ErrPickCancelled},
		{script: scriptError, msg: "boom"},
	} {
		path, err := runPicker(shCmd(context.Background(), tc.script))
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
	script := writeFakePicker(t, t.TempDir())
	t.Setenv(PickerEnv, script)
	if got, err := pickFolder(context.Background(), "elegida"); err != nil || got != pickedPrefix+"elegida" {
		t.Fatalf("pickFolder = %q, %v", got, err)
	}
}

// El diálogo de archivos devuelve una ruta por línea; el comando de pruebas
// recibe --files y el texto.
func TestPickFilesFromEnv(t *testing.T) {
	script := writeFakeFilesPicker(t, t.TempDir())
	t.Setenv(PickerEnv, script)
	got, err := pickFiles(context.Background(), "adjunto")
	if err != nil || len(got) != 2 || got[0] != pickedPrefix+"adjunto uno.pdf" || got[1] != pickedPrefix+"dos.txt" {
		t.Fatalf("pickFiles = %q, %v", got, err)
	}
	if _, err := runPickerLines(shCmd(context.Background(), scriptExit1)); !errors.Is(err, nmhost.ErrPickCancelled) {
		t.Fatalf("cancel: %v", err)
	}
}

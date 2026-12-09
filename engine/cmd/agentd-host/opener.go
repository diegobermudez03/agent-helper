package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
)

// OpenerEnv nombra un comando que reemplaza al programa del sistema que abre
// archivos (pruebas): recibe "--open" o "--reveal" y la ruta.
const OpenerEnv = "AGENT_HELPER_OPENER"

// openPath abre un archivo de una tarea con su programa, o lo muestra en su
// carpeta (host.open_path, TASK-064). La ruta ya pasó nmhost.CheckOpenPath.
func openPath(ctx context.Context, path string, reveal bool) error {
	mode := "--open"
	if reveal {
		mode = "--reveal"
	}
	if cmd := os.Getenv(OpenerEnv); cmd != "" {
		return runOpener(exec.CommandContext(ctx, cmd, mode, path), false)
	}
	switch runtime.GOOS {
	case "darwin":
		args := []string{"--", path}
		if reveal {
			args = []string{"-R", "--", path}
		}
		return runOpener(exec.CommandContext(ctx, "/usr/bin/open", args...), false)
	case "windows":
		// explorer.exe sale con 1 aunque abra bien: no se mira su estado.
		explorer := filepath.Join(os.Getenv("SystemRoot"), "explorer.exe")
		if reveal {
			return runOpener(exec.CommandContext(ctx, explorer, "/select,"+path), true)
		}
		return runOpener(exec.CommandContext(ctx, explorer, path), true)
	case "linux":
		p, err := exec.LookPath("xdg-open")
		if err != nil {
			return nmhost.ErrPickUnsupported
		}
		if reveal {
			path = filepath.Dir(path)
		}
		return runOpener(exec.CommandContext(ctx, p, path), false)
	}
	return nmhost.ErrPickUnsupported
}

func runOpener(cmd *exec.Cmd, ignoreExit bool) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err := cmd.Run()
	if _, exit := err.(*exec.ExitError); exit && ignoreExit {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%s: %v: %s", filepath.Base(cmd.Path), err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

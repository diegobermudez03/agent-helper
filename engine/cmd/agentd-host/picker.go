package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
)

// PickerEnv nombra un comando que reemplaza al diálogo del sistema (pruebas):
// recibe el texto del diálogo como argumento, escribe la ruta en stdout y
// sale con 1 (sin salida) si el usuario cancela.
const PickerEnv = "AGENT_HELPER_PICKER"

// pickFiles abre el diálogo de archivos del sistema (host.pick_files). El
// comando de PickerEnv recibe "--files" y el texto, y escribe una ruta por
// línea.
func pickFiles(ctx context.Context, prompt string) ([]string, error) {
	if prompt == "" {
		prompt = "Choose files for Agent Helper"
	}
	if cmd := os.Getenv(PickerEnv); cmd != "" {
		return runPickerLines(exec.CommandContext(ctx, cmd, "--files", prompt))
	}
	return systemFilesPicker(ctx, prompt)
}

// runPickerLines corre un diálogo de varios archivos: una ruta por línea
// (las vacías se ignoran). Sin rutas (estado 0 o 1) es una cancelación.
func runPickerLines(cmd *exec.Cmd) ([]string, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	var paths []string
	for _, l := range strings.Split(string(out), "\n") {
		if l = strings.TrimRight(l, "\r"); strings.TrimSpace(l) != "" {
			paths = append(paths, l)
		}
	}
	var exit *exec.ExitError
	switch {
	case len(paths) == 0 && (err == nil || errors.As(err, &exit) && exit.ExitCode() == 1):
		return nil, nmhost.ErrPickCancelled
	case err != nil:
		return nil, fmt.Errorf("%s: %v: %s", cmd.Path, err, strings.TrimSpace(stderr.String()))
	}
	return paths, nil
}

// pickFolder abre el diálogo de carpetas del sistema (host.pick_folder).
func pickFolder(ctx context.Context, prompt string) (string, error) {
	if prompt == "" {
		prompt = "Choose a folder for Agent Helper"
	}
	if cmd := os.Getenv(PickerEnv); cmd != "" {
		return runPicker(exec.CommandContext(ctx, cmd, prompt))
	}
	return systemFolderPicker(ctx, prompt)
}

// runPicker corre el diálogo: la primera línea de stdout es la ruta. Una
// salida vacía (con estado 0 o 1) es una cancelación.
func runPicker(cmd *exec.Cmd) (string, error) {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	path, _, _ := strings.Cut(string(out), "\n")
	path = strings.TrimSpace(path)
	var exit *exec.ExitError
	switch {
	case path == "" && (err == nil || errors.As(err, &exit) && exit.ExitCode() == 1):
		return "", nmhost.ErrPickCancelled
	case err != nil:
		return "", fmt.Errorf("%s: %v: %s", cmd.Path, err, strings.TrimSpace(stderr.String()))
	}
	return path, nil
}

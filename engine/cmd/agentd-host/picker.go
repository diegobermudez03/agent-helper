package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
)

// PickerEnv nombra un comando que reemplaza al diálogo del sistema (pruebas):
// recibe el texto del diálogo como argumento, escribe la ruta en stdout y
// sale con 1 (sin salida) si el usuario cancela.
const PickerEnv = "AGENT_HELPER_PICKER"

// chooseFolder es el AppleScript del diálogo de macOS. "activate" lo trae al
// frente (lo abre osascript, que no tiene ventana propia); cancelar devuelve
// una cadena vacía en vez del error -128.
var chooseFolder = []string{
	"on run argv",
	"activate",
	"try",
	"return POSIX path of (choose folder with prompt (item 1 of argv))",
	"on error number -128",
	`return ""`,
	"end try",
	"end run",
}

// pickFolder abre el diálogo de carpetas del sistema (host.pick_folder).
func pickFolder(ctx context.Context, prompt string) (string, error) {
	if prompt == "" {
		prompt = "Choose a folder for Agent Helper"
	}
	if cmd := os.Getenv(PickerEnv); cmd != "" {
		return runPicker(exec.CommandContext(ctx, cmd, prompt))
	}
	switch runtime.GOOS {
	case "darwin":
		args := []string{}
		for _, l := range chooseFolder {
			args = append(args, "-e", l)
		}
		return runPicker(exec.CommandContext(ctx, "/usr/bin/osascript", append(args, prompt)...))
	case "linux":
		if p, err := exec.LookPath("zenity"); err == nil {
			return runPicker(exec.CommandContext(ctx, p, "--file-selection", "--directory", "--title", prompt))
		}
		if p, err := exec.LookPath("kdialog"); err == nil {
			return runPicker(exec.CommandContext(ctx, p, "--getexistingdirectory", ".", "--title", prompt))
		}
	}
	return "", nmhost.ErrPickUnsupported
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

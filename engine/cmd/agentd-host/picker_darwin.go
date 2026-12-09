//go:build darwin

package main

import (
	"context"
	"os/exec"
)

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

// chooseFiles es el AppleScript del diálogo de archivos, con selección
// múltiple: una ruta por línea.
var chooseFiles = []string{
	"on run argv",
	"activate",
	"try",
	"set picked to choose file with prompt (item 1 of argv) with multiple selections allowed",
	"on error number -128",
	`return ""`,
	"end try",
	`set out to ""`,
	"repeat with f in picked",
	"set out to out & POSIX path of f & linefeed",
	"end repeat",
	"return out",
	"end run",
}

func osascript(ctx context.Context, script []string, prompt string) *exec.Cmd {
	args := []string{}
	for _, l := range script {
		args = append(args, "-e", l)
	}
	return exec.CommandContext(ctx, "/usr/bin/osascript", append(args, prompt)...)
}

func systemFilesPicker(ctx context.Context, prompt string) ([]string, error) {
	return runPickerLines(osascript(ctx, chooseFiles, prompt))
}

func systemFolderPicker(ctx context.Context, prompt string) (string, error) {
	return runPicker(osascript(ctx, chooseFolder, prompt))
}

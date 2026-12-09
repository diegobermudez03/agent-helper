//go:build linux

package main

import (
	"context"
	"os/exec"

	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
)

func systemFilesPicker(ctx context.Context, prompt string) ([]string, error) {
	if p, err := exec.LookPath("zenity"); err == nil {
		return runPickerLines(exec.CommandContext(ctx, p, "--file-selection", "--multiple", "--separator=\n", "--title", prompt))
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return runPickerLines(exec.CommandContext(ctx, p, "--getopenfilename", ".", "--multiple", "--separate-output", "--title", prompt))
	}
	return nil, nmhost.ErrPickUnsupported
}

func systemFolderPicker(ctx context.Context, prompt string) (string, error) {
	if p, err := exec.LookPath("zenity"); err == nil {
		return runPicker(exec.CommandContext(ctx, p, "--file-selection", "--directory", "--title", prompt))
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return runPicker(exec.CommandContext(ctx, p, "--getexistingdirectory", ".", "--title", prompt))
	}
	return "", nmhost.ErrPickUnsupported
}

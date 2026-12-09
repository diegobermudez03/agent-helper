//go:build !windows

package ipc

import (
	"os"
	"path/filepath"
)

// defaultDir: <config del usuario>/agent-helper (en macOS,
// ~/Library/Application Support/agent-helper).
func defaultDir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "agent-helper"), nil
}

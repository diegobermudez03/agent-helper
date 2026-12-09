//go:build !unix && !windows

package ipc

import (
	"errors"
	"io/fs"
	"os"
)

// Fuera de Unix y Windows el servidor no arranca.

func ownerUID(fs.FileInfo) (int, bool) { return 0, false }

func lockFile(string) (*os.File, error) {
	return nil, errors.New("the engine only runs on macOS and Windows")
}

func secureDir(string, fs.FileInfo) error { return nil }

//go:build !unix

package ipc

import (
	"errors"
	"io/fs"
	"os"
)

// En Windows el canal será un named pipe con ACL (F4); hasta entonces el
// servidor no arranca fuera de Unix.

func ownerUID(fs.FileInfo) (int, bool) { return 0, false }

func lockFile(string) (*os.File, error) {
	return nil, errors.New("ipc server is only supported on Unix for now")
}

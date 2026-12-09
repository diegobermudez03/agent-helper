//go:build !windows

package workspace

import (
	"errors"
	"syscall"
)

// crossDevice dice si un rename falló por cruzar de disco.
func crossDevice(err error) bool { return errors.Is(err, syscall.EXDEV) }

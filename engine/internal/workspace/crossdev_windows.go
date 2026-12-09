//go:build windows

package workspace

import (
	"errors"
	"syscall"
)

// errorNotSameDevice es ERROR_NOT_SAME_DEVICE: lo que devuelve Windows al
// renombrar entre volúmenes (en Unix, EXDEV).
const errorNotSameDevice = syscall.Errno(0x11)

// crossDevice dice si un rename falló por cruzar de disco.
func crossDevice(err error) bool {
	return errors.Is(err, errorNotSameDevice) || errors.Is(err, syscall.EXDEV)
}

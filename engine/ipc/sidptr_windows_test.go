//go:build windows

package ipc

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// unsafePointerToSID devuelve el SID que lleva dentro un permiso de la
// lista: va justo después de la cabecera, en SidStart.
func unsafePointerToSID(ace *windows.ACCESS_ALLOWED_ACE) unsafe.Pointer {
	return unsafe.Pointer(uintptr(unsafe.Pointer(ace)) + unsafe.Offsetof(ace.SidStart))
}

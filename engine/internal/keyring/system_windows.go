//go:build windows

// El llavero de Windows: el Administrador de credenciales (ADR-0052). Cada
// secreto es una credencial genérica llamada "<servicio>:<clave>", que la
// persona puede ver y borrar en el panel de Credenciales de Windows y que el
// desinstalador quita. El valor va en el blob de la credencial, cuyo límite
// es de 2560 bytes: los largos se guardan en partes, como en macOS.
package keyring

import (
	"errors"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	advapi32        = windows.NewLazySystemDLL("advapi32.dll")
	procCredReadW   = advapi32.NewProc("CredReadW")
	procCredWriteW  = advapi32.NewProc("CredWriteW")
	procCredDeleteW = advapi32.NewProc("CredDeleteW")
	procCredFree    = advapi32.NewProc("CredFree")
)

const (
	credTypeGeneric         = 1
	credPersistLocalMachine = 2
	// ERROR_NOT_FOUND: no hay credencial con ese nombre.
	errorNotFound = syscall.Errno(1168)
)

// credentialW es CREDENTIALW de wincred.h.
type credentialW struct {
	Flags              uint32
	Type               uint32
	TargetName         *uint16
	Comment            *uint16
	LastWritten        windows.Filetime
	CredentialBlobSize uint32
	CredentialBlob     *byte
	Persist            uint32
	AttributeCount     uint32
	Attributes         uintptr
	TargetAlias        *uint16
	UserName           *uint16
}

// available dice si este sistema tiene llavero.
func (k System) available() error { return nil }

// target es el nombre de la credencial de una clave.
func (k System) target(key string) string { return k.service() + ":" + key }

// getRaw lee una credencial tal cual está guardada.
func (k System) getRaw(key string) (string, error) {
	name, err := windows.UTF16PtrFromString(k.target(key))
	if err != nil {
		return "", err
	}
	var cred *credentialW
	r, _, e := procCredReadW.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0, uintptr(unsafe.Pointer(&cred)))
	if r == 0 {
		if errors.Is(e, errorNotFound) {
			return "", ErrNotFound
		}
		return "", e
	}
	defer procCredFree.Call(uintptr(unsafe.Pointer(cred)))
	if cred.CredentialBlobSize == 0 || cred.CredentialBlob == nil {
		return "", nil
	}
	return string(unsafe.Slice(cred.CredentialBlob, cred.CredentialBlobSize)), nil
}

// setRaw guarda o reemplaza una credencial.
func (k System) setRaw(key, stored string) error {
	name, err := windows.UTF16PtrFromString(k.target(key))
	if err != nil {
		return err
	}
	user, err := windows.UTF16PtrFromString(key)
	if err != nil {
		return err
	}
	blob := []byte(stored)
	cred := credentialW{
		Type:               credTypeGeneric,
		TargetName:         name,
		Persist:            credPersistLocalMachine,
		CredentialBlobSize: uint32(len(blob)),
		UserName:           user,
	}
	if len(blob) > 0 {
		cred.CredentialBlob = &blob[0]
	}
	r, _, e := procCredWriteW.Call(uintptr(unsafe.Pointer(&cred)), 0)
	// El blob y los punteros tienen que seguir vivos hasta aquí.
	runtime.KeepAlive(blob)
	runtime.KeepAlive(name)
	runtime.KeepAlive(user)
	if r == 0 {
		return fmt.Errorf("CredWrite: %w", e)
	}
	return nil
}

// deleteRaw borra una credencial; si no existe, no hace nada.
func (k System) deleteRaw(key string) error {
	name, err := windows.UTF16PtrFromString(k.target(key))
	if err != nil {
		return err
	}
	r, _, e := procCredDeleteW.Call(uintptr(unsafe.Pointer(name)), credTypeGeneric, 0)
	if r == 0 && !errors.Is(e, errorNotFound) {
		return fmt.Errorf("CredDelete: %w", e)
	}
	return nil
}

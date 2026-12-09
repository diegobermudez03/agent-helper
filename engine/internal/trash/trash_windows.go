package trash

import (
	"context"
	"fmt"
	"syscall"
	"unsafe"
)

// Windows: SHFileOperationW con FOF_ALLOWUNDO manda a la Papelera de
// reciclaje sin diálogos. Comprobado en Windows 11 con
// AGENTD_TEST_REAL_TRASH=1 (TASK-046).

var (
	shell32         = syscall.NewLazyDLL("shell32.dll")
	shFileOperation = shell32.NewProc("SHFileOperationW")
)

const (
	foDelete           = 0x0003
	fofSilent          = 0x0004
	fofNoConfirmation  = 0x0010
	fofAllowUndo       = 0x0040
	fofNoErrorUI       = 0x0400
	fofNoConfirmMkdir  = 0x0200
	fofWantNukeWarning = 0x4000 // sin papelera para esa ruta: falla en vez de borrar
)

// shFileOpStruct es SHFILEOPSTRUCTW con el alineamiento de 64 bits.
type shFileOpStruct struct {
	hwnd                  uintptr
	wFunc                 uint32
	pFrom                 *uint16
	pTo                   *uint16
	fFlags                uint16
	fAnyOperationsAborted int32
	hNameMappings         uintptr
	lpszProgressTitle     *uint16
}

func systemTrash() Func {
	if shell32.Load() != nil || shFileOperation.Find() != nil {
		return nil
	}
	return func(ctx context.Context, abs string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		u, err := syscall.UTF16FromString(abs)
		if err != nil {
			return fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		from := append(u, 0) // lista terminada en doble NUL
		op := shFileOpStruct{
			wFunc:  foDelete,
			pFrom:  &from[0],
			fFlags: fofAllowUndo | fofNoConfirmation | fofSilent | fofNoErrorUI | fofNoConfirmMkdir | fofWantNukeWarning,
		}
		r, _, _ := shFileOperation.Call(uintptr(unsafe.Pointer(&op)))
		if r != 0 || op.fAnyOperationsAborted != 0 {
			return fmt.Errorf("%w: SHFileOperation code %#x", ErrUnavailable, r)
		}
		return nil
	}
}

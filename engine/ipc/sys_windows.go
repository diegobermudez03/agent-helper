//go:build windows

package ipc

import (
	"errors"
	"io/fs"
	"os"

	"golang.org/x/sys/windows"
)

// En Windows el canal es el mismo socket de dominio Unix que en macOS: lo
// admite el sistema desde Windows 10 1803 y Go lo habla igual. Lo que cambia
// es la protección (ADR-0052): no hay bits de permiso ni credenciales del
// otro extremo, así que quien puede abrir el socket lo decide la lista de
// control de acceso de la carpeta del motor, que secureDir deja solo para el
// usuario actual.

func ownerUID(fs.FileInfo) (int, bool) { return 0, false }

// lockFile toma un candado exclusivo sin espera sobre path. Windows lo
// suelta al cerrar el archivo o al morir el proceso, así que un motor caído
// nunca deja el candado tomado.
func lockFile(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	var ov windows.Overlapped
	err = windows.LockFileEx(windows.Handle(f.Fd()),
		windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ov)
	if err != nil {
		f.Close()
		if errors.Is(err, windows.ERROR_LOCK_VIOLATION) || errors.Is(err, windows.ERROR_IO_PENDING) {
			return nil, ErrAlreadyRunning
		}
		return nil, err
	}
	return f, nil
}

// secureDir deja la carpeta del motor accesible solo para el usuario actual:
// una lista de control de acceso propia (sin heredar la del padre) con un
// único permiso total para su cuenta. Es el equivalente de chmod 0700.
func secureDir(dir string, _ fs.FileInfo) error {
	sid, err := currentUserSID()
	if err != nil {
		return err
	}
	access := []windows.EXPLICIT_ACCESS{{
		AccessPermissions: windows.GENERIC_ALL,
		AccessMode:        windows.GRANT_ACCESS,
		Inheritance:       windows.SUB_CONTAINERS_AND_OBJECTS_INHERIT,
		Trustee: windows.TRUSTEE{
			TrusteeForm:  windows.TRUSTEE_IS_SID,
			TrusteeType:  windows.TRUSTEE_IS_USER,
			TrusteeValue: windows.TrusteeValueFromSID(sid),
		},
	}}
	acl, err := windows.ACLFromEntries(access, nil)
	if err != nil {
		return err
	}
	// PROTECTED_DACL: deja de heredar los permisos de la carpeta de arriba.
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil, nil, acl, nil)
}

func currentUserSID() (*windows.SID, error) {
	token := windows.GetCurrentProcessToken()
	u, err := token.GetTokenUser()
	if err != nil {
		return nil, err
	}
	return u.User.Sid, nil
}

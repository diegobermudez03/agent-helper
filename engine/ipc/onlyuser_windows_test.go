//go:build windows

package ipc

import (
	"testing"

	"golang.org/x/sys/windows"
)

// checkOnlyForUser comprueba la lista de control de acceso de la carpeta:
// sin heredar la de arriba y con un único permiso, el del usuario actual
// (ADR-0052). Es el equivalente de los permisos 0700 de Unix.
func checkOnlyForUser(t *testing.T, dir string) {
	t.Helper()
	sd, err := windows.GetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	if ctrl, _, err := sd.Control(); err != nil {
		t.Fatal(err)
	} else if ctrl&windows.SE_DACL_PROTECTED == 0 {
		t.Errorf("la carpeta sigue heredando permisos de la de arriba")
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if dacl == nil {
		t.Fatal("sin lista de control de acceso")
	}
	me, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	// Una carpeta con herencia da dos permisos por entrada (el que vale
	// para ella y el que heredan los hijos): lo que importa es que todos
	// sean del usuario actual.
	if dacl.AceCount == 0 {
		t.Fatal("lista de control de acceso vacía")
	}
	for i := uint16(0); i < dacl.AceCount; i++ {
		var ace *windows.ACCESS_ALLOWED_ACE
		if err := windows.GetAce(dacl, uint32(i), &ace); err != nil {
			t.Fatal(err)
		}
		sid := (*windows.SID)(unsafePointerToSID(ace))
		if !sid.Equals(me) {
			t.Errorf("permiso %d es de %s, no del usuario actual %s", i, sid, me)
		}
	}
}

// checkSocketOnlyForUser: el socket hereda la lista de la carpeta, que ya se
// comprueba; Windows no tiene bits de permiso.
func checkSocketOnlyForUser(*testing.T, string) {}

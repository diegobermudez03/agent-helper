//go:build !windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// pickedPrefix es la carpeta que devuelven los diálogos de mentira.
const pickedPrefix = "/tmp/"

// shCmd corre un guion corto con la shell del sistema.
func shCmd(ctx context.Context, script string) *exec.Cmd {
	return exec.CommandContext(ctx, "/bin/sh", "-c", script)
}

// Guiones cortos para probar runPicker: salida con ruta, cancelación con
// estado 1, cancelación sin salida, y error con mensaje.
var (
	scriptEchoPath = "echo " + pickedPrefix + "My Folder/; echo extra"
	scriptExit1    = "exit 1"
	scriptNoOutput = "true"
	scriptError    = "echo boom >&2; exit 2"
	echoedPath     = pickedPrefix + "My Folder/"
)

// writeFakePicker escribe un diálogo de carpetas de mentira: imprime
// pickedPrefix y el texto que recibe.
func writeFakePicker(t *testing.T, dir string) string {
	t.Helper()
	return writeExec(t, filepath.Join(dir, "picker.sh"), "#!/bin/sh\necho \""+pickedPrefix+"$1\"\n")
}

// writeFakeFilesPicker escribe un diálogo de archivos de mentira.
func writeFakeFilesPicker(t *testing.T, dir string) string {
	t.Helper()
	return writeExec(t, filepath.Join(dir, "picker.sh"),
		"#!/bin/sh\n[ \"$1\" = --files ] || exit 2\necho \""+pickedPrefix+"$2 uno.pdf\"\necho\necho "+pickedPrefix+"dos.txt\n")
}

// writeFakeOpener escribe un abridor de mentira que anota lo que recibe.
func writeFakeOpener(t *testing.T, dir, logf string) string {
	t.Helper()
	return writeExec(t, filepath.Join(dir, "opener.sh"), "#!/bin/sh\necho \"$1 $2\" >> "+logf+"\n")
}

// writeFailingOpener escribe un abridor que falla con un mensaje.
func writeFailingOpener(t *testing.T, path string) string {
	t.Helper()
	return writeExec(t, path, "#!/bin/sh\necho no puedo >&2\nexit 3\n")
}

func writeExec(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// openerScriptName es el nombre del guion del abridor de mentira.
func openerScriptName(dir string) string { return filepath.Join(dir, "opener.sh") }

// writeFixedPicker escribe un diálogo que siempre devuelve la carpeta dir.
func writeFixedPicker(t *testing.T, dir string) string {
	t.Helper()
	return writeExec(t, filepath.Join(dir, "picker.sh"), "#!/bin/sh\necho "+dir+"/\n")
}

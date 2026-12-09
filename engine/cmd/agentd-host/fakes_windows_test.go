//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// pickedPrefix es la carpeta que devuelven los diálogos de mentira.
const pickedPrefix = `C:\tmp\`

// shCmd corre un guion corto con la shell del sistema (PowerShell).
func shCmd(ctx context.Context, script string) *exec.Cmd {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	ps := filepath.Join(root, `System32\WindowsPowerShell\v1.0\powershell.exe`)
	return exec.CommandContext(ctx, ps, "-NoLogo", "-NonInteractive", "-NoProfile", "-Command", script)
}

// Guiones cortos para probar runPicker.
var (
	scriptEchoPath = `Write-Output '` + pickedPrefix + `My Folder\'; Write-Output 'extra'`
	scriptExit1    = "exit 1"
	scriptNoOutput = "exit 0"
	scriptError    = `[Console]::Error.WriteLine('boom'); exit 2`
	echoedPath     = pickedPrefix + `My Folder\`
)

// writeFakePicker escribe un diálogo de carpetas de mentira.
func writeFakePicker(t *testing.T, dir string) string {
	t.Helper()
	return writeExec(t, filepath.Join(dir, "picker.cmd"), "@echo off\r\necho "+pickedPrefix+"%~1\r\n")
}

// writeFakeFilesPicker escribe un diálogo de archivos de mentira.
func writeFakeFilesPicker(t *testing.T, dir string) string {
	t.Helper()
	body := "@echo off\r\n" +
		"if not \"%~1\"==\"--files\" exit /b 2\r\n" +
		"echo " + pickedPrefix + "%~2 uno.pdf\r\n" +
		"echo.\r\n" +
		"echo " + pickedPrefix + "dos.txt\r\n"
	return writeExec(t, filepath.Join(dir, "picker.cmd"), body)
}

// writeFakeOpener escribe un abridor de mentira que anota lo que recibe.
func writeFakeOpener(t *testing.T, dir, logf string) string {
	t.Helper()
	return writeExec(t, filepath.Join(dir, "opener.cmd"), "@echo off\r\necho %~1 %~2>> \""+logf+"\"\r\n")
}

// writeFailingOpener escribe un abridor que falla con un mensaje.
func writeFailingOpener(t *testing.T, path string) string {
	t.Helper()
	return writeExec(t, path, "@echo off\r\necho no puedo 1>&2\r\nexit /b 3\r\n")
}

func writeExec(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// openerScriptName es el nombre del guion del abridor de mentira.
func openerScriptName(dir string) string { return filepath.Join(dir, "opener.cmd") }

// writeFixedPicker escribe un diálogo que siempre devuelve la carpeta dir.
func writeFixedPicker(t *testing.T, dir string) string {
	t.Helper()
	// Con la barra final, para comprobar que runPicker la quita.
	return writeExec(t, filepath.Join(dir, "picker.cmd"), "@echo off\r\necho "+dir+string(filepath.Separator)+"\r\n")
}

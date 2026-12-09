//go:build windows

package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

// Los diálogos de Windows se abren con PowerShell y los cuadros de Windows
// Forms (ADR-0052): el motor no usa cgo y el sistema trae .NET Framework.
// Siempre con powershell.exe, no con pwsh: PowerShell 7 necesita el tiempo
// de ejecución de escritorio, que puede no estar.
//
// -STA es obligatorio para los cuadros de diálogo; la ventana invisible con
// TopMost los trae al frente, porque el host no tiene ventana propia.
const psDialogHeader = `
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false
Add-Type -AssemblyName System.Windows.Forms
$owner = New-Object System.Windows.Forms.Form
$owner.TopMost = $true
`

func psDialog(ctx context.Context, script string) *exec.Cmd {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	ps := filepath.Join(root, `System32\WindowsPowerShell\v1.0\powershell.exe`)
	cmd := exec.CommandContext(ctx, ps, "-NoLogo", "-NonInteractive", "-NoProfile", "-STA", "-Command", psDialogHeader+script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd
}

// psQuote cita para PowerShell entre comillas simples.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func systemFilesPicker(ctx context.Context, prompt string) ([]string, error) {
	script := `
$d = New-Object System.Windows.Forms.OpenFileDialog
$d.Title = ` + psQuote(prompt) + `
$d.Multiselect = $true
$d.CheckFileExists = $true
if ($d.ShowDialog($owner) -ne [System.Windows.Forms.DialogResult]::OK) { exit 1 }
$d.FileNames | ForEach-Object { [Console]::Out.WriteLine($_) }
`
	return runPickerLines(psDialog(ctx, script))
}

func systemFolderPicker(ctx context.Context, prompt string) (string, error) {
	script := `
$d = New-Object System.Windows.Forms.FolderBrowserDialog
$d.Description = ` + psQuote(prompt) + `
$d.ShowNewFolderButton = $true
if ($d.ShowDialog($owner) -ne [System.Windows.Forms.DialogResult]::OK) { exit 1 }
[Console]::Out.WriteLine($d.SelectedPath)
`
	return runPicker(psDialog(ctx, script))
}

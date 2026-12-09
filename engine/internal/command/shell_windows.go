//go:build windows

package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// En Windows la shell de run_command es PowerShell (ADR-0052): pwsh.exe si
// está instalado, si no el powershell.exe que trae el sistema.
//
// El comando no viaja en la línea de órdenes (hay un límite de 32 KB y
// problemas de comillas) ni por la entrada estándar (PowerShell 5.1 la
// decodifica con la página de códigos del sistema y rompe los acentos): se
// escribe en un guion .ps1 en UTF-8 con marca de orden de bytes, junto a la
// salida del comando, y se borra al terminar.
const (
	powerShellFallback = `System32\WindowsPowerShell\v1.0\powershell.exe`
	scriptExt          = ".ps1"
)

// pickShell elige PowerShell. No mira $SHELL: en Windows suele apuntar a la
// shell de Git Bash, que no es la del usuario.
func pickShell([]string) string {
	for _, n := range []string{"pwsh.exe", "powershell.exe"} {
		if p, err := exec.LookPath(n); err == nil {
			if abs, err := filepath.Abs(p); err == nil {
				return abs
			}
		}
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, powerShellFallback)
}

// serverShell: en Windows los servidores MCP se lanzan directamente, sin
// shell. No hay perfil que leer para el PATH (el proceso ya hereda el del
// usuario) y las carpetas del Python y el Node incluidos van por el entorno.
func serverShell([]string) string { return "" }

func isExec(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// script envuelve el comando: fija la codificación de salida en UTF-8,
// antepone pathFirst al PATH y devuelve el código de salida del comando.
func script(command string, pathFirst []string) string {
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Continue'\n")
	b.WriteString("$ProgressPreference = 'SilentlyContinue'\n")
	// Sin consola, PowerShell escribiría con la página de códigos del
	// sistema; el motor lee la salida como UTF-8.
	b.WriteString("[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding $false\n")
	b.WriteString("$OutputEncoding = [Console]::OutputEncoding\n")
	// PowerShell 7 colorea la salida con secuencias ANSI.
	b.WriteString("if ($PSStyle) { $PSStyle.OutputRendering = 'PlainText' }\n")
	// Sin esto, "comando > archivo.txt" guarda UTF-16 en PowerShell 5.1 y
	// Set-Content usa la página de códigos del sistema: lo que escriba la IA
	// no se podría volver a leer como texto.
	for _, c := range []string{"Out-File", "Set-Content", "Add-Content"} {
		b.WriteString("$PSDefaultParameterValues['" + c + ":Encoding'] = 'utf8'\n")
	}
	if len(pathFirst) > 0 {
		b.WriteString("$env:PATH = ")
		for _, d := range pathFirst {
			b.WriteString(psQuote(d) + " + ';' + ")
		}
		b.WriteString("$env:PATH\n")
	}
	b.WriteString("$LASTEXITCODE = 0\n")
	b.WriteString(command + "\n")
	// $? es falso si el último comando falló; un cmdlet que falla no cambia
	// $LASTEXITCODE.
	b.WriteString("if (-not $?) { if ($LASTEXITCODE -eq 0) { exit 1 } }\n")
	b.WriteString("exit $LASTEXITCODE\n")
	return b.String()
}

// psQuote cita para PowerShell entre comillas simples.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// shellArgs escribe el guion junto a la salida y devuelve los argumentos de
// PowerShell. cleanup borra el guion cuando el proceso ya terminó.
//
// -ExecutionPolicy Bypass vale solo para este proceso y no cambia ningún
// ajuste del equipo: es la forma documentada de ejecutar un guion propio
// recién escrito (ADR-0052). No desactiva ninguna protección del sistema.
func (r *Runner) shellArgs(command, outputID string) (args []string, cleanup func(), err error) {
	path, err := r.writeScript(command, outputID)
	if err != nil {
		return nil, nil, err
	}
	args = []string{"-NoLogo", "-NonInteractive", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", path}
	return args, func() { os.Remove(path) }, nil
}

// utf8BOM marca el guion como UTF-8: PowerShell 5.1 lo lee con la página de
// códigos del sistema si no la encuentra.
var utf8BOM = []byte{0xef, 0xbb, 0xbf}

func (r *Runner) writeScript(command, outputID string) (string, error) {
	if err := os.MkdirAll(r.cfg.OutputDir, 0o700); err != nil {
		return "", errf(KindIO, "could not create the output folder")
	}
	name := outputID
	if name == "" {
		name = "cmd"
	}
	path := filepath.Join(r.cfg.OutputDir, name+scriptExt)
	data := append(append([]byte{}, utf8BOM...), []byte(script(command, r.cfg.PathFirst))...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", errf(KindIO, "could not write the command script")
	}
	return path, nil
}

// EnvRef es cómo se escribe el valor de una variable de entorno en la shell
// de este sistema, para decírselo a la IA.
func EnvRef(name string) string { return "$env:" + name }

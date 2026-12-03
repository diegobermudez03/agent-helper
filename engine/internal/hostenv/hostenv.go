// Package hostenv describe a la IA el equipo donde corre el motor (TASK-042,
// ADR-0027): sistema, shell de run_command y utilidades presentes, para que
// no gaste mensajes probando comandos a ciegas. Nunca incluye rutas
// personales ni lanza programas que abran diálogos del sistema.
package hostenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Tool es una utilidad que se busca en el PATH. Alt son nombres alternativos
// que cuentan como la misma utilidad.
type Tool struct {
	Label string
	Names []string
	// OS limita la búsqueda a un sistema (vacío = todos).
	OS string
}

// Known es la lista corta y fija de utilidades que se detectan.
var Known = []Tool{
	{Label: "git", Names: []string{"git"}},
	{Label: "node", Names: []string{"node"}},
	{Label: "python3", Names: []string{"python3"}},
	{Label: "curl", Names: []string{"curl"}},
	{Label: "pdftotext", Names: []string{"pdftotext"}},
	{Label: "libreoffice", Names: []string{"soffice", "libreoffice"}},
	{Label: "pandoc", Names: []string{"pandoc"}},
	{Label: "textutil", Names: []string{"textutil"}, OS: "darwin"},
	{Label: "sips", Names: []string{"sips"}, OS: "darwin"},
	{Label: "powershell", Names: []string{"pwsh", "powershell"}, OS: "windows"},
}

// Probe reúne lo que se consulta del equipo; las pruebas lo reemplazan.
type Probe struct {
	GOOS string
	// Version es la versión del sistema ("" si no se sabe).
	Version func() string
	// LookPath devuelve la ruta de una utilidad del PATH o un error.
	LookPath func(name string) (string, error)
	// DevTools indica en macOS si están las herramientas de línea de comandos
	// (xcode-select -p). Sin ellas, /usr/bin/python3 y git abren un diálogo.
	DevTools func() bool
	// Shell es la shell de run_command (solo su nombre).
	Shell string
}

// Info es el resultado de la detección.
type Info struct {
	OS      string // "macOS", "Windows", "Linux"
	Version string
	Shell   string
	Present []string // etiquetas ordenadas
	Absent  []string
}

// SystemProbe consulta el equipo real. shell es la shell que usará
// run_command (ruta o nombre; solo se conserva el nombre).
func SystemProbe(shell string) Probe {
	p := Probe{GOOS: runtime.GOOS, LookPath: exec.LookPath, Shell: filepath.Base(shell)}
	p.Version = func() string { return osVersion(runtime.GOOS) }
	p.DevTools = func() bool {
		out, err := exec.Command("xcode-select", "-p").Output()
		if err != nil {
			return false
		}
		_, err = os.Stat(strings.TrimSpace(string(out)))
		return err == nil
	}
	return p
}

// Detect aplica la sonda. En macOS, git y python3 en /usr/bin son
// envoltorios que abren el diálogo de herramientas de desarrollo si faltan:
// sin ellas se cuentan como ausentes (no se ejecutan).
func Detect(p Probe) Info {
	info := Info{Shell: baseName(p.Shell)}
	switch p.GOOS {
	case "darwin":
		info.OS = "macOS"
	case "windows":
		info.OS = "Windows"
	case "linux":
		info.OS = "Linux"
	default:
		info.OS = p.GOOS
	}
	if p.Version != nil {
		info.Version = strings.TrimSpace(p.Version())
	}
	devTools := p.GOOS != "darwin" || (p.DevTools != nil && p.DevTools())
	for _, t := range Known {
		if t.OS != "" && t.OS != p.GOOS {
			continue
		}
		found := false
		for _, n := range t.Names {
			path, err := p.LookPath(n)
			if err != nil {
				continue
			}
			if p.GOOS == "darwin" && !devTools && filepath.Dir(path) == "/usr/bin" && (n == "python3" || n == "git") {
				continue
			}
			found = true
			break
		}
		if found {
			info.Present = append(info.Present, t.Label)
		} else {
			info.Absent = append(info.Absent, t.Label)
		}
	}
	sort.Strings(info.Present)
	sort.Strings(info.Absent)
	return info
}

// Describe devuelve las pocas líneas para las instrucciones de la IA.
func (i Info) Describe() string {
	var b strings.Builder
	b.WriteString("The user's computer: " + i.OS)
	if i.Version != "" {
		b.WriteString(" " + i.Version)
	}
	if i.Shell != "" && i.Shell != "." {
		b.WriteString("; run_command uses " + i.Shell)
	}
	b.WriteString(".\n")
	if len(i.Present) > 0 {
		b.WriteString("Available: " + strings.Join(i.Present, ", ") + ".\n")
	}
	if len(i.Absent) > 0 {
		b.WriteString("Not installed (do not try them): " + strings.Join(i.Absent, ", ") + ".\n")
	}
	return b.String()
}

// baseName deja solo el nombre de la shell, con rutas de cualquier sistema.
func baseName(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		p = p[i+1:]
	}
	return p
}

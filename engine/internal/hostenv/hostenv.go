// Package hostenv describe a la IA el equipo donde corre el motor (TASK-042,
// ADR-0027): sistema, shell de run_command y utilidades presentes, para que
// no gaste mensajes probando comandos a ciegas. Nunca incluye rutas
// personales ni lanza programas que abran diálogos del sistema.
package hostenv

import (
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"runtime"
	"slices"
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
	// Bundled es el Python incluido (ADR-0031); nil si la instalación no lo
	// trae. Si está, python3 se describe con él y no con el del sistema.
	Bundled *Bundled
	// Node es el Node incluido (ADR-0035); nil si la instalación no lo trae.
	// Si está, node se describe con él y no con el del sistema.
	Node *BundledNode
}

// Bundled describe el Python incluido.
type Bundled struct {
	// Usable: python3 ya funciona. Si no, Preparing dice si se está
	// instalando; si tampoco, Error dice por qué falló.
	Usable    bool
	Preparing bool
	Version   string
	Libraries []string
	Error     string
}

// BundledNode describe el Node incluido.
type BundledNode struct {
	Usable    bool
	Preparing bool
	Version   string
	Error     string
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
			// Rutas de macOS con separador propio: filepath.Dir usaría el
			// del equipo donde corre la prueba (en Windows, "\usr\bin").
			if p.GOOS == "darwin" && !devTools && pathpkg.Dir(filepath.ToSlash(path)) == "/usr/bin" && (n == "python3" || n == "git") {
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
	present, absent := i.Present, i.Absent
	bundled := func(s string) bool { return (s == "python3" && i.Bundled != nil) || (s == "node" && i.Node != nil) }
	present = slices.DeleteFunc(slices.Clone(present), bundled)
	absent = slices.DeleteFunc(slices.Clone(absent), bundled)
	if len(present) > 0 {
		b.WriteString("Available: " + strings.Join(present, ", ") + ".\n")
	}
	if len(absent) > 0 {
		b.WriteString("Not installed (do not try them): " + strings.Join(absent, ", ") + ".\n")
	}
	if p := i.Bundled; p != nil {
		libs := strings.Join(p.Libraries, ", ")
		switch {
		case p.Usable:
			v := "a Python"
			if p.Version != "" {
				v = "Python " + p.Version
			}
			b.WriteString("python3 and python run " + v + " included with Agent Helper (not the system one), with " + libs +
				": use it for scripts that read or write Excel, Word, PowerPoint and PDF files, images and charts. Install other packages with pip install <name>. uv and uvx are available.\n")
		case p.Preparing:
			b.WriteString("python3 and python will run a Python included with Agent Helper, with " + libs +
				"; it is still being installed (a few minutes the first time): if python3 says it is not ready, wait or tell the user. uv and uvx are available.\n")
		default:
			b.WriteString("The Python included with Agent Helper could not be installed (" + p.Error +
				"): python3 does not work until the user presses Repair under Python in Help, in the Agent Helper side panel.\n")
		}
	}
	if n := i.Node; n != nil {
		switch {
		case n.Usable:
			v := "a Node.js"
			if n.Version != "" {
				v = "Node.js " + n.Version
			}
			b.WriteString("node, npm and npx run " + v + " included with Agent Helper (not a system one): npx -y <package> runs npm tools, and npm install -g installs them.\n")
		case n.Preparing:
			b.WriteString("node, npm and npx will run a Node.js included with Agent Helper; it is still being installed: if node says it is not ready, wait or tell the user.\n")
		default:
			b.WriteString("The Node.js included with Agent Helper could not be installed (" + n.Error +
				"): node, npm and npx do not work until the user presses Repair under Node.js in Help, in the Agent Helper side panel.\n")
		}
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

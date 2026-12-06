package workspace

import (
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
)

// DefaultSkipDirs son las carpetas que list_dir (al bajar niveles),
// search_files, find_files y el mapa de la carpeta saltan por ruido:
// dependencias, artefactos de compilación, entornos y cachés (TASK-052). No
// son secretos: con include_ignored, o pidiendo su ruta, se leen. Se comparan
// con el nombre de la carpeta, a cualquier profundidad, sin mayúsculas.
var DefaultSkipDirs = []string{
	".git", "node_modules",
	"dist", "build", "out", "target", ".next", ".nuxt",
	".venv", "venv", "__pycache__", ".cache", "coverage", ".gradle",
	"Pods", "DerivedData",
}

// gitDir nunca se recorre, ni con include_ignored: son los datos internos de
// git (comprimidos, inútiles para buscar).
const gitDir = ".git"

// maxGitignoreBytes acota el .gitignore de la raíz que se lee.
const maxGitignoreBytes = 256 << 10

// maxIgnoredNames son los nombres de carpetas saltadas que se citan en el
// resumen.
const maxIgnoredNames = 4

// ignorer decide qué entradas salta un recorrido y cuenta lo saltado para el
// resumen. Uno por llamada y raíz: el .gitignore puede cambiar entre llamadas.
type ignorer struct {
	skip  []string  // DefaultSkipDirs (o Options.SkipDirs)
	git   []gitRule // .gitignore de la raíz, si la raíz es un repositorio
	all   bool      // include_ignored: solo se salta .git
	dirs  int
	files int
	names []string // primeras carpetas saltadas, para el resumen
}

type gitRule struct {
	re      *regexp.Regexp
	negate  bool
	dirOnly bool
}

// ignorer arma las reglas de la raíz r. Con include los ignorados vuelven a
// entrar (salvo .git). El .gitignore solo cuenta si la raíz es un
// repositorio (tiene .git, carpeta o archivo de un worktree).
func (w *Workspace) ignorer(r *root, include bool) *ignorer {
	ig := &ignorer{skip: w.skipDirs, all: include}
	if include || r.r == nil || r.only != "" {
		return ig
	}
	if _, err := r.r.Lstat(gitDir); err != nil {
		return ig
	}
	f, err := r.r.Open(".gitignore")
	if err != nil {
		return ig
	}
	defer f.Close()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return ig
	}
	data, err := io.ReadAll(io.LimitReader(f, maxGitignoreBytes))
	if err != nil {
		return ig
	}
	ig.git = parseGitignore(string(data))
	return ig
}

// ignored dice si se salta la entrada rel (relativa a la raíz) y la cuenta.
func (ig *ignorer) ignored(rel string, dir bool) bool {
	name := path.Base(rel)
	if dir && strings.EqualFold(name, gitDir) {
		return true // ni se cuenta: siempre se salta
	}
	if ig.all {
		return false
	}
	skip := dir && slices.ContainsFunc(ig.skip, func(s string) bool { return strings.EqualFold(s, name) })
	if !skip {
		skip = ig.gitIgnored(rel, dir)
	}
	if !skip {
		return false
	}
	if dir {
		ig.dirs++
		if len(ig.names) < maxIgnoredNames && !slices.Contains(ig.names, name) {
			ig.names = append(ig.names, name)
		}
	} else {
		ig.files++
	}
	return true
}

func (ig *ignorer) gitIgnored(rel string, dir bool) bool {
	out := false
	for _, r := range ig.git {
		if r.dirOnly && !dir {
			continue
		}
		if r.re.MatchString(rel) {
			out = !r.negate
		}
	}
	return out
}

// summary es la nota de lo saltado, o "" si no se saltó nada. how dice qué
// hace include_ignored en esa herramienta ("list them", "search them"…).
func (ig *ignorer) summary(how string) string {
	if ig.dirs == 0 && ig.files == 0 {
		return ""
	}
	var parts []string
	if ig.dirs > 0 {
		names := strings.Join(ig.names, ", ")
		if ig.dirs > len(ig.names) {
			names += ", …"
		}
		parts = append(parts, fmt.Sprintf("%d ignored %s (%s)", ig.dirs, plural(ig.dirs, "folder", "folders"), names))
	}
	if ig.files > 0 {
		parts = append(parts, fmt.Sprintf("%d %s in .gitignore", ig.files, plural(ig.files, "file", "files")))
	}
	return fmt.Sprintf("[skipped %s; include_ignored: true to %s]\n", strings.Join(parts, " and "), how)
}

// compactNames quita repetidos y deja maxIgnoredNames nombres.
func compactNames(names []string) []string {
	var out []string
	for _, n := range names {
		if len(out) < maxIgnoredNames && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// parseGitignore compila las reglas de un .gitignore: comentarios, "!",
// "/" final (solo carpetas), "/" inicial o intermedio (anclado a la raíz),
// "*", "?", "[...]" y "**". Las reglas que no compilan se ignoran. La
// comparación no distingue mayúsculas, como git en macOS y Windows.
func parseGitignore(text string) []gitRule {
	var rules []gitRule
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.HasSuffix(line, `\ `) {
			line = strings.TrimRight(line[:len(line)-2], " ") + `\ `
		} else {
			line = strings.TrimRight(line, " \t")
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		var r gitRule
		if s, ok := strings.CutPrefix(line, "!"); ok {
			r.negate, line = true, s
		} else if strings.HasPrefix(line, `\!`) || strings.HasPrefix(line, `\#`) {
			line = line[1:]
		}
		if s, ok := strings.CutSuffix(line, "/"); ok {
			r.dirOnly, line = true, s
		}
		anchored := strings.Contains(line, "/")
		line = strings.TrimPrefix(line, "/")
		if line == "" {
			continue
		}
		expr := globExpr(line)
		if anchored {
			expr = "^" + expr + "$"
		} else {
			expr = "(?:^|/)" + expr + "$"
		}
		re, err := regexp.Compile("(?i)" + expr)
		if err != nil {
			continue
		}
		r.re = re
		rules = append(rules, r)
	}
	return rules
}

// globExpr traduce un glob de .gitignore a una expresión regular sin anclas:
// "*" y "?" no cruzan "/", "**/" es cualquier número de carpetas y "**" al
// final, todo lo de dentro.
func globExpr(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); i++ {
		switch c := p[i]; c {
		case '*':
			if i+1 < len(p) && p[i+1] == '*' {
				i++
				if i+1 < len(p) && p[i+1] == '/' {
					i++
					b.WriteString("(?:.*/)?")
				} else {
					b.WriteString(".*")
				}
			} else {
				b.WriteString("[^/]*")
			}
		case '?':
			b.WriteString("[^/]")
		case '[':
			j := strings.IndexByte(p[i+1:], ']')
			if j <= 0 {
				b.WriteString(`\[`)
				continue
			}
			class := p[i+1 : i+1+j]
			if s, ok := strings.CutPrefix(class, "!"); ok {
				class = "^" + s
			}
			b.WriteString("[" + strings.ReplaceAll(class, `\`, `\\`) + "]")
			i += j + 1
		case '\\':
			if i+1 < len(p) {
				i++
				b.WriteString(regexp.QuoteMeta(p[i : i+1]))
			}
		default:
			// Byte a byte: los bytes de una runa de varios bytes no se
			// escapan y vuelven a quedar juntos.
			b.WriteString(regexp.QuoteMeta(p[i : i+1]))
		}
	}
	return b.String()
}

package workspace

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Límites de find_files (TASK-052). No tiene tope de profundidad: el tope es
// de carpetas visitadas y de tiempo.
const (
	MaxFindResults = 200   // rutas por llamada
	MaxFindDirs    = 20000 // carpetas recorridas por llamada
)

// FindArgs son los argumentos de find_files. Pattern es un glob: sin "/" se
// compara con el nombre de cada archivo o carpeta; con "/", con la ruta desde
// Path ("**" cruza carpetas).
type FindArgs struct {
	Pattern        string `json:"pattern"`
	Path           string `json:"path"`
	IncludeIgnored bool   `json:"include_ignored"`
}

// FindFiles busca archivos y carpetas por nombre en todo el árbol, sin seguir
// symlinks ni entrar en secretos ni en lo ignorado (salvo include_ignored).
// Devuelve una ruta por línea, con el tamaño de los archivos.
func (w *Workspace) FindFiles(ctx context.Context, a FindArgs) (tools.Output, error) {
	pattern := strings.TrimSpace(a.Pattern)
	if pattern == "" {
		return tools.Output{}, errf(KindInvalid, "", "pattern must not be empty")
	}
	if len(pattern) > 256 {
		return tools.Output{}, errf(KindInvalid, "", "pattern is longer than 256 characters")
	}
	byPath := strings.Contains(strings.Trim(pattern, "/"), "/")
	re, err := regexp.Compile("(?i)^" + globExpr(strings.Trim(pattern, "/")) + "$")
	if err != nil {
		return tools.Output{}, errf(KindInvalid, "", "invalid pattern %q", a.Pattern)
	}
	r, rel, err := w.locate(a.Path)
	if err != nil {
		return tools.Output{}, err
	}
	roots := w.roots
	if r != nil {
		roots = []*root{r}
	}
	f := &finder{w: w, ctx: ctx, re: re, byPath: byPath, deadline: time.Now().Add(w.searchTime),
		maxOut: tools.Cap(MaxSearchOutputBytes, tools.BudgetFrom(ctx).OutputBytes)}
	var shown string
	for _, root := range roots {
		start := rel
		if r == nil {
			start = "."
		}
		t, err := w.resolve(root, start)
		if err != nil {
			return tools.Output{}, err
		}
		if !t.info.IsDir() {
			return tools.Output{}, errf(KindNotDir, w.display(root, t.rel), "is not a directory; find_files searches inside a folder")
		}
		if shown == "" || r == nil {
			shown = w.display(root, t.rel)
		}
		f.root, f.base, f.ig = root, t.rel, w.ignorer(root, a.IncludeIgnored)
		err = f.walk(t.rel)
		f.ignoredDirs += f.ig.dirs
		f.ignoredFiles += f.ig.files
		f.ignoredNames = append(f.ignoredNames, f.ig.names...)
		if errors.Is(err, errStop) {
			break
		}
		if err != nil {
			return tools.Output{}, err
		}
	}
	if r == nil {
		shown = "all roots"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %d %s matching %s\n", shown, f.n, plural(f.n, "path", "paths"), pattern)
	b.WriteString(f.out.String())
	if f.n == 0 {
		b.WriteString("no matches\n")
	}
	ig := ignorer{dirs: f.ignoredDirs, files: f.ignoredFiles, names: compactNames(f.ignoredNames)}
	b.WriteString(ig.summary("search them"))
	if f.stop != "" {
		fmt.Fprintf(&b, "[truncated: stopped after %s; narrow the pattern or path]\n", f.stop)
	}
	return tools.Output{Text: b.String(), Truncated: f.stop != ""}, nil
}

type finder struct {
	w        *Workspace
	ctx      context.Context
	re       *regexp.Regexp
	byPath   bool
	deadline time.Time
	maxOut   int

	root *root
	base string // carpeta de partida, relativa a la raíz
	ig   *ignorer

	ignoredDirs  int
	ignoredFiles int
	ignoredNames []string

	dirs int
	n    int
	out  strings.Builder
	stop string
}

func (f *finder) walk(dir string) error {
	if err := f.ctx.Err(); err != nil {
		return err
	}
	if f.dirs == MaxFindDirs {
		f.stop = fmt.Sprintf("visiting %d folders", MaxFindDirs)
		return errStop
	}
	if time.Now().After(f.deadline) {
		f.stop = fmt.Sprintf("searching for %s", f.w.searchTime)
		return errStop
	}
	f.dirs++
	d, err := f.root.r.Open(osPath(dir))
	if err != nil {
		return nil // ilegible: se omite
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	for _, e := range entries {
		rel := path.Join(dir, e.Name())
		if f.w.secret(f.root, rel) || f.ig.ignored(rel, e.IsDir()) {
			continue
		}
		subject := e.Name()
		if f.byPath {
			subject = strings.TrimPrefix(strings.TrimPrefix(rel, f.base), "/")
		}
		if f.re.MatchString(subject) {
			if err := f.add(dir, e); err != nil {
				return err
			}
		}
		if e.IsDir() && e.Type()&fs.ModeSymlink == 0 {
			if err := f.walk(rel); err != nil {
				return err
			}
		}
	}
	return nil
}

func (f *finder) add(dir string, e fs.DirEntry) error {
	if f.n == MaxFindResults {
		f.stop = fmt.Sprintf("%d results", MaxFindResults)
		return errStop
	}
	line := f.w.describeEntry(f.root, dir, e)
	line = f.w.display(f.root, path.Join(dir, e.Name())) + strings.TrimPrefix(line, e.Name()) + "\n"
	if f.out.Len()+len(line) > f.maxOut {
		f.stop = fmt.Sprintf("output reached %d bytes", f.maxOut)
		return errStop
	}
	f.out.WriteString(line)
	f.n++
	return nil
}

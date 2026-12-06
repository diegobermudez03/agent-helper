package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// MaxListDepth es la profundidad máxima de list_dir.
const MaxListDepth = 6

// ListDirArgs son los argumentos de list_dir. Depth 0 o 1 lista solo la
// carpeta; Glob filtra los archivos por nombre (o por ruta relativa a la
// carpeta listada si tiene "/").
type ListDirArgs struct {
	Path  string `json:"path"`
	Depth int    `json:"depth"`
	Glob  string `json:"glob"`
	// IncludeIgnored muestra también lo ignorado (ignore.go).
	IncludeIgnored bool `json:"include_ignored"`
}

// ListDir lista una carpeta sin recursión, en orden alfabético. Marca las
// carpetas con "/", los symlinks con "@" (sin revelar su destino) y los
// secretos como excluidos, sin leerlos. Salta lo ignorado (ignore.go) salvo
// con include_ignored, y lo dice.
func (w *Workspace) ListDir(ctx context.Context, a ListDirArgs) (tools.Output, error) {
	r, rel, err := w.locate(a.Path)
	if err != nil {
		return tools.Output{}, err
	}
	if r == nil {
		var out strings.Builder
		fmt.Fprintf(&out, "roots (%d):\n", len(w.roots))
		for _, root := range w.roots {
			out.WriteString(root.name + "/\n")
		}
		return tools.Output{Text: out.String()}, nil
	}
	t, err := w.resolve(r, rel)
	if err != nil {
		return tools.Output{}, err
	}
	shown := w.display(r, t.rel)
	if !t.info.IsDir() {
		return tools.Output{}, errf(KindNotDir, shown, "is not a directory; use read_files")
	}
	if a.Depth > 1 || a.Glob != "" {
		return w.listTree(ctx, t, shown, max(a.Depth, 1), a.Glob, a.IncludeIgnored)
	}
	d, err := t.open()
	if err != nil {
		return tools.Output{}, ioErr(shown, err)
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return tools.Output{}, ioErr(shown, err)
	}
	if err := ctx.Err(); err != nil {
		return tools.Output{}, err
	}
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	ig := w.ignorer(t.root, a.IncludeIgnored)
	entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		rel := path.Join(t.rel, e.Name())
		// Con include_ignored se lista todo, también .git.
		return !ig.all && !w.secret(t.root, rel) && ig.ignored(rel, e.IsDir())
	})

	var out strings.Builder
	fmt.Fprintf(&out, "%s (%d entries)\n", shown, len(entries))
	for i, e := range entries {
		if i == MaxListEntries {
			fmt.Fprintf(&out, "[truncated: showing %d of %d entries; list a subdirectory, use find_files or search_files]\n", MaxListEntries, len(entries))
			out.WriteString(ig.summary("list them"))
			return tools.Output{Text: out.String(), Truncated: true}, nil
		}
		out.WriteString(w.describeEntry(t.root, t.rel, e))
		out.WriteByte('\n')
	}
	out.WriteString(ig.summary("list them"))
	return tools.Output{Text: out.String()}, nil
}

func (w *Workspace) describeEntry(r *root, dir string, e fs.DirEntry) string {
	name := e.Name()
	if w.secret(r, path.Join(dir, name)) {
		return name + "  [excluded: secret]"
	}
	switch {
	case e.Type()&fs.ModeSymlink != 0:
		return name + "@  [symlink]"
	case e.IsDir():
		return name + "/"
	case e.Type().IsRegular():
		if info, err := e.Info(); err == nil {
			return fmt.Sprintf("%s  (%s)", name, humanSize(info.Size()))
		}
		return name
	default:
		return name + "  [special file]"
	}
}

func humanSize(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

// listTree lista una carpeta hasta depth niveles, una ruta relativa por
// línea. Con glob muestra solo los archivos que coinciden. No sigue symlinks
// ni entra en secretos; salta lo ignorado salvo con include.
func (w *Workspace) listTree(ctx context.Context, t target, shown string, depth int, glob string, include bool) (tools.Output, error) {
	if depth > MaxListDepth {
		return tools.Output{}, errf(KindInvalid, shown, "depth is at most %d", MaxListDepth)
	}
	glob = strings.ToLower(strings.Trim(glob, "/"))
	if glob != "" {
		if _, err := path.Match(glob, ""); err != nil {
			return tools.Output{}, errf(KindInvalid, shown, "invalid glob %q", glob)
		}
	}
	l := &lister{w: w, ctx: ctx, root: t.root, base: t.rel, depth: depth, glob: glob, ig: w.ignorer(t.root, include)}
	if err := l.walk(t.rel, 1); err != nil && err != errStop {
		return tools.Output{}, err
	}
	var out strings.Builder
	what := "entries"
	if glob != "" {
		what = "files matching " + glob
	}
	fmt.Fprintf(&out, "%s (depth %d, %d %s)\n", shown, depth, l.n, what)
	out.WriteString(l.out.String())
	if l.full {
		fmt.Fprintf(&out, "[truncated: stopped at %d entries; list a subdirectory, lower depth, use glob or find_files]\n", MaxListEntries)
	}
	out.WriteString(l.ig.summary("list them"))
	return tools.Output{Text: out.String(), Truncated: l.full}, nil
}

type lister struct {
	w     *Workspace
	ctx   context.Context
	root  *root
	base  string // carpeta listada, relativa a la raíz
	depth int
	glob  string
	ig    *ignorer
	out   strings.Builder
	n     int
	full  bool
}

func (l *lister) walk(dir string, level int) error {
	if err := l.ctx.Err(); err != nil {
		return err
	}
	d, err := l.root.r.Open(osPath(dir))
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
		shown := strings.TrimPrefix(strings.TrimPrefix(rel, l.base), "/")
		secret := l.w.secret(l.root, rel)
		if !secret && l.ig.ignored(rel, e.IsDir()) {
			continue
		}
		descend := e.IsDir() && !secret && level < l.depth
		if l.glob == "" || (!e.IsDir() && !secret && l.match(shown)) {
			if l.n == MaxListEntries {
				l.full = true
				return errStop
			}
			line := l.w.describeEntry(l.root, dir, e)
			line = shown + strings.TrimPrefix(line, e.Name())
			l.out.WriteString(line)
			l.out.WriteByte('\n')
			l.n++
		}
		if descend {
			if err := l.walk(rel, level+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (l *lister) match(rel string) bool {
	subject := strings.ToLower(path.Base(rel))
	if strings.Contains(l.glob, "/") {
		subject = strings.ToLower(rel)
	}
	ok, _ := path.Match(l.glob, subject)
	return ok
}

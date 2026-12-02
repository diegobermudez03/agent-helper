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

// ListDirArgs son los argumentos de list_dir.
type ListDirArgs struct {
	Path string `json:"path"`
}

// ListDir lista una carpeta sin recursión, en orden alfabético. Marca las
// carpetas con "/", los symlinks con "@" (sin revelar su destino) y los
// secretos como excluidos, sin leerlos.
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
		return tools.Output{}, errf(KindNotDir, shown, "is not a directory; use read_file")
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

	var out strings.Builder
	fmt.Fprintf(&out, "%s (%d entries)\n", shown, len(entries))
	for i, e := range entries {
		if i == MaxListEntries {
			fmt.Fprintf(&out, "[truncated: showing %d of %d entries; list a subdirectory or use search_files]\n", MaxListEntries, len(entries))
			return tools.Output{Text: out.String(), Truncated: true}, nil
		}
		out.WriteString(w.describeEntry(t.root, t.rel, e))
		out.WriteByte('\n')
	}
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

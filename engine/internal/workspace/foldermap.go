package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// Límites del mapa de la carpeta (TASK-052).
const (
	// MaxMapBytes es el tamaño máximo del mapa: va en el primer mensaje de
	// cada conversación.
	MaxMapBytes = 1500
	// MaxMapDuration y MaxMapEntries acotan el recorrido; pasados, los
	// conteos se dan como mínimos.
	MaxMapDuration = 1500 * time.Millisecond
	MaxMapEntries  = 200_000
)

// RulesFiles son los archivos de instrucciones que el mapa señala si están en
// la raíz (sin distinguir mayúsculas; README con cualquier extensión).
var RulesFiles = []string{"AGENTS.md", "CLAUDE.md", "README*", ".cursorrules"}

// docExts son las extensiones que cuentan como documentos al decidir qué tipo
// de carpeta parece. No interpreta lenguajes de programación (ADR-0021): solo
// separa documentos, imágenes y medios de lo demás.
var docExts = map[string]bool{
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true, ".ppt": true, ".pptx": true,
	".odt": true, ".ods": true, ".odp": true, ".rtf": true, ".txt": true, ".md": true, ".csv": true,
	".pages": true, ".numbers": true, ".key": true, ".epub": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".heic": true, ".webp": true, ".svg": true, ".tif": true, ".tiff": true,
	".mp3": true, ".m4a": true, ".wav": true, ".mp4": true, ".mov": true, ".avi": true, ".mkv": true,
	".zip": true,
}

// mapNode es una carpeta del mapa: sus conteos incluyen todo lo de dentro.
type mapNode struct {
	name  string
	files int
	dirs  int
	subs  []*mapNode // solo en el primer nivel
}

type mapper struct {
	w        *Workspace
	ctx      context.Context
	root     *root
	ig       *ignorer
	deadline time.Time
	entries  int
	partial  bool
	docs     int
	files    int
}

// FolderMap describe la carpeta del proyecto (la primera raíz) para el primer
// mensaje de una conversación: qué tipo de carpeta parece, un árbol de dos
// niveles con conteos y los archivos de reglas de la raíz. Salta secretos y lo
// ignorado, como list_dir. Una carpeta vacía devuelve "". Cabe en
// MaxMapBytes.
//
// Si la raíz es la carpeta personal, el mapa no entra en sus carpetas: en
// macOS, leer Documentos, Escritorio o Descargas abre un aviso de permisos, y
// eso no debe pasar antes de que la IA lo pida.
func (w *Workspace) FolderMap(ctx context.Context) (string, error) {
	r := w.roots[0]
	m := &mapper{w: w, ctx: ctx, root: r, ig: w.ignorer(r, false), deadline: time.Now().Add(MaxMapDuration)}
	top, err := m.readDir("")
	if err != nil {
		return "", err
	}
	if r.extra != nil {
		return homeMap(top), nil
	}
	var dirs []*mapNode
	var files []string
	for _, e := range top {
		if e.IsDir() {
			n := &mapNode{name: e.Name()}
			sub, err := m.readDir(e.Name())
			if err != nil {
				return "", err
			}
			for _, se := range sub {
				rel := path.Join(e.Name(), se.Name())
				if !se.IsDir() {
					n.files++
					m.file(se.Name())
					continue
				}
				c := &mapNode{name: se.Name()}
				if err := m.count(rel, c); err != nil {
					return "", err
				}
				n.subs = append(n.subs, c)
				n.dirs += 1 + c.dirs
				n.files += c.files
			}
			dirs = append(dirs, n)
			continue
		}
		files = append(files, e.Name())
		m.file(e.Name())
	}
	if len(dirs) == 0 && len(files) == 0 {
		return "", nil
	}

	var head strings.Builder
	head.WriteString("Map of the project folder (two levels; counts include subfolders; ignored folders left out):\n")
	totalDirs := len(dirs)
	for _, d := range dirs {
		totalDirs += d.dirs
	}
	more := ""
	if m.partial {
		more = "+"
	}
	fmt.Fprintf(&head, "Kind: %s. %d%s %s in %d%s %s.\n", m.kind(), m.files, more, plural(m.files, "file", "files"), totalDirs, more, plural(totalDirs, "folder", "folders"))
	if m.partial {
		head.WriteString("The folder is large: counts stopped early.\n")
	}
	tail := ""
	if rules := rulesPresent(files); len(rules) > 0 {
		tail = fmt.Sprintf("Instructions files here: %s. Read them before changing anything.\n", strings.Join(rules, ", "))
	}

	// Se achica el árbol hasta que el mapa quepa.
	for _, lim := range []struct{ top, subs, files int }{
		{30, 8, 15}, {20, 5, 10}, {15, 3, 8}, {12, 0, 6}, {8, 0, 4}, {5, 0, 0}, {0, 0, 0},
	} {
		text := head.String() + tree(dirs, files, lim.top, lim.subs, lim.files, more) + tail
		if len(text) <= MaxMapBytes {
			return text, nil
		}
	}
	return clip(head.String()+tail, MaxMapBytes), nil
}

// homeMap es el mapa de la carpeta personal: solo su primer nivel.
func homeMap(top []fs.DirEntry) string {
	if len(top) == 0 {
		return ""
	}
	var dirs, files []string
	for _, e := range top {
		if e.IsDir() {
			dirs = append(dirs, e.Name()+"/")
		} else {
			files = append(files, e.Name())
		}
	}
	head := "Map of the project folder: it is the user's home folder (hidden folders and app data are excluded). Its folders, not opened yet:\n"
	for _, n := range []int{40, 20, 10, 0} {
		text := head + nameList(dirs, n) + "\n"
		if len(files) > 0 {
			text += fmt.Sprintf("Files at the top: %d\n", len(files))
		}
		if len(text) <= MaxMapBytes {
			return text
		}
	}
	return head
}

// nameList junta hasta n nombres y dice cuántos faltan.
func nameList(names []string, n int) string {
	if len(names) <= n {
		return strings.Join(names, ", ")
	}
	if n == 0 {
		return fmt.Sprintf("%d folders", len(names))
	}
	return strings.Join(names[:n], ", ") + fmt.Sprintf(", and %d more", len(names)-n)
}

func tree(dirs []*mapNode, files []string, maxTop, maxSubs, maxFiles int, more string) string {
	var b strings.Builder
	for i, d := range dirs {
		if i == maxTop {
			fmt.Fprintf(&b, "… and %d more folders\n", len(dirs)-maxTop)
			break
		}
		fmt.Fprintf(&b, "%s/ (%s)\n", d.name, counts(d, more))
		for j, s := range d.subs {
			if j == maxSubs {
				if maxSubs > 0 {
					fmt.Fprintf(&b, "  … and %d more folders\n", len(d.subs)-maxSubs)
				}
				break
			}
			fmt.Fprintf(&b, "  %s/ (%s)\n", s.name, counts(s, more))
		}
	}
	if len(files) > 0 {
		shown := files[:min(len(files), maxFiles)]
		line := strings.Join(shown, ", ")
		switch {
		case len(shown) == 0:
			line = fmt.Sprintf("%d files", len(files))
		case len(files) > len(shown):
			line += fmt.Sprintf(", and %d more", len(files)-len(shown))
		}
		fmt.Fprintf(&b, "Files at the top: %s\n", line)
	}
	return b.String()
}

func counts(n *mapNode, more string) string {
	s := fmt.Sprintf("%d%s %s", n.files, more, plural(n.files, "file", "files"))
	if n.dirs > 0 {
		s += fmt.Sprintf(", %d%s %s", n.dirs, more, plural(n.dirs, "folder", "folders"))
	}
	return s
}

func rulesPresent(files []string) []string {
	var out []string
	for _, f := range files {
		lower := strings.ToLower(f)
		for _, p := range RulesFiles {
			if ok, _ := path.Match(strings.ToLower(p), lower); ok {
				out = append(out, f)
				break
			}
		}
	}
	return out
}

func (m *mapper) kind() string {
	if _, err := m.root.r.Lstat(gitDir); err == nil {
		return "a git repository"
	}
	if m.files > 0 && m.docs*10 >= m.files*7 {
		return "documents (mostly documents, images or media)"
	}
	return "mixed"
}

func (m *mapper) file(name string) {
	m.files++
	if docExts[strings.ToLower(path.Ext(name))] {
		m.docs++
	}
}

// readDir lee una carpeta sin secretos ni ignorados, en orden alfabético.
// Una carpeta ilegible queda vacía.
func (m *mapper) readDir(rel string) ([]fs.DirEntry, error) {
	if err := m.ctx.Err(); err != nil {
		return nil, err
	}
	if m.partial {
		return nil, nil
	}
	if m.entries >= MaxMapEntries || time.Now().After(m.deadline) {
		m.partial = true
		return nil, nil
	}
	d, err := m.root.r.Open(osPath(rel))
	if err != nil {
		return nil, nil
	}
	entries, err := d.ReadDir(-1)
	d.Close()
	if err != nil {
		return nil, nil
	}
	m.entries += len(entries)
	entries = slices.DeleteFunc(entries, func(e fs.DirEntry) bool {
		p := path.Join(rel, e.Name())
		dir := e.IsDir() && e.Type()&fs.ModeSymlink == 0
		return m.w.secret(m.root, p) || m.ig.ignored(p, dir)
	})
	slices.SortFunc(entries, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return entries, nil
}

// count suma a n los archivos y carpetas de rel, a cualquier profundidad.
func (m *mapper) count(rel string, n *mapNode) error {
	entries, err := m.readDir(rel)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() {
			n.dirs++
			if err := m.count(path.Join(rel, e.Name()), n); err != nil {
				return err
			}
			continue
		}
		n.files++
		m.file(e.Name())
	}
	return nil
}

// clip recorta s a n bytes sin partir una línea.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if i := strings.LastIndexByte(s[:n], '\n'); i > 0 {
		return s[:i+1]
	}
	return ""
}

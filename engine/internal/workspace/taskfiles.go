package workspace

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// Archivos de una tarea (TASK-064): lo que creó o cambió, para que el panel
// los liste con "Abrir" y "Mostrar en la carpeta". Salen de los registros de
// deshacer (apply_patch, delete_path, move_path) y, si la tarea ejecutó
// comandos, de los archivos que cambiaron en sus carpetas mientras corría
// (un documento que genera un script). El host solo abre rutas de esta lista.

// Operaciones de un archivo de la tarea.
const (
	TaskFileCreated = "created" // apply_patch lo creó
	TaskFileChanged = "changed" // apply_patch lo cambió
	TaskFileMoved   = "moved"   // move_path lo dejó aquí
	TaskFileDeleted = "deleted" // delete_path lo borró
	TaskFileCommand = "command" // cambió mientras corría un comando de la tarea
)

// Topes del recorrido de las carpetas de los comandos.
const (
	MaxTaskFiles       = 30   // archivos que devuelve la lista
	maxTaskFileVisits  = 5000 // entradas que se miran como mucho
	maxTaskFileDepth   = 3    // niveles bajo la carpeta del comando
	taskFileSlackAfter = 2 * time.Second
)

// TaskFile es un archivo que la tarea creó, cambió, movió o borró. Path es
// la ruta como la ve la IA; Abs, la ruta absoluta; Root, la carpeta
// autorizada que la contiene (la del proyecto o la de un adjunto). Exists
// dice si hoy hay un archivo normal en Abs.
type TaskFile struct {
	Path   string
	Abs    string
	Root   string
	Op     string
	Exists bool
	Bytes  int64
}

// TaskFiles arma la lista de los cambios con registro de deshacer, en el
// orden en que ocurrieron; cada ruta sale una vez, con su último estado (lo
// creado y luego cambiado sigue siendo "created"; lo borrado después, "deleted").
func (w *Workspace) TaskFiles(runID string, steps []UndoStep) []TaskFile {
	var out []TaskFile
	idx := map[string]int{}
	put := func(f TaskFile) {
		if i, ok := idx[f.Abs]; ok {
			if out[i].Op == TaskFileCreated && f.Op == TaskFileChanged {
				f.Op = TaskFileCreated
			}
			out[i] = f
			return
		}
		idx[f.Abs] = len(out)
		out = append(out, f)
	}
	for _, s := range steps {
		slot, err := UndoSlot(w.undoDir, runID, s.ActionID)
		if err != nil || w.undoDir == "" {
			continue
		}
		rec, err := ReadUndoRecord(slot)
		if err != nil || rec == nil {
			continue
		}
		r := w.rootByName(rec.Root)
		if r == nil || r.abs == "" {
			continue
		}
		base := realPath(r.abs)
		abs := func(rel string) string { return filepath.Join(base, filepath.FromSlash(rel)) }
		switch rec.Op {
		case UndoCreate:
			put(TaskFile{Path: rec.Path, Abs: abs(rec.Rel), Root: base, Op: TaskFileCreated})
		case UndoPatch:
			put(TaskFile{Path: rec.Path, Abs: abs(rec.Rel), Root: base, Op: TaskFileChanged})
		case UndoDelete:
			put(TaskFile{Path: rec.Path, Abs: abs(rec.Rel), Root: base, Op: TaskFileDeleted})
		case UndoMove:
			if rec.Kind != "" && rec.Kind != EntryFile {
				continue // una carpeta movida no se abre como archivo
			}
			put(TaskFile{Path: rec.Path, Abs: abs(rec.Rel), Root: base, Op: TaskFileDeleted})
			put(TaskFile{Path: rec.To, Abs: abs(rec.ToRel), Root: base, Op: TaskFileMoved})
		}
	}
	for i := range out {
		out[i].Exists, out[i].Bytes = regularFile(out[i].Abs)
	}
	return out
}

// regularFile dice si en p hay un archivo normal (sin seguir un enlace).
func regularFile(p string) (bool, int64) {
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() {
		return false, 0
	}
	return true, info.Size()
}

// CommandFiles busca, bajo las carpetas donde corrieron los comandos de la
// tarea (rutas absolutas), los archivos que cambiaron entre since y until.
// Salta lo ignorado y los secretos, como list_dir, y no sigue enlaces. En la
// carpeta personal solo mira su primer nivel (entrar en Documentos abriría
// un aviso de permisos de macOS). Partial dice si el recorrido paró por los
// topes. skip son rutas absolutas que ya están en la lista.
func (w *Workspace) CommandFiles(ctx context.Context, dirs []string, since, until time.Time, skip map[string]bool) (files []TaskFile, partial bool) {
	visits := 0
	seen := map[string]bool{}
	for _, dir := range dirs {
		r, rel := w.rootOf(dir)
		if r == nil || r.r == nil || r.only != "" {
			continue
		}
		depth := maxTaskFileDepth
		if r.extra != nil && rel == "." {
			depth = 0
		}
		ig := w.ignorer(r, false)
		base := realPath(r.abs)
		err := fs.WalkDir(r.r.FS(), rel, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if p == rel {
					return err
				}
				return nil // una carpeta sin permiso no corta el resto
			}
			if visits++; visits > maxTaskFileVisits {
				partial = true
				return fs.SkipAll
			}
			if p == rel {
				return nil
			}
			if w.secret(r, p) || ig.ignored(p, d.IsDir()) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				sub := p
				if rel != "." {
					sub = strings.TrimPrefix(p, rel+"/")
				}
				if strings.Count(sub, "/") >= depth {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			info, err := d.Info()
			if err != nil || info.ModTime().Before(since) || info.ModTime().After(until.Add(taskFileSlackAfter)) {
				return nil
			}
			abs := filepath.Join(base, filepath.FromSlash(p))
			if skip[abs] || seen[abs] {
				return nil
			}
			if len(files) >= MaxTaskFiles {
				partial = true
				return fs.SkipAll
			}
			seen[abs] = true
			files = append(files, TaskFile{Path: w.display(r, p), Abs: abs, Root: base, Op: TaskFileCommand, Exists: true, Bytes: info.Size()})
			return nil
		})
		if err != nil && !errors.Is(err, fs.SkipAll) && ctx.Err() != nil {
			return files, true
		}
	}
	return files, partial
}

// rootOf devuelve la raíz que contiene la ruta absoluta dir y la ruta
// relativa a ella ("." para la raíz), o nil si no está en ninguna.
func (w *Workspace) rootOf(dir string) (*root, string) {
	dir = realPath(dir)
	for _, r := range w.roots {
		rel, err := filepath.Rel(realPath(r.abs), dir)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		rel = path.Clean(filepath.ToSlash(rel))
		return r, rel
	}
	return nil, ""
}

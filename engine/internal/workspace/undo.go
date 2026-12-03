package workspace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Deshacer (ADR-0028). Antes de cada cambio de apply_patch, delete_path y
// move_path, el motor guarda en su carpeta de datos lo necesario para
// revertirlo, junto a la acción que lo hizo:
//
//	<UndoDir>/<run>/<action>/record.json   qué se hizo (UndoRecord)
//	<UndoDir>/<run>/<action>/data          copia de lo anterior (si hace falta)
//
// record.json se escribe antes del cambio: tras un corte, el registro existe
// aunque el cambio no haya ocurrido, y deshacer lo detecta (estado "done").
// Las copias nunca incluyen secretos: las herramientas ya los rechazan, y la
// copia vuelve a comprobar cada entrada. La restauración (undo_restore.go)
// pasa por las mismas reglas que las herramientas.

// Límites de las copias para deshacer.
const (
	// DefaultMaxUndoBytes es lo máximo que se copia por acción. Un borrado
	// más grande no se copia: va a la papelera del sistema, si la hay.
	DefaultMaxUndoBytes = 256 << 20
	// UndoMaxAge y UndoMaxTotal: la limpieza borra las copias de tareas más
	// viejas y, si el total pasa el tope, las más viejas primero.
	UndoMaxAge   = 30 * 24 * time.Hour
	UndoMaxTotal = 2 << 30

	undoRecordFile = "record.json"
	undoDataName   = "data"
	undoKeepName   = "replaced" // lo que pisó un "deshacer de todos modos"
	undoMarkName   = "undone"   // el paso ya se revirtió
	undoDirPerm    = 0o700
	restorePrefix  = ".agent-restore-"
)

// Operaciones de un registro.
const (
	UndoPatch  = "patch"  // apply_patch sobre un archivo existente
	UndoCreate = "create" // apply_patch que creó un archivo
	UndoDelete = "delete"
	UndoMove   = "move"
)

// Motivos por los que una copia no se guardó.
const (
	NotSavedTooLarge = "too_large"
	NotSavedSpecial  = "special" // FIFO, socket o dispositivo dentro
)

// UndoRecord describe un cambio y cómo revertirlo.
type UndoRecord struct {
	Op   string `json:"op"`
	Root string `json:"root"`
	Path string `json:"path"` // como la ve el modelo
	Rel  string `json:"rel"`  // ruta real dentro de la raíz
	// To y ToRel: destino de un movimiento.
	To    string `json:"to,omitempty"`
	ToRel string `json:"to_rel,omitempty"`
	// Before y After son versiones (Version) del contenido antes y después:
	// apply_patch las tiene; un borrado de un archivo guarda Before.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Kind   string `json:"kind,omitempty"` // EntryFile, EntryDir… de lo borrado o movido
	// Fingerprint es la huella (Tree) de lo borrado: si lo que hay en su
	// lugar tiene la misma, ya está restaurado.
	Fingerprint string `json:"fingerprint,omitempty"`
	Bytes       int64  `json:"bytes,omitempty"`
	// Saved: data tiene la copia. NotSaved dice por qué no.
	Saved    bool   `json:"saved,omitempty"`
	NotSaved string `json:"not_saved,omitempty"`
	// Trashed: lo borrado fue a la papelera del sistema.
	Trashed bool `json:"trashed,omitempty"`
	// CreatedDirs son las carpetas que el cambio creó (de la más externa a la
	// más interna); deshacer las quita si quedan vacías.
	CreatedDirs []string  `json:"created_dirs,omitempty"`
	At          time.Time `json:"at"`
}

var undoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// undoSlot es la carpeta de la acción del contexto, o "" si no hay carpeta
// de deshacer o la ejecución no viene del bucle (pruebas, CLI sin datos).
func (w *Workspace) undoSlot(ctx context.Context) string {
	if w.undoDir == "" {
		return ""
	}
	ref, ok := tools.ActionFrom(ctx)
	if !ok || !undoIDPattern.MatchString(ref.RunID) || !undoIDPattern.MatchString(ref.ActionID) {
		return ""
	}
	return filepath.Join(w.undoDir, ref.RunID, ref.ActionID)
}

// UndoSlot es la carpeta de deshacer de una acción.
func UndoSlot(undoDir, runID, actionID string) (string, error) {
	if !undoIDPattern.MatchString(runID) || !undoIDPattern.MatchString(actionID) {
		return "", fmt.Errorf("workspace: invalid run or action id")
	}
	return filepath.Join(undoDir, runID, actionID), nil
}

// ReadUndoRecord lee el registro de una acción; nil si no existe.
func ReadUndoRecord(slot string) (*UndoRecord, error) {
	data, err := os.ReadFile(filepath.Join(slot, undoRecordFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec UndoRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, fmt.Errorf("workspace: undo record: %w", err)
	}
	return &rec, nil
}

// beginUndo prepara la carpeta de una acción (vacía: una acción repetida
// tras un corte empieza de cero).
func beginUndo(slot string) error {
	if err := os.RemoveAll(slot); err != nil {
		return err
	}
	return os.MkdirAll(slot, undoDirPerm)
}

func writeUndoRecord(slot string, rec *UndoRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	suffix := make([]byte, tempSuffixBytes)
	rand.Read(suffix)
	tmp := filepath.Join(slot, undoRecordFile+"."+hex.EncodeToString(suffix)+".tmp")
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, filepath.Join(slot, undoRecordFile))
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

// undoErr es el error que ve el modelo si no se pudo guardar la copia: el
// cambio no se hace.
func undoErr(shown string, err error) error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return errf(KindIO, shown, "could not save the copy needed to undo this change, so nothing was changed (%s)", strings.TrimSpace(plainErr(err)))
}

// plainErr describe un error sin rutas absolutas.
func plainErr(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Op + ": " + pe.Err.Error()
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return le.Op + ": " + le.Err.Error()
	}
	return err.Error()
}

// errNotCopyable: dentro hay algo que no se puede copiar (FIFO, socket…).
var errNotCopyable = errors.New("special file")

// copyOut copia la entrada rel de la raíz r a dst (fuera de la raíz), sin
// seguir symlinks y comprobando que nada sea un secreto. budget es el tope de
// bytes; si se pasa, devuelve un error KindTooLarge. Si sum no es nil y la
// entrada es un archivo, recibe la versión de su contenido.
func (w *Workspace) copyOut(ctx context.Context, r *root, rel, dst string, budget int64, sum *string) error {
	left := budget
	var walk func(rel, dst string, top bool) error
	walk = func(rel, dst string, top bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		shown := w.display(r, rel)
		if w.secret(r, rel) {
			return errf(KindSecret, shown, "excluded by the secrets list")
		}
		info, err := r.r.Lstat(osPath(rel))
		if err != nil {
			return ioErr(shown, err)
		}
		switch entryKind(info.Mode()) {
		case EntrySymlink:
			link, err := r.r.Readlink(osPath(rel))
			if err != nil {
				return ioErr(shown, err)
			}
			if os.Symlink(link, dst) != nil {
				// Windows pide permisos para crear enlaces: sin copia, como
				// un archivo especial.
				return errNotCopyable
			}
			return nil
		case EntryFile:
			if info.Size() > left {
				return errf(KindTooLarge, shown, "too large to keep a copy")
			}
			f, err := r.r.Open(osPath(rel))
			if err != nil {
				return ioErr(shown, err)
			}
			defer f.Close()
			if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
				return errf(KindConflict, shown, "changed while it was being copied")
			}
			out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm()|0o600)
			if err != nil {
				return err
			}
			h := sha256.New()
			var src io.Reader = io.LimitReader(f, left+1)
			if top && sum != nil {
				src = io.TeeReader(src, h)
			}
			n, err := io.Copy(out, src)
			if err == nil {
				err = out.Sync()
			}
			if cerr := out.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return err
			}
			if n > left {
				return errf(KindTooLarge, shown, "too large to keep a copy")
			}
			left -= n
			if top && sum != nil {
				*sum = hex.EncodeToString(h.Sum(nil))[:versionHexChars]
			}
			return os.Chtimes(dst, info.ModTime(), info.ModTime())
		case EntryDir:
			if err := os.Mkdir(dst, info.Mode().Perm()|undoDirPerm); err != nil {
				return err
			}
			d, err := r.r.Open(osPath(rel))
			if err != nil {
				return ioErr(shown, err)
			}
			list, err := d.ReadDir(-1)
			d.Close()
			if err != nil {
				return ioErr(shown, err)
			}
			sortEntries(list)
			for _, de := range list {
				if err := walk(path.Join(rel, de.Name()), filepath.Join(dst, de.Name()), false); err != nil {
					return err
				}
			}
			return os.Chtimes(dst, info.ModTime(), info.ModTime())
		}
		return errNotCopyable
	}
	return walk(rel, dst, true)
}

// saveCopy guarda en slot/data la copia de rel, si cabe (rec.Saved), o
// anota por qué no (rec.NotSaved). Si rel es un archivo, devuelve la versión
// de lo copiado. Un error de E/S o un secreto aborta.
func (w *Workspace) saveCopy(ctx context.Context, slot string, r *root, rel string, rec *UndoRecord) (string, error) {
	data := filepath.Join(slot, undoDataName)
	if rec.Bytes > w.maxUndoBytes {
		rec.NotSaved = NotSavedTooLarge
		return "", nil
	}
	var sum string
	err := w.copyOut(ctx, r, rel, data, w.maxUndoBytes, &sum)
	var e *Error
	switch {
	case err == nil:
		rec.Saved = true
		return sum, nil
	case errors.Is(err, errNotCopyable):
		rec.NotSaved = NotSavedSpecial
	case errors.As(err, &e) && e.Kind == KindTooLarge:
		rec.NotSaved = NotSavedTooLarge
	default:
		removeTree(data)
		return "", err
	}
	return "", removeTree(data)
}

// missingDirs devuelve las carpetas que faltan para crear rel (de la más
// externa a la más interna), sin crearlas.
func missingDirs(r *root, rel string) []string {
	var out []string
	for dir := path.Dir(rel); dir != "." && dir != "/"; dir = path.Dir(dir) {
		if _, err := r.r.Lstat(osPath(dir)); err == nil {
			break
		}
		out = append(out, dir)
	}
	slices.Reverse(out)
	return out
}

// trashOrRemove manda la entrada a la papelera del sistema o, si no hay o
// falla, la borra. Devuelve si fue a la papelera.
func (w *Workspace) trashOrRemove(ctx context.Context, r *root, rel string, isDir bool) (bool, error) {
	if w.trash != nil {
		if err := w.trash(ctx, filepath.Join(r.abs, osPath(rel))); err == nil {
			if _, lerr := r.r.Lstat(osPath(rel)); errors.Is(lerr, fs.ErrNotExist) {
				return true, nil
			}
		}
	}
	var err error
	if isDir {
		err = r.r.RemoveAll(osPath(rel))
	} else {
		err = r.r.Remove(osPath(rel))
	}
	return false, err
}

// PruneUndo borra las copias de deshacer de tareas más viejas que maxAge y,
// si el total pasa maxBytes, las más viejas primero. keep protege tareas
// (por ejemplo, las que siguen en curso). Devuelve cuántas borró.
func PruneUndo(dir string, maxAge time.Duration, maxBytes int64, now time.Time, keep func(runID string) bool) (int, error) {
	list, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	type runDir struct {
		name string
		at   time.Time
		size int64
	}
	var runs []runDir
	var total int64
	for _, de := range list {
		if !de.IsDir() || !undoIDPattern.MatchString(de.Name()) {
			continue
		}
		rd := runDir{name: de.Name()}
		filepath.WalkDir(filepath.Join(dir, de.Name()), func(_ string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if info, err := d.Info(); err == nil {
				if info.Mode().IsRegular() {
					rd.size += info.Size()
				}
				if d.Name() == undoRecordFile && info.ModTime().After(rd.at) {
					rd.at = info.ModTime()
				}
			}
			return nil
		})
		if rd.at.IsZero() {
			if info, err := de.Info(); err == nil {
				rd.at = info.ModTime()
			}
		}
		total += rd.size
		runs = append(runs, rd)
	}
	slices.SortFunc(runs, func(a, b runDir) int { return a.at.Compare(b.at) })
	removed := 0
	var errs []error
	for _, rd := range runs {
		old := now.Sub(rd.at) > maxAge
		if !old && total <= maxBytes {
			continue
		}
		if keep != nil && keep(rd.name) {
			continue
		}
		if err := removeTree(filepath.Join(dir, rd.name)); err != nil {
			errs = append(errs, err)
			continue
		}
		total -= rd.size
		removed++
	}
	return removed, errors.Join(errs...)
}

// removeTree borra una carpeta de copias aunque tenga carpetas sin permiso
// de escritura.
func removeTree(p string) error {
	if err := os.RemoveAll(p); err == nil {
		return nil
	}
	filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			os.Chmod(q, 0o700)
		}
		return nil
	})
	return os.RemoveAll(p)
}

package workspace

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Deshacer los cambios de una tarea (ADR-0028): se revierten en orden
// inverso, cada uno solo si lo que hay en disco es lo que dejó la tarea. Si
// algo cambió después (el usuario, otra tarea, un comando), el paso queda en
// conflicto y solo se pisa con force; lo pisado se copia junto a la acción y
// va a la papelera del sistema.

// UndoStep es una acción a deshacer, en el orden en que ocurrió.
type UndoStep struct {
	ActionID string
	Tool     string
	Path     string // lo que tocó, como lo vio el usuario (si no hay registro)
}

// Estados de un paso al deshacer.
const (
	UndoReady    = "ready"    // se puede revertir
	UndoConflict = "conflict" // cambió después de la tarea: solo con force
	UndoDone     = "done"     // ya está como antes (o el cambio no llegó a ocurrir)
	UndoLost     = "lost"     // no hay copia: no se puede revertir desde aquí
	UndoUndone   = "undone"   // resultado: revertido
	UndoFailed   = "failed"   // resultado: no se pudo
	UndoSkipped  = "skipped"  // resultado: no se intentó (se paró antes)
)

// Motivos de conflict y lost.
const (
	UndoChanged  = "changed"  // el archivo cambió después
	UndoMissing  = "missing"  // ya no está
	UndoOccupied = "occupied" // en su lugar hay otra cosa
	UndoNoCopy   = "no_copy"  // sin registro (tarea anterior o copias limpiadas)
)

// UndoItem es un paso de deshacer, para la vista.
type UndoItem struct {
	ActionID string `json:"action_id"`
	Op       string `json:"op"`
	Path     string `json:"path"`
	To       string `json:"to,omitempty"`
	Kind     string `json:"kind,omitempty"`
	State    string `json:"state"`
	Reason   string `json:"reason,omitempty"`
	InTrash  bool   `json:"in_trash,omitempty"`
	Error    string `json:"error,omitempty"`
}

// PlanUndo dice qué pasaría al deshacer los pasos (en el orden en que
// ocurrieron) sin cambiar nada. Devuelve los pasos en el orden en que se
// revierten (el inverso). Cada paso se evalúa como si los anteriores ya se
// hubieran revertido (con force si estaban en conflicto).
func (w *Workspace) PlanUndo(ctx context.Context, runID string, steps []UndoStep) ([]UndoItem, error) {
	v := &undoView{w: w, over: map[string]vstate{}}
	var out []UndoItem
	for i := len(steps) - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		it, rec, r := w.undoItem(runID, steps[i])
		if rec != nil {
			v.r = r
			it.State, it.Reason = v.check(rec)
			if it.State == UndoReady || it.State == UndoConflict {
				v.apply(rec)
			}
		}
		out = append(out, it)
	}
	return out, nil
}

// Undo revierte los pasos (en el orden en que ocurrieron) de atrás hacia
// delante. Sin force, para en el primer conflicto (lo que queda, "skipped").
// Devuelve el resultado de cada paso en el orden en que se revirtió.
func (w *Workspace) Undo(ctx context.Context, runID string, steps []UndoStep, force bool) ([]UndoItem, error) {
	var out []UndoItem
	stopped := false
	for i := len(steps) - 1; i >= 0; i-- {
		it, rec, r := w.undoItem(runID, steps[i])
		if rec == nil {
			out = append(out, it)
			continue
		}
		if stopped {
			it.State = UndoSkipped
			out = append(out, it)
			continue
		}
		if err := ctx.Err(); err != nil {
			return out, err
		}
		v := &undoView{w: w, r: r}
		state, reason := v.check(rec)
		it.Reason = reason
		switch {
		case state == UndoConflict && !force:
			it.State = UndoConflict
			stopped = true
		case state == UndoReady || state == UndoConflict:
			slot, _ := UndoSlot(w.undoDir, runID, it.ActionID)
			if err := w.revert(ctx, slot, r, rec, state == UndoConflict, reason); err != nil {
				it.State, it.Error = UndoFailed, err.Error()
				stopped = true
			} else {
				it.State = UndoUndone
				// Si se repite tras un corte, este paso ya está.
				os.WriteFile(filepath.Join(slot, undoMarkName), nil, 0o600)
			}
		default:
			it.State = state
		}
		out = append(out, it)
	}
	return out, nil
}

// undoItem lee el registro de un paso. Sin registro (o con uno de otra
// raíz), el paso queda "lost".
func (w *Workspace) undoItem(runID string, s UndoStep) (UndoItem, *UndoRecord, *root) {
	it := UndoItem{ActionID: s.ActionID, Op: opOfTool(s.Tool), Path: s.Path, State: UndoLost, Reason: UndoNoCopy}
	slot, err := UndoSlot(w.undoDir, runID, s.ActionID)
	if err != nil || w.undoDir == "" {
		return it, nil, nil
	}
	rec, err := ReadUndoRecord(slot)
	if err != nil || rec == nil {
		return it, nil, nil
	}
	it.Op, it.Path, it.To, it.Kind = rec.Op, rec.Path, rec.To, rec.Kind
	if _, err := os.Stat(filepath.Join(slot, undoMarkName)); err == nil {
		it.State, it.Reason = UndoDone, ""
		return it, nil, nil
	}
	var r *root
	for _, x := range w.roots {
		if x.name == rec.Root {
			r = x
		}
	}
	if r == nil {
		return it, nil, nil
	}
	if (rec.Op == UndoDelete || rec.Op == UndoPatch) && !rec.Saved {
		it.Reason, it.InTrash = rec.NotSaved, rec.Trashed
		if it.Reason == "" {
			it.Reason = UndoNoCopy
		}
		return it, nil, nil
	}
	it.State, it.Reason = "", ""
	return it, rec, r
}

func opOfTool(tool string) string {
	switch tool {
	case "delete_path":
		return UndoDelete
	case "move_path":
		return UndoMove
	}
	return UndoPatch
}

// --- vista de lo que habría en disco ---------------------------------------

// vstate es lo que habría en una ruta tras revertir los pasos posteriores
// (solo en PlanUndo).
type vstate struct {
	gone    bool
	alias   string // la ruta real donde está hoy ese contenido
	version string // versión conocida del archivo
	opaque  bool   // existe; contenido desconocido (carpeta restaurada)
}

// vfile es lo que la vista sabe de una ruta.
type vfile struct {
	exists  bool
	known   bool // version es la del contenido
	version string
	unknown bool // existe pero no se puede saber qué tiene: se supone bien
}

type undoView struct {
	w    *Workspace
	r    *root
	over map[string]vstate // nil = solo el disco (al deshacer de verdad)
}

func (v *undoView) physical(rel string) vfile {
	info, err := v.r.r.Lstat(osPath(rel))
	if err != nil {
		return vfile{}
	}
	f := vfile{exists: true}
	if !info.Mode().IsRegular() || info.Size() > MaxFileBytes {
		return f
	}
	data, err := v.r.r.ReadFile(osPath(rel))
	if err == nil {
		f.known, f.version = true, Version(data)
	}
	return f
}

func (v *undoView) state(s vstate) vfile {
	switch {
	case s.gone:
		return vfile{}
	case s.alias != "":
		return v.physical(s.alias)
	case s.version != "":
		return vfile{exists: true, known: true, version: s.version}
	}
	return vfile{exists: true, unknown: true}
}

// virtual devuelve el estado de rel en la vista, si alguna entrada lo cubre.
func (v *undoView) virtual(rel string) (vstate, bool) {
	if v.over == nil {
		return vstate{}, false
	}
	if s, ok := v.over[rel]; ok {
		return s, true
	}
	for p := path.Dir(rel); p != "." && p != "/"; p = path.Dir(p) {
		s, ok := v.over[p]
		if !ok {
			continue
		}
		switch {
		case s.gone:
			return vstate{gone: true}, true
		case s.alias != "":
			return vstate{alias: path.Join(s.alias, rel[len(p)+1:])}, true
		}
		return vstate{opaque: true}, true
	}
	return vstate{}, false
}

func (v *undoView) lookup(rel string) vfile {
	if s, ok := v.virtual(rel); ok {
		return v.state(s)
	}
	return v.physical(rel)
}

// sameTree dice si en rel (en disco, sin pasos revertidos encima) está lo
// que tiene la huella fp.
func (v *undoView) sameTree(rel, fp string) bool {
	if _, ok := v.virtual(rel); ok {
		return false
	}
	info, err := v.r.r.Lstat(osPath(rel))
	if err != nil {
		return false
	}
	tr, err := v.w.survey(context.Background(), target{root: v.r, rel: rel, info: info})
	return err == nil && tr.Fingerprint == fp
}

// check decide el estado de un paso con lo que hay (o habría) en disco.
func (v *undoView) check(rec *UndoRecord) (string, string) {
	switch rec.Op {
	case UndoPatch:
		cur := v.lookup(rec.Rel)
		switch {
		case !cur.exists:
			return UndoConflict, UndoMissing
		case cur.unknown || cur.known && cur.version == rec.After:
			return UndoReady, ""
		case cur.known && cur.version == rec.Before:
			return UndoDone, ""
		}
		return UndoConflict, UndoChanged
	case UndoCreate:
		cur := v.lookup(rec.Rel)
		switch {
		case !cur.exists:
			return UndoDone, ""
		case cur.unknown || cur.known && cur.version == rec.After:
			return UndoReady, ""
		}
		return UndoConflict, UndoChanged
	case UndoDelete:
		cur := v.lookup(rec.Rel)
		switch {
		case !cur.exists:
			return UndoReady, ""
		case rec.Kind == EntryFile && cur.known && rec.Before != "" && cur.version == rec.Before:
			return UndoDone, ""
		case rec.Kind != EntryFile && rec.Fingerprint != "" && v.sameTree(rec.Rel, rec.Fingerprint):
			return UndoDone, ""
		}
		return UndoConflict, UndoOccupied
	case UndoMove:
		to, from := v.lookup(rec.ToRel), v.lookup(rec.Rel)
		switch {
		case !to.exists && from.exists:
			return UndoDone, ""
		case !to.exists:
			return UndoLost, UndoMissing
		case from.exists:
			return UndoConflict, UndoOccupied
		}
		return UndoReady, ""
	}
	return UndoLost, UndoNoCopy
}

// apply anota en la vista el efecto de revertir rec.
func (v *undoView) apply(rec *UndoRecord) {
	switch rec.Op {
	case UndoPatch:
		v.over[rec.Rel] = vstate{version: rec.Before}
	case UndoCreate:
		v.over[rec.Rel] = vstate{gone: true}
	case UndoDelete:
		v.dropUnder(rec.Rel)
		if rec.Kind == EntryFile && rec.Before != "" {
			v.over[rec.Rel] = vstate{version: rec.Before}
		} else {
			v.over[rec.Rel] = vstate{opaque: true}
		}
	case UndoMove:
		moved, ok := v.virtual(rec.ToRel)
		if !ok {
			moved = vstate{alias: rec.ToRel}
		}
		v.dropUnder(rec.Rel)
		prefix := rec.ToRel + "/"
		for k, s := range v.over {
			if strings.HasPrefix(k, prefix) {
				delete(v.over, k)
				v.over[rec.Rel+"/"+k[len(prefix):]] = s
			}
		}
		v.over[rec.Rel] = moved
		v.over[rec.ToRel] = vstate{gone: true}
	}
}

func (v *undoView) dropUnder(rel string) {
	prefix := rel + "/"
	for k := range v.over {
		if strings.HasPrefix(k, prefix) {
			delete(v.over, k)
		}
	}
}

// --- revertir ----------------------------------------------------------------

// revert deshace un paso ya comprobado. conflict: pisar lo que haya
// (guardando una copia y mandándolo a la papelera).
func (w *Workspace) revert(ctx context.Context, slot string, r *root, rec *UndoRecord, conflict bool, reason string) error {
	if err := w.undoTarget(r, rec.Rel); err != nil {
		return err
	}
	switch rec.Op {
	case UndoPatch:
		data, perm, err := backupFile(slot, rec)
		if err != nil {
			return err
		}
		create := false
		if conflict {
			if reason == UndoChanged {
				if err := w.discard(ctx, slot, r, rec.Rel); err != nil {
					return err
				}
			}
			create = true
		}
		if create {
			if err := r.r.MkdirAll(osPath(path.Dir(rec.Rel)), newDirPerm); err != nil {
				return ioErr(rec.Path, err)
			}
		}
		check := func() error {
			if create {
				return nil
			}
			if f := (&undoView{w: w, r: r}).physical(rec.Rel); !f.known || f.version != rec.After {
				return errf(KindConflict, rec.Path, "changed while undoing")
			}
			return nil
		}
		return writeAtomic(r.r, rec.Rel, data, perm, create, check, rec.Path)
	case UndoCreate:
		if conflict {
			if err := w.discard(ctx, slot, r, rec.Rel); err != nil {
				return err
			}
		} else if err := r.r.Remove(osPath(rec.Rel)); err != nil {
			return ioErr(rec.Path, err)
		}
		removeEmptyDirs(r, rec.CreatedDirs)
		return nil
	case UndoDelete:
		if conflict {
			if err := w.discard(ctx, slot, r, rec.Rel); err != nil {
				return err
			}
		}
		return w.restore(ctx, filepath.Join(slot, undoDataName), r, rec.Rel, rec.Path)
	case UndoMove:
		if err := w.undoTarget(r, rec.ToRel); err != nil {
			return err
		}
		if conflict {
			if err := w.discard(ctx, slot, r, rec.Rel); err != nil {
				return err
			}
		}
		if dir := path.Dir(rec.Rel); dir != "." {
			if err := r.r.MkdirAll(osPath(dir), newDirPerm); err != nil {
				return ioErr(rec.Path, err)
			}
		}
		if _, err := r.r.Lstat(osPath(rec.Rel)); err == nil {
			return errf(KindConflict, rec.Path, "was created while undoing")
		}
		if err := r.r.Rename(osPath(rec.ToRel), osPath(rec.Rel)); err != nil {
			return ioErr(rec.To, err)
		}
		removeEmptyDirs(r, rec.CreatedDirs)
		return nil
	}
	return errf(KindInvalid, rec.Path, "unknown change")
}

// undoTarget aplica a una ruta que se va a escribir al deshacer las reglas de
// las herramientas: ni la raíz, ni secretos, ni datos de git, y la carpeta
// que la contiene (si existe) sigue siendo la misma ruta real.
func (w *Workspace) undoTarget(r *root, rel string) error {
	shown := w.display(r, rel)
	switch {
	case rel == "" || rel == ".":
		return errf(KindInvalid, shown, "is the project root")
	case w.secret(r, rel):
		return errf(KindSecret, shown, "excluded by the secrets list")
	case gitData(rel):
		return errf(KindSecret, shown, "is git's own data")
	}
	dir := path.Dir(rel)
	if dir == "." {
		return nil
	}
	pt, err := w.resolve(r, dir)
	switch {
	case isNotFound(err):
		return nil
	case err != nil:
		return err
	case pt.rel != dir || !pt.info.IsDir():
		return errf(KindConflict, shown, "its folder now refers to something else")
	}
	return nil
}

// backupFile lee la copia de un archivo parcheado y comprueba que sea la
// versión anterior.
func backupFile(slot string, rec *UndoRecord) ([]byte, fs.FileMode, error) {
	p := filepath.Join(slot, undoDataName)
	info, err := os.Lstat(p)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxFileBytes {
		return nil, 0, errf(KindNotFound, rec.Path, "the saved copy is missing")
	}
	data, err := os.ReadFile(p)
	if err != nil || Version(data) != rec.Before {
		return nil, 0, errf(KindConflict, rec.Path, "the saved copy is damaged")
	}
	return data, info.Mode().Perm(), nil
}

// discard aparta lo que hay en rel antes de pisarlo: una copia junto a la
// acción (si cabe) y la papelera del sistema. Si no se puede ni copiar ni
// mandar a la papelera, no se pisa.
func (w *Workspace) discard(ctx context.Context, slot string, r *root, rel string) error {
	shown := w.display(r, rel)
	info, err := r.r.Lstat(osPath(rel))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ioErr(shown, err)
	}
	keep := filepath.Join(slot, undoKeepName)
	if err := removeTree(keep); err != nil {
		return ioErr(shown, err)
	}
	copied := false
	if err := w.copyOut(ctx, r, rel, keep, w.maxUndoBytes, nil); err == nil {
		copied = true
	} else {
		removeTree(keep)
		var e *Error
		if errors.As(err, &e) && e.Kind == KindSecret {
			return err
		}
	}
	if !copied {
		if w.trash == nil {
			return errf(KindTooLarge, shown, "is too large to keep a copy before replacing it; move it away by hand and undo again")
		}
		if err := w.trash(ctx, filepath.Join(r.abs, osPath(rel))); err != nil {
			return errf(KindIO, shown, "could not be moved to the trash before replacing it")
		}
		return nil
	}
	if _, err := w.trashOrRemove(ctx, r, rel, info.IsDir()); err != nil {
		return ioErr(shown, err)
	}
	return nil
}

// restore copia la copia guardada src (archivo, enlace o carpeta) a rel, que
// no debe existir: primero a un nombre temporal en la misma carpeta y luego,
// de una vez, a su sitio.
func (w *Workspace) restore(ctx context.Context, src string, r *root, rel, shown string) error {
	if _, err := os.Lstat(src); err != nil {
		return errf(KindNotFound, shown, "the saved copy is missing")
	}
	dir := path.Dir(rel)
	if dir != "." {
		if err := r.r.MkdirAll(osPath(dir), newDirPerm); err != nil {
			return ioErr(shown, err)
		}
	}
	suffix := make([]byte, tempSuffixBytes)
	rand.Read(suffix)
	tmp := path.Join(dir, restorePrefix+hex.EncodeToString(suffix))
	if err := w.copyIn(ctx, src, r, tmp); err != nil {
		r.r.RemoveAll(osPath(tmp))
		return err
	}
	if _, err := r.r.Lstat(osPath(rel)); err == nil {
		r.r.RemoveAll(osPath(tmp))
		return errf(KindConflict, shown, "was created while undoing")
	}
	if err := r.r.Rename(osPath(tmp), osPath(rel)); err != nil {
		r.r.RemoveAll(osPath(tmp))
		return ioErr(shown, err)
	}
	syncDir(r.r, dir)
	return nil
}

// copyIn copia src (fuera de la raíz) a rel dentro de la raíz, sin seguir
// symlinks, con permisos y fechas.
func (w *Workspace) copyIn(ctx context.Context, src string, r *root, rel string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	shown := w.display(r, rel)
	info, err := os.Lstat(src)
	if err != nil {
		return errf(KindNotFound, shown, "the saved copy is missing")
	}
	switch entryKind(info.Mode()) {
	case EntrySymlink:
		link, err := os.Readlink(src)
		if err != nil {
			return ioErr(shown, err)
		}
		if err := r.r.Symlink(link, osPath(rel)); err != nil {
			return ioErr(shown, err)
		}
		return nil
	case EntryFile:
		in, err := os.Open(src)
		if err != nil {
			return ioErr(shown, err)
		}
		defer in.Close()
		out, err := r.r.OpenFile(osPath(rel), os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
		if err != nil {
			return ioErr(shown, err)
		}
		_, err = io.Copy(out, in)
		if err == nil {
			err = out.Chmod(info.Mode().Perm())
		}
		if err == nil {
			err = out.Sync()
		}
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return ioErr(shown, err)
		}
		r.r.Chtimes(osPath(rel), info.ModTime(), info.ModTime())
		return nil
	case EntryDir:
		if err := r.r.Mkdir(osPath(rel), info.Mode().Perm()|0o700); err != nil {
			return ioErr(shown, err)
		}
		list, err := os.ReadDir(src)
		if err != nil {
			return ioErr(shown, err)
		}
		for _, de := range list {
			if err := w.copyIn(ctx, filepath.Join(src, de.Name()), r, path.Join(rel, de.Name())); err != nil {
				return err
			}
		}
		r.r.Chtimes(osPath(rel), info.ModTime(), info.ModTime())
		return nil
	}
	return errf(KindNotRegular, shown, "the saved copy has a special file")
}

// removeEmptyDirs quita las carpetas que creó un cambio, de la más interna a
// la más externa, si quedaron vacías.
func removeEmptyDirs(r *root, dirs []string) {
	for i := len(dirs) - 1; i >= 0; i-- {
		if r.r.Remove(osPath(dirs[i])) != nil {
			return
		}
	}
}

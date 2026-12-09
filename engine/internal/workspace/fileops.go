package workspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// delete_path y move_path (ADR-0021), en dos pasos como apply_patch:
//
//  1. ProposeDelete / ProposeMove resuelven las rutas, recorren lo afectado
//     (sin seguir symlinks) y devuelven un plan con su efecto: qué se borra o
//     se mueve, cuántos archivos y carpetas, y una huella del contenido. No
//     cambian nada.
//  2. Delete / Move, ya aprobado el plan, vuelven a resolver y a recorrer: si
//     la huella cambió (alguien añadió, borró o cambió algo), no hacen nada y
//     piden proponer otra vez. Así se borra o se mueve exactamente lo que el
//     usuario vio.
//
// Reglas: nunca la raíz, nunca algo que la lista de secretos excluya (ni
// carpetas que lo contengan), nunca los datos de git (.git); el último
// componente no se sigue si es un symlink: se borra o se mueve el enlace,
// no su destino. Toda E/S pasa por os.Root.

// Límites de delete_path y move_path.
const (
	MaxOpEntries    = 10000 // entradas recorridas al borrar o mover una carpeta
	MaxShownEntries = 40    // entradas listadas en el plan para el usuario
)

// Tipos de entrada de un plan.
const (
	EntryFile    = "file"
	EntryDir     = "dir"
	EntrySymlink = "symlink"
	EntryOther   = "other" // FIFO, socket, dispositivo
)

// DeleteArgs son los argumentos de delete_path.
type DeleteArgs struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive"`
}

// Tree resume lo que afecta una operación: la entrada y, si es carpeta, todo
// lo que contiene.
type Tree struct {
	Kind  string `json:"kind"`  // EntryFile, EntryDir, EntrySymlink o EntryOther
	Files int    `json:"files"` // archivos (y enlaces y otros) dentro, o 1
	Dirs  int    `json:"dirs"`  // subcarpetas dentro (sin contar la entrada)
	Bytes int64  `json:"bytes"` // tamaño de los archivos regulares
	// Entries son las primeras rutas de dentro (relativas a la entrada, las
	// carpetas con "/" final), para mostrar al usuario. More cuenta el resto.
	Entries []string `json:"entries,omitempty"`
	More    int      `json:"more,omitempty"`
	// Link es el destino de un symlink, tal como está escrito.
	Link        string `json:"link,omitempty"`
	Fingerprint string `json:"fingerprint"`
}

// DeletePlan es un borrado validado, listo para aprobar.
type DeletePlan struct {
	Root string `json:"root"`
	Path string `json:"path"` // como la ve el modelo
	Rel  string `json:"rel"`  // ruta real dentro de la raíz
	Tree
}

// MoveArgs son los argumentos de move_path.
type MoveArgs struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// MovePlan es un movimiento o cambio de nombre validado, listo para aprobar.
type MovePlan struct {
	Root    string `json:"root"`
	From    string `json:"from"`
	FromRel string `json:"from_rel"`
	To      string `json:"to"`
	ToRel   string `json:"to_rel"`
	// CaseOnly: solo cambian mayúsculas y minúsculas en un disco que no las
	// distingue (el destino "existe" porque es el mismo archivo).
	CaseOnly bool `json:"case_only,omitempty"`
	Tree
}

// entry resuelve una ruta sin seguir su último componente: la carpeta que la
// contiene se resuelve como cualquier ruta (symlinks dentro de la raíz) y la
// entrada se examina con Lstat. Rechaza la raíz, los secretos (pedidos o
// reales) y los datos de git.
func (w *Workspace) entry(p string) (*root, target, error) {
	r, rel, err := w.locate(p)
	if err != nil {
		return nil, target{}, err
	}
	if r == nil || rel == "." {
		return nil, target{}, errf(KindInvalid, p, "is the project root; name something inside it")
	}
	if r.only != "" {
		return nil, target{}, errAttachedOp(r)
	}
	if w.secret(r, rel) {
		return nil, target{}, errf(KindSecret, w.display(r, rel), "excluded by the secrets list")
	}
	pt, err := w.resolve(r, path.Dir(rel))
	if err != nil {
		return nil, target{}, err
	}
	if !pt.info.IsDir() {
		return nil, target{}, errf(KindNotDir, w.display(r, pt.rel), "is not a directory")
	}
	real := path.Join(pt.rel, path.Base(rel))
	shown := w.display(r, real)
	if w.secret(r, real) {
		return nil, target{}, errf(KindSecret, shown, "excluded by the secrets list")
	}
	if gitData(real) {
		return nil, target{}, errf(KindSecret, shown, "is git's own data; use git commands with run_command instead")
	}
	info, err := r.r.Lstat(osPath(real))
	if err != nil {
		return nil, target{}, ioErr(shown, err)
	}
	return r, target{root: r, rel: real, info: info}, nil
}

// gitData indica si rel es .git o está dentro de una carpeta .git.
func gitData(rel string) bool {
	for _, part := range splitPath(strings.ToLower(rel)) {
		if part == ".git" {
			return true
		}
	}
	return false
}

func entryKind(m fs.FileMode) string {
	switch {
	case m.IsDir():
		return EntryDir
	case m&fs.ModeSymlink != 0:
		return EntrySymlink
	case m.IsRegular():
		return EntryFile
	}
	return EntryOther
}

// survey recorre la entrada t (sin seguir symlinks) y resume lo que contiene.
// Falla si dentro hay un secreto o demasiadas entradas. La huella cubre
// nombres, tipos, tamaños y fechas de los archivos y destinos de los enlaces;
// no las fechas de las carpetas, que cambian al moverlas.
func (w *Workspace) survey(ctx context.Context, t target) (Tree, error) {
	shown := w.display(t.root, t.rel)
	tr := Tree{Kind: entryKind(t.info.Mode())}
	h := sha256.New()
	add := func(rel string, info fs.FileInfo) error {
		kind := entryKind(info.Mode())
		fmt.Fprintf(h, "%s\x00%s\x00", rel, kind)
		switch kind {
		case EntryFile:
			fmt.Fprintf(h, "%d\x00%d\x00%o\x00", info.Size(), info.ModTime().UnixNano(), info.Mode().Perm())
			tr.Bytes += info.Size()
		case EntrySymlink:
			full := path.Join(t.rel, rel)
			if rel == "" {
				full = t.rel
			}
			link, err := t.root.r.Readlink(osPath(full))
			if err != nil {
				return ioErr(w.display(t.root, full), err)
			}
			fmt.Fprintf(h, "%s\x00", link)
			if rel == "" {
				// El panel y la IA ven barras normales en cualquier sistema.
				tr.Link = filepath.ToSlash(link)
			}
		}
		if rel == "" {
			if kind != EntryDir {
				tr.Files = 1
			}
			return nil
		}
		if kind == EntryDir {
			tr.Dirs++
			rel += "/"
		} else {
			tr.Files++
		}
		if len(tr.Entries) < MaxShownEntries {
			tr.Entries = append(tr.Entries, rel)
		} else {
			tr.More++
		}
		return nil
	}
	if err := add("", t.info); err != nil {
		return Tree{}, err
	}
	if tr.Kind != EntryDir {
		tr.Fingerprint = hex.EncodeToString(h.Sum(nil))[:versionHexChars]
		return tr, nil
	}
	seen := 0
	var walk func(rel string) error
	walk = func(rel string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		full := path.Join(t.rel, rel)
		f, err := t.root.r.Open(osPath(full))
		if err != nil {
			return ioErr(w.display(t.root, full), err)
		}
		list, err := f.ReadDir(-1)
		f.Close()
		if err != nil {
			return ioErr(w.display(t.root, full), err)
		}
		sortEntries(list)
		for _, de := range list {
			seen++
			if seen > MaxOpEntries {
				return errf(KindTooLarge, shown, "contains more than %d entries; use run_command for this", MaxOpEntries)
			}
			child := path.Join(rel, de.Name())
			childFull := path.Join(t.rel, child)
			if w.secret(t.root, childFull) {
				return errf(KindSecret, shown, "contains %s, which is excluded by the secrets list; ask the user to handle it", w.display(t.root, childFull))
			}
			info, err := de.Info()
			if err != nil {
				return ioErr(w.display(t.root, childFull), err)
			}
			if err := add(child, info); err != nil {
				return err
			}
			if info.IsDir() {
				if err := walk(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := walk(""); err != nil {
		return Tree{}, err
	}
	tr.Fingerprint = hex.EncodeToString(h.Sum(nil))[:versionHexChars]
	return tr, nil
}

func sortEntries(list []fs.DirEntry) {
	slices.SortFunc(list, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
}

// ProposeDelete valida un borrado y describe su efecto sin cambiar nada.
func (w *Workspace) ProposeDelete(ctx context.Context, a DeleteArgs) (*DeletePlan, error) {
	r, t, err := w.entry(a.Path)
	if err != nil {
		return nil, err
	}
	tr, err := w.survey(ctx, t)
	if err != nil {
		return nil, err
	}
	shown := w.display(r, t.rel)
	if tr.Kind == EntryDir && !a.Recursive && tr.Files+tr.Dirs > 0 {
		return nil, errf(KindInvalid, shown, "is a folder with %s inside; to delete it and everything in it, call again with recursive true", countText(tr))
	}
	return &DeletePlan{Root: r.name, Path: shown, Rel: t.rel, Tree: tr}, nil
}

// current vuelve a resolver la entrada de un plan y comprueba que sigue siendo
// la misma (misma ruta real y misma huella).
func (w *Workspace) current(ctx context.Context, rootName, shown, rel, fingerprint string) (*root, target, error) {
	r, t, err := w.entry(shown)
	if err != nil {
		return nil, target{}, err
	}
	if r.name != rootName || t.rel != rel {
		return nil, target{}, errf(KindConflict, shown, "now refers to something else; propose the action again")
	}
	tr, err := w.survey(ctx, t)
	if err != nil {
		return nil, target{}, err
	}
	if tr.Fingerprint != fingerprint {
		return nil, target{}, errf(KindConflict, shown, "changed after the action was proposed; check it and propose the action again")
	}
	return r, t, nil
}

// Delete borra lo que dice un plan aprobado, si nada cambió desde la
// propuesta.
func (w *Workspace) Delete(ctx context.Context, p *DeletePlan) (tools.Output, error) {
	r, t, err := w.current(ctx, p.Root, p.Path, p.Rel, p.Fingerprint)
	if err != nil {
		return tools.Output{}, err
	}
	if err := ctx.Err(); err != nil {
		return tools.Output{}, err
	}
	slot := w.undoSlot(ctx)
	var rec *UndoRecord
	if slot != "" {
		rec = &UndoRecord{Op: UndoDelete, Root: r.name, Path: p.Path, Rel: t.rel, Kind: p.Kind, Bytes: p.Bytes,
			Fingerprint: p.Fingerprint, At: time.Now()}
		if err := beginUndo(slot); err != nil {
			return tools.Output{}, undoErr(p.Path, err)
		}
		sum, err := w.saveCopy(ctx, slot, r, t.rel, rec)
		if err != nil {
			return tools.Output{}, undoErr(p.Path, err)
		}
		if rec.Kind == EntryFile {
			rec.Before = sum
		}
		if err := writeUndoRecord(slot, rec); err != nil {
			return tools.Output{}, undoErr(p.Path, err)
		}
	}
	trashed, err := w.trashOrRemove(ctx, r, t.rel, t.info.IsDir())
	if err != nil {
		return tools.Output{}, ioErr(p.Path, err)
	}
	syncDir(r.r, path.Dir(t.rel))
	where := ""
	if trashed {
		where = " It went to the system trash."
		if rec != nil {
			rec.Trashed = true
			writeUndoRecord(slot, rec) // si falla, deshacer usa igual la copia
		}
	}
	return tools.Output{Text: fmt.Sprintf("Deleted %s %s%s.%s\n", kindNoun(p.Kind), p.Path, detail(p.Tree), where)}, nil
}

// DeleteStatus dice, tras un corte, si el borrado ocurrió.
func (w *Workspace) DeleteStatus(ctx context.Context, p *DeletePlan) (tools.EffectState, error) {
	return w.presence(ctx, p.Root, p.Path, p.Rel, p.Fingerprint)
}

// presence compara el estado actual de una entrada con el de su plan: si
// existe igual, el efecto no ocurrió; si ya no existe, ocurrió; si cambió,
// no se sabe.
func (w *Workspace) presence(ctx context.Context, rootName, shown, rel, fingerprint string) (tools.EffectState, error) {
	_, _, err := w.current(ctx, rootName, shown, rel, fingerprint)
	switch {
	case err == nil:
		return tools.EffectNotApplied, nil
	case isNotFound(err):
		return tools.EffectApplied, nil
	case ctx.Err() != nil:
		return "", ctx.Err()
	}
	return tools.EffectUnknown, nil
}

// ProposeMove valida un movimiento o cambio de nombre sin cambiar nada. El
// destino es la ruta final completa y no puede existir.
func (w *Workspace) ProposeMove(ctx context.Context, a MoveArgs) (*MovePlan, error) {
	r, from, err := w.entry(a.From)
	if err != nil {
		return nil, err
	}
	tr, err := w.survey(ctx, from)
	if err != nil {
		return nil, err
	}
	fromShown := w.display(r, from.rel)
	to, caseOnly, err := w.moveTarget(r, from, a.To)
	if err != nil {
		return nil, err
	}
	return &MovePlan{Root: r.name, From: fromShown, FromRel: from.rel, To: w.display(r, to), ToRel: to, CaseOnly: caseOnly, Tree: tr}, nil
}

// moveTarget resuelve el destino de un movimiento: misma raíz, no existe (o
// es el mismo archivo con otras mayúsculas), no es secreto ni de git, y no
// queda dentro de la carpeta que se mueve.
func (w *Workspace) moveTarget(r *root, from target, to string) (string, bool, error) {
	tr, rel, err := w.locate(to)
	if err != nil {
		return "", false, err
	}
	if tr == nil || rel == "." {
		return "", false, errf(KindInvalid, to, "is the project root; give the full new path, including the name")
	}
	if tr.only != "" {
		return "", false, errAttachedOp(tr)
	}
	if tr != r {
		return "", false, errf(KindInvalid, to, "is in another root; moving between roots is not supported")
	}
	if w.secret(r, rel) {
		return "", false, errf(KindSecret, w.display(r, rel), "excluded by the secrets list")
	}
	pt, exists, err := w.resolveForWrite(r, path.Dir(rel))
	if err != nil {
		return "", false, err
	}
	if exists && !pt.info.IsDir() {
		return "", false, errf(KindNotDir, w.display(r, pt.rel), "is not a directory")
	}
	real := path.Join(pt.rel, path.Base(rel))
	shown := w.display(r, real)
	if w.secret(r, real) {
		return "", false, errf(KindSecret, shown, "excluded by the secrets list")
	}
	if gitData(real) {
		return "", false, errf(KindSecret, shown, "is inside git's own data; use git commands with run_command instead")
	}
	if real == from.rel {
		return "", false, errf(KindInvalid, shown, "is the same path; nothing to move")
	}
	if from.info.IsDir() && strings.HasPrefix(real+"/", from.rel+"/") {
		return "", false, errf(KindInvalid, shown, "is inside the folder being moved")
	}
	caseOnly := false
	if info, err := r.r.Lstat(osPath(real)); err == nil {
		if !os.SameFile(info, from.info) {
			return "", false, errf(KindExists, shown, "already exists; choose another name, or delete it first with delete_path")
		}
		caseOnly = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", false, ioErr(shown, err)
	}
	return real, caseOnly, nil
}

// Move mueve lo que dice un plan aprobado, si nada cambió desde la propuesta
// y el destino sigue libre.
func (w *Workspace) Move(ctx context.Context, p *MovePlan) (tools.Output, error) {
	r, from, err := w.current(ctx, p.Root, p.From, p.FromRel, p.Fingerprint)
	if err != nil {
		return tools.Output{}, err
	}
	to, caseOnly, err := w.moveTarget(r, from, p.To)
	if err != nil {
		var e *Error
		if errors.As(err, &e) && e.Kind == KindExists {
			return tools.Output{}, errf(KindConflict, p.To, "was created after the move was proposed; check it and propose the move again")
		}
		return tools.Output{}, err
	}
	if to != p.ToRel || caseOnly != p.CaseOnly {
		return tools.Output{}, errf(KindConflict, p.To, "now refers to something else; propose the move again")
	}
	if err := ctx.Err(); err != nil {
		return tools.Output{}, err
	}
	if slot := w.undoSlot(ctx); slot != "" {
		rec := &UndoRecord{Op: UndoMove, Root: r.name, Path: p.From, Rel: from.rel, To: p.To, ToRel: to, Kind: p.Kind, Bytes: p.Bytes,
			CreatedDirs: missingDirs(r, to), At: time.Now()}
		err := beginUndo(slot)
		if err == nil {
			err = writeUndoRecord(slot, rec)
		}
		if err != nil {
			return tools.Output{}, undoErr(p.From, err)
		}
	}
	if dir := path.Dir(to); dir != "." {
		if err := r.r.MkdirAll(osPath(dir), newDirPerm); err != nil {
			return tools.Output{}, ioErr(w.display(r, dir), err)
		}
	}
	if err := r.r.Rename(osPath(from.rel), osPath(to)); err != nil {
		if crossDevice(err) {
			return tools.Output{}, errf(KindIO, p.From, "cannot be moved to another disk with move_path; use run_command (mv) instead")
		}
		return tools.Output{}, ioErr(p.From, err)
	}
	syncDir(r.r, path.Dir(from.rel))
	syncDir(r.r, path.Dir(to))
	note := ""
	if p.Kind == EntryFile {
		note = " The content did not change: its version for apply_patch is the same."
	}
	return tools.Output{Text: fmt.Sprintf("Moved %s %s to %s%s.%s\n", kindNoun(p.Kind), p.From, p.To, detail(p.Tree), note)}, nil
}

// MoveStatus dice, tras un corte, si el movimiento ocurrió: origen igual y
// destino libre = no ocurrió; origen ausente y destino presente = ocurrió.
func (w *Workspace) MoveStatus(ctx context.Context, p *MovePlan) (tools.EffectState, error) {
	if p.CaseOnly {
		return tools.EffectUnknown, nil
	}
	src, err := w.presence(ctx, p.Root, p.From, p.FromRel, p.Fingerprint)
	if err != nil {
		return "", err
	}
	r, rel, err := w.locate(p.To)
	if err != nil || r == nil {
		return tools.EffectUnknown, nil
	}
	_, lerr := r.r.Lstat(osPath(rel))
	dst := lerr == nil
	switch {
	case src == tools.EffectNotApplied && errors.Is(lerr, fs.ErrNotExist):
		return tools.EffectNotApplied, nil
	case src == tools.EffectApplied && dst:
		return tools.EffectApplied, nil
	}
	return tools.EffectUnknown, nil
}

func kindNoun(kind string) string {
	switch kind {
	case EntryDir:
		return "folder"
	case EntrySymlink:
		return "symbolic link"
	case EntryFile:
		return "file"
	}
	return "special file"
}

// countText describe el contenido de una carpeta: "3 files and 1 folder".
func countText(t Tree) string {
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	return plural(t.Files, "file", "files") + " and " + plural(t.Dirs, "folder", "folders")
}

// detail es lo que se añade al nombre en el resultado: tamaño o contenido.
func detail(t Tree) string {
	switch t.Kind {
	case EntryDir:
		return " (" + countText(t) + ", " + humanBytes(t.Bytes) + ")"
	case EntryFile:
		return " (" + humanBytes(t.Bytes) + ")"
	}
	return ""
}

func humanBytes(n int64) string {
	switch {
	case n < 1<<10:
		return fmt.Sprintf("%d bytes", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	case n < 1<<30:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
}

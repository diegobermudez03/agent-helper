package workspace

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/diff"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Escritura con apply_patch, en tres pasos separados:
//
//  1. ProposePatch valida el parche contra el archivo actual y su versión
//     base, calcula el contenido nuevo y el diff. No escribe nada.
//  2. Alguien aprueba la Proposal (el usuario, vía ApproveFunc o el bucle de
//     ejecución). Una Proposal es serializable para persistirla mientras
//     espera.
//  3. ApplyPatch vuelve a resolver la ruta, comprueba que el archivo sigue en
//     la versión base y escribe de forma atómica: archivo temporal en la misma
//     carpeta, fsync y rename, todo a través de os.Root.
//
// Límite conocido: entre la última comprobación y el rename otro proceso
// podría escribir el archivo; esa ventana es de microsegundos y el rename
// nunca deja un archivo a medio escribir.

// Límites de apply_patch.
const (
	MaxPatchEdits       = 20        // bloques old_text/new_text por llamada
	MaxEditChars        = 64 << 10  // caracteres por old_text, new_text o content
	MaxPatchOutputBytes = 16 << 10  // diff devuelto al modelo
	versionHexChars     = 16        // 64 bits de SHA-256
	newFileVersion      = "new"     // base_version para crear un archivo
	tempSuffixBytes     = 6         // bytes aleatorios en el nombre temporal
	newFilePerm         = 0o644     // permisos de un archivo nuevo (antes de umask)
	newDirPerm          = 0o755     // permisos de carpetas creadas
	maxMatchesReported  = 10        // coincidencias que se cuentan al rechazar
	tempPrefix          = ".agent-" // prefijo del archivo temporal
)

// Version identifica el contenido de un archivo: los primeros 16 caracteres
// hexadecimales de su SHA-256. read_file la muestra y apply_patch la exige.
func Version(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])[:versionHexChars]
}

// Edit reemplaza OldText, que debe aparecer exactamente una vez, por NewText.
type Edit struct {
	OldText string `json:"old_text"`
	NewText string `json:"new_text"`
}

// PatchArgs son los argumentos de apply_patch. Para modificar un archivo:
// BaseVersion es la versión que mostró read_file y Edits los reemplazos. Para
// crearlo: BaseVersion "new" y Content. Files cambia varios archivos en una
// sola propuesta (TASK-053): o Path, o Files, nunca los dos.
type PatchArgs struct {
	Path        string      `json:"path,omitempty"`
	BaseVersion string      `json:"base_version,omitempty"`
	Edits       []Edit      `json:"edits,omitempty"`
	Content     *string     `json:"content,omitempty"`
	Files       []FilePatch `json:"files,omitempty"`
}

// FilePatch es un archivo de un parche de varios archivos, con los mismos
// campos que un parche de uno.
type FilePatch struct {
	Path        string  `json:"path"`
	BaseVersion string  `json:"base_version"`
	Edits       []Edit  `json:"edits,omitempty"`
	Content     *string `json:"content,omitempty"`
}

// Límites de un parche de varios archivos.
const (
	MaxPatchFiles    = 20       // archivos por llamada
	MaxPatchSetBytes = 16 << 20 // contenido nuevo sumado de todos
)

// Proposal es un parche validado y listo para aprobar. Contiene todo lo
// necesario para aplicarlo después, incluso tras reiniciar el motor. Un
// parche de varios archivos es una Proposal con Files (una por archivo, en
// orden) y Stats sumadas; sus demás campos van vacíos. Parts da siempre la
// lista de archivos.
type Proposal struct {
	Root        string     `json:"root"`         // nombre de la raíz
	Path        string     `json:"path"`         // ruta como la ve el modelo
	Rel         string     `json:"rel"`          // ruta real dentro de la raíz
	Create      bool       `json:"create"`       // archivo nuevo
	BaseVersion string     `json:"base_version"` // "new" si Create
	NewVersion  string     `json:"new_version"`
	NewContent  []byte     `json:"new_content"`
	Diff        string     `json:"diff"` // unificado, completo, para la UI
	Stats       diff.Stats `json:"stats"`
	// Files: los archivos de un parche de varios (TASK-053).
	Files []*Proposal `json:"files,omitempty"`
}

// Parts son los archivos de la propuesta: los de Files o ella misma.
func (p *Proposal) Parts() []*Proposal {
	if len(p.Files) > 0 {
		return p.Files
	}
	return []*Proposal{p}
}

// Multi indica un parche de varios archivos.
func (p *Proposal) Multi() bool { return len(p.Files) > 0 }

// Label nombra lo que cambia: la ruta, o "N files (a, b, …)".
func (p *Proposal) Label() string {
	if !p.Multi() {
		return p.Path
	}
	names := make([]string, 0, 3)
	for i, f := range p.Files {
		if i == 3 {
			names = append(names, "…")
			break
		}
		names = append(names, f.Path)
	}
	return fmt.Sprintf("%d files (%s)", len(p.Files), strings.Join(names, ", "))
}

// ApproveFunc decide si se aplica una propuesta. Devuelve false si el usuario
// la rechaza; un error aborta la llamada sin escribir.
type ApproveFunc func(ctx context.Context, p *Proposal) (bool, error)

// ProposePatch valida el parche y calcula el resultado sin escribir nada.
// Con Files valida todos los archivos: si uno falla, no hay propuesta.
func (w *Workspace) ProposePatch(ctx context.Context, a PatchArgs) (*Proposal, error) {
	if len(a.Files) == 0 {
		if strings.TrimSpace(a.Path) == "" {
			return nil, errf(KindInvalid, "", `apply_patch needs "path" (one file) or "files" (several)`)
		}
		if strings.TrimSpace(a.BaseVersion) == "" {
			return nil, errf(KindInvalid, a.Path, `base_version is missing: use the version shown by read_files, or "new" to create the file`)
		}
		return w.proposeFile(ctx, FilePatch{Path: a.Path, BaseVersion: a.BaseVersion, Edits: a.Edits, Content: a.Content})
	}
	if a.Path != "" || a.BaseVersion != "" || len(a.Edits) > 0 || a.Content != nil {
		return nil, errf(KindInvalid, "", `send either "path" with its fields (one file) or "files" (several), not both`)
	}
	if len(a.Files) > MaxPatchFiles {
		return nil, errf(KindInvalid, "", "files has %d entries; the limit is %d per call", len(a.Files), MaxPatchFiles)
	}
	set := &Proposal{}
	seen := map[string]string{}
	total := 0
	for i, f := range a.Files {
		if strings.TrimSpace(f.Path) == "" || strings.TrimSpace(f.BaseVersion) == "" {
			return nil, errf(KindInvalid, f.Path, "files[%d] needs path and base_version", i)
		}
		p, err := w.proposeFile(ctx, f)
		if err != nil {
			return nil, err
		}
		key := p.Root + "\x00" + p.Rel
		if prev, ok := seen[key]; ok {
			return nil, errf(KindInvalid, p.Path, "appears twice in files (also as %q); put all its edits in one entry", prev)
		}
		seen[key] = f.Path
		if total += len(p.NewContent); total > MaxPatchSetBytes {
			return nil, errf(KindTooLarge, p.Path, "the files together would be more than %d bytes; split the change into several calls", MaxPatchSetBytes)
		}
		set.Files = append(set.Files, p)
		set.Stats.Added += p.Stats.Added
		set.Stats.Removed += p.Stats.Removed
	}
	if len(set.Files) == 1 {
		return set.Files[0], nil
	}
	return set, nil
}

// proposeFile valida el parche de un archivo.
func (w *Workspace) proposeFile(ctx context.Context, a FilePatch) (*Proposal, error) {
	r, rel, err := w.locate(a.Path)
	if err != nil {
		return nil, err
	}
	if r == nil || rel == "." {
		return nil, errf(KindIsDir, a.Path, "is a directory; apply_patch needs a file path")
	}
	base := strings.ToLower(strings.TrimSpace(a.BaseVersion))
	create := base == newFileVersion
	switch {
	case create && (a.Content == nil || len(a.Edits) > 0):
		return nil, errf(KindInvalid, a.Path, `base_version "new" creates a file: send "content" and no "edits"`)
	case !create && (a.Content != nil || len(a.Edits) == 0):
		return nil, errf(KindInvalid, a.Path, `to change an existing file send "edits" and the base_version shown by read_files; "content" is only for new files (base_version "new")`)
	}

	t, exists, err := w.resolveForWrite(r, rel)
	if err != nil {
		return nil, err
	}
	shown := w.display(r, t.rel)
	p := &Proposal{Root: r.name, Path: shown, Rel: t.rel, Create: create, BaseVersion: base}

	if create {
		if exists {
			return nil, errf(KindExists, shown, "already exists; read it with read_files and patch it using its version")
		}
		p.NewContent = []byte(*a.Content)
		p.Diff, p.Stats = diff.Unified("/dev/null", "b/"+shown, "", *a.Content)
	} else {
		if !exists {
			return nil, errf(KindNotFound, shown, `no such file; to create it use base_version "new" and "content"`)
		}
		old, err := w.readForPatch(t, shown)
		if err != nil {
			return nil, err
		}
		if Version(old) != base {
			return nil, errf(KindStale, shown, "the file changed since you read it (base_version %q is not current); read it again and redo the patch", a.BaseVersion)
		}
		updated, err := applyEdits(string(old), a.Edits, shown)
		if err != nil {
			return nil, err
		}
		if updated == string(old) {
			return nil, errf(KindInvalid, shown, "the patch makes no changes")
		}
		p.NewContent = []byte(updated)
		p.Diff, p.Stats = diff.Unified("a/"+shown, "b/"+shown, string(old), updated)
	}
	if len(p.NewContent) > MaxFileBytes {
		return nil, errf(KindTooLarge, shown, "resulting file would be %d bytes; the limit is %d", len(p.NewContent), MaxFileBytes)
	}
	p.NewVersion = Version(p.NewContent)
	return p, ctx.Err()
}

// ApplyPatch escribe una propuesta aprobada. Falla con KindStale o
// KindConflict si el archivo cambió, se borró, se creó o ahora resuelve a otro
// destino desde que se propuso el parche. Devuelve la versión nueva (vacía en
// un parche de varios archivos: cada uno tiene la suya en Files).
//
// Un parche de varios archivos comprueba todos antes de escribir el primero:
// si uno falla, no escribe ninguno. Si una escritura falla a mitad, devuelve
// los ya escritos a su contenido anterior. Un archivo que ya tiene el
// contenido nuevo (el motor se cortó a mitad) no se vuelve a escribir.
func (w *Workspace) ApplyPatch(ctx context.Context, p *Proposal) (string, error) {
	if p.Multi() {
		return "", w.applySet(ctx, p)
	}
	pw, err := w.prepareWrite(p)
	if err != nil {
		return "", err
	}
	if err := pw.check(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := w.commitWrite(ctx, pw); err != nil {
		return "", err
	}
	return p.NewVersion, nil
}

// pendingWrite es un archivo de un parche ya resuelto, listo para escribir.
type pendingWrite struct {
	p     *Proposal
	r     *root
	t     target
	shown string
	perm  fs.FileMode
	check func() error
	old   []byte   // contenido anterior que vio check (archivo existente)
	dirs  []string // carpetas que faltaban (archivo nuevo)
	slot  string   // carpeta de deshacer usada
	part  int      // 1… en un parche de varios archivos
}

// prepareWrite resuelve el destino de una propuesta de un archivo y arma la
// comprobación de que sigue como cuando se propuso.
func (w *Workspace) prepareWrite(p *Proposal) (*pendingWrite, error) {
	if Version(p.NewContent) != p.NewVersion {
		return nil, errf(KindInvalid, p.Path, "proposal content does not match its version")
	}
	r, rel, err := w.locate(p.Path)
	if err != nil {
		return nil, err
	}
	if r == nil || r.name != p.Root || rel == "." {
		return nil, errf(KindConflict, p.Path, "the path no longer refers to the same root; propose the patch again")
	}
	t, exists, err := w.resolveForWrite(r, rel)
	if err != nil {
		return nil, err
	}
	shown := w.display(r, t.rel)
	if t.rel != p.Rel {
		return nil, errf(KindConflict, shown, "the path now resolves to a different file; propose the patch again")
	}
	pw := &pendingWrite{p: p, r: r, t: t, shown: shown, perm: fs.FileMode(newFilePerm)}
	if p.Create {
		if exists {
			return nil, errf(KindConflict, shown, "the file was created after the patch was proposed; read it and patch it instead")
		}
		pw.check = func() error {
			_, err := r.r.Lstat(osPath(t.rel))
			switch {
			case err == nil:
				return errf(KindConflict, shown, "the file was created after the patch was proposed; read it and patch it instead")
			case !errors.Is(err, fs.ErrNotExist):
				return ioErr(shown, err)
			}
			return nil
		}
		return pw, nil
	}
	if !exists {
		return nil, errf(KindConflict, shown, "the file was deleted after the patch was proposed")
	}
	pw.perm = t.info.Mode().Perm()
	pw.check = func() error {
		cur, err := w.resolve(r, t.rel)
		if err != nil {
			var e *Error
			if errors.As(err, &e) && e.Kind == KindNotFound {
				return errf(KindConflict, shown, "the file was deleted after the patch was proposed")
			}
			return err
		}
		old, err := w.readForPatch(cur, shown)
		if err != nil {
			return err
		}
		if Version(old) != p.BaseVersion {
			return errf(KindStale, shown, "the file changed after the patch was proposed; read it again and redo the patch")
		}
		pw.old = old
		return nil
	}
	return pw, nil
}

// commitWrite guarda el registro de deshacer y escribe el archivo.
func (w *Workspace) commitWrite(ctx context.Context, pw *pendingWrite) error {
	p, r, t := pw.p, pw.r, pw.t
	if pw.slot = w.undoSlot(ctx); pw.slot != "" {
		if err := w.recordPatch(ctx, pw.slot, r, t, p); err != nil {
			return err
		}
	}
	if p.Create {
		pw.dirs = missingDirs(r, t.rel)
		if dir := path.Dir(t.rel); dir != "." {
			if err := r.r.MkdirAll(osPath(dir), newDirPerm); err != nil {
				return ioErr(pw.shown, err)
			}
		}
	}
	return writeAtomic(r.r, t.rel, p.NewContent, pw.perm, p.Create, pw.check, pw.shown)
}

// PartActionID es el identificador con que se guarda para deshacer el
// archivo n (desde 1) de un parche de varios archivos: un registro por
// archivo (ADR-0028), en <UndoDir>/<run>/<acción>-f<n>.
func PartActionID(actionID string, n int) string {
	return fmt.Sprintf("%s-f%d", actionID, n)
}

// applySet escribe un parche de varios archivos (ver ApplyPatch).
func (w *Workspace) applySet(ctx context.Context, p *Proposal) error {
	ref, hasRef := tools.ActionFrom(ctx)
	var writes []*pendingWrite
	for i, f := range p.Files {
		if st, err := w.PatchStatus(ctx, f); err == nil && st == PatchApplied {
			continue // escrito antes de un corte
		}
		pw, err := w.prepareWrite(f)
		if err != nil {
			return untouched(err)
		}
		if err := pw.check(); err != nil {
			return untouched(err)
		}
		pw.part = i + 1
		writes = append(writes, pw)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	for k, pw := range writes {
		wctx := ctx
		if hasRef {
			wctx = tools.WithAction(ctx, tools.ActionRef{RunID: ref.RunID, ActionID: PartActionID(ref.ActionID, pw.part)})
		}
		if err := w.commitWrite(wctx, pw); err != nil {
			if failed := w.rollback(writes[:k+1]); len(failed) > 0 {
				return errf(KindIO, pw.shown, "%s; the files written before it could not be put back: %s", strings.TrimPrefix(err.Error(), pw.shown+": "), strings.Join(failed, ", "))
			}
			return untouched(err)
		}
	}
	return nil
}

// untouched añade al error de un parche de varios archivos que ninguno
// cambió.
func untouched(err error) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	c := *e
	c.Message += " (this patch changed none of its files)"
	return &c
}

// rollback devuelve a su contenido anterior los archivos de un parche de
// varios archivos que ya se escribieron (el último puede no haberse escrito).
// Devuelve los que no pudo devolver.
func (w *Workspace) rollback(writes []*pendingWrite) []string {
	var failed []string
	for i := len(writes) - 1; i >= 0; i-- {
		pw := writes[i]
		st, err := w.PatchStatus(context.Background(), pw.p)
		if err == nil && st == PatchNotApplied {
			if pw.slot != "" {
				os.RemoveAll(pw.slot)
			}
			continue
		}
		if err != nil || st != PatchApplied {
			failed = append(failed, pw.shown)
			continue
		}
		isNew := func() error {
			cur, err := w.resolve(pw.r, pw.t.rel)
			if err != nil {
				return err
			}
			data, err := w.readForPatch(cur, pw.shown)
			if err != nil {
				return err
			}
			if Version(data) != pw.p.NewVersion {
				return errf(KindConflict, pw.shown, "changed meanwhile")
			}
			return nil
		}
		if pw.p.Create {
			err = isNew()
			if err == nil {
				err = pw.r.r.Remove(osPath(pw.t.rel))
			}
			if err == nil {
				removeEmptyDirs(pw.r, pw.dirs)
			}
		} else {
			err = writeAtomic(pw.r.r, pw.t.rel, pw.old, pw.perm, false, isNew, pw.shown)
		}
		if err != nil {
			failed = append(failed, pw.shown)
			continue
		}
		if pw.slot != "" {
			os.RemoveAll(pw.slot)
		}
	}
	return failed
}

// recordPatch guarda, antes de escribir, lo necesario para deshacer el
// parche: la copia del archivo anterior o, si se crea, las carpetas que
// faltan (ADR-0028).
func (w *Workspace) recordPatch(ctx context.Context, slot string, r *root, t target, p *Proposal) error {
	if err := beginUndo(slot); err != nil {
		return undoErr(p.Path, err)
	}
	rec := &UndoRecord{Op: UndoPatch, Root: r.name, Path: p.Path, Rel: t.rel, Before: p.BaseVersion, After: p.NewVersion,
		Kind: EntryFile, At: time.Now()}
	if p.Create {
		rec.Op, rec.Before, rec.CreatedDirs = UndoCreate, "", missingDirs(r, t.rel)
	} else {
		rec.Bytes = t.info.Size()
		sum, err := w.saveCopy(ctx, slot, r, t.rel, rec)
		if err != nil {
			return undoErr(p.Path, err)
		}
		if rec.Saved && sum != p.BaseVersion {
			return errf(KindStale, p.Path, "the file changed after the patch was proposed; read it again and redo the patch")
		}
	}
	if err := writeUndoRecord(slot, rec); err != nil {
		return undoErr(p.Path, err)
	}
	return nil
}

// writeAtomic escribe data en un temporal de la misma carpeta y lo mueve a
// rel. check se ejecuta justo antes del paso final. Si create, el paso final
// es un hard link (falla si el destino ya existe) y, si el sistema de
// archivos no admite links, un rename.
func writeAtomic(root *os.Root, rel string, data []byte, perm fs.FileMode, create bool, check func() error, shown string) (err error) {
	dir, base := path.Split(rel)
	suffix := make([]byte, tempSuffixBytes)
	if _, err := rand.Read(suffix); err != nil {
		return errf(KindIO, shown, "cannot create temporary name")
	}
	tmp := dir + tempPrefix + base + "." + hex.EncodeToString(suffix) + ".tmp"
	f, err := root.OpenFile(osPath(tmp), os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return ioErr(shown, err)
	}
	defer func() {
		if f != nil {
			f.Close()
		}
		// Tras un rename exitoso el temporal ya no existe y Remove no hace nada.
		root.Remove(osPath(tmp))
	}()
	if _, err := f.Write(data); err != nil {
		return ioErr(shown, err)
	}
	if !create {
		// OpenFile aplica la umask; se restauran los permisos originales.
		if err := f.Chmod(perm); err != nil {
			return ioErr(shown, err)
		}
	}
	if err := f.Sync(); err != nil {
		return ioErr(shown, err)
	}
	if err := f.Close(); err != nil {
		f = nil
		return ioErr(shown, err)
	}
	f = nil
	if err := check(); err != nil {
		return err
	}
	if create {
		err := root.Link(osPath(tmp), osPath(rel))
		switch {
		case err == nil:
			syncDir(root, dir)
			return nil
		case errors.Is(err, fs.ErrExist):
			return errf(KindConflict, shown, "the file was created after the patch was proposed; read it and patch it instead")
		}
		// Sin soporte de hard links: rename, ya comprobado que no existe.
	}
	if err := root.Rename(osPath(tmp), osPath(rel)); err != nil {
		return ioErr(shown, err)
	}
	syncDir(root, dir)
	return nil
}

// syncDir persiste la entrada del directorio tras el rename. Es best effort:
// algunos sistemas no permiten fsync de carpetas.
func syncDir(root *os.Root, dir string) {
	d, err := root.Open(osPath(strings.TrimSuffix(dir, "/")))
	if err != nil {
		return
	}
	d.Sync()
	d.Close()
}

// resolveForWrite resuelve una ruta que puede no existir todavía. Si existe,
// devuelve su destino real (exists true). Si no, resuelve la carpeta existente
// más cercana y añade el resto de componentes, comprobando que ninguno sea un
// symlink colgante y que la ruta final no sea un secreto.
func (w *Workspace) resolveForWrite(r *root, rel string) (target, bool, error) {
	t, err := w.resolve(r, rel)
	if err == nil {
		return t, true, nil
	}
	if !isNotFound(err) {
		return target{}, false, err
	}
	parts := splitPath(rel)
	for i := len(parts) - 1; i >= 0; i-- {
		prefix := "."
		if i > 0 {
			prefix = path.Join(parts[:i]...)
		}
		pt, err := w.resolve(r, prefix)
		if err != nil {
			if isNotFound(err) {
				continue
			}
			return target{}, false, err
		}
		if !pt.info.IsDir() {
			return target{}, false, errf(KindNotDir, w.display(r, pt.rel), "is not a directory")
		}
		next := path.Join(pt.rel, parts[i])
		if _, err := r.r.Lstat(osPath(next)); err == nil {
			return target{}, false, errf(KindNotFound, w.display(r, next), "is a symbolic link to a missing target")
		} else if !errors.Is(err, fs.ErrNotExist) {
			return target{}, false, ioErr(w.display(r, next), err)
		}
		real := path.Join(append([]string{pt.rel}, parts[i:]...)...)
		if w.secret(r, real) {
			return target{}, false, errf(KindSecret, w.display(r, real), "excluded by the secrets list")
		}
		return target{root: r, rel: real}, false, nil
	}
	return target{}, false, err
}

func isNotFound(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == KindNotFound
}

// readForPatch lee un archivo existente para parchearlo.
func (w *Workspace) readForPatch(t target, shown string) ([]byte, error) {
	switch {
	case t.info.IsDir():
		return nil, errf(KindIsDir, shown, "is a directory; apply_patch needs a file path")
	case !t.info.Mode().IsRegular():
		return nil, errf(KindNotRegular, shown, "is not a regular file")
	case t.info.Size() > MaxFileBytes:
		return nil, errf(KindTooLarge, shown, "file is %d bytes; apply_patch accepts up to %d", t.info.Size(), MaxFileBytes)
	}
	f, err := t.open()
	if err != nil {
		return nil, ioErr(shown, err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, MaxFileBytes+1))
	if err != nil {
		return nil, ioErr(shown, err)
	}
	if len(data) > MaxFileBytes {
		return nil, errf(KindTooLarge, shown, "file is larger than %d bytes", MaxFileBytes)
	}
	if slices.Contains(data[:min(len(data), sniffBytes)], 0) {
		return nil, errf(KindBinary, shown, "binary file; apply_patch only edits text")
	}
	return data, nil
}

// applyEdits aplica los reemplazos sobre el contenido original. Cada old_text
// debe aparecer una sola vez y los tramos no pueden solaparse. Si el archivo
// usa CRLF y el modelo envió "\n", se adapta el texto.
func applyEdits(content string, edits []Edit, shown string) (string, error) {
	type span struct {
		start, end int
		text       string
		idx        int
	}
	crlf := strings.Contains(content, "\r\n")
	spans := make([]span, 0, len(edits))
	for i, e := range edits {
		oldText, newText := e.OldText, e.NewText
		if oldText == "" {
			return "", errf(KindInvalid, shown, "edits[%d].old_text is empty", i)
		}
		start := strings.Index(content, oldText)
		if start < 0 && crlf && !strings.Contains(oldText, "\r") {
			oldText = strings.ReplaceAll(oldText, "\n", "\r\n")
			newText = strings.ReplaceAll(strings.ReplaceAll(newText, "\r\n", "\n"), "\n", "\r\n")
			start = strings.Index(content, oldText)
		}
		if start < 0 {
			return "", errf(KindNoMatch, shown, "edits[%d].old_text was not found; copy the exact text from read_files (without the line numbers), including indentation and blank lines", i)
		}
		if n := countMatches(content, oldText); n > 1 {
			more := ""
			if n >= maxMatchesReported {
				more = "+"
			}
			return "", errf(KindNoMatch, shown, "edits[%d].old_text matches %d%s places; include more surrounding lines so it matches exactly once", i, n, more)
		}
		spans = append(spans, span{start: start, end: start + len(oldText), text: newText, idx: i})
	}
	slices.SortFunc(spans, func(a, b span) int { return a.start - b.start })
	var sb strings.Builder
	pos := 0
	for i, s := range spans {
		if i > 0 && s.start < spans[i-1].end {
			a, b := min(spans[i-1].idx, s.idx), max(spans[i-1].idx, s.idx)
			return "", errf(KindInvalid, shown, "edits[%d] and edits[%d] overlap; merge them into one edit", a, b)
		}
		sb.WriteString(content[pos:s.start])
		sb.WriteString(s.text)
		pos = s.end
	}
	sb.WriteString(content[pos:])
	return sb.String(), nil
}

// countMatches cuenta apariciones, también solapadas, hasta maxMatchesReported.
func countMatches(s, sub string) int {
	n := 0
	for i := 0; n < maxMatchesReported; {
		j := strings.Index(s[i:], sub)
		if j < 0 {
			break
		}
		n++
		i += j + 1
	}
	return n
}

// patchTool es el handler de apply_patch: propone, pide aprobación y aplica.
func (w *Workspace) patchTool(ctx context.Context, a PatchArgs) (tools.Output, error) {
	p, err := w.ProposePatch(ctx, a)
	if err != nil {
		return tools.Output{}, err
	}
	if w.approve == nil {
		return tools.Output{}, errf(KindRejected, p.Path, "writing is disabled in this session (no approval channel); describe the change to the user instead")
	}
	ok, err := w.approve(ctx, p)
	if err != nil {
		return tools.Output{}, err
	}
	if !ok {
		return tools.Output{}, RejectedError(p)
	}
	version, err := w.ApplyPatch(ctx, p)
	if err != nil {
		return tools.Output{}, err
	}
	return AppliedOutput(p, version), nil
}

// RejectedError es el error que recibe el modelo cuando el usuario no aprueba
// una propuesta. IsDenied lo reconoce.
func RejectedError(p *Proposal) error {
	return errf(KindRejected, p.Label(), "the user rejected this patch, so nothing was written; do not repeat it or a variant of it: take a clearly different way, or ask in your final answer what to change")
}

// AppliedOutput es el resultado de apply_patch que ve el modelo tras aplicar
// la propuesta: versión nueva y diff acotado.
func AppliedOutput(p *Proposal, version string) tools.Output {
	var out strings.Builder
	if p.Multi() {
		fmt.Fprintf(&out, "Changed %d files (+%d -%d lines). New versions (use them as base_version for the next patch to each file):\n", len(p.Files), p.Stats.Added, p.Stats.Removed)
		for _, f := range p.Files {
			verb := "patched"
			if f.Create {
				verb = "created"
			}
			fmt.Fprintf(&out, "- %s: %s, +%d -%d, version %s\n", f.Path, verb, f.Stats.Added, f.Stats.Removed, f.NewVersion)
		}
	} else {
		verb := "Patched"
		if p.Create {
			verb = "Created"
		}
		fmt.Fprintf(&out, "%s %s (+%d -%d lines). New version: %s (use it as base_version for the next patch to this file).\n",
			verb, p.Path, p.Stats.Added, p.Stats.Removed, version)
	}
	d, truncated := p.FullDiff(), false
	if len(d) > MaxPatchOutputBytes {
		d, truncated = string(trimToRune([]byte(d[:MaxPatchOutputBytes]))), true
		d += "\n[diff truncated]"
	}
	out.WriteString(d)
	return tools.Output{Text: out.String(), Truncated: truncated}
}

// FullDiff es el diff de todos los archivos de la propuesta, uno tras otro.
func (p *Proposal) FullDiff() string {
	if !p.Multi() {
		return p.Diff
	}
	var b strings.Builder
	for _, f := range p.Files {
		b.WriteString(f.Diff)
		if !strings.HasSuffix(f.Diff, "\n") {
			b.WriteString("\n")
		}
	}
	return b.String()
}

// PatchState dice si una propuesta ya está escrita en disco.
type PatchState string

const (
	PatchApplied    PatchState = "applied"     // el archivo tiene el contenido nuevo
	PatchNotApplied PatchState = "not_applied" // el archivo sigue en la versión base
	PatchUnknown    PatchState = "unknown"     // otra versión: alguien más lo cambió
)

// PatchStatus compara el archivo actual con la propuesta. Sirve para
// reconciliar después de un corte: si el proceso murió durante ApplyPatch, el
// bucle sabe si la escritura ocurrió sin repetirla a ciegas.
//
// En un parche de varios archivos: aplicado si lo están todos; desconocido si
// alguno tiene otra versión; si no, sin aplicar (también si solo faltan
// algunos: ApplyPatch escribe los que faltan).
func (w *Workspace) PatchStatus(ctx context.Context, p *Proposal) (PatchState, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if p.Multi() {
		applied := 0
		for _, f := range p.Files {
			st, err := w.PatchStatus(ctx, f)
			if err != nil {
				return "", err
			}
			switch st {
			case PatchUnknown:
				return PatchUnknown, nil
			case PatchApplied:
				applied++
			}
		}
		if applied == len(p.Files) {
			return PatchApplied, nil
		}
		return PatchNotApplied, nil
	}
	r, rel, err := w.locate(p.Path)
	if err != nil {
		return "", err
	}
	if r == nil || r.name != p.Root || rel == "." {
		return PatchUnknown, nil
	}
	t, exists, err := w.resolveForWrite(r, rel)
	if err != nil {
		return "", err
	}
	if t.rel != p.Rel {
		return PatchUnknown, nil
	}
	if !exists {
		if p.Create {
			return PatchNotApplied, nil
		}
		return PatchUnknown, nil
	}
	cur, err := w.readForPatch(t, w.display(r, t.rel))
	if err != nil {
		return "", err
	}
	switch Version(cur) {
	case p.NewVersion:
		return PatchApplied, nil
	case p.BaseVersion:
		return PatchNotApplied, nil
	}
	return PatchUnknown, nil
}

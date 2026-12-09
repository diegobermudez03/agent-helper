package workspace

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// undoFixture: una raíz con archivos sencillos, una carpeta de copias y una
// papelera falsa (mueve a base/trash). Las acciones se registran con act().
type undoFix struct {
	t       *testing.T
	w       *Workspace
	proj    string
	undo    string
	trashed []string
	steps   []UndoStep
	n       int
}

func newUndoFix(t *testing.T, opts Options) *undoFix {
	t.Helper()
	base := t.TempDir()
	f := &undoFix{t: t, proj: filepath.Join(base, "proj"), undo: filepath.Join(base, "undo")}
	write(t, filepath.Join(f.proj, "a.txt"), "uno\n")
	write(t, filepath.Join(f.proj, "c.txt"), "borrar\n")
	if err := os.Chmod(filepath.Join(f.proj, "c.txt"), 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(f.proj, "d", "x.txt"), "x\n")
	write(t, filepath.Join(f.proj, "d", "sub", "y.txt"), "y\n")
	symlink(t, "x.txt", filepath.Join(f.proj, "d", "link"))
	write(t, filepath.Join(f.proj, "e.txt"), "mover\n")
	write(t, filepath.Join(f.proj, ".env"), "API_KEY=secreto\n")
	opts.UndoDir = f.undo
	opts.Home = "-"
	if opts.Trash == nil {
		trashDir := filepath.Join(base, "trash")
		os.MkdirAll(trashDir, 0o700)
		opts.Trash = func(_ context.Context, abs string) error {
			f.trashed = append(f.trashed, abs)
			return os.Rename(abs, filepath.Join(trashDir, fmt.Sprintf("%d-%s", len(f.trashed), filepath.Base(abs))))
		}
	}
	w, err := New([]RootSpec{{Name: "project", Path: f.proj}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	f.w = w
	return f
}

// act da el contexto de la siguiente acción de la tarea "run1" y la anota.
func (f *undoFix) act(tool, p string) context.Context {
	f.n++
	id := fmt.Sprintf("act%d", f.n)
	f.steps = append(f.steps, UndoStep{ActionID: id, Tool: tool, Path: p})
	return tools.WithAction(ctx, tools.ActionRef{RunID: "run1", ActionID: id})
}

func (f *undoFix) patch(path, old, new string) {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.proj, path))
	if err != nil {
		f.t.Fatal(err)
	}
	p, err := f.w.ProposePatch(ctx, PatchArgs{Path: path, BaseVersion: Version(data), Edits: []Edit{{OldText: old, NewText: new}}})
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.w.ApplyPatch(f.act("apply_patch", path), p); err != nil {
		f.t.Fatal(err)
	}
}

func (f *undoFix) create(path, content string) {
	f.t.Helper()
	p, err := f.w.ProposePatch(ctx, PatchArgs{Path: path, BaseVersion: "new", Content: &content})
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.w.ApplyPatch(f.act("apply_patch", path), p); err != nil {
		f.t.Fatal(err)
	}
}

func (f *undoFix) del(path string) string {
	f.t.Helper()
	p, err := f.w.ProposeDelete(ctx, DeleteArgs{Path: path, Recursive: true})
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := f.w.Delete(f.act("delete_path", path), p)
	if err != nil {
		f.t.Fatal(err)
	}
	return out.Text
}

func (f *undoFix) move(from, to string) {
	f.t.Helper()
	p, err := f.w.ProposeMove(ctx, MoveArgs{From: from, To: to})
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := f.w.Move(f.act("move_path", from), p); err != nil {
		f.t.Fatal(err)
	}
}

func (f *undoFix) read(path string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.proj, path))
	if err != nil {
		f.t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func (f *undoFix) gone(path string) {
	f.t.Helper()
	if _, err := os.Lstat(filepath.Join(f.proj, path)); err == nil {
		f.t.Fatalf("%s still exists", path)
	}
}

func states(items []UndoItem) string {
	var parts []string
	for _, it := range items {
		s := it.Op + ":" + it.Path + "=" + it.State
		if it.Reason != "" {
			s += "(" + it.Reason + ")"
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

// Un parche (dos veces), un archivo nuevo con carpetas, un borrado de
// archivo, uno de carpeta (con un enlace) y un movimiento: todo vuelve.
func TestUndoAllKinds(t *testing.T) {
	f := newUndoFix(t, Options{})
	f.patch("a.txt", "uno", "dos")
	f.patch("a.txt", "dos", "tres")
	f.create("nueva/carpeta/b.txt", "nuevo\n")
	if out := f.del("c.txt"); !strings.Contains(out, "system trash") {
		t.Fatalf("delete output %q", out)
	}
	f.del("d")
	f.move("e.txt", "movidos/e2.txt")
	f.gone("c.txt")
	f.gone("d")
	if len(f.trashed) != 2 {
		t.Fatalf("trashed %v", f.trashed)
	}

	plan, err := f.w.PlanUndo(ctx, "run1", f.steps)
	if err != nil {
		t.Fatal(err)
	}
	want := "move:e.txt=ready delete:d=ready delete:c.txt=ready create:nueva/carpeta/b.txt=ready patch:a.txt=ready patch:a.txt=ready"
	if got := states(plan); got != want {
		t.Fatalf("plan:\n got %s\nwant %s", got, want)
	}
	res, err := f.w.Undo(ctx, "run1", f.steps, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := states(res); got != strings.ReplaceAll(want, "ready", "undone") {
		t.Fatalf("undo: %s", got)
	}
	if f.read("a.txt") != "uno\n" || f.read("c.txt") != "borrar\n" || f.read("d/x.txt") != "x\n" || f.read("d/sub/y.txt") != "y\n" || f.read("e.txt") != "mover\n" {
		t.Fatal("contents not restored")
	}
	if link, err := os.Readlink(filepath.Join(f.proj, "d", "link")); err != nil || link != "x.txt" {
		t.Fatalf("link = %q %v", link, err)
	}
	// Windows no tiene bits de permiso (ADR-0052).
	if info, _ := os.Stat(filepath.Join(f.proj, "c.txt")); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("perm %v", info.Mode().Perm())
	}
	f.gone("nueva")
	f.gone("movidos")
	// Sin restos de nombres temporales.
	list, _ := os.ReadDir(f.proj)
	for _, de := range list {
		if strings.HasPrefix(de.Name(), ".agent-") {
			t.Fatalf("leftover %s", de.Name())
		}
	}
	// Otra vez: ya está todo como antes.
	again, err := f.w.Undo(ctx, "run1", f.steps, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range again {
		if it.State != UndoDone {
			t.Fatalf("second undo: %s", states(again))
		}
	}
}

// Lo que cambió después de la tarea no se pisa sin force; con force, lo
// pisado queda copiado y va a la papelera.
func TestUndoConflicts(t *testing.T) {
	f := newUndoFix(t, Options{})
	f.patch("a.txt", "uno", "dos")
	f.del("c.txt")
	write(t, filepath.Join(f.proj, "a.txt"), "lo cambió el usuario\n")
	write(t, filepath.Join(f.proj, "c.txt"), "otro c\n")

	plan, _ := f.w.PlanUndo(ctx, "run1", f.steps)
	if got := states(plan); got != "delete:c.txt=conflict(occupied) patch:a.txt=conflict(changed)" {
		t.Fatalf("plan %s", got)
	}
	res, _ := f.w.Undo(ctx, "run1", f.steps, false)
	if got := states(res); got != "delete:c.txt=conflict(occupied) patch:a.txt=skipped" {
		t.Fatalf("undo without force %s", got)
	}
	if f.read("a.txt") != "lo cambió el usuario\n" || f.read("c.txt") != "otro c\n" {
		t.Fatal("changed something without force")
	}
	trashedBefore := len(f.trashed)
	res, _ = f.w.Undo(ctx, "run1", f.steps, true)
	if got := states(res); got != "delete:c.txt=undone(occupied) patch:a.txt=undone(changed)" {
		t.Fatalf("undo with force %s", got)
	}
	if f.read("a.txt") != "uno\n" || f.read("c.txt") != "borrar\n" {
		t.Fatal("not restored")
	}
	if len(f.trashed) != trashedBefore+2 {
		t.Fatalf("replaced items should go to the trash: %v", f.trashed)
	}
	kept, err := os.ReadFile(filepath.Join(f.undo, "run1", "act1", undoKeepName))
	if err != nil || string(kept) != "lo cambió el usuario\n" {
		t.Fatalf("kept copy %q %v", kept, err)
	}
}

// Un archivo que cambió entre dos parches de la misma tarea (por un
// comando) deja el primer parche en conflicto; el segundo se revierte.
func TestUndoChainBrokenByCommand(t *testing.T) {
	f := newUndoFix(t, Options{})
	f.patch("a.txt", "uno", "dos")
	write(t, filepath.Join(f.proj, "a.txt"), "dos y algo\n") // run_command
	f.patch("a.txt", "algo", "más")
	plan, _ := f.w.PlanUndo(ctx, "run1", f.steps)
	if got := states(plan); got != "patch:a.txt=ready patch:a.txt=conflict(changed)" {
		t.Fatalf("plan %s", got)
	}
}

// Mover un archivo parcheado y parchearlo otra vez: la vista previa sigue el
// archivo por sus nombres.
func TestUndoFollowsMoves(t *testing.T) {
	f := newUndoFix(t, Options{})
	f.patch("a.txt", "uno", "dos")
	f.move("a.txt", "z/b.txt")
	f.patch("z/b.txt", "dos", "tres")
	f.move("d", "dd")
	f.patch("dd/x.txt", "x", "equis")
	plan, _ := f.w.PlanUndo(ctx, "run1", f.steps)
	for _, it := range plan {
		if it.State != UndoReady {
			t.Fatalf("plan %s", states(plan))
		}
	}
	res, _ := f.w.Undo(ctx, "run1", f.steps, false)
	for _, it := range res {
		if it.State != UndoUndone {
			t.Fatalf("undo %s", states(res))
		}
	}
	if f.read("a.txt") != "uno\n" || f.read("d/x.txt") != "x\n" {
		t.Fatal("not restored")
	}
	f.gone("z")
	f.gone("dd")
}

// Un borrado más grande que el tope no se copia: queda en la papelera y
// deshacer lo dice. Sin papelera, se borra igual (el usuario lo aprobó).
func TestUndoTooLarge(t *testing.T) {
	f := newUndoFix(t, Options{MaxUndoBytes: 3})
	f.del("d")
	rec, err := ReadUndoRecord(filepath.Join(f.undo, "run1", "act1"))
	if err != nil || rec.Saved || rec.NotSaved != NotSavedTooLarge || !rec.Trashed {
		t.Fatalf("record %+v %v", rec, err)
	}
	if _, err := os.Lstat(filepath.Join(f.undo, "run1", "act1", undoDataName)); err == nil {
		t.Fatal("partial copy left behind")
	}
	plan, _ := f.w.PlanUndo(ctx, "run1", f.steps)
	if len(plan) != 1 || plan[0].State != UndoLost || plan[0].Reason != NotSavedTooLarge || !plan[0].InTrash {
		t.Fatalf("plan %+v", plan)
	}
	// Una acción sin registro (tarea anterior a deshacer) también es "lost".
	plan, _ = f.w.PlanUndo(ctx, "run1", []UndoStep{{ActionID: "nope", Tool: "delete_path", Path: "q"}})
	if plan[0].State != UndoLost || plan[0].Reason != UndoNoCopy || plan[0].Op != UndoDelete {
		t.Fatalf("plan %+v", plan)
	}
}

// Sin papelera del sistema, delete_path borra y la copia permite deshacer.
func TestUndoWithoutTrash(t *testing.T) {
	f := newUndoFix(t, Options{Trash: func(context.Context, string) error { return fmt.Errorf("no trash here") }})
	if out := f.del("c.txt"); strings.Contains(out, "trash") {
		t.Fatalf("output %q", out)
	}
	f.gone("c.txt")
	res, _ := f.w.Undo(ctx, "run1", f.steps, false)
	if res[0].State != UndoUndone || f.read("c.txt") != "borrar\n" {
		t.Fatalf("undo %s", states(res))
	}
}

// Los secretos nunca se copian fuera de su sitio: las herramientas los
// rechazan y la copia vuelve a comprobarlo.
func TestUndoNeverCopiesSecrets(t *testing.T) {
	f := newUndoFix(t, Options{})
	write(t, filepath.Join(f.proj, "conf", ".env"), "TOKEN=x\n")
	if _, err := f.w.ProposeDelete(ctx, DeleteArgs{Path: "conf", Recursive: true}); err == nil {
		t.Fatal("deleting a folder with a secret was allowed")
	}
	// Un secreto que aparece entre la propuesta y el borrado: la huella
	// cambia y no se copia nada.
	write(t, filepath.Join(f.proj, "conf2", "ok.txt"), "ok\n")
	p, err := f.w.ProposeDelete(ctx, DeleteArgs{Path: "conf2", Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(f.proj, "conf2", "id_rsa"), "KEY\n")
	if _, err := f.w.Delete(f.act("delete_path", "conf2"), p); err == nil {
		t.Fatal("delete went ahead")
	}
	// Y la copia por sí sola también los rechaza.
	r := f.w.roots[0]
	err = f.w.copyOut(ctx, r, "conf2", filepath.Join(t.TempDir(), "x"), 1<<20, nil)
	wantKind(t, err, KindSecret)
	filepath.WalkDir(f.undo, func(p string, d fs.DirEntry, err error) error {
		if err == nil && (d.Name() == ".env" || d.Name() == "id_rsa") {
			t.Fatalf("secret copied: %s", p)
		}
		return nil
	})
	// Un parche nunca toca un secreto.
	content := "x"
	if _, err := f.w.ProposePatch(ctx, PatchArgs{Path: ".env.local", BaseVersion: "new", Content: &content}); err == nil {
		t.Fatal("patching a secret was allowed")
	}
}

// Sin acción en el contexto (CLI, pruebas) no se guarda nada.
func TestUndoNeedsAction(t *testing.T) {
	f := newUndoFix(t, Options{})
	p, _ := f.w.ProposeDelete(ctx, DeleteArgs{Path: "c.txt"})
	if _, err := f.w.Delete(ctx, p); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(f.undo); err == nil {
		t.Fatal("undo folder created without an action")
	}
}

func TestPruneUndo(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	mk := func(run string, age time.Duration, size int) {
		slot := filepath.Join(dir, run, "a1")
		os.MkdirAll(slot, 0o700)
		os.WriteFile(filepath.Join(slot, undoDataName), make([]byte, size), 0o600)
		rec := filepath.Join(slot, undoRecordFile)
		os.WriteFile(rec, []byte("{}"), 0o600)
		os.Chtimes(rec, now.Add(-age), now.Add(-age))
	}
	mk("viejo", 40*24*time.Hour, 10)
	mk("medio", 5*24*time.Hour, 100)
	mk("nuevo", time.Hour, 100)
	mk("activo", 50*24*time.Hour, 10)
	n, err := PruneUndo(dir, UndoMaxAge, 150, now, func(id string) bool { return id == "activo" })
	if err != nil || n != 2 {
		t.Fatalf("removed %d %v", n, err)
	}
	for run, want := range map[string]bool{"viejo": false, "medio": false, "nuevo": true, "activo": true} {
		if _, err := os.Stat(filepath.Join(dir, run)); (err == nil) != want {
			t.Fatalf("%s exists = %v", run, err == nil)
		}
	}
}

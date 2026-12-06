package workspace

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Parche de varios archivos (TASK-053): todo o nada, un registro de deshacer
// por archivo.

func setFix(t *testing.T) *undoFix {
	f := newUndoFix(t, Options{})
	write(t, filepath.Join(f.proj, "b.txt"), "dos\n")
	return f
}

func (f *undoFix) setArgs(stale bool) PatchArgs {
	content := "nuevo\n"
	bv := versionOf(f.t, filepath.Join(f.proj, "b.txt"))
	if stale {
		bv = Version([]byte("otra cosa\n"))
	}
	return PatchArgs{Files: []FilePatch{
		{Path: "a.txt", BaseVersion: versionOf(f.t, filepath.Join(f.proj, "a.txt")), Edits: []Edit{{OldText: "uno", NewText: "UNO"}}},
		{Path: "b.txt", BaseVersion: bv, Edits: []Edit{{OldText: "dos", NewText: "DOS"}}},
		{Path: "nueva/c.txt", BaseVersion: "new", Content: &content},
	}}
}

func TestPatchSetStaleChangesNothing(t *testing.T) {
	f := setFix(t)
	// Versión vieja al proponer: no hay propuesta.
	_, err := f.w.ProposePatch(ctx, f.setArgs(true))
	var e *Error
	if !errors.As(err, &e) || e.Kind != KindStale || e.Path != "b.txt" {
		t.Fatalf("propuesta con versión vieja: %v", err)
	}
	// Propuesta buena, pero b.txt cambia antes de aplicar: no escribe ninguno.
	p, err := f.w.ProposePatch(ctx, f.setArgs(false))
	if err != nil {
		t.Fatal(err)
	}
	if !p.Multi() || len(p.Parts()) != 3 || p.Stats.Added != 3 || p.Stats.Removed != 2 {
		t.Fatalf("propuesta: multi=%v partes=%d stats=%+v", p.Multi(), len(p.Parts()), p.Stats)
	}
	if got := p.Label(); got != "3 files (a.txt, b.txt, nueva/c.txt)" {
		t.Errorf("Label = %q", got)
	}
	// Viaja como JSON (se guarda en la acción).
	raw, _ := json.Marshal(p)
	var back Proposal
	if err := json.Unmarshal(raw, &back); err != nil || len(back.Files) != 3 {
		t.Fatalf("JSON: %v %d", err, len(back.Files))
	}
	write(t, filepath.Join(f.proj, "b.txt"), "cambiado por otro\n")
	_, err = f.w.ApplyPatch(f.act("apply_patch", ""), &back)
	if !errors.As(err, &e) || e.Kind != KindStale || !strings.Contains(e.Message, "changed none of its files") {
		t.Fatalf("aplicar con b.txt cambiado: %v", err)
	}
	if got := readString(t, filepath.Join(f.proj, "a.txt")); got != "uno\n" {
		t.Errorf("a.txt cambió: %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.proj, "nueva")); !os.IsNotExist(err) {
		t.Errorf("se creó la carpeta nueva: %v", err)
	}
	if st, err := f.w.PatchStatus(ctx, &back); err != nil || st != PatchUnknown {
		t.Errorf("PatchStatus = %v, %v", st, err)
	}
	noTempFiles(t, f.proj)
}

func TestPatchSetAppliesAndUndoes(t *testing.T) {
	f := setFix(t)
	p, err := f.w.ProposePatch(ctx, f.setArgs(false))
	if err != nil {
		t.Fatal(err)
	}
	if st, _ := f.w.PatchStatus(ctx, p); st != PatchNotApplied {
		t.Fatalf("antes: %v", st)
	}
	actx := f.act("apply_patch", "")
	if _, err := f.w.ApplyPatch(actx, p); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.txt": "UNO\n", "b.txt": "DOS\n", "nueva/c.txt": "nuevo\n"} {
		if got := readString(t, filepath.Join(f.proj, name)); got != want {
			t.Errorf("%s = %q, quiero %q", name, got, want)
		}
	}
	if st, _ := f.w.PatchStatus(ctx, p); st != PatchApplied {
		t.Errorf("después: %v", st)
	}
	out := AppliedOutput(p, "")
	for _, want := range []string{"Changed 3 files", "- a.txt: patched", "- nueva/c.txt: created", p.Files[1].NewVersion, "+DOS"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("resultado sin %q:\n%s", want, out.Text)
		}
	}
	// Un registro por archivo, en <acción>-f<n>.
	ref, _ := tools.ActionFrom(actx)
	var steps []UndoStep
	for i := range p.Files {
		id := PartActionID(ref.ActionID, i+1)
		rec, err := ReadUndoRecord(filepath.Join(f.undo, "run1", id))
		if err != nil || rec == nil {
			t.Fatalf("registro %s: %v %v", id, rec, err)
		}
		steps = append(steps, UndoStep{ActionID: id, Tool: "apply_patch"})
	}
	items, err := f.w.Undo(ctx, "run1", steps, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		if it.State != UndoUndone {
			t.Errorf("deshacer %s: %s %s %s", it.Path, it.State, it.Reason, it.Error)
		}
	}
	if got := readString(t, filepath.Join(f.proj, "a.txt")); got != "uno\n" {
		t.Errorf("a.txt tras deshacer = %q", got)
	}
	if got := readString(t, filepath.Join(f.proj, "b.txt")); got != "dos\n" {
		t.Errorf("b.txt tras deshacer = %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.proj, "nueva")); !os.IsNotExist(err) {
		t.Errorf("la carpeta creada sigue: %v", err)
	}
}

// Tras un corte a mitad (un archivo ya escrito), aplicar otra vez escribe
// solo los que faltan.
func TestPatchSetResumesHalfWritten(t *testing.T) {
	f := setFix(t)
	p, err := f.w.ProposePatch(ctx, f.setArgs(false))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.w.ApplyPatch(ctx, p.Files[0]); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.w.PatchStatus(ctx, p); st != PatchNotApplied {
		t.Fatalf("a medias: %v", st)
	}
	if _, err := f.w.ApplyPatch(ctx, p); err != nil {
		t.Fatal(err)
	}
	if st, _ := f.w.PatchStatus(ctx, p); st != PatchApplied {
		t.Errorf("después: %v", st)
	}
}

func TestPatchSetArgs(t *testing.T) {
	f := setFix(t)
	c := "x"
	av := versionOf(t, filepath.Join(f.proj, "a.txt"))
	cases := map[string]PatchArgs{
		"vacío":            {},
		"sin versión":      {Path: "a.txt", Edits: []Edit{{OldText: "uno", NewText: "x"}}},
		"path y files":     {Path: "a.txt", Files: []FilePatch{{Path: "b.txt", BaseVersion: "new", Content: &c}}},
		"repetido":         {Files: []FilePatch{{Path: "a.txt", BaseVersion: av, Edits: []Edit{{OldText: "uno", NewText: "x"}}}, {Path: "./a.txt", BaseVersion: av, Edits: []Edit{{OldText: "uno", NewText: "y"}}}}},
		"entrada sin ruta": {Files: []FilePatch{{BaseVersion: "new", Content: &c}, {Path: "z.txt", BaseVersion: "new", Content: &c}}},
	}
	for name, a := range cases {
		var e *Error
		if _, err := f.w.ProposePatch(ctx, a); !errors.As(err, &e) || e.Kind != KindInvalid {
			t.Errorf("%s: %v", name, err)
		}
	}
	var many []FilePatch
	for range MaxPatchFiles + 1 {
		many = append(many, FilePatch{Path: "z.txt", BaseVersion: "new", Content: &c})
	}
	if _, err := f.w.ProposePatch(ctx, PatchArgs{Files: many}); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("demasiados: %v", err)
	}
	// Un solo archivo en files es un parche normal.
	p, err := f.w.ProposePatch(ctx, PatchArgs{Files: []FilePatch{{Path: "z.txt", BaseVersion: "new", Content: &c}}})
	if err != nil || p.Multi() || p.Path != "z.txt" {
		t.Errorf("uno en files: %+v %v", p, err)
	}
}

// Si una escritura falla a mitad (aquí, no se puede guardar la copia para
// deshacer el segundo archivo), el primero vuelve a su contenido.
func TestPatchSetRollsBackOnWriteFailure(t *testing.T) {
	f := setFix(t)
	p, err := f.w.ProposePatch(ctx, f.setArgs(false))
	if err != nil {
		t.Fatal(err)
	}
	actx := f.act("apply_patch", "")
	ref, _ := tools.ActionFrom(actx)
	locked := filepath.Join(f.undo, "run1", PartActionID(ref.ActionID, 2), "locked")
	write(t, filepath.Join(locked, "x"), "x")
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked, 0o700) })
	_, err = f.w.ApplyPatch(actx, p)
	if err == nil || !strings.Contains(err.Error(), "changed none of its files") {
		t.Fatalf("aplicar: %v", err)
	}
	if got := readString(t, filepath.Join(f.proj, "a.txt")); got != "uno\n" {
		t.Errorf("a.txt no volvió: %q", got)
	}
	if got := readString(t, filepath.Join(f.proj, "b.txt")); got != "dos\n" {
		t.Errorf("b.txt cambió: %q", got)
	}
	if _, err := os.Stat(filepath.Join(f.undo, "run1", PartActionID(ref.ActionID, 1))); !os.IsNotExist(err) {
		t.Errorf("quedó la copia del primero: %v", err)
	}
	noTempFiles(t, f.proj)
}

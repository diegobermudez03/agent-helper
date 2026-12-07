package workspace

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// attachFix: proyecto en base/proj y, fuera, base/docs con el adjunto
// notas.txt y un vecino privado.txt que no se adjunta.
func attachFix(t *testing.T) (*Workspace, string) {
	t.Helper()
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	docs := filepath.Join(base, "docs")
	write(t, filepath.Join(proj, "a.txt"), "uno\n")
	write(t, filepath.Join(docs, "notas.txt"), "hola\nmundo\n")
	write(t, filepath.Join(docs, "privado.txt"), "no mirar\n")
	w, err := New([]RootSpec{{Name: "project", Path: proj}}, Options{Home: "-", UndoDir: filepath.Join(base, "undo"),
		Attached: []Attached{{Name: "notas.txt", Path: filepath.Join(docs, "notas.txt")}}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, base
}

func TestAttachedReadAndPatch(t *testing.T) {
	w, base := attachFix(t)
	out, err := w.ReadFile(ctx, ReadFileArgs{Path: "@attached/notas.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "@attached/notas.txt") || !strings.Contains(out.Text, "mundo") {
		t.Fatalf("read: %q", out.Text)
	}
	if strings.Contains(out.Text, base) {
		t.Fatalf("read shows the absolute path: %q", out.Text)
	}
	if _, err := w.SearchFiles(ctx, SearchArgs{Query: "mundo", Path: "@attached/notas.txt"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(base, "docs", "notas.txt"))
	p, err := w.ProposePatch(ctx, PatchArgs{Path: "@attached/notas.txt", BaseVersion: Version(data), Edits: []Edit{{OldText: "mundo", NewText: "todos"}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "@attached/notas.txt" {
		t.Fatalf("proposal path %q", p.Path)
	}
	actx := tools.WithAction(ctx, tools.ActionRef{RunID: "run1", ActionID: "act1"})
	if _, err := w.ApplyPatch(actx, p); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(base, "docs", "notas.txt")); string(got) != "hola\ntodos\n" {
		t.Fatalf("after patch %q", got)
	}
	// Se deshace como cualquier cambio.
	steps := []UndoStep{{ActionID: "act1", Tool: "apply_patch", Path: "@attached/notas.txt"}}
	res, err := w.Undo(ctx, "run1", steps, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := states(res); got != "patch:@attached/notas.txt=undone" {
		t.Fatalf("undo %s", got)
	}
	if got, _ := os.ReadFile(filepath.Join(base, "docs", "notas.txt")); string(got) != "hola\nmundo\n" {
		t.Fatalf("after undo %q", got)
	}
	// Sin restos del escrito atómico junto al adjunto.
	list, _ := os.ReadDir(filepath.Join(base, "docs"))
	if len(list) != 2 {
		t.Fatalf("docs: %v", list)
	}
}

func TestAttachedOnlyThatFile(t *testing.T) {
	w, base := attachFix(t)
	for _, p := range []string{"@attached/privado.txt", "@attached/notas.txt/../privado.txt", "@attached/notas.txt/x", "@attached", "@attached/"} {
		if _, err := w.ReadFile(ctx, ReadFileArgs{Path: p}); err == nil {
			t.Fatalf("%s: read allowed", p)
		}
	}
	if _, err := w.ListDir(ctx, ListDirArgs{Path: "@attached/notas.txt"}); err == nil {
		t.Fatal("list_dir of an attachment allowed")
	}
	// Crear otro archivo en su carpeta no se puede.
	c := "x"
	if _, err := w.ProposePatch(ctx, PatchArgs{Path: "@attached/otro.txt", BaseVersion: "new", Content: &c}); err == nil {
		t.Fatal("created a sibling of the attachment")
	}
	// Ni borrar ni mover.
	_, err := w.ProposeDelete(ctx, DeleteArgs{Path: "@attached/notas.txt"})
	wantKind(t, err, KindInvalid)
	_, err = w.ProposeMove(ctx, MoveArgs{From: "@attached/notas.txt", To: "n.txt"})
	wantKind(t, err, KindInvalid)
	_, err = w.ProposeMove(ctx, MoveArgs{From: "a.txt", To: "@attached/notas.txt"})
	wantKind(t, err, KindInvalid)
	// Si el adjunto pasa a ser un enlace a su vecino, deja de leerse.
	docs := filepath.Join(base, "docs")
	os.Remove(filepath.Join(docs, "notas.txt"))
	symlink(t, "privado.txt", filepath.Join(docs, "notas.txt"))
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "@attached/notas.txt"})
	wantKind(t, err, KindOutsideRoot)
	os.Remove(filepath.Join(docs, "notas.txt"))
	symlink(t, filepath.Join(base, "proj", "a.txt"), filepath.Join(docs, "notas.txt"))
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "@attached/notas.txt"})
	wantKind(t, err, KindOutsideRoot)
}

func TestAttachedMissingFolder(t *testing.T) {
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	write(t, filepath.Join(proj, "a.txt"), "uno\n")
	w, err := New([]RootSpec{{Name: "project", Path: proj}}, Options{Home: "-",
		Attached: []Attached{{Name: "x.txt", Path: filepath.Join(base, "gone", "x.txt")}}})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "@attached/x.txt"})
	wantKind(t, err, KindNotFound)
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: "a.txt"}); err != nil {
		t.Fatal(err)
	}
}

func TestCheckAttachment(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	proj := filepath.Join(home, "proj")
	write(t, filepath.Join(proj, "in.txt"), "x")
	write(t, filepath.Join(home, "Downloads", "tesis.pdf"), "%PDF")
	write(t, filepath.Join(home, "Downloads", "server.key"), "k")
	write(t, filepath.Join(home, ".aws", "credentials"), "k")
	write(t, filepath.Join(home, ".config", "app.json"), "{}")
	write(t, filepath.Join(home, "Library", "Cookies", "c.txt"), "c")
	write(t, filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs", "plan.docx"), "d")
	write(t, filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs", ".env"), "d")
	write(t, filepath.Join(base, "otro", "datos.csv"), "a,b")
	symlink(t, filepath.Join(home, "Downloads", "tesis.pdf"), filepath.Join(home, "enlace.pdf"))

	ok := func(p string) AttachmentCheck {
		t.Helper()
		c, err := CheckAttachment(p, proj, home)
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		return c
	}
	// El motivo viaja como código (el panel lo traduce, ADR-0048).
	bad := func(p, want string) {
		t.Helper()
		_, err := CheckAttachment(p, proj, home)
		var ae *AttachError
		if !errors.As(err, &ae) || ae.Code != want {
			t.Fatalf("%s: err = %v, want code %q", p, err, want)
		}
		if want != "bad_path" && ae.Name != filepath.Base(p) {
			t.Fatalf("%s: name %q", p, ae.Name)
		}
	}
	if c := ok(filepath.Join(home, "Downloads", "tesis.pdf")); c.InProject || c.Size != 4 {
		t.Fatalf("tesis: %+v", c)
	}
	if c := ok(filepath.Join(proj, "in.txt")); !c.InProject || c.Rel != "in.txt" {
		t.Fatalf("in project: %+v", c)
	}
	ok(filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs", "plan.docx"))
	ok(filepath.Join(base, "otro", "datos.csv"))
	// Una carpeta del camino que es un enlace se resuelve.
	symlink(t, filepath.Join(home, "Downloads"), filepath.Join(base, "dl"))
	if c := ok(filepath.Join(base, "dl", "tesis.pdf")); c.Path != filepath.Join(realPath(home), "Downloads", "tesis.pdf") {
		t.Fatalf("resolved %q", c.Path)
	}
	bad(filepath.Join(home, "Downloads", "server.key"), "private")
	bad(filepath.Join(home, ".aws", "credentials"), "private")
	bad(filepath.Join(home, ".config", "app.json"), "private")
	bad(filepath.Join(home, "Library", "Cookies", "c.txt"), "private")
	bad(filepath.Join(home, "Library", "Mobile Documents", "com~apple~CloudDocs", ".env"), "private")
	bad(filepath.Join(home, "enlace.pdf"), "symlink")
	bad(filepath.Join(home, "Downloads"), "is_dir")
	bad(filepath.Join(home, "Downloads", "nada.pdf"), "gone")
	bad("Downloads/tesis.pdf", "bad_path")
	bad(filepath.Join(home, "Downloads", "a\nb.pdf"), "bad_path")
}

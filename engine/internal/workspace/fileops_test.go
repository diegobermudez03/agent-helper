package workspace

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

func exists(t *testing.T, p string) bool {
	t.Helper()
	_, err := os.Lstat(p)
	return err == nil
}

func TestDeleteFile(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	p, err := w.ProposeDelete(ctx, DeleteArgs{Path: "src/util.go"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != EntryFile || p.Files != 1 || p.Bytes != int64(len("package src\n// TODO: arreglar\nfunc Util() {}\n")) || p.Path != "src/util.go" {
		t.Fatalf("plan %+v", p)
	}
	if !exists(t, filepath.Join(proj, "src", "util.go")) {
		t.Fatal("proposing deleted the file")
	}
	if st, _ := w.DeleteStatus(ctx, p); st != tools.EffectNotApplied {
		t.Fatalf("status before = %s", st)
	}
	out, err := w.Delete(ctx, p)
	if err != nil || !strings.Contains(out.Text, "Deleted file src/util.go") {
		t.Fatalf("delete: %q %v", out.Text, err)
	}
	if exists(t, filepath.Join(proj, "src", "util.go")) {
		t.Fatal("file still there")
	}
	if st, _ := w.DeleteStatus(ctx, p); st != tools.EffectApplied {
		t.Fatalf("status after = %s", st)
	}
	if _, err := w.Delete(ctx, p); !isNotFound(err) {
		t.Fatalf("deleting twice: %v", err)
	}
}

// Un folder con contenido pide recursive; borrarlo no sigue los symlinks de
// dentro (src/up apunta a la raíz y src/sneaky fuera de ella).
func TestDeleteFolderDoesNotFollowLinks(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	write(t, filepath.Join(proj, "src", "deep", "a.txt"), "a")
	_, err := w.ProposeDelete(ctx, DeleteArgs{Path: "src"})
	if e := wantKind(t, err, KindInvalid); !strings.Contains(e.Message, "recursive true") {
		t.Fatalf("message %q", e.Message)
	}
	p, err := w.ProposeDelete(ctx, DeleteArgs{Path: "src", Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"deep/", "deep/a.txt", "sneaky", "up", "util.go"}
	if p.Kind != EntryDir || p.Files != 4 || p.Dirs != 1 || !slices.Equal(p.Entries, want) {
		t.Fatalf("plan %+v", p)
	}
	if _, err := w.Delete(ctx, p); err != nil {
		t.Fatal(err)
	}
	if exists(t, filepath.Join(proj, "src")) {
		t.Fatal("folder still there")
	}
	for _, keep := range []string{filepath.Join(base, "outside", "secret.txt"), filepath.Join(proj, "main.go")} {
		if !exists(t, keep) {
			t.Fatalf("%s was deleted through a link", keep)
		}
	}
}

func TestDeleteEmptyFolderAndLink(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	if err := os.Mkdir(filepath.Join(proj, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := w.ProposeDelete(ctx, DeleteArgs{Path: "empty"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Delete(ctx, p); err != nil || exists(t, filepath.Join(proj, "empty")) {
		t.Fatalf("empty folder: %v", err)
	}
	// Un symlink que sale de la raíz se borra él, no su destino.
	p, err = w.ProposeDelete(ctx, DeleteArgs{Path: "escape_dir"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != EntrySymlink || p.Link != "../outside" {
		t.Fatalf("plan %+v", p)
	}
	if _, err := w.Delete(ctx, p); err != nil {
		t.Fatal(err)
	}
	if exists(t, filepath.Join(proj, "escape_dir")) || !exists(t, filepath.Join(base, "outside", "secret.txt")) {
		t.Fatal("deleting the link touched its target")
	}
}

func TestDeleteRefused(t *testing.T) {
	w, base := fixture(t)
	cases := []struct {
		path string
		kind Kind
	}{
		{".", KindInvalid},
		{"", KindInvalid},
		{"../outside/secret.txt", KindOutsideRoot},
		{"/etc/hosts", KindOutsideRoot},
		{"escape_dir/secret.txt", KindOutsideRoot}, // a través de un symlink que sale
		{"src/sneaky/secret.txt", KindOutsideRoot},
		{".env", KindSecret},
		{".ssh", KindSecret},
		{".ssh/config", KindSecret},
		{"certs", KindSecret}, // contiene server.pem
		{".git", KindSecret},
		{".git/HEAD", KindSecret},
		{"missing.txt", KindNotFound},
	}
	for _, c := range cases {
		_, err := w.ProposeDelete(ctx, DeleteArgs{Path: c.path, Recursive: true})
		wantKind(t, err, c.kind)
	}
	if !exists(t, filepath.Join(base, "proj", "certs", "server.pem")) {
		t.Fatal("a refused delete removed something")
	}
}

// Si algo cambia entre la propuesta y la aprobación, no se borra nada.
func TestDeleteConflict(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	p, err := w.ProposeDelete(ctx, DeleteArgs{Path: "src", Recursive: true})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(proj, "src", "new.go"), "package src\n")
	_, err = w.Delete(ctx, p)
	wantKind(t, err, KindConflict)
	if !exists(t, filepath.Join(proj, "src", "util.go")) {
		t.Fatal("deleted after a conflict")
	}
	if st, _ := w.DeleteStatus(ctx, p); st != tools.EffectUnknown {
		t.Fatalf("status of a changed folder = %s", st)
	}
	// Un archivo cambiado también.
	p, err = w.ProposeDelete(ctx, DeleteArgs{Path: "main.go"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(proj, "main.go"), "package main // changed\n")
	_, err = w.Delete(ctx, p)
	wantKind(t, err, KindConflict)
}

func TestMoveFile(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	before, _ := os.ReadFile(filepath.Join(proj, "main.go"))
	p, err := w.ProposeMove(ctx, MoveArgs{From: "main.go", To: "cmd/app/main.go"})
	if err != nil {
		t.Fatal(err)
	}
	if p.From != "main.go" || p.To != "cmd/app/main.go" || p.Kind != EntryFile {
		t.Fatalf("plan %+v", p)
	}
	if st, _ := w.MoveStatus(ctx, p); st != tools.EffectNotApplied {
		t.Fatalf("status before = %s", st)
	}
	out, err := w.Move(ctx, p)
	if err != nil || !strings.Contains(out.Text, "Moved file main.go to cmd/app/main.go") {
		t.Fatalf("move: %q %v", out.Text, err)
	}
	after, err := os.ReadFile(filepath.Join(proj, "cmd", "app", "main.go"))
	if err != nil || string(after) != string(before) || exists(t, filepath.Join(proj, "main.go")) {
		t.Fatalf("after move: %q %v", after, err)
	}
	if st, _ := w.MoveStatus(ctx, p); st != tools.EffectApplied {
		t.Fatalf("status after = %s", st)
	}
}

func TestMoveFolder(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	p, err := w.ProposeMove(ctx, MoveArgs{From: "src", To: "lib"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != EntryDir || p.Files != 3 {
		t.Fatalf("plan %+v", p)
	}
	if _, err := w.Move(ctx, p); err != nil {
		t.Fatal(err)
	}
	if !exists(t, filepath.Join(proj, "lib", "util.go")) || exists(t, filepath.Join(proj, "src")) {
		t.Fatal("folder not moved")
	}
}

func TestMoveRefused(t *testing.T) {
	w, base := fixture(t)
	write(t, filepath.Join(base, "proj", "notes.txt"), "n")
	cases := []struct {
		from, to string
		kind     Kind
	}{
		{"notes.txt", "main.go", KindExists},
		{"notes.txt", ".env.local", KindSecret},
		{"notes.txt", "keys/server.key", KindSecret},
		{"notes.txt", ".git/notes.txt", KindSecret},
		{"notes.txt", "../outside/notes.txt", KindOutsideRoot},
		{"notes.txt", "escape_dir/notes.txt", KindOutsideRoot}, // el destino pasa por un symlink que sale
		{"notes.txt", "/tmp/notes.txt", KindOutsideRoot},
		{"notes.txt", ".", KindInvalid},
		{"notes.txt", "notes.txt", KindInvalid},
		{".env", "env.txt", KindSecret},
		{"certs", "public", KindSecret}, // contiene server.pem
		{".git", "git-backup", KindSecret},
		{"escape_dir/secret.txt", "stolen.txt", KindOutsideRoot},
		{"src", "src/inner", KindInvalid},
		{".", "all", KindInvalid},
	}
	for _, c := range cases {
		t.Logf("%s -> %s", c.from, c.to)
		_, err := w.ProposeMove(ctx, MoveArgs{From: c.from, To: c.to})
		wantKind(t, err, c.kind)
	}
	if exists(t, filepath.Join(base, "proj", "stolen.txt")) || exists(t, filepath.Join(base, "outside", "notes.txt")) {
		t.Fatal("a refused move happened")
	}
}

// Si el destino aparece o el origen cambia tras la propuesta, no se mueve.
func TestMoveConflict(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	p, err := w.ProposeMove(ctx, MoveArgs{From: "main.go", To: "app.go"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(proj, "app.go"), "someone else\n")
	_, err = w.Move(ctx, p)
	wantKind(t, err, KindConflict)
	if b, _ := os.ReadFile(filepath.Join(proj, "app.go")); string(b) != "someone else\n" || !exists(t, filepath.Join(proj, "main.go")) {
		t.Fatal("moved over a new file")
	}
	if st, _ := w.MoveStatus(ctx, p); st != tools.EffectUnknown {
		t.Fatalf("status with both present = %s", st)
	}
	p, err = w.ProposeMove(ctx, MoveArgs{From: "src", To: "lib"})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(proj, "src", "util.go"), "changed\n")
	_, err = w.Move(ctx, p)
	wantKind(t, err, KindConflict)
}

// En un disco que no distingue mayúsculas, cambiar solo mayúsculas funciona.
func TestMoveCaseOnly(t *testing.T) {
	w, base := fixture(t)
	proj := filepath.Join(base, "proj")
	if !exists(t, filepath.Join(proj, "MAIN.GO")) {
		t.Skip("case-sensitive file system")
	}
	p, err := w.ProposeMove(ctx, MoveArgs{From: "main.go", To: "Main.go"})
	if err != nil {
		t.Fatal(err)
	}
	if !p.CaseOnly {
		t.Fatalf("plan %+v", p)
	}
	if _, err := w.Move(ctx, p); err != nil {
		t.Fatal(err)
	}
	names, _ := os.ReadDir(proj)
	found := false
	for _, n := range names {
		found = found || n.Name() == "Main.go"
	}
	if !found {
		t.Fatal("name did not change")
	}
}

// Las herramientas no corren sin propuesta: ejecutarlas por el registro las
// rechaza sin tocar nada.
func TestEffectToolsNeedApproval(t *testing.T) {
	w, base := fixture(t)
	reg := tools.NewRegistry()
	if err := w.Register(reg); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, args string }{
		{"delete_path", `{"path":"main.go"}`},
		{"move_path", `{"from":"main.go","to":"x.go"}`},
	} {
		def, _ := reg.Get(c.name)
		if def.Effect == nil || !def.SideEffects || def.PermissionClass() != tools.ClassFileChange {
			t.Fatalf("%s: %+v", c.name, def)
		}
		if _, err := reg.Execute(ctx, c.name, []byte(c.args)); err != tools.ErrNeedsApproval {
			t.Fatalf("%s ran without approval: %v", c.name, err)
		}
	}
	if !exists(t, filepath.Join(base, "proj", "main.go")) {
		t.Fatal("main.go touched")
	}
}

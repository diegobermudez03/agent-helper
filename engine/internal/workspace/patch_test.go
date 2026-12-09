package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

func versionOf(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return Version(b)
}

func readString(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// noTempFiles comprueba que no quedó ningún temporal de escritura.
func noTempFiles(t *testing.T, root string) {
	t.Helper()
	filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err == nil && strings.HasPrefix(d.Name(), tempPrefix) {
			t.Errorf("temporal sin borrar: %s", p)
		}
		return nil
	})
}

const mainGo = "package main\n\nfunc main() {\n\tprintln(\"hola\")\n}\n"

// patchFixture crea base/proj (la raíz) y base/outside.
func patchFixture(t *testing.T, opts Options) (*Workspace, string) {
	t.Helper()
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	write(t, filepath.Join(base, "outside", "x.txt"), "outside\n")
	write(t, filepath.Join(proj, "main.go"), mainGo)
	write(t, filepath.Join(proj, ".env"), "API_KEY=secreto\n")
	write(t, filepath.Join(proj, "bin.dat"), "a\x00b")
	w, err := New([]RootSpec{{Name: "proj", Path: proj}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, proj
}

func TestProposeThenApply(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	file := filepath.Join(proj, "main.go")
	if err := os.Chmod(file, 0o755); err != nil {
		t.Fatal(err)
	}
	base := versionOf(t, file)

	p, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: base, Edits: []Edit{
		{OldText: "println(\"hola\")", NewText: "println(\"adiós\")"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	wantDiff := "--- a/main.go\n+++ b/main.go\n@@ -1,5 +1,5 @@\n package main\n \n func main() {\n-\tprintln(\"hola\")\n+\tprintln(\"adiós\")\n }\n"
	if p.Diff != wantDiff {
		t.Fatalf("diff:\n%s", p.Diff)
	}
	if p.Stats.Added != 1 || p.Stats.Removed != 1 || p.Create || p.BaseVersion != base {
		t.Fatalf("propuesta: %+v", p)
	}
	// Proponer no escribe.
	if readString(t, file) != mainGo {
		t.Fatal("la propuesta escribió el archivo")
	}

	v, err := w.ApplyPatch(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(mainGo, "hola", "adiós", 1)
	if got := readString(t, file); got != want {
		t.Fatalf("contenido = %q", got)
	}
	if v != Version([]byte(want)) || v != p.NewVersion {
		t.Fatalf("versión = %s", v)
	}
	// Windows no tiene bits de permiso (ADR-0052).
	if info, _ := os.Stat(file); runtime.GOOS != "windows" && info.Mode().Perm() != 0o755 {
		t.Errorf("permisos = %v, se deben conservar", info.Mode().Perm())
	}
	noTempFiles(t, proj)

	// La misma propuesta no se puede aplicar dos veces: su base ya no es la actual.
	_, err = w.ApplyPatch(ctx, p)
	wantKind(t, err, KindStale)

	// read_file muestra la versión nueva, que sirve para el siguiente parche.
	out, err := w.ReadFile(ctx, ReadFileArgs{Path: "main.go"})
	if err != nil || !strings.Contains(out.Text, "version "+v+")") {
		t.Fatalf("read_file: %q, %v", out.Text, err)
	}
}

func TestStaleBaseVersionIsBlocked(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	file := filepath.Join(proj, "main.go")
	old := versionOf(t, file)
	write(t, file, mainGo+"// cambio de otro editor\n")

	_, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: old, Edits: []Edit{{OldText: "hola", NewText: "x"}}})
	e := wantKind(t, err, KindStale)
	if !strings.Contains(e.Message, "read it again") {
		t.Errorf("mensaje: %s", e.Message)
	}
	_, err = w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: "0000000000000000", Edits: []Edit{{OldText: "hola", NewText: "x"}}})
	wantKind(t, err, KindStale)
	// Mayúsculas y espacios en la versión se toleran.
	_, err = w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: " " + strings.ToUpper(versionOf(t, file)) + " ", Edits: []Edit{{OldText: "hola", NewText: "x"}}})
	if err != nil {
		t.Fatal(err)
	}
}

func TestEditMatching(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	write(t, filepath.Join(proj, "dup.txt"), "x = 1\ny = 2\nx = 1\n")
	write(t, filepath.Join(proj, "crlf.txt"), "uno\r\ndos\r\ntres\r\n")
	dup := versionOf(t, filepath.Join(proj, "dup.txt"))
	mv := versionOf(t, filepath.Join(proj, "main.go"))

	t.Run("contexto que no coincide", func(t *testing.T) {
		_, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: mv, Edits: []Edit{{OldText: "func main() {\n    println(\"hola\")", NewText: "x"}}})
		e := wantKind(t, err, KindNoMatch)
		if !strings.Contains(e.Message, "edits[0].old_text was not found") {
			t.Errorf("mensaje: %s", e.Message)
		}
	})
	t.Run("números de línea copiados", func(t *testing.T) {
		_, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: mv, Edits: []Edit{{OldText: "4\tprintln", NewText: "x"}}})
		wantKind(t, err, KindNoMatch)
	})
	t.Run("ambiguo", func(t *testing.T) {
		_, err := w.ProposePatch(ctx, PatchArgs{Path: "dup.txt", BaseVersion: dup, Edits: []Edit{{OldText: "x = 1", NewText: "x = 3"}}})
		e := wantKind(t, err, KindNoMatch)
		if !strings.Contains(e.Message, "matches 2 places") {
			t.Errorf("mensaje: %s", e.Message)
		}
		// Con más contexto queda único.
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "dup.txt", BaseVersion: dup, Edits: []Edit{{OldText: "y = 2\nx = 1", NewText: "y = 2\nx = 3"}}})
		if err != nil || string(p.NewContent) != "x = 1\ny = 2\nx = 3\n" {
			t.Fatalf("%v", err)
		}
	})
	t.Run("varios bloques", func(t *testing.T) {
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "dup.txt", BaseVersion: dup, Edits: []Edit{
			{OldText: "\nx = 1\n", NewText: "\nx = 9\n"},
			{OldText: "x = 1\ny", NewText: "x = 0\ny"},
		}})
		if err != nil || string(p.NewContent) != "x = 0\ny = 2\nx = 9\n" {
			t.Fatalf("%q, %v", p.NewContent, err)
		}
	})
	t.Run("bloques solapados", func(t *testing.T) {
		_, err := w.ProposePatch(ctx, PatchArgs{Path: "dup.txt", BaseVersion: dup, Edits: []Edit{
			{OldText: "y = 2\nx", NewText: "a"},
			{OldText: "1\ny = 2", NewText: "b"},
		}})
		e := wantKind(t, err, KindInvalid)
		if !strings.Contains(e.Message, "overlap") {
			t.Errorf("mensaje: %s", e.Message)
		}
	})
	t.Run("sin cambios", func(t *testing.T) {
		_, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: mv, Edits: []Edit{{OldText: "hola", NewText: "hola"}}})
		wantKind(t, err, KindInvalid)
	})
	t.Run("CRLF", func(t *testing.T) {
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "crlf.txt", BaseVersion: versionOf(t, filepath.Join(proj, "crlf.txt")), Edits: []Edit{{OldText: "uno\ndos\n", NewText: "uno\n2\n"}}})
		if err != nil || string(p.NewContent) != "uno\r\n2\r\ntres\r\n" {
			t.Fatalf("%q, %v", p.NewContent, err)
		}
	})
	t.Run("borrar texto", func(t *testing.T) {
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "dup.txt", BaseVersion: dup, Edits: []Edit{{OldText: "y = 2\n", NewText: ""}}})
		if err != nil || string(p.NewContent) != "x = 1\nx = 1\n" {
			t.Fatalf("%q, %v", p.NewContent, err)
		}
	})
}

func TestCreateFile(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	content := "package util\n"
	p, err := w.ProposePatch(ctx, PatchArgs{Path: "pkg/util/util.go", BaseVersion: "new", Content: &content})
	if err != nil {
		t.Fatal(err)
	}
	if p.Diff != "--- /dev/null\n+++ b/pkg/util/util.go\n@@ -0,0 +1 @@\n+package util\n" || !p.Create {
		t.Fatalf("diff:\n%s", p.Diff)
	}
	if _, err := os.Stat(filepath.Join(proj, "pkg")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("la propuesta creó carpetas")
	}
	if _, err := w.ApplyPatch(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got := readString(t, filepath.Join(proj, "pkg", "util", "util.go")); got != content {
		t.Fatalf("contenido = %q", got)
	}
	noTempFiles(t, proj)

	// Crear sobre un archivo existente se rechaza.
	_, err = w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: "new", Content: &content})
	wantKind(t, err, KindExists)
	// Aplicar otra vez la misma propuesta: el archivo ya existe.
	_, err = w.ApplyPatch(ctx, p)
	wantKind(t, err, KindConflict)

	// Archivo vacío.
	empty := ""
	p, err = w.ProposePatch(ctx, PatchArgs{Path: "vacío.txt", BaseVersion: "new", Content: &empty})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.ApplyPatch(ctx, p); err != nil {
		t.Fatal(err)
	}
	if got := readString(t, filepath.Join(proj, "vacío.txt")); got != "" {
		t.Fatalf("contenido = %q", got)
	}
}

func TestChangesBetweenProposalAndApply(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	file := filepath.Join(proj, "main.go")
	propose := func() *Proposal {
		t.Helper()
		write(t, file, mainGo)
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: Version([]byte(mainGo)), Edits: []Edit{{OldText: "hola", NewText: "chao"}}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("archivo borrado", func(t *testing.T) {
		p := propose()
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		_, err := w.ApplyPatch(ctx, p)
		e := wantKind(t, err, KindConflict)
		if !strings.Contains(e.Message, "deleted") {
			t.Errorf("mensaje: %s", e.Message)
		}
		if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
			t.Error("no debe recrear el archivo borrado")
		}
		noTempFiles(t, proj)
	})
	t.Run("archivo modificado", func(t *testing.T) {
		p := propose()
		write(t, file, mainGo+"// otro editor\n")
		_, err := w.ApplyPatch(ctx, p)
		wantKind(t, err, KindStale)
		if readString(t, file) != mainGo+"// otro editor\n" {
			t.Error("se sobrescribió el cambio de otro editor")
		}
	})
	t.Run("archivo creado antes de aplicar", func(t *testing.T) {
		c := "nuevo\n"
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "late.txt", BaseVersion: "new", Content: &c})
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(proj, "late.txt"), "de otro\n")
		_, err = w.ApplyPatch(ctx, p)
		wantKind(t, err, KindConflict)
		if readString(t, filepath.Join(proj, "late.txt")) != "de otro\n" {
			t.Error("se sobrescribió el archivo creado por otro")
		}
	})
	t.Run("la ruta ahora es un symlink a otro archivo", func(t *testing.T) {
		p := propose()
		write(t, filepath.Join(proj, "other.go"), mainGo)
		os.Remove(file)
		symlink(t, "other.go", file)
		_, err := w.ApplyPatch(ctx, p)
		wantKind(t, err, KindConflict)
		os.Remove(file)
	})
	t.Run("propuesta alterada", func(t *testing.T) {
		p := propose()
		p.NewContent = []byte("otra cosa")
		_, err := w.ApplyPatch(ctx, p)
		wantKind(t, err, KindInvalid)
		if readString(t, file) != mainGo {
			t.Error("se escribió una propuesta alterada")
		}
	})
	t.Run("propuesta persistida en JSON", func(t *testing.T) {
		p := propose()
		raw, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		var back Proposal
		if err := json.Unmarshal(raw, &back); err != nil {
			t.Fatal(err)
		}
		if _, err := w.ApplyPatch(ctx, &back); err != nil {
			t.Fatal(err)
		}
		if readString(t, file) != strings.Replace(mainGo, "hola", "chao", 1) {
			t.Error("contenido incorrecto")
		}
	})
	t.Run("contexto cancelado", func(t *testing.T) {
		p := propose()
		c, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := w.ApplyPatch(c, p); !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v", err)
		}
		if readString(t, file) != mainGo {
			t.Error("escribió con el contexto cancelado")
		}
	})
}

// TestAtomicWriteCheckFailure simula un cambio justo antes del rename: el
// destino queda intacto y el temporal se borra.
func TestAtomicWriteCheckFailure(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	r := w.roots[0].r
	boom := errf(KindStale, "main.go", "changed")
	for _, create := range []bool{false, true} {
		rel := "main.go"
		if create {
			rel = "nuevo.txt"
		}
		err := writeAtomic(r, rel, []byte("X"), 0o644, create, func() error { return boom }, rel)
		if !errors.Is(err, boom) {
			t.Fatalf("err = %v", err)
		}
		noTempFiles(t, proj)
	}
	if readString(t, filepath.Join(proj, "main.go")) != mainGo {
		t.Error("destino modificado")
	}
	if _, err := os.Stat(filepath.Join(proj, "nuevo.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Error("se creó el archivo")
	}
}

func TestPatchSecurity(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	base := filepath.Dir(proj)
	write(t, filepath.Join(proj, "src", "a.go"), "package src\n")
	symlink(t, "../outside", filepath.Join(proj, "escape_dir"))
	symlink(t, "../outside/x.txt", filepath.Join(proj, "escape_file"))
	symlink(t, "missing.txt", filepath.Join(proj, "dangling"))
	symlink(t, ".env", filepath.Join(proj, "env_alias"))
	symlink(t, "src/a.go", filepath.Join(proj, "alias.go"))
	c := "x\n"
	anyEdit := []Edit{{OldText: "x", NewText: "y"}}

	cases := []struct {
		name string
		args PatchArgs
		kind Kind
	}{
		{"relativa hacia fuera", PatchArgs{Path: "../outside/x.txt", BaseVersion: "x", Edits: anyEdit}, KindOutsideRoot},
		{"crear fuera", PatchArgs{Path: "../outside/new.txt", BaseVersion: "new", Content: &c}, KindOutsideRoot},
		{"absoluta", PatchArgs{Path: filepath.Join(base, "outside", "x.txt"), BaseVersion: "x", Edits: anyEdit}, KindOutsideRoot},
		{"symlink a archivo de fuera", PatchArgs{Path: "escape_file", BaseVersion: "x", Edits: anyEdit}, KindOutsideRoot},
		{"crear vía symlink a carpeta de fuera", PatchArgs{Path: "escape_dir/new.txt", BaseVersion: "new", Content: &c}, KindOutsideRoot},
		{"crear vía symlink colgante", PatchArgs{Path: "dangling", BaseVersion: "new", Content: &c}, KindNotFound},
		{"secreto", PatchArgs{Path: ".env", BaseVersion: "x", Edits: anyEdit}, KindSecret},
		{"secreto vía symlink", PatchArgs{Path: "env_alias", BaseVersion: "x", Edits: anyEdit}, KindSecret},
		{"crear secreto", PatchArgs{Path: "config/.env.local", BaseVersion: "new", Content: &c}, KindSecret},
		{"crear llave", PatchArgs{Path: "server.key", BaseVersion: "new", Content: &c}, KindSecret},
		{"crear dentro de carpeta secreta", PatchArgs{Path: ".ssh/config", BaseVersion: "new", Content: &c}, KindSecret},
		{"carpeta", PatchArgs{Path: "src", BaseVersion: "x", Edits: anyEdit}, KindIsDir},
		{"raíz", PatchArgs{Path: ".", BaseVersion: "new", Content: &c}, KindIsDir},
		{"binario", PatchArgs{Path: "bin.dat", BaseVersion: Version([]byte("a\x00b")), Edits: []Edit{{OldText: "a", NewText: "b"}}}, KindBinary},
		{"bajo un archivo", PatchArgs{Path: "main.go/x.txt", BaseVersion: "new", Content: &c}, KindNotDir},
		{"inexistente sin new", PatchArgs{Path: "nope.txt", BaseVersion: "abc", Edits: anyEdit}, KindNotFound},
		{"new con edits", PatchArgs{Path: "n.txt", BaseVersion: "new", Edits: anyEdit}, KindInvalid},
		{"content sin new", PatchArgs{Path: "main.go", BaseVersion: "abc", Content: &c}, KindInvalid},
		{"sin edits", PatchArgs{Path: "main.go", BaseVersion: "abc"}, KindInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := w.ProposePatch(ctx, tc.args)
			e := wantKind(t, err, tc.kind)
			// Solo se exige no filtrar rutas que el modelo no envió.
			if !filepath.IsAbs(tc.args.Path) && strings.Contains(e.Error(), base) {
				t.Errorf("el error expone la ruta absoluta: %v", e)
			}
		})
	}
	if readString(t, filepath.Join(base, "outside", "x.txt")) != "outside\n" {
		t.Error("se modificó un archivo de fuera")
	}

	// Un symlink dentro de la raíz se respeta: se escribe el destino real y
	// el symlink sigue siendo symlink.
	p, err := w.ProposePatch(ctx, PatchArgs{Path: "alias.go", BaseVersion: Version([]byte("package src\n")), Edits: []Edit{{OldText: "src", NewText: "fuente"}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Path != "src/a.go" || !strings.HasPrefix(p.Diff, "--- a/src/a.go\n") {
		t.Fatalf("ruta real: %s", p.Path)
	}
	if _, err := w.ApplyPatch(ctx, p); err != nil {
		t.Fatal(err)
	}
	if readString(t, filepath.Join(proj, "src", "a.go")) != "package fuente\n" {
		t.Error("no se escribió el destino")
	}
	if info, err := os.Lstat(filepath.Join(proj, "alias.go")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Error("el symlink fue reemplazado")
	}
}

// TestApplyPatchToolNeedsApproval prueba el flujo completo vía el registro:
// sin aprobación no se escribe.
func TestApplyPatchToolNeedsApproval(t *testing.T) {
	var seen *Proposal
	decision := false
	var approveErr error
	w, proj := patchFixture(t, Options{ApprovePatch: func(_ context.Context, p *Proposal) (bool, error) {
		seen = p
		return decision, approveErr
	}})
	file := filepath.Join(proj, "main.go")
	reg := tools.NewRegistry()
	if err := w.Register(reg); err != nil {
		t.Fatal(err)
	}
	args, _ := json.Marshal(map[string]any{
		"path":         "main.go",
		"base_version": Version([]byte(mainGo)),
		"edits":        []map[string]string{{"old_text": "hola", "new_text": "mundo"}},
	})

	// Rechazado por el usuario.
	_, err := reg.Execute(ctx, "apply_patch", args)
	wantKind(t, err, KindRejected)
	if !IsDenied(err) || seen == nil || !strings.Contains(seen.Diff, "+\tprintln(\"mundo\")") {
		t.Fatalf("el aprobador debe ver el diff; denied=%v", IsDenied(err))
	}
	if readString(t, file) != mainGo {
		t.Fatal("escribió sin aprobación")
	}

	// Error del canal de aprobación.
	approveErr = errors.New("ui caída")
	if _, err := reg.Execute(ctx, "apply_patch", args); !errors.Is(err, approveErr) {
		t.Fatalf("err = %v", err)
	}
	approveErr = nil
	if readString(t, file) != mainGo {
		t.Fatal("escribió con error de aprobación")
	}

	// Aprobado.
	decision = true
	out, err := reg.Execute(ctx, "apply_patch", args)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(mainGo, "hola", "mundo", 1)
	if readString(t, file) != want {
		t.Fatal("no se aplicó")
	}
	if !strings.HasPrefix(out.Text, "Patched main.go (+1 -1 lines). New version: "+Version([]byte(want))) || !strings.Contains(out.Text, "@@ -1,5 +1,5 @@") {
		t.Errorf("salida: %q", out.Text)
	}

	// Crear vía la herramienta.
	out, err = reg.Execute(ctx, "apply_patch", json.RawMessage(`{"path":"docs/a.md","base_version":"new","content":"# A\n"}`))
	if err != nil || !strings.HasPrefix(out.Text, "Created docs/a.md (+1 -0 lines)") {
		t.Fatalf("%q, %v", out.Text, err)
	}

	// El esquema rechaza propiedades desconocidas y edits vacíos.
	if _, err := reg.Execute(ctx, "apply_patch", json.RawMessage(`{"path":"main.go","base_version":"x","edits":[{"old_text":"","new_text":"y"}]}`)); err == nil {
		t.Error("old_text vacío debe rechazarse")
	}
	if _, err := reg.Execute(ctx, "apply_patch", json.RawMessage(`{"path":"main.go","base_version":"x","diff":"..."}`)); err == nil {
		t.Error("propiedad desconocida")
	}
}

func TestApplyPatchToolWithoutApprover(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	reg := tools.NewRegistry()
	if err := w.Register(reg); err != nil {
		t.Fatal(err)
	}
	_, err := reg.Execute(ctx, "apply_patch", json.RawMessage(`{"path":"n.txt","base_version":"new","content":"x"}`))
	wantKind(t, err, KindRejected)
	if _, err := os.Stat(filepath.Join(proj, "n.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("escribió sin canal de aprobación")
	}
}

func TestPatchMultipleRoots(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, filepath.Join(b, "y.txt"), "hello\n")
	w, err := New([]RootSpec{{Name: "front", Path: a}, {Name: "back", Path: b}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	p, err := w.ProposePatch(ctx, PatchArgs{Path: "back/y.txt", BaseVersion: Version([]byte("hello\n")), Edits: []Edit{{OldText: "hello", NewText: "bye"}}})
	if err != nil {
		t.Fatal(err)
	}
	if p.Root != "back" || p.Rel != "y.txt" || !strings.HasPrefix(p.Diff, "--- a/back/y.txt") {
		t.Fatalf("propuesta: %+v", p)
	}
	if _, err := w.ApplyPatch(ctx, p); err != nil {
		t.Fatal(err)
	}
	if readString(t, filepath.Join(b, "y.txt")) != "bye\n" {
		t.Error("no se aplicó")
	}
	c := "x"
	_, err = w.ProposePatch(ctx, PatchArgs{Path: "new.txt", BaseVersion: "new", Content: &c})
	wantKind(t, err, KindNotFound) // "new.txt" no es una raíz
}

func TestPatchStatus(t *testing.T) {
	w, proj := patchFixture(t, Options{})
	file := filepath.Join(proj, "main.go")
	edit := func() *Proposal {
		p, err := w.ProposePatch(ctx, PatchArgs{Path: "main.go", BaseVersion: versionOf(t, file), Edits: []Edit{{OldText: "hola", NewText: "chao"}}})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	status := func(p *Proposal, want PatchState) {
		t.Helper()
		got, err := w.PatchStatus(ctx, p)
		if err != nil || got != want {
			t.Fatalf("status = %s, %v; want %s", got, err, want)
		}
	}

	p := edit()
	status(p, PatchNotApplied)
	if _, err := w.ApplyPatch(ctx, p); err != nil {
		t.Fatal(err)
	}
	status(p, PatchApplied)
	write(t, file, "otra cosa\n")
	status(p, PatchUnknown)
	os.Remove(file)
	status(p, PatchUnknown)

	content := "nuevo\n"
	c, err := w.ProposePatch(ctx, PatchArgs{Path: "dir/nuevo.txt", BaseVersion: "new", Content: &content})
	if err != nil {
		t.Fatal(err)
	}
	status(c, PatchNotApplied)
	if _, err := w.ApplyPatch(ctx, c); err != nil {
		t.Fatal(err)
	}
	status(c, PatchApplied)
	write(t, filepath.Join(proj, "dir", "nuevo.txt"), "distinto\n")
	status(c, PatchUnknown)

	// Una propuesta de otra raíz o con la ruta real cambiada no se da por aplicada.
	other := *c
	other.Root = "otra"
	status(&other, PatchUnknown)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := w.PatchStatus(cancelled, c); err == nil {
		t.Fatal("cancelled context accepted")
	}
}

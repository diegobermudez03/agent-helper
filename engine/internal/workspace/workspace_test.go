package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

var ctx = context.Background()

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func symlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks no disponibles: %v", err)
	}
}

// fixture crea:
//
//	base/outside/secret.txt         fuera de la raíz
//	base/proj/...                   la raíz autorizada, con symlinks de escape
func fixture(t *testing.T) (*Workspace, string) {
	t.Helper()
	base := t.TempDir()
	proj := filepath.Join(base, "proj")
	outside := filepath.Join(base, "outside")
	write(t, filepath.Join(outside, "secret.txt"), "TODO outside secret\n")
	write(t, filepath.Join(proj, "main.go"), "package main\n\nfunc main() {\n\tprintln(\"hola\")\n}\n")
	write(t, filepath.Join(proj, "src", "util.go"), "package src\n// TODO: arreglar\nfunc Util() {}\n")
	write(t, filepath.Join(proj, ".env"), "API_KEY=TODO-supersecret\n")
	write(t, filepath.Join(proj, ".env.example"), "API_KEY=\n")
	write(t, filepath.Join(proj, "certs", "server.pem"), "TODO pem\n")
	write(t, filepath.Join(proj, ".ssh", "config"), "Host TODO\n")
	write(t, filepath.Join(proj, ".git", "HEAD"), "TODO ref\n")
	write(t, filepath.Join(proj, "node_modules", "x.js"), "// TODO\n")
	write(t, filepath.Join(proj, "bin.dat"), "TODO\x00\x01\x02")

	symlink(t, "../outside/secret.txt", filepath.Join(proj, "escape_rel"))
	symlink(t, filepath.Join(outside, "secret.txt"), filepath.Join(proj, "escape_abs"))
	symlink(t, "../outside", filepath.Join(proj, "escape_dir"))
	symlink(t, "chain2", filepath.Join(proj, "chain1"))
	symlink(t, "src/../../outside/secret.txt", filepath.Join(proj, "chain2"))
	symlink(t, "chain_ok2", filepath.Join(proj, "chain_ok1"))
	symlink(t, "src/util.go", filepath.Join(proj, "chain_ok2"))
	symlink(t, ".env", filepath.Join(proj, "env_alias"))
	symlink(t, "loopB", filepath.Join(proj, "loopA"))
	symlink(t, "loopA", filepath.Join(proj, "loopB"))
	symlink(t, "..", filepath.Join(proj, "src", "up"))
	symlink(t, "../../outside", filepath.Join(proj, "src", "sneaky"))

	w, err := New([]RootSpec{{Name: "proj", Path: proj}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, base
}

func wantKind(t *testing.T, err error, kind Kind) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Kind != kind {
		t.Fatalf("err = %v, want kind %s", err, kind)
	}
	return e
}

func TestEscapesAreRejected(t *testing.T) {
	w, base := fixture(t)
	tests := []struct {
		path string
		kind Kind
	}{
		{"../outside/secret.txt", KindOutsideRoot},
		{"src/../../outside/secret.txt", KindOutsideRoot},
		{"..", KindOutsideRoot},
		{filepath.Join(base, "outside", "secret.txt"), KindOutsideRoot},
		{"/etc/passwd", KindOutsideRoot},
		{"escape_rel", KindOutsideRoot},
		{"escape_abs", KindOutsideRoot},
		{"escape_dir/secret.txt", KindOutsideRoot},
		{"chain1", KindOutsideRoot},
		{"src/sneaky/secret.txt", KindOutsideRoot},
		{"src/up/src/up/escape_dir/secret.txt", KindOutsideRoot},
		// La limpieza es léxica antes de resolver: queda src/escape_rel.
		{"src/up/../escape_rel", KindNotFound},
		{"loopA", KindSymlinkLoop},
		{"a\x00b", KindInvalid},
		{strings.Repeat("a/", MaxPathChars), KindInvalid},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			_, err := w.ReadFile(ctx, ReadFileArgs{Path: tc.path})
			e := wantKind(t, err, tc.kind)
			if strings.Contains(e.Error(), base) && !filepath.IsAbs(tc.path) {
				t.Errorf("el error expone una ruta absoluta: %v", e)
			}
			if tc.kind == KindOutsideRoot && !IsDenied(err) {
				t.Errorf("IsDenied = false para %v", err)
			}
		})
	}
	// list_dir y search_files usan la misma resolución.
	_, err := w.ListDir(ctx, ListDirArgs{Path: "escape_dir"})
	wantKind(t, err, KindOutsideRoot)
	_, err = w.SearchFiles(ctx, SearchArgs{Query: "TODO", Path: "src/sneaky"})
	wantKind(t, err, KindOutsideRoot)
}

// Segunda capa: aunque la resolución propia fallara, os.Root no deja salir.
func TestOSRootBlocksEscapes(t *testing.T) {
	w, _ := fixture(t)
	for _, p := range []string{"escape_rel", "escape_abs", "chain1", "escape_dir/secret.txt", "../outside/secret.txt"} {
		if f, err := w.roots[0].r.Open(p); err == nil {
			f.Close()
			t.Errorf("os.Root abrió %s", p)
		}
	}
}

func TestSymlinksInsideRoot(t *testing.T) {
	w, _ := fixture(t)
	for _, p := range []string{"chain_ok1", "src/up/src/util.go", "./src/../src/util.go"} {
		out, err := w.ReadFile(ctx, ReadFileArgs{Path: p})
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		// La cabecera muestra la ruta real.
		if !strings.HasPrefix(out.Text, "src/util.go (lines 1-3 of 3, version "+Version([]byte("package src\n// TODO: arreglar\nfunc Util() {}\n"))+")") {
			t.Errorf("%s: %q", p, out.Text)
		}
	}
}

func TestSecretsAreExcluded(t *testing.T) {
	w, _ := fixture(t)
	for _, p := range []string{".env", ".ENV", "env_alias", "certs/server.pem", ".ssh/config", "src/up/.env"} {
		_, err := w.ReadFile(ctx, ReadFileArgs{Path: p})
		wantKind(t, err, KindSecret)
		if !IsDenied(err) {
			t.Errorf("%s: IsDenied = false", p)
		}
	}
	_, err := w.ListDir(ctx, ListDirArgs{Path: ".ssh"})
	wantKind(t, err, KindSecret)
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: ".env.example"}); err != nil {
		t.Fatalf("la plantilla .env.example debe poder leerse: %v", err)
	}
}

func TestDenylist(t *testing.T) {
	d, err := NewDenylist([]string{"*.secret", "config/prod/*", "vault", "!keep.secret"})
	if err != nil {
		t.Fatal(err)
	}
	tests := map[string]bool{
		"a.secret":           true,
		"deep/dir/B.SECRET":  true,
		"keep.secret":        false,
		"config/prod/db.yml": true,
		"config/dev/db.yml":  false,
		"other/config/prod/": false,
		"vault":              true,
		"vault/inner/x.txt":  true,
		"src/vaulted.go":     false,
		"":                   false,
	}
	for p, want := range tests {
		if got := d.Match(p); got != want {
			t.Errorf("Match(%q) = %v, want %v", p, got, want)
		}
	}
	if _, err := NewDenylist([]string{"[a-"}); err == nil {
		t.Error("se esperaba error por patrón inválido")
	}
	if _, err := NewDenylist([]string{"!"}); err == nil {
		t.Error("se esperaba error por patrón vacío")
	}
}

func TestCustomSecretPatterns(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, ".env"), "x\n")
	write(t, filepath.Join(dir, "private.txt"), "x\n")
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{SecretPatterns: []string{"private.*"}})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "private.txt"})
	wantKind(t, err, KindSecret)
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: ".env"}); err != nil {
		t.Fatalf("la lista configurada sustituye a la por defecto: %v", err)
	}
}

func lines(n int, f func(i int) string) string {
	var b strings.Builder
	for i := 1; i <= n; i++ {
		b.WriteString(f(i))
		b.WriteByte('\n')
	}
	return b.String()
}

func TestReadFileRanges(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "n.txt"), lines(1000, func(i int) string { return fmt.Sprintf("line %d", i) }))
	nv := versionOf(t, filepath.Join(dir, "n.txt"))
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	tests := []struct {
		name          string
		args          ReadFileArgs
		header, first string
		last          string
		truncated     bool
		footer        string
	}{
		{name: "por defecto", args: ReadFileArgs{Path: "n.txt"}, header: "n.txt (lines 1-400 of 1000, version " + nv + "; more from start_line 401)", first: "1\tline 1", last: "400\tline 400", truncated: true, footer: "401"},
		{name: "intervalo", args: ReadFileArgs{Path: "n.txt", StartLine: 37, EndLine: 70}, header: "n.txt (lines 37-70 of 1000, version " + nv + ")", first: "37\tline 37", last: "70\tline 70"},
		{name: "final", args: ReadFileArgs{Path: "n.txt", StartLine: 995}, header: "n.txt (lines 995-1000 of 1000, version " + nv + ")", first: "995\tline 995", last: "1000\tline 1000"},
		{name: "end_line pasado el final", args: ReadFileArgs{Path: "n.txt", StartLine: 999, EndLine: 5000}, header: "n.txt (lines 999-1000 of 1000, version " + nv + ")", first: "999\tline 999", last: "1000\tline 1000"},
		{name: "más de 400 pedidas", args: ReadFileArgs{Path: "n.txt", StartLine: 100, EndLine: 900}, header: "n.txt (lines 100-499 of 1000, version " + nv + "; more from start_line 500)", first: "100\tline 100", last: "499\tline 499", truncated: true, footer: "500"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := w.ReadFile(ctx, tc.args)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.Split(strings.TrimSuffix(out.Text, "\n"), "\n")
			if got[0] != tc.header || got[1] != tc.first {
				t.Fatalf("inicio = %q / %q", got[0], got[1])
			}
			// El texto cortado no lleva aviso al final: la cabecera dice desde
			// dónde seguir y More lo da para read_more (TASK-051).
			last := got[len(got)-1]
			if tc.truncated && (out.More == nil || out.More.Path != "n.txt" || fmt.Sprint(out.More.StartLine) != tc.footer) {
				t.Errorf("more = %+v, want start_line %s", out.More, tc.footer)
			}
			if !tc.truncated && out.More != nil {
				t.Errorf("more = %+v", out.More)
			}
			if last != tc.last || out.Truncated != tc.truncated {
				t.Errorf("última = %q, truncated = %v", last, out.Truncated)
			}
		})
	}

	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "n.txt", StartLine: 1001})
	wantKind(t, err, KindInvalid)
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "n.txt", StartLine: 10, EndLine: 9})
	wantKind(t, err, KindInvalid)
}

func TestReadFileLimitsAndFormats(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "wide.txt"), lines(100, func(int) string { return strings.Repeat("x", 1500) }))
	write(t, filepath.Join(dir, "long.txt"), strings.Repeat("y", 5000)+"\nshort\n")
	write(t, filepath.Join(dir, "rune.txt"), strings.Repeat("a", MaxLineBytes-1)+"ñ tail\n")
	write(t, filepath.Join(dir, "crlf.txt"), "a\r\nb\r\n")
	write(t, filepath.Join(dir, "nonl.txt"), "a\nb")
	write(t, filepath.Join(dir, "empty.txt"), "")
	write(t, filepath.Join(dir, "bin.dat"), "abc\x00def")
	write(t, filepath.Join(dir, "sub", "x.txt"), "x")
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	out, err := w.ReadFile(ctx, ReadFileArgs{Path: "wide.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || len(out.Text) > MaxReadBytes+200 {
		t.Fatalf("límite de bytes: truncated = %v, len = %d", out.Truncated, len(out.Text))
	}
	shown := MaxReadBytes / (1500 + 4)
	if !strings.Contains(out.Text, fmt.Sprintf("; more from start_line %d)\n", shown+1)) || out.More == nil || out.More.StartLine != shown+1 {
		t.Errorf("cabecera inesperada: %q", out.Text[:120])
	}

	out, err = w.ReadFile(ctx, ReadFileArgs{Path: "long.txt"})
	if err != nil {
		t.Fatal(err)
	}
	want := "long.txt (lines 1-2 of 2, version " + versionOf(t, filepath.Join(dir, "long.txt")) + ")\n1\t" + strings.Repeat("y", MaxLineBytes) + fmt.Sprintf(" … [line cut at %d bytes]\n2\tshort\n", MaxLineBytes)
	if out.Text != want || out.Truncated {
		t.Errorf("línea larga: %q", out.Text[len(out.Text)-80:])
	}

	out, err = w.ReadFile(ctx, ReadFileArgs{Path: "rune.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "\t"+strings.Repeat("a", MaxLineBytes-1)+" … [line cut") {
		t.Errorf("la runa partida debe quitarse: %q", out.Text[len(out.Text)-60:])
	}

	for p, want := range map[string]string{
		"crlf.txt":  "crlf.txt (lines 1-2 of 2, version " + Version([]byte("a\r\nb\r\n")) + ")\n1\ta\n2\tb\n",
		"nonl.txt":  "nonl.txt (lines 1-2 of 2, version " + Version([]byte("a\nb")) + ")\n1\ta\n2\tb\n",
		"empty.txt": "empty.txt (empty file, version " + Version(nil) + ")\n",
	} {
		out, err := w.ReadFile(ctx, ReadFileArgs{Path: p})
		if err != nil || out.Text != want {
			t.Errorf("%s: %q, %v", p, out.Text, err)
		}
	}
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "bin.dat"})
	wantKind(t, err, KindBinary)
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "sub"})
	wantKind(t, err, KindIsDir)
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "missing.txt"})
	wantKind(t, err, KindNotFound)
}

func TestListDir(t *testing.T) {
	w, _ := fixture(t)
	out, err := w.ListDir(ctx, ListDirArgs{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\n.env  [excluded: secret]\n",
		"\n.env.example  (9 B)\n",
		"\n.ssh  [excluded: secret]\n",
		"\ncerts/\n",
		"\nescape_dir@  [symlink]\n",
		"\nmain.go  (",
		"\nsrc/\n",
	} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("falta %q en:\n%s", want, out.Text)
		}
	}
	if !strings.HasPrefix(out.Text, ". (") || out.Truncated {
		t.Errorf("cabecera: %q", out.Text)
	}
	if strings.Contains(out.Text, "outside") {
		t.Error("list_dir no debe revelar destinos de symlinks")
	}
	_, err = w.ListDir(ctx, ListDirArgs{Path: "main.go"})
	wantKind(t, err, KindNotDir)

	out, err = w.ListDir(ctx, ListDirArgs{Path: "src/up/certs"})
	if err != nil || !strings.Contains(out.Text, "server.pem  [excluded: secret]") {
		t.Errorf("secreto dentro de carpeta: %q, %v", out.Text, err)
	}
}

func TestListDirLimit(t *testing.T) {
	dir := t.TempDir()
	for i := range MaxListEntries + 5 {
		write(t, filepath.Join(dir, fmt.Sprintf("f%04d", i)), "")
	}
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.ListDir(ctx, ListDirArgs{Path: "."})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || !strings.Contains(out.Text, fmt.Sprintf("showing %d of %d", MaxListEntries, MaxListEntries+5)) {
		t.Errorf("truncado: %v", out.Truncated)
	}
	if strings.Count(out.Text, "\n") != MaxListEntries+2 {
		t.Errorf("líneas = %d", strings.Count(out.Text, "\n"))
	}
}

func TestSearchSkipsSecretsBinariesAndSymlinks(t *testing.T) {
	w, _ := fixture(t)
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "todo"})
	if err != nil {
		t.Fatal(err)
	}
	want := "src/util.go:2: // TODO: arreglar\n[1 matches in 1 files; examined 4 files; skipped 1 binary]\n[skipped 1 ignored folder (node_modules); include_ignored: true to search them]\n"
	if out.Text != want || out.Truncated {
		t.Errorf("búsqueda:\n%s\nwant:\n%s", out.Text, want)
	}
	_, err = w.SearchFiles(ctx, SearchArgs{Query: "x", Path: ".env"})
	wantKind(t, err, KindSecret)
}

func TestSearchModes(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.go"), "func Foo() {}\nfunc foo() {}\nvar x = \"a.b\"\n")
	write(t, filepath.Join(dir, "docs", "b.md"), "Foo in docs\n")
	write(t, filepath.Join(dir, "long.txt"), strings.Repeat("ñ", 400)+"NEEDLE"+strings.Repeat("z", 400)+"\n")
	write(t, filepath.Join(dir, "big.txt"), strings.Repeat("Foo\n", MaxSearchFileBytes/4+1))
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	tests := []struct {
		name string
		args SearchArgs
		want []string // líneas de resultado, en orden
	}{
		{"sin mayúsculas", SearchArgs{Query: "foo"}, []string{"a.go:1: func Foo() {}", "a.go:2: func foo() {}", "docs/b.md:1: Foo in docs"}},
		{"con mayúsculas", SearchArgs{Query: "Foo", CaseSensitive: true}, []string{"a.go:1: func Foo() {}", "docs/b.md:1: Foo in docs"}},
		{"literal escapa", SearchArgs{Query: "a.b"}, []string{`a.go:3: var x = "a.b"`}},
		{"regex", SearchArgs{Query: `^func [a-z]`, Mode: "regex", CaseSensitive: true}, []string{"a.go:2: func foo() {}"}},
		{"glob nombre", SearchArgs{Query: "foo", Glob: "*.md"}, []string{"docs/b.md:1: Foo in docs"}},
		{"glob ruta", SearchArgs{Query: "foo", Glob: "docs/*"}, []string{"docs/b.md:1: Foo in docs"}},
		{"ruta", SearchArgs{Query: "foo", Path: "docs"}, []string{"docs/b.md:1: Foo in docs"}},
		{"archivo", SearchArgs{Query: "foo", Path: "a.go", MaxResults: 1}, []string{"a.go:1: func Foo() {}"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			out, err := w.SearchFiles(ctx, tc.args)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, l := range strings.Split(out.Text, "\n") {
				if l != "" && !strings.HasPrefix(l, "[") {
					got = append(got, l)
				}
			}
			if strings.Join(got, "\n") != strings.Join(tc.want, "\n") {
				t.Errorf("got:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}

	out, err := w.SearchFiles(ctx, SearchArgs{Query: "foo", MaxResults: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || !strings.Contains(out.Text, "reached max_results=1") {
		t.Errorf("max_results: %q", out.Text)
	}
	out, err = w.SearchFiles(ctx, SearchArgs{Query: "foo", Glob: "big.txt"})
	if err != nil || out.Text != fmt.Sprintf("no matches\n[0 matches in 0 files; examined 0 files; skipped 1 over %d bytes]\n", MaxSearchFileBytes) {
		t.Errorf("archivo grande: %q, %v", out.Text, err)
	}

	out, err = w.SearchFiles(ctx, SearchArgs{Query: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	line := strings.SplitN(out.Text, "\n", 2)[0]
	frag := strings.TrimPrefix(line, "long.txt:1: ")
	if !strings.Contains(frag, "NEEDLE") || len(frag) > MaxSnippetBytes+2*len("…") || !strings.HasPrefix(frag, "…") || !strings.HasSuffix(frag, "…") {
		t.Errorf("fragmento (%d bytes): %q", len(frag), frag)
	}

	_, err = w.SearchFiles(ctx, SearchArgs{Query: "(", Mode: "regex"})
	wantKind(t, err, KindInvalid)
	_, err = w.SearchFiles(ctx, SearchArgs{Query: "x", Glob: "[a-"})
	wantKind(t, err, KindInvalid)

	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := w.SearchFiles(cctx, SearchArgs{Query: "foo"}); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelación: %v", err)
	}
}

func TestSearchFileLimit(t *testing.T) {
	if testing.Short() {
		t.Skip("crea miles de archivos")
	}
	dir := t.TempDir()
	for i := range MaxSearchFiles + 1 {
		write(t, filepath.Join(dir, fmt.Sprintf("d%02d", i%50), fmt.Sprintf("f%05d.txt", i)), "nothing\n")
	}
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "zzz"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || !strings.Contains(out.Text, fmt.Sprintf("examined %d files", MaxSearchFiles)) {
		t.Errorf("límite de archivos: %q", out.Text)
	}
}

func TestMultipleRoots(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	write(t, filepath.Join(a, "x.txt"), "hello from a\n")
	write(t, filepath.Join(b, "y.txt"), "hello from b\n")
	w, err := New([]RootSpec{{Name: "front", Path: a}, {Name: "back", Path: b}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	out, err := w.ListDir(ctx, ListDirArgs{Path: "front/.."})
	if err != nil || out.Text != "roots (2):\nfront/\nback/\n" {
		t.Fatalf("raíces: %q, %v", out.Text, err)
	}
	out, err = w.ReadFile(ctx, ReadFileArgs{Path: "back/y.txt"})
	if err != nil || !strings.HasPrefix(out.Text, "back/y.txt (lines 1-1 of 1, version ") {
		t.Fatalf("lectura: %q, %v", out.Text, err)
	}
	out, err = w.SearchFiles(ctx, SearchArgs{Query: "hello"})
	if err != nil || !strings.HasPrefix(out.Text, "front/x.txt:1: hello from a\nback/y.txt:1: hello from b\n") {
		t.Fatalf("búsqueda: %q, %v", out.Text, err)
	}
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "other/x.txt"})
	wantKind(t, err, KindNotFound)
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "front/../../x"})
	wantKind(t, err, KindOutsideRoot)

	if _, err := New([]RootSpec{{Name: "a", Path: a}, {Name: "a", Path: b}}, Options{}); err == nil {
		t.Error("nombres duplicados")
	}
	if _, err := New([]RootSpec{{Name: "a/b", Path: a}}, Options{}); err == nil {
		t.Error("nombre con /")
	}
	if _, err := New(nil, Options{}); err == nil {
		t.Error("sin raíces")
	}
	if _, err := New([]RootSpec{{Name: "a", Path: filepath.Join(a, "missing")}}, Options{}); err == nil {
		t.Error("raíz inexistente")
	}
}

func TestRegisterAndExecute(t *testing.T) {
	w, _ := fixture(t)
	reg := tools.NewRegistry()
	if err := w.Register(reg); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(reg.Names(), ","); got != "apply_patch,delete_path,find_files,list_dir,move_path,read_files,search_files" {
		t.Fatalf("nombres = %s", got)
	}
	out, err := reg.Execute(ctx, "read_file", json.RawMessage(`{"path":"main.go","start_line":3.0,"end_line":4}`))
	if err != nil {
		t.Fatal(err)
	}
	if out.Text != "main.go (lines 3-4 of 5, version "+Version([]byte("package main\n\nfunc main() {\n\tprintln(\"hola\")\n}\n"))+")\n3\tfunc main() {\n4\t\tprintln(\"hola\")\n" {
		t.Errorf("read_file: %q", out.Text)
	}
	if _, err := reg.Execute(ctx, "list_dir", nil); err != nil {
		t.Errorf("list_dir sin args: %v", err)
	}
	_, err = reg.Execute(ctx, "read_file", json.RawMessage(`{"path":"escape_rel"}`))
	if !IsDenied(err) {
		t.Errorf("escape vía registro: %v", err)
	}
	var ae *tools.ArgsError
	if _, err := reg.Execute(ctx, "search_files", json.RawMessage(`{"query":"x","max_results":1000}`)); !errors.As(err, &ae) {
		t.Errorf("max_results fuera de rango: %v", err)
	}
	b, err := json.Marshal(reg.Definitions())
	if err != nil || strings.Contains(string(b), "Run") {
		t.Errorf("las definiciones no deben serializar el handler: %s", b)
	}
}

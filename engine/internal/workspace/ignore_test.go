package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// bigTree arma una carpeta con node_modules, dist y .venv llenos, un archivo
// de verdad en src y, si repo, un .git y un .gitignore.
func bigTree(t *testing.T, repo bool) (*Workspace, string) {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, "src", "app.txt"), "needle aquí\n")
	for _, d := range []string{"node_modules/lib", "dist", ".venv/lib/site", "src/__pycache__"} {
		for i := range 5 {
			write(t, filepath.Join(dir, filepath.FromSlash(d), "f"+string(rune('a'+i))+".txt"), "needle ruido\n")
		}
	}
	if repo {
		write(t, filepath.Join(dir, ".git", "HEAD"), "ref: refs/heads/main needle\n")
		write(t, filepath.Join(dir, ".gitignore"), "# comentario\n*.log\n/generated/\ntmp/**\n!keep.log\ndocs/**/draft-*.md\n")
		write(t, filepath.Join(dir, "debug.log"), "needle\n")
		write(t, filepath.Join(dir, "keep.log"), "needle\n")
		write(t, filepath.Join(dir, "generated", "out.txt"), "needle\n")
		write(t, filepath.Join(dir, "src", "generated", "real.txt"), "needle\n") // /generated/ está anclado
		write(t, filepath.Join(dir, "tmp", "a", "b.txt"), "needle\n")
		write(t, filepath.Join(dir, "docs", "a", "b", "draft-1.md"), "needle\n")
		write(t, filepath.Join(dir, "docs", "final.md"), "needle\n")
	}
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{Home: "-"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, dir
}

func TestIgnoredFoldersSkippedAndReported(t *testing.T) {
	w, _ := bigTree(t, false)

	list, err := w.ListDir(ctx, ListDirArgs{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(list.Text, "node_modules") && !strings.Contains(list.Text, "skipped") || strings.Contains(list.Text, "dist/\n") {
		t.Errorf("list_dir mostró ignorados:\n%s", list.Text)
	}
	if !strings.Contains(list.Text, "[skipped 3 ignored folders (.venv, dist, node_modules); include_ignored: true to list them]") {
		t.Errorf("list_dir no dijo qué saltó:\n%s", list.Text)
	}
	tree, err := w.ListDir(ctx, ListDirArgs{Depth: 4})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tree.Text, "fa.txt") || !strings.Contains(tree.Text, "4 ignored folders") {
		t.Errorf("list_dir depth 4:\n%s", tree.Text)
	}

	search, err := w.SearchFiles(ctx, SearchArgs{Query: "needle"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(search.Text, "[1 matches in 1 files; examined 1 files]") || !strings.Contains(search.Text, "skipped 4 ignored folders") {
		t.Errorf("search_files:\n%s", search.Text)
	}

	find, err := w.FindFiles(ctx, FindArgs{Pattern: "*.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(find.Text, ": 1 path matching *.txt\nsrc/app.txt  (") || !strings.Contains(find.Text, "skipped 4 ignored folders") {
		t.Errorf("find_files:\n%s", find.Text)
	}

	// include_ignored los vuelve a incluir en las tres.
	list, _ = w.ListDir(ctx, ListDirArgs{IncludeIgnored: true})
	for _, d := range []string{".venv/", "dist/", "node_modules/"} {
		if !strings.Contains(list.Text, d) {
			t.Errorf("list_dir include_ignored sin %s:\n%s", d, list.Text)
		}
	}
	if strings.Contains(list.Text, "skipped") {
		t.Errorf("list_dir include_ignored dice que saltó algo:\n%s", list.Text)
	}
	search, _ = w.SearchFiles(ctx, SearchArgs{Query: "needle", IncludeIgnored: true})
	if !strings.Contains(search.Text, "[21 matches in 21 files") {
		t.Errorf("search_files include_ignored:\n%s", search.Text)
	}
	find, _ = w.FindFiles(ctx, FindArgs{Pattern: "*.txt", IncludeIgnored: true})
	if !strings.Contains(find.Text, ": 21 paths matching") || !strings.Contains(find.Text, "node_modules/lib/fa.txt") {
		t.Errorf("find_files include_ignored:\n%s", find.Text)
	}

	// Pedir una carpeta ignorada por su ruta la lista.
	list, err = w.ListDir(ctx, ListDirArgs{Path: "dist"})
	if err != nil || !strings.Contains(list.Text, "dist (5 entries)") {
		t.Errorf("list_dir dist: %v\n%s", err, list.Text)
	}
}

func TestGitignoreRespected(t *testing.T) {
	w, dir := bigTree(t, true)
	find, err := w.FindFiles(ctx, FindArgs{Pattern: "*"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"keep.log", "src/generated/real.txt", "docs/final.md", ".gitignore"} {
		if !strings.Contains(find.Text, want) {
			t.Errorf("find_files sin %s:\n%s", want, find.Text)
		}
	}
	for _, bad := range []string{"debug.log", "\ngenerated/", "tmp/a", "draft-1.md", "HEAD", "fa.txt"} {
		if strings.Contains(find.Text, bad) {
			t.Errorf("find_files incluyó %s:\n%s", bad, find.Text)
		}
	}
	if !strings.Contains(find.Text, "2 files in .gitignore") {
		t.Errorf("find_files no contó los archivos de .gitignore:\n%s", find.Text)
	}
	search, _ := w.SearchFiles(ctx, SearchArgs{Query: "needle"})
	if strings.Contains(search.Text, "debug.log") || strings.Contains(search.Text, "HEAD") || !strings.Contains(search.Text, "keep.log:1:") {
		t.Errorf("search_files con .gitignore:\n%s", search.Text)
	}
	// include_ignored: todo menos .git.
	search, _ = w.SearchFiles(ctx, SearchArgs{Query: "needle", IncludeIgnored: true})
	if !strings.Contains(search.Text, "debug.log:1:") || strings.Contains(search.Text, ".git/HEAD") {
		t.Errorf("search_files include_ignored:\n%s", search.Text)
	}

	// Sin .git la carpeta no es un repositorio: el .gitignore no cuenta.
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	find, _ = w.FindFiles(ctx, FindArgs{Pattern: "*.log"})
	if !strings.Contains(find.Text, "debug.log") {
		t.Errorf("sin repositorio el .gitignore no debería contar:\n%s", find.Text)
	}
}

func TestParseGitignore(t *testing.T) {
	rules := parseGitignore("*.o\n!important.o\nbuild/\n/root-only\na/**/z\n\\#hash\nsp\\ \n**/cache\n[ab]x.txt\n")
	ig := &ignorer{git: rules}
	for _, c := range []struct {
		rel  string
		dir  bool
		want bool
	}{
		{"x.o", false, true},
		{"deep/y.O", false, true},
		{"deep/important.o", false, false},
		{"build", true, true},
		{"src/build", true, true},
		{"build", false, false}, // build/ solo carpetas
		{"root-only", false, true},
		{"src/root-only", false, false},
		{"a/z", false, true},
		{"a/b/c/z", false, true},
		{"b/a/z", false, false},
		{"#hash", false, true},
		{"sp ", false, true},
		{"x/y/cache", true, true},
		{"ax.txt", false, true},
		{"cx.txt", false, false},
	} {
		if got := ig.gitIgnored(c.rel, c.dir); got != c.want {
			t.Errorf("%q (dir %v) = %v, want %v", c.rel, c.dir, got, c.want)
		}
	}
}

func TestFindFilesDeep(t *testing.T) {
	dir := t.TempDir()
	deep := filepath.Join(dir, "a", "b", "c", "d", "e", "f", "g", "h", "i")
	write(t, filepath.Join(deep, "objetivo.yaml"), "k: v\n")
	write(t, filepath.Join(dir, "a", "otro.yaml"), "k: v\n")
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{Home: "-"})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.FindFiles(ctx, FindArgs{Pattern: "OBJETIVO.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "a/b/c/d/e/f/g/h/i/objetivo.yaml  (5 B)") {
		t.Fatalf("profundidad 9:\n%s", out.Text)
	}
	out, _ = w.FindFiles(ctx, FindArgs{Pattern: "a/**/*.yaml"})
	if !strings.Contains(out.Text, "2 paths") {
		t.Errorf("glob con **:\n%s", out.Text)
	}
	out, _ = w.FindFiles(ctx, FindArgs{Pattern: "*.yaml", Path: "a/b"})
	if !strings.Contains(out.Text, "1 path") || strings.Contains(out.Text, "otro.yaml") {
		t.Errorf("con path:\n%s", out.Text)
	}
	out, _ = w.FindFiles(ctx, FindArgs{Pattern: "e"})
	if !strings.Contains(out.Text, "a/b/c/d/e/\n") {
		t.Errorf("carpetas por nombre:\n%s", out.Text)
	}
	out, _ = w.FindFiles(ctx, FindArgs{Pattern: "nada.txt"})
	if !strings.Contains(out.Text, "no matches") {
		t.Errorf("sin coincidencias:\n%s", out.Text)
	}
	if _, err := w.FindFiles(ctx, FindArgs{Pattern: "x", Path: "a/otro.yaml"}); err == nil {
		t.Error("find_files sobre un archivo debería fallar")
	}
	if _, err := w.FindFiles(ctx, FindArgs{Pattern: " "}); err == nil {
		t.Error("patrón vacío debería fallar")
	}
}

func TestFindFilesSkipsSecretsAndSymlinks(t *testing.T) {
	w, _ := fixture(t)
	out, err := w.FindFiles(ctx, FindArgs{Pattern: "*"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Text, ".env  ") || strings.Contains(out.Text, "server.pem") || strings.Contains(out.Text, ".ssh") {
		t.Errorf("find_files mostró secretos:\n%s", out.Text)
	}
	if !strings.Contains(out.Text, "escape_dir@  [symlink]") || strings.Contains(out.Text, "escape_dir/") {
		t.Errorf("find_files y los symlinks:\n%s", out.Text)
	}
}

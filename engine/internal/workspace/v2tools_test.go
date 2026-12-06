package workspace

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

func TestReadFiles(t *testing.T) {
	w, _ := fixture(t)
	out, err := w.ReadFiles(ctx, ReadFilesArgs{Files: []ReadFileArgs{{Path: "main.go"}, {Path: ".env"}, {Path: "src/util.go"}, {Path: "nope.txt"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"== main.go (lines 1-5 of 5, version ",
		"== .env: error: ",
		"== src/util.go (lines 1-3 of 3, version ",
		"2\t// TODO: arreglar",
		"== nope.txt: error: ",
	} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("falta %q en:\n%s", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "supersecret") {
		t.Fatal("read_files filtró un secreto")
	}
	if _, err := w.ReadFiles(ctx, ReadFilesArgs{}); err == nil {
		t.Fatal("sin rutas debería fallar")
	}
	if _, err := w.ReadFiles(ctx, ReadFilesArgs{Files: make([]ReadFileArgs, MaxReadFilesPaths+1)}); err == nil {
		t.Fatal("demasiadas rutas debería fallar")
	}
}

func TestReadFilesBudget(t *testing.T) {
	dir := t.TempDir()
	// Cada archivo ronda los 40 KiB: caben dos y el tercero queda nombrado.
	big := lines(390, func(i int) string { return strings.Repeat("x", 100) })
	for _, n := range []string{"a.txt", "b.txt", "c.txt"} {
		write(t, filepath.Join(dir, n), big)
	}
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.ReadFiles(ctx, ReadFilesArgs{Files: []ReadFileArgs{{Path: "a.txt"}, {Path: "b.txt"}, {Path: "c.txt"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || len(out.Text) > MaxReadFilesBytes+200 {
		t.Fatalf("truncated=%v len=%d", out.Truncated, len(out.Text))
	}
	if !strings.Contains(out.Text, "[not read, output limit") || !strings.Contains(out.Text, ": c.txt;") {
		t.Fatalf("falta el aviso de c.txt:\n%s", out.Text[len(out.Text)-300:])
	}
}

func TestListDirDepthAndGlob(t *testing.T) {
	w, base := fixture(t)
	write(t, filepath.Join(base, "proj", "src", "deep", "x.go"), "package deep\n")
	out, err := w.ListDir(ctx, ListDirArgs{Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"src/\n", "src/util.go  (", "src/deep/\n", "[skipped 1 ignored folder (node_modules); include_ignored: true to list them]", ".env  [excluded: secret]", "escape_dir@  [symlink]"} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("depth 2: falta %q en:\n%s", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "x.js") || strings.Contains(out.Text, "HEAD") || strings.Contains(out.Text, "config") {
		t.Errorf("depth 2 entró en carpetas omitidas o secretas:\n%s", out.Text)
	}

	out, err = w.ListDir(ctx, ListDirArgs{Depth: 3, Glob: "*.go"})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Split(strings.TrimSpace(out.Text), "\n")
	if len(got) != 5 || !strings.HasPrefix(got[0], ". (depth 3, 3 files matching *.go)") ||
		!strings.HasPrefix(got[1], "main.go") || !strings.HasPrefix(got[2], "src/deep/x.go") || !strings.HasPrefix(got[3], "src/util.go") {
		t.Fatalf("glob:\n%s", out.Text)
	}

	out, err = w.ListDir(ctx, ListDirArgs{Path: "src", Depth: 2, Glob: "deep/*.go"})
	if err != nil || !strings.Contains(out.Text, "\ndeep/x.go  (") {
		t.Fatalf("glob con ruta relativa a la carpeta: %v\n%s", err, out.Text)
	}
	if _, err := w.ListDir(ctx, ListDirArgs{Depth: MaxListDepth + 1}); err == nil {
		t.Fatal("depth demasiado grande debería fallar")
	}
}

func TestListDirTreeLimit(t *testing.T) {
	dir := t.TempDir()
	for i := range MaxListEntries + 5 {
		write(t, filepath.Join(dir, "d", fmt.Sprintf("f%04d.txt", i)), "x")
	}
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.ListDir(ctx, ListDirArgs{Depth: 2})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || !strings.Contains(out.Text, "[truncated: stopped at 500 entries") {
		t.Fatalf("sin truncado:\n%s", out.Text[len(out.Text)-200:])
	}
}

func TestSearchContext(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), lines(20, func(i int) string {
		if i == 5 || i == 7 || i == 15 {
			return "hit"
		}
		return fmt.Sprintf("line %d", i)
	}))
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "hit", Context: 2})
	if err != nil {
		t.Fatal(err)
	}
	want := "a.txt-3- line 3\na.txt-4- line 4\na.txt:5: hit\na.txt-6- line 6\na.txt:7: hit\na.txt-8- line 8\na.txt-9- line 9\n--\n" +
		"a.txt-13- line 13\na.txt-14- line 14\na.txt:15: hit\na.txt-16- line 16\na.txt-17- line 17\n[3 matches in 1 files"
	if !strings.HasPrefix(out.Text, want) {
		t.Fatalf("contexto:\n%s\nquería:\n%s", out.Text, want)
	}
	out, err = w.SearchFiles(ctx, SearchArgs{Query: "hit"})
	if err != nil || !strings.HasPrefix(out.Text, "a.txt:5: hit\na.txt:7: hit\na.txt:15: hit\n[3 matches") {
		t.Fatalf("sin contexto: %v\n%s", err, out.Text)
	}
	if _, err := w.SearchFiles(ctx, SearchArgs{Query: "hit", Context: MaxSearchContext + 1}); err == nil {
		t.Fatal("context fuera de rango debería fallar")
	}
}

// Cada archivo con su intervalo (TASK-051); More es el primero que quedó a
// medias y su cabecera dice desde dónde seguir.
func TestReadFilesRanges(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "a.txt"), lines(50, func(i int) string { return fmt.Sprintf("a%d", i) }))
	write(t, filepath.Join(dir, "b.txt"), lines(900, func(i int) string { return fmt.Sprintf("b%d", i) }))
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.ReadFiles(ctx, ReadFilesArgs{Files: []ReadFileArgs{
		{Path: "a.txt", StartLine: 10, EndLine: 12},
		{Path: "b.txt", StartLine: 300},
		{Path: "a.txt", StartLine: 49},
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"== a.txt (lines 10-12 of 50, version ",
		"10\ta10\n11\ta11\n12\ta12\n== b.txt (lines 300-699 of 900, version ",
		"; more from start_line 700)\n300\tb300\n",
		"699\tb699\n== a.txt (lines 49-50 of 50, version ",
		"50\ta50\n",
	} {
		if !strings.Contains(out.Text, want) {
			t.Errorf("falta %q en:\n%.600s", want, out.Text)
		}
	}
	if strings.Contains(out.Text, "9\ta9\n") || strings.Contains(out.Text, "13\ta13\n") || strings.Contains(out.Text, "700\tb700") {
		t.Error("se leyó fuera de los intervalos")
	}
	if !out.Truncated || out.More == nil || *out.More != (tools.More{Path: "b.txt", StartLine: 700}) {
		t.Fatalf("truncated=%v more=%+v", out.Truncated, out.More)
	}
}

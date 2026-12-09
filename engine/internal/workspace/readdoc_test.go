package workspace

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	dt "github.com/diegobermudez03/agent-helper/engine/internal/doctext/doctexttest"
)

// docFixture abre un proyecto con documentos generados en la prueba. calls
// cuenta las extracciones (para ver la caché).
func docFixture(t *testing.T, files map[string][]byte, opts Options) (*Workspace, string, *atomic.Int32) {
	t.Helper()
	dir := t.TempDir()
	for name, data := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	calls := &atomic.Int32{}
	inner := opts.Extract
	if inner == nil {
		inner = doctext.InProcess
	}
	opts.Extract = func(ctx context.Context, k doctext.Kind, data []byte) (*doctext.Doc, error) {
		calls.Add(1)
		return inner(ctx, k, data)
	}
	opts.Home = "-"
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	return w, dir, calls
}

func TestReadDocuments(t *testing.T) {
	w, _, _ := docFixture(t, map[string][]byte{
		"docs/guia.pdf": dt.PDF([][]string{{"Guía de estudio", "La célula es la unidad básica."}, {"Segunda página"}}, dt.PDFOptions{Widths: true}),
		"informe.docx": dt.DOCX(
			dt.Heading("Informe"),
			dt.Para("Resumen del mes."),
			dt.Table([][]string{{"Producto", "Cantidad"}, {"Peras", "7"}}),
		),
		"libro.xlsx": dt.XLSX(
			dt.Sheet{Name: "Enero", Rows: [][]dt.Cell{{{Text: "Gasto"}, {Text: "Valor"}}, {{Text: "Luz"}, {Num: "45.5"}}}},
			dt.Sheet{Name: "Febrero", Rows: [][]dt.Cell{{{Text: "Gasto"}, {Text: "Valor"}}, {{Text: "Agua"}, {Num: "20"}}}},
		),
	}, Options{})

	cases := map[string]string{
		"docs/guia.pdf": "docs/guia.pdf (PDF document, 2 pages; text extracted by agent-helper, read-only: apply_patch cannot change it; lines 1-5 of 5)\n" +
			"1\t[page 1 of 2]\n2\tGuía de estudio\n3\tLa célula es la unidad básica.\n4\t[page 2 of 2]\n5\tSegunda página\n",
		"informe.docx": "informe.docx (Word document; text extracted by agent-helper, read-only: apply_patch cannot change it; lines 1-5 of 5)\n" +
			"1\t# Informe\n2\tResumen del mes.\n3\t| Producto | Cantidad |\n4\t| --- | --- |\n5\t| Peras | 7 |\n",
		"libro.xlsx": "libro.xlsx (Excel document, 2 sheets; text extracted by agent-helper, read-only: apply_patch cannot change it; lines 1-6 of 6)\n" +
			"1\t[sheet 1 of 2: Enero]\n2\trow 1: Gasto | Valor\n3\trow 2: Luz | 45.5\n4\t[sheet 2 of 2: Febrero]\n5\trow 1: Gasto | Valor\n6\trow 2: Agua | 20\n",
	}
	for path, want := range cases {
		out, err := w.ReadFile(ctx, ReadFileArgs{Path: path})
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if out.Text != want || out.Truncated {
			t.Fatalf("%s:\n%s\nwant:\n%s", path, out.Text, want)
		}
	}

	// read_files mezcla documentos y texto.
	out, err := w.ReadFiles(ctx, ReadFilesArgs{Files: []ReadFileArgs{{Path: "informe.docx"}, {Path: "libro.xlsx"}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "== informe.docx (Word document") || !strings.Contains(out.Text, "row 2: Agua | 20") {
		t.Fatalf("read_files:\n%s", out.Text)
	}
	// Un intervalo de líneas funciona igual que en un archivo de texto.
	out, err = w.ReadFile(ctx, ReadFileArgs{Path: "libro.xlsx", StartLine: 4, EndLine: 5})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(out.Text, "lines 4-5 of 6)\n4\t[sheet 2 of 2: Febrero]\n5\trow 1: Gasto | Valor\n") {
		t.Fatalf("range:\n%s", out.Text)
	}
}

func TestReadDocumentPagesAndCache(t *testing.T) {
	var pages [][]string
	for p := range 30 {
		var ls []string
		for l := range 20 {
			ls = append(ls, fmt.Sprintf("página %d línea %d", p+1, l+1))
		}
		pages = append(pages, ls)
	}
	w, _, calls := docFixture(t, map[string][]byte{"largo.pdf": dt.PDF(pages, dt.PDFOptions{OneBlock: true})}, Options{})
	total := 30 * 21
	out, err := w.ReadFile(ctx, ReadFileArgs{Path: "largo.pdf"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || !strings.Contains(out.Text, fmt.Sprintf("lines 1-%d of %d; more from start_line %d)", MaxReadLines, total, MaxReadLines+1)) || out.More == nil || out.More.StartLine != MaxReadLines+1 {
		t.Fatalf("first part:\n%s", out.Text[:300])
	}
	out, err = w.ReadFile(ctx, ReadFileArgs{Path: "largo.pdf", StartLine: MaxReadLines + 1})
	if err != nil {
		t.Fatal(err)
	}
	if out.Truncated || !strings.HasSuffix(out.Text, fmt.Sprintf("%d\tpágina 30 línea 20\n", total)) {
		t.Fatalf("second part ends:\n%s", out.Text[len(out.Text)-200:])
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("extracted %d times; the second read should use the cache", n)
	}
	_, err = w.ReadFile(ctx, ReadFileArgs{Path: "largo.pdf", StartLine: total + 1})
	wantKind(t, err, KindInvalid)
}

func TestReadDocumentErrors(t *testing.T) {
	good := dt.DOCX(dt.Para("hola"))
	w, dir, _ := docFixture(t, map[string][]byte{
		"escaneado.pdf": dt.PDF([][]string{{}, {}, {}}, dt.PDFOptions{}),
		"roto.docx":     good[:len(good)/2],
		"roto.pdf":      []byte("%PDF-1.4\nesto no es un pdf"),
		"viejo.doc":     append([]byte{0xd0, 0xcf, 0x11, 0xe0, 0}, make([]byte, 100)...),
		"libro.xlsx":    []byte("texto plano con extensión de Excel"),
	}, Options{})

	e := wantKind(t, readErr(w, "escaneado.pdf"), KindNoText)
	if !strings.Contains(e.Message, "scanned") || !strings.Contains(e.Message, "OCR") {
		t.Fatalf("scanned: %v", e)
	}
	wantKind(t, readErr(w, "roto.docx"), KindUnreadable)
	wantKind(t, readErr(w, "roto.pdf"), KindUnreadable)
	wantKind(t, readErr(w, "libro.xlsx"), KindUnreadable)
	e = wantKind(t, readErr(w, "viejo.doc"), KindBinary)
	if !strings.Contains(e.Message, ".docx") {
		t.Fatalf("old .doc: %v", e)
	}

	// Demasiado grande: archivo disperso, no se llega a leer.
	f, err := os.Create(filepath.Join(dir, "enorme.pdf"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(doctext.MaxInputBytes + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()
	wantKind(t, readErr(w, "enorme.pdf"), KindTooLarge)

	// Los errores no muestran rutas del equipo.
	for _, p := range []string{"escaneado.pdf", "roto.docx", "roto.pdf", "enorme.pdf"} {
		if err := readErr(w, p); strings.Contains(err.Error(), dir) {
			t.Fatalf("%s: error leaks the folder: %v", p, err)
		}
	}
}

func TestReadDocumentTimeout(t *testing.T) {
	stuck := func(ctx context.Context, k doctext.Kind, _ []byte) (*doctext.Doc, error) {
		<-ctx.Done()
		return nil, &doctext.Error{Code: doctext.CodeTimeout, Message: "reading the PDF file took too long"}
	}
	w, _, _ := docFixture(t, map[string][]byte{"lento.pdf": dt.PDF([][]string{{"x"}}, dt.PDFOptions{})}, Options{Extract: stuck})
	w.extractTime = 100 * time.Millisecond
	start := time.Now()
	e := wantKind(t, readErr(w, "lento.pdf"), KindUnreadable)
	if !strings.Contains(e.Message, "too long") || time.Since(start) > 2*time.Second {
		t.Fatalf("timeout: %v after %v", e, time.Since(start))
	}
}

func TestSearchDocuments(t *testing.T) {
	good := dt.DOCX(dt.Para("hola"))
	w, _, _ := docFixture(t, map[string][]byte{
		"a.pdf":     dt.PDF([][]string{{"primera", "la aguja azul"}, {"segunda"}}, dt.PDFOptions{Widths: true}),
		"b.docx":    dt.DOCX(dt.Heading("Informe"), dt.Para("Una aguja en el pajar.")),
		"c.xlsx":    dt.XLSX(dt.Sheet{Name: "Hoja", Rows: [][]dt.Cell{{{Text: "Dato"}}, {{Text: "aguja de oro"}}}}),
		"roto.docx": good[:len(good)/2],
		"vacio.pdf": dt.PDF([][]string{{}}, dt.PDFOptions{}),
		"notas.txt": []byte("aguja\n"),
	}, Options{})
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "aguja"})
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"notas.txt:1: aguja\n"} {
		if !strings.Contains(out.Text, line) {
			t.Fatalf("missing %q:\n%s", line, out.Text)
		}
	}
	if !strings.Contains(out.Text, "4 matches in 4 files") || !strings.Contains(out.Text, "searched the text of 3 PDF/Word/Excel/PowerPoint documents") ||
		!strings.Contains(out.Text, "skipped 2 unreadable") {
		t.Fatalf("search:\n%s", out.Text)
	}
	// El número de línea coincide con read_file.
	for _, name := range []string{"a.pdf", "b.docx", "c.xlsx"} {
		var n int
		for _, l := range strings.Split(out.Text, "\n") {
			if strings.HasPrefix(l, name+":") {
				fmt.Sscanf(strings.TrimPrefix(l, name+":"), "%d:", &n)
			}
		}
		if n == 0 {
			t.Fatalf("no match for %s:\n%s", name, out.Text)
		}
		read, err := w.ReadFile(ctx, ReadFileArgs{Path: name, StartLine: n, EndLine: n})
		if err != nil || !strings.Contains(read.Text, fmt.Sprintf("%d\t", n)) || !strings.Contains(strings.ToLower(read.Text), "aguja") {
			t.Fatalf("%s line %d: %v\n%s", name, n, err, read.Text)
		}
	}
	// Con contexto y glob.
	out, err = w.SearchFiles(ctx, SearchArgs{Query: "aguja", Glob: "*.pdf", Context: 1})
	if err != nil || !strings.Contains(out.Text, "a.pdf-") || strings.Contains(out.Text, "b.docx") {
		t.Fatalf("glob:\n%s %v", out.Text, err)
	}
}

func TestSearchDocumentsBudget(t *testing.T) {
	stuck := func(ctx context.Context, k doctext.Kind, _ []byte) (*doctext.Doc, error) {
		<-ctx.Done()
		return nil, &doctext.Error{Code: doctext.CodeTimeout, Message: "too long"}
	}
	w, _, _ := docFixture(t, map[string][]byte{
		"a.pdf":       dt.PDF([][]string{{"x"}}, dt.PDFOptions{}),
		"b.pdf":       dt.PDF([][]string{{"y"}}, dt.PDFOptions{}),
		"z-notas.txt": []byte("aguja\n"),
	}, Options{Extract: stuck})
	w.searchTime = 200 * time.Millisecond
	w.extractTime = 10 * time.Second
	start := time.Now()
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "aguja"})
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 3*time.Second || !out.Truncated || !strings.Contains(out.Text, "not checked") || strings.Contains(out.Text, "skipped 1 unreadable") {
		t.Fatalf("budget after %v:\n%s", time.Since(start), out.Text)
	}
}

func readErr(w *Workspace, p string) error {
	_, err := w.ReadFile(ctx, ReadFileArgs{Path: p})
	return err
}

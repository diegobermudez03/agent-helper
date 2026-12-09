package doctext_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	dt "github.com/diegobermudez03/agent-helper/engine/internal/doctext/doctexttest"
)

// TestMain hace que el binario de prueba sirva también de proceso hijo, como
// hace agentd con su subcomando oculto.
// Variables que convierten al binario de prueba en el hijo que hace falta:
// uno que no contesta nunca y otro que muere sin contestar. Así las pruebas
// no dependen de guiones de shell ni de /usr/bin/false (TASK-043).
const (
	envHang = "AH_DOCTEXT_HANG"
	envFail = "AH_DOCTEXT_FAIL"
)

func TestMain(m *testing.M) {
	if os.Getenv(envHang) == "1" {
		time.Sleep(30 * time.Second)
		os.Exit(0)
	}
	if os.Getenv(envFail) == "1" {
		os.Exit(1)
	}
	if len(os.Args) > 1 && os.Args[1] == doctext.ChildCommand {
		os.Exit(doctext.ServeChild(os.Args[2:], os.Stdin, os.Stdout))
	}
	os.Exit(m.Run())
}

func wantCode(t *testing.T, err error, code doctext.Code) {
	t.Helper()
	var e *doctext.Error
	if !errors.As(err, &e) || e.Code != code {
		t.Fatalf("error = %v, want code %s", err, code)
	}
}

func contains(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Fatalf("text does not contain %q:\n%s", w, text)
		}
	}
}

func TestPDF(t *testing.T) {
	for _, opt := range []dt.PDFOptions{{}, {OneBlock: true}, {Widths: true}, {OneBlock: true, Widths: true}, {CustomCodes: true}, {CustomCodes: true, OneBlock: true}} {
		data := dt.PDF([][]string{
			{"Guía de estudio", "Capítulo uno: la célula (resumen)"},
			{},
			{"Página tres, año 2026"},
		}, opt)
		doc, err := doctext.Extract(doctext.PDF, data)
		if err != nil {
			t.Fatalf("%+v: %v", opt, err)
		}
		if doc.Units != 3 || doc.Kind != doctext.PDF {
			t.Fatalf("%+v: units %d kind %s", opt, doc.Units, doc.Kind)
		}
		want := "[page 1 of 3]\nGuía de estudio\nCapítulo uno: la célula (resumen)\n[page 2 of 3]\n[page 2: no text; it looks like a scanned image]\n[page 3 of 3]\nPágina tres, año 2026\n"
		if doc.Text != want {
			t.Fatalf("%+v: text:\n%q\nwant:\n%q", opt, doc.Text, want)
		}
	}
}

func TestPDFScannedAndDamaged(t *testing.T) {
	_, err := doctext.Extract(doctext.PDF, dt.PDF([][]string{{}, {}}, dt.PDFOptions{}))
	wantCode(t, err, doctext.CodeNoText)

	good := dt.PDF([][]string{{"hola"}}, dt.PDFOptions{})
	for name, data := range map[string][]byte{
		"truncated": good[:len(good)/2],
		"garbage":   append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte{0xff, 0, 0x13}, 500)...),
		"no header": []byte("hello"),
		"bad xref":  bytes.Replace(good, []byte("xref\n0"), []byte("xref\nX"), 1),
	} {
		_, err := doctext.Extract(doctext.PDF, data)
		wantCode(t, err, doctext.CodeDamaged)
		if strings.Contains(err.Error(), "/") && strings.Contains(err.Error(), os.TempDir()) {
			t.Fatalf("%s: error leaks a path: %v", name, err)
		}
	}
}

func TestDOCX(t *testing.T) {
	data := dt.DOCX(
		dt.Heading("Informe de ventas"),
		dt.Para("Este informe resume el trimestre."),
		dt.Item("Primer punto"),
		dt.Table([][]string{{"Producto", "Cantidad"}, {"Manzanas | verdes", "12"}}),
		dt.Para("Fin."),
	)
	doc, err := doctext.Extract(doctext.DOCX, data)
	if err != nil {
		t.Fatal(err)
	}
	want := "# Informe de ventas\nEste informe resume el trimestre.\n- Primer punto\n| Producto | Cantidad |\n| --- | --- |\n| Manzanas \\| verdes | 12 |\nFin.\n"
	if doc.Text != want {
		t.Fatalf("text:\n%q\nwant:\n%q", doc.Text, want)
	}
}

func TestDOCXSkipsFallbackAndTabDefinitions(t *testing.T) {
	body := `<w:p><w:pPr><w:tabs><w:tab w:val="left" w:pos="720"/></w:tabs></w:pPr><w:r><w:t>uno</w:t></w:r><w:r><w:tab/><w:t>dos</w:t></w:r></w:p>` +
		`<w:p><w:r><mc:AlternateContent><mc:Choice Requires="wps"><w:txbxContent><w:p><w:r><w:t>caja</w:t></w:r></w:p></w:txbxContent></mc:Choice><mc:Fallback><w:p><w:r><w:t>caja</w:t></w:r></w:p></mc:Fallback></mc:AlternateContent></w:r></w:p>`
	doc, err := doctext.Extract(doctext.DOCX, dt.DOCX(body))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != "uno\tdos\ncaja\n" {
		t.Fatalf("text %q", doc.Text)
	}
}

func TestXLSX(t *testing.T) {
	data := dt.XLSX(
		dt.Sheet{Name: "Ventas", Rows: [][]dt.Cell{
			{{Text: "Producto"}, {Text: "Cantidad"}, {Text: "Fecha"}, {Text: "Margen"}},
			{{Text: "Manzana"}, {Num: "12"}, {Num: "46096", Style: dt.StyleDate}, {Num: "0.25", Style: dt.StylePercent}},
			{},
			{{Text: "Total"}, {Num: "12", Formula: "SUM(B2:B3)"}, {}, {Formula: "B4*2"}},
		}},
		dt.Sheet{Name: "Notas", Rows: [][]dt.Cell{{{}, {Text: "solo B1"}}}},
	)
	doc, err := doctext.Extract(doctext.XLSX, data)
	if err != nil {
		t.Fatal(err)
	}
	want := "[sheet 1 of 2: Ventas]\nrow 1: Producto | Cantidad | Fecha | Margen\nrow 2: Manzana | 12 | 2026-03-15 | 25%\nrow 4: Total | 12 |  | =B4*2\n[sheet 2 of 2: Notas]\nrow 1:  | solo B1\n"
	if doc.Text != want || doc.Units != 2 {
		t.Fatalf("text:\n%q\nwant:\n%q", doc.Text, want)
	}
}

func TestOOXMLDamagedAndEmpty(t *testing.T) {
	_, err := doctext.Extract(doctext.DOCX, []byte("PK\x03\x04 not really a zip"))
	wantCode(t, err, doctext.CodeDamaged)
	_, err = doctext.Extract(doctext.XLSX, dt.DOCX(dt.Para("x")))
	wantCode(t, err, doctext.CodeDamaged)
	_, err = doctext.Extract(doctext.DOCX, dt.DOCX())
	wantCode(t, err, doctext.CodeNoText)
	_, err = doctext.Extract(doctext.XLSX, dt.XLSX(dt.Sheet{Name: "Vacía"}))
	wantCode(t, err, doctext.CodeNoText)
	good := dt.DOCX(dt.Para("hola"))
	_, err = doctext.Extract(doctext.DOCX, good[:len(good)-30])
	wantCode(t, err, doctext.CodeDamaged)
}

func TestTooLarge(t *testing.T) {
	_, err := doctext.Extract(doctext.PDF, make([]byte, doctext.MaxInputBytes+1))
	wantCode(t, err, doctext.CodeTooLarge)
}

func TestLongLinesAreWrapped(t *testing.T) {
	long := strings.Repeat("palabra ", 400) // 3200 bytes
	doc, err := doctext.Extract(doctext.DOCX, dt.DOCX(dt.Para(long)))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(doc.Text, "\n"), "\n")
	if len(lines) < 4 {
		t.Fatalf("got %d lines", len(lines))
	}
	for _, l := range lines {
		if len(l) > doctext.MaxLineBytes {
			t.Fatalf("line of %d bytes", len(l))
		}
	}
	if strings.Join(lines, " ") != strings.TrimSpace(long) {
		t.Fatal("wrapping changed the text")
	}
}

func TestDetect(t *testing.T) {
	cases := []struct {
		name string
		head string
		kind doctext.Kind
		ok   bool
	}{
		{"a.pdf", "%PDF-1.7", doctext.PDF, true},
		{"sin-extension", "%PDF-1.4", doctext.PDF, true},
		{"Informe.DOCX", "PK\x03\x04", doctext.DOCX, true},
		{"libro.xlsm", "PK\x03\x04", doctext.XLSX, true},
		{"datos.zip", "PK\x03\x04", "", false},
		{"notas.txt", "hola", "", false},
	}
	for _, c := range cases {
		k, ok := doctext.Detect(c.name, []byte(c.head))
		if k != c.kind || ok != c.ok {
			t.Fatalf("%s: got %s %v", c.name, k, ok)
		}
	}
	if doctext.Unsupported("viejo.doc") == "" || doctext.Unsupported("a.txt") != "" {
		t.Fatal("Unsupported")
	}
}

func TestSubprocess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ex := doctext.Subprocess(exe)
	ctx := context.Background()
	doc, err := ex(ctx, doctext.PDF, dt.PDF([][]string{{"desde el hijo <&>"}}, dt.PDFOptions{}))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Text != "[page 1 of 1]\ndesde el hijo <&>\n" {
		t.Fatalf("text %q", doc.Text)
	}
	_, err = ex(ctx, doctext.PDF, []byte("nada"))
	wantCode(t, err, doctext.CodeDamaged)

	// Un hijo que no responde se mata al vencer el plazo.
	t.Setenv(envHang, "1")
	hang := doctext.Subprocess(exe)
	ctx2, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = hang(ctx2, doctext.PDF, nil)
	wantCode(t, err, doctext.CodeTimeout)
	if time.Since(start) > 3*time.Second {
		t.Fatalf("took %v", time.Since(start))
	}
	os.Unsetenv(envHang)
	// Un PDF cuyo árbol de páginas es un ciclo deja al lector en un bucle:
	// el hijo se mata al vencer el plazo y el motor sigue.
	ctx3, cancel3 := context.WithTimeout(ctx, time.Second)
	defer cancel3()
	_, err = ex(ctx3, doctext.PDF, dt.CyclicPDF())
	wantCode(t, err, doctext.CodeTimeout)

	// Un hijo que muere sin respuesta es un archivo dañado, no un pánico.
	os.Unsetenv(envHang)
	t.Setenv(envFail, "1")
	_, err = doctext.Subprocess(exe)(ctx, doctext.PDF, nil)
	wantCode(t, err, doctext.CodeDamaged)
}

func TestInProcessTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := doctext.InProcess(ctx, doctext.PDF, dt.PDF([][]string{{"x"}}, dt.PDFOptions{}))
	if err == nil {
		// La extracción pudo terminar antes de mirar ctx; ambos son válidos.
		return
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestPPTX(t *testing.T) {
	data := dt.PPTX(
		dt.Slide{Title: "Plan 2027", Body: []string{"Crecer en tres mercados"}, Notes: "Decir que el tercero es opcional", Footer: "Confidencial"},
		dt.Slide{Title: "Cifras", Table: [][]string{{"Mes", "Ventas"}, {"Enero", "12|3"}}},
		dt.Slide{},
	)
	doc, err := doctext.Extract(doctext.PPTX, data)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Kind != doctext.PPTX || doc.Units != 3 {
		t.Fatalf("kind %s units %d", doc.Kind, doc.Units)
	}
	// sldIdLst lista las diapositivas al revés: el orden sale de ahí.
	want := "[slide 1 of 3]\n[no text on this slide]\n[slide 2 of 3]\n# Cifras\n| Mes | Ventas |\n| Enero | 12\\|3 |\n[slide 3 of 3]\n# Plan 2027\nCrecer en tres mercados\n[notes]\nDecir que el tercero es opcional\n"
	if doc.Text != want {
		t.Fatalf("text:\n%q\nwant:\n%q", doc.Text, want)
	}
	if strings.Contains(doc.Text, "Confidencial") || strings.Contains(doc.Text, "imagen") {
		t.Fatalf("footer or slide image read:\n%s", doc.Text)
	}

	_, err = doctext.Extract(doctext.PPTX, dt.PPTX(dt.Slide{}))
	wantCode(t, err, doctext.CodeNoText)
	_, err = doctext.Extract(doctext.PPTX, dt.DOCX(dt.Para("x")))
	wantCode(t, err, doctext.CodeDamaged)
	_, err = doctext.Extract(doctext.PPTX, []byte("no es un zip"))
	wantCode(t, err, doctext.CodeDamaged)

	if k, ok := doctext.Detect("deck.PPTX", nil); !ok || k != doctext.PPTX {
		t.Fatal("Detect pptx")
	}
	if doctext.Unsupported("viejo.ppt") == "" || doctext.Unsupported("a.pptx") != "" {
		t.Fatal("Unsupported ppt")
	}
}

// Una presentación dañada o con partes enormes no cuelga ni tumba al hijo.
func TestPPTXSubprocess(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ex := doctext.Subprocess(exe)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	doc, err := ex(ctx, doctext.PPTX, dt.PPTX(dt.Slide{Title: "Hola"}))
	if err != nil || !strings.Contains(doc.Text, "# Hola") {
		t.Fatalf("%v %v", doc, err)
	}
	cut := dt.PPTX(dt.Slide{Title: "Hola"})
	_, err = ex(ctx, doctext.PPTX, cut[:len(cut)/2])
	wantCode(t, err, doctext.CodeDamaged)
	// Un árbol XML con miles de niveles se rechaza sin agotar la memoria.
	deep := strings.Repeat("<a:x>", 5000)
	_, err = ex(ctx, doctext.PPTX, dt.PPTXRaw("ppt/slides/slide1.xml", `<p:sld xmlns:a="a" xmlns:p="p">`+deep+`</p:sld>`))
	wantCode(t, err, doctext.CodeDamaged)
}

func TestXLSXFormulas(t *testing.T) {
	data := dt.XLSX(dt.Sheet{Name: "Cuentas", Rows: [][]dt.Cell{
		{{Text: "A"}, {Text: "B"}, {Text: "Total"}},
		{{Num: "2"}, {Num: "3"}, {Num: "5", Formula: "SUM(A2:B2)"}},
		{{Num: "4"}, {Num: "6"}, {Formula: "SUM(A3:B3)"}},
	}})
	plain, err := doctext.Extract(doctext.XLSX, data)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, plain.Text, "row 2: 2 | 3 | 5\n", "row 3: 4 | 6 | =SUM(A3:B3)\n")
	doc, err := doctext.Extract(doctext.XLSX.WithFormulas(), data)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Kind != doctext.XLSX {
		t.Fatalf("kind %s", doc.Kind)
	}
	contains(t, doc.Text, "row 2: 2 | 3 | C2: =SUM(A2:B2) → 5\n", "row 3: 4 | 6 | C3: =SUM(A3:B3)\n", "row 1: A | B | Total\n")
	if doctext.PDF.WithFormulas() != doctext.PDF {
		t.Fatal("WithFormulas only changes XLSX")
	}
}

func TestPDFBlankPagesNote(t *testing.T) {
	data := dt.PDF([][]string{{"uno"}, {}, {"tres"}, {}}, dt.PDFOptions{})
	doc, err := doctext.Extract(doctext.PDF, data)
	if err != nil {
		t.Fatal(err)
	}
	contains(t, doc.Text, "[page 2: no text; it looks like a scanned image]\n", "[page 4: no text;")
	contains(t, doc.Note, "2 of 4 pages have no text", "2, 4")
	full, _ := doctext.Extract(doctext.PDF, dt.PDF([][]string{{"uno"}}, dt.PDFOptions{}))
	if full.Note != "" {
		t.Fatalf("note %q", full.Note)
	}
}

// Package doctexttest genera documentos PDF, DOCX y XLSX mínimos para las
// pruebas, sin datos reales ni archivos guardados en el repositorio.
package doctexttest

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// PDFOptions ajusta PDF.
type PDFOptions struct {
	// OneBlock dibuja cada página en un solo bloque de texto, cambiando de
	// línea con Td (como LaTeX), en vez de un bloque por línea.
	OneBlock bool
	// Widths añade los anchos de los caracteres a la fuente, como los PDF de
	// los procesadores de texto.
	Widths bool
	// CustomCodes escribe cada carácter con un código propio del documento
	// (1, 2, 3…), con /Encoding /Differences y una tabla ToUnicode, como
	// las fuentes Type 3 de los PDF que imprime Firefox. Sin leer la
	// ToUnicode, el texto sale con las letras cambiadas.
	CustomCodes bool
}

// PDF genera un PDF con una página por elemento de pages; cada página tiene
// sus líneas en Helvetica (WinAnsi: admite tildes y eñes). Una página sin
// líneas no tiene texto (como una página escaneada).
func PDF(pages [][]string, opt PDFOptions) []byte {
	var objs []string
	toUnicode := ""
	// 1 catálogo, 2 páginas, 3 fuente, luego por página: página y contenido.
	kids := make([]string, len(pages))
	for i := range pages {
		kids[i] = fmt.Sprintf("%d 0 R", 4+2*i)
	}
	font := "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding"
	if opt.Widths {
		w := make([]string, 224)
		for i := range w {
			w[i] = "556"
		}
		w[0] = "278" // espacio
		font += " /FirstChar 32 /LastChar 255 /Widths [" + strings.Join(w, " ") + "]"
	}
	var codes map[rune]byte
	if opt.CustomCodes {
		codes = map[rune]byte{}
		var diffs, cmap strings.Builder
		for _, lines := range pages {
			for _, l := range lines {
				for _, r := range l {
					if _, ok := codes[r]; !ok && len(codes) < 254 {
						c := byte(len(codes) + 1)
						codes[r] = c
						fmt.Fprintf(&diffs, " /g%d", c)
						fmt.Fprintf(&cmap, "<%02X> <%04X>\n", c, r)
					}
				}
			}
		}
		font = "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding << /Type /Encoding /Differences [1" + diffs.String() + "] >> /ToUnicode TOUNICODE"
		toUnicode = "/CIDInit /ProcSet findresource begin 12 dict begin begincmap /CMapName /T1 def /CMapType 2 def\n1 begincodespacerange <00> <FF> endcodespacerange\n" +
			fmt.Sprintf("%d beginbfchar\n%sendbfchar\nendcmap CMapName currentdict /CMap defineresource pop end end\n", len(codes), cmap.String())
	}
	font += " >>"
	objs = append(objs,
		"<< /Type /Catalog /Pages 2 0 R >>",
		fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages)),
		font,
	)
	for i, lines := range pages {
		var content strings.Builder
		if opt.OneBlock && len(lines) > 0 {
			content.WriteString("BT /F1 12 Tf 72 720 Td\n")
			for j, l := range lines {
				if j > 0 {
					content.WriteString("0 -16 Td\n")
				}
				fmt.Fprintf(&content, "(%s) Tj\n", encode(l, codes))
			}
			content.WriteString("ET\n")
		} else {
			for j, l := range lines {
				fmt.Fprintf(&content, "BT /F1 12 Tf 72 %d Td (%s) Tj ET\n", 720-16*j, encode(l, codes))
			}
		}
		c := content.String()
		objs = append(objs,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i),
			fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(c), c),
		)
	}
	if toUnicode != "" {
		n := len(objs) + 1
		objs[2] = strings.Replace(objs[2], "TOUNICODE", fmt.Sprintf("%d 0 R", n), 1)
		objs = append(objs, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(toUnicode), toUnicode))
	}
	return assemblePDF(objs)
}

// encode escribe l como literal de PDF, con los códigos propios si los hay.
func encode(l string, codes map[rune]byte) string {
	if codes == nil {
		return pdfString(l)
	}
	var b strings.Builder
	for _, r := range l {
		fmt.Fprintf(&b, "\\%03o", codes[r])
	}
	return b.String()
}

// CyclicPDF es un PDF malicioso: su árbol de páginas se contiene a sí mismo,
// y un lector ingenuo da vueltas para siempre buscando la primera página.
func CyclicPDF() []byte {
	return assemblePDF([]string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [2 0 R] /Count 5 >>",
	})
}

// assemblePDF numera los objetos desde 1 y escribe la tabla xref.
func assemblePDF(objs []string) []byte {
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xe2\xe3\xcf\xd3\n")
	offsets := make([]int, len(objs))
	for i, o := range objs {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, xref)
	return b.Bytes()
}

// pdfString escapa un texto para un literal de PDF en WinAnsi (Latin-1 para
// los caracteres comunes del español).
func pdfString(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '(' || r == ')' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x80:
			b.WriteRune(r)
		case r <= 0xff:
			fmt.Fprintf(&b, "\\%03o", r)
		default:
			b.WriteByte('?')
		}
	}
	return b.String()
}

// zipFiles empaqueta partes en un zip, en el orden dado.
func zipFiles(parts ...[2]string) []byte {
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, p := range parts {
		w, err := z.Create(p[0])
		if err != nil {
			panic(err)
		}
		if _, err := w.Write([]byte(p[1])); err != nil {
			panic(err)
		}
	}
	if err := z.Close(); err != nil {
		panic(err)
	}
	return b.Bytes()
}

var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func esc(s string) string { return xmlEscaper.Replace(s) }

const wNS = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006"`

// Para, Heading, Item y Table son bloques del cuerpo de un DOCX.
func Para(text string) string {
	return `<w:p><w:r><w:t xml:space="preserve">` + esc(text) + `</w:t></w:r></w:p>`
}

// Heading usa el estilo "Ttulo1" (como Word en español), cuyo nombre interno
// es "heading 1".
func Heading(text string) string {
	return `<w:p><w:pPr><w:pStyle w:val="Ttulo1"/></w:pPr><w:r><w:t>` + esc(text) + `</w:t></w:r></w:p>`
}

// Item es un elemento de una lista.
func Item(text string) string {
	return `<w:p><w:pPr><w:numPr><w:ilvl w:val="0"/><w:numId w:val="1"/></w:numPr></w:pPr><w:r><w:t>` + esc(text) + `</w:t></w:r></w:p>`
}

// Table es una tabla con una fila por elemento.
func Table(rows [][]string) string {
	var b strings.Builder
	b.WriteString("<w:tbl><w:tblPr/>")
	for _, r := range rows {
		b.WriteString("<w:tr>")
		for _, c := range r {
			b.WriteString("<w:tc><w:tcPr/>" + Para(c) + "</w:tc>")
		}
		b.WriteString("</w:tr>")
	}
	b.WriteString("</w:tbl>")
	return b.String()
}

// DOCX genera un documento de Word con los bloques dados.
func DOCX(blocks ...string) []byte {
	return zipFiles(
		[2]string{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`},
		[2]string{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>`},
		[2]string{"word/_rels/document.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		[2]string{"word/styles.xml", `<?xml version="1.0" encoding="UTF-8"?><w:styles ` + wNS + `><w:style w:type="paragraph" w:styleId="Normal"><w:name w:val="Normal"/></w:style><w:style w:type="paragraph" w:styleId="Ttulo1"><w:name w:val="heading 1"/><w:pPr><w:outlineLvl w:val="0"/></w:pPr></w:style></w:styles>`},
		[2]string{"word/document.xml", `<?xml version="1.0" encoding="UTF-8"?><w:document ` + wNS + `><w:body>` + strings.Join(blocks, "") + `<w:sectPr/></w:body></w:document>`},
	)
}

// Cell es una celda de XLSX. Un texto va a la tabla de textos compartidos;
// Num es un número tal como lo guarda Excel; Style elige el formato
// (StyleDate, StylePercent); Formula guarda la fórmula junto al valor.
type Cell struct {
	Text    string
	Num     string
	Style   int
	Formula string
}

// Estilos de celda de XLSX.
const (
	StyleGeneral = 0
	StyleDate    = 1 // dd/mm/yyyy (numFmtId 14)
	StylePercent = 2 // 0% (numFmtId 9)
)

// Sheet es una hoja de XLSX; Rows[i][j] va en la fila i+1, columna j+1.
type Sheet struct {
	Name string
	Rows [][]Cell
}

// XLSX genera un libro de Excel con las hojas dadas.
func XLSX(sheets ...Sheet) []byte {
	var shared []string
	index := map[string]int{}
	var wbSheets, wbRels, ctypes strings.Builder
	parts := [][2]string{}
	for i, s := range sheets {
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
		for r, row := range s.Rows {
			fmt.Fprintf(&b, `<row r="%d">`, r+1)
			for c, cell := range row {
				ref := fmt.Sprintf("%s%d", colName(c+1), r+1)
				switch {
				case cell.Text != "":
					n, ok := index[cell.Text]
					if !ok {
						n = len(shared)
						index[cell.Text] = n
						shared = append(shared, cell.Text)
					}
					fmt.Fprintf(&b, `<c r="%s" t="s"><v>%d</v></c>`, ref, n)
				case cell.Num != "" || cell.Formula != "":
					fmt.Fprintf(&b, `<c r="%s" s="%d">`, ref, cell.Style)
					if cell.Formula != "" {
						b.WriteString("<f>" + esc(cell.Formula) + "</f>")
					}
					if cell.Num != "" {
						b.WriteString("<v>" + cell.Num + "</v>")
					}
					b.WriteString("</c>")
				}
			}
			b.WriteString("</row>")
		}
		b.WriteString("</sheetData></worksheet>")
		name := fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)
		parts = append(parts, [2]string{name, b.String()})
		fmt.Fprintf(&wbSheets, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, esc(s.Name), i+1, i+1)
		fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, i+1)
		fmt.Fprintf(&ctypes, `<Override PartName="/%s" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, name)
	}
	n := len(sheets)
	fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/sharedStrings" Target="sharedStrings.xml"/>`, n+1)
	fmt.Fprintf(&wbRels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>`, n+2)
	var ss strings.Builder
	fmt.Fprintf(&ss, `<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" count="%d" uniqueCount="%d">`, len(shared), len(shared))
	for _, s := range shared {
		ss.WriteString(`<si><t xml:space="preserve">` + esc(s) + `</t></si>`)
	}
	ss.WriteString("</sst>")
	all := [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` + ctypes.String() + `</Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><workbookPr/><sheets>` + wbSheets.String() + `</sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + wbRels.String() + `</Relationships>`},
		{"xl/sharedStrings.xml", ss.String()},
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8"?><styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cellStyleXfs count="1"><xf numFmtId="0"/></cellStyleXfs><cellXfs count="3"><xf numFmtId="0" xfId="0"/><xf numFmtId="14" xfId="0" applyNumberFormat="1"/><xf numFmtId="9" xfId="0" applyNumberFormat="1"/></cellXfs></styleSheet>`},
	}
	return zipFiles(append(all, parts...)...)
}

func colName(n int) string {
	s := ""
	for n > 0 {
		n--
		s = string(rune('A'+n%26)) + s
		n /= 26
	}
	return s
}

// Slide es una diapositiva de PPTX: Title y Body son párrafos, Table una
// tabla, Notes las notas del orador y Footer un pie (que no se lee).
type Slide struct {
	Title  string
	Body   []string
	Table  [][]string
	Notes  string
	Footer string
}

const pNS = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`

func pShape(ph, text string) string {
	phTag := ""
	if ph != "" {
		phTag = `<p:ph type="` + ph + `"/>`
	}
	return `<p:sp><p:nvSpPr><p:cNvPr id="1" name="s"/><p:cNvSpPr/><p:nvPr>` + phTag + `</p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:p><a:r><a:t>` + esc(text) + `</a:t></a:r></a:p></p:txBody></p:sp>`
}

// PPTX genera una presentación con las diapositivas dadas.
func PPTX(slides ...Slide) []byte {
	var ids, prels, ctypes strings.Builder
	parts := [][2]string{}
	for i, s := range slides {
		n := i + 1
		var b strings.Builder
		b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><p:sld ` + pNS + `><p:cSld><p:spTree>`)
		if s.Title != "" {
			b.WriteString(pShape("title", s.Title))
		}
		for _, para := range s.Body {
			b.WriteString(pShape("body", para))
		}
		if s.Table != nil {
			b.WriteString(`<p:graphicFrame><a:graphic><a:graphicData><a:tbl>`)
			for _, r := range s.Table {
				b.WriteString("<a:tr>")
				for _, c := range r {
					b.WriteString(`<a:tc><a:txBody><a:bodyPr/><a:p><a:r><a:t>` + esc(c) + `</a:t></a:r></a:p></a:txBody></a:tc>`)
				}
				b.WriteString("</a:tr>")
			}
			b.WriteString(`</a:tbl></a:graphicData></a:graphic></p:graphicFrame>`)
		}
		if s.Footer != "" {
			b.WriteString(pShape("ftr", s.Footer))
			b.WriteString(pShape("sldNum", fmt.Sprint(n)))
		}
		b.WriteString(`</p:spTree></p:cSld></p:sld>`)
		parts = append(parts, [2]string{fmt.Sprintf("ppt/slides/slide%d.xml", n), b.String()})
		srel := ""
		if s.Notes != "" {
			srel = fmt.Sprintf(`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide" Target="../notesSlides/notesSlide%d.xml"/>`, n)
			parts = append(parts, [2]string{fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", n),
				`<?xml version="1.0" encoding="UTF-8"?><p:notes ` + pNS + `><p:cSld><p:spTree>` + pShape("sldImg", "imagen") + pShape("body", s.Notes) + pShape("sldNum", fmt.Sprint(n)) + `</p:spTree></p:cSld></p:notes>`})
		}
		parts = append(parts, [2]string{fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n),
			`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + srel + `</Relationships>`})
		// Los ids de las diapositivas van al revés de su nombre para probar
		// que el orden sale de sldIdLst.
		fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, n, n)
		fmt.Fprintf(&ctypes, `<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, n)
	}
	for i := len(slides); i >= 1; i-- {
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%d"/>`, 255+i, i)
	}
	all := [][2]string{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/>` + ctypes.String() + `</Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`},
		{"ppt/presentation.xml", `<?xml version="1.0" encoding="UTF-8"?><p:presentation ` + pNS + `><p:sldIdLst>` + ids.String() + `</p:sldIdLst></p:presentation>`},
		{"ppt/_rels/presentation.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + prels.String() + `</Relationships>`},
	}
	return zipFiles(append(all, parts...)...)
}

// PPTXRaw es una presentación mínima con una sola diapositiva cuyo XML es el
// dado tal cual (para probar archivos dañados).
func PPTXRaw(slidePart, xml string) []byte {
	return zipFiles(
		[2]string{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`},
		[2]string{"ppt/presentation.xml", `<?xml version="1.0" encoding="UTF-8"?><p:presentation ` + pNS + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`},
		[2]string{"ppt/_rels/presentation.xml.rels", `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide1.xml"/></Relationships>`},
		[2]string{slidePart, xml},
	)
}

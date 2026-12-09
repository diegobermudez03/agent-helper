package doctext

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/diegobermudez03/agent-helper/engine/internal/pdf"
)

// extractPDF saca el texto de cada página, rehaciendo las líneas a partir de
// la posición de cada carácter. Solo lee el texto que el PDF trae como
// texto: un PDF escaneado (imágenes) da CodeNoText, sin OCR.
func extractPDF(data []byte) (*Doc, error) {
	start := pdfStart(data)
	if start < 0 {
		return nil, errorf(CodeDamaged, "not a valid PDF file (no %%PDF header)")
	}
	data = data[start:]
	// El lector solo acepta cabeceras 1.x; PDF 2.0 se lee igual para texto.
	if bytes.HasPrefix(data, []byte("%PDF-2.")) {
		data = bytes.Clone(data)
		copy(data, "%PDF-1.7")
	}
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	switch {
	case errors.Is(err, pdf.ErrInvalidPassword) || err != nil && strings.Contains(err.Error(), "encrypt"):
		return nil, errorf(CodeEncrypted, "the PDF is protected with a password; ask the user for a copy without protection")
	case err != nil:
		return nil, errorf(CodeDamaged, "could not read the PDF (%v); it may be damaged", err)
	}
	total := r.NumPage()
	if total <= 0 {
		return nil, errorf(CodeDamaged, "the PDF has no pages; it may be damaged")
	}
	pages := min(total, MaxPages)
	w := newWriter()
	doc := &Doc{Units: total}
	withText := 0
	var damaged, blank []int
	for i := 1; i <= pages; i++ {
		if !w.line(fmt.Sprintf("[page %d of %d]", i, total)) {
			break
		}
		lines, err := pageLines(r.Page(i))
		if err != nil {
			damaged = append(damaged, i)
			w.line("[this page could not be read]")
			continue
		}
		if len(lines) == 0 {
			blank = append(blank, i)
			w.line(fmt.Sprintf("[page %d: no text; it looks like a scanned image]", i))
			continue
		}
		withText++
		for _, l := range lines {
			if !w.line(l) {
				break
			}
		}
	}
	if withText == 0 {
		if len(damaged) == pages {
			return nil, errorf(CodeDamaged, "could not read any page of the PDF; it may be damaged")
		}
		return nil, errorf(CodeNoText, "the PDF has no text to extract (%d pages); it is probably scanned images. Text recognition (OCR) is not supported: ask the user for a version with text", total)
	}
	doc.Text = w.String()
	if len(blank) > 0 {
		doc.Note = fmt.Sprintf("%d of %d pages have no text (they look like scanned images; text recognition is not supported): %s", len(blank), pages, pageList(blank))
	}
	switch {
	case w.full:
		doc.Cut = fmt.Sprintf("text cut at %d bytes", MaxTextBytes)
	case total > pages:
		doc.Cut = fmt.Sprintf("only the first %d of %d pages are read", pages, total)
	}
	return doc, nil
}

// pageLines devuelve las líneas de texto de una página, en el orden en que
// el PDF dibuja los caracteres. Cambia de línea cuando cambia la altura y
// pone un espacio cuando hay un hueco entre dos caracteres.
func pageLines(p pdf.Page) (lines []string, err error) {
	defer func() {
		if r := recover(); r != nil {
			lines, err = nil, fmt.Errorf("%v", r)
		}
	}()
	if p.V.IsNull() {
		return nil, errors.New("missing page")
	}
	var cur strings.Builder
	var lineY, endX float64
	started := false
	flush := func() {
		if s := strings.TrimSpace(clean(cur.String())); s != "" {
			lines = append(lines, s)
		}
		cur.Reset()
	}
	for _, t := range p.Content().Text {
		if t.S == "" {
			continue
		}
		size := math.Abs(t.FontSize)
		if size == 0 {
			size = 10
		}
		switch {
		case !started:
			started = true
		case math.Abs(t.Y-lineY) > size*0.5:
			flush()
		case t.W > 0 && t.X-endX > size*0.2 && !endsSpace(cur.String()) && !startsSpace(t.S):
			cur.WriteByte(' ')
		}
		if cur.Len() == 0 {
			lineY = t.Y
		}
		cur.WriteString(t.S)
		endX = t.X + t.W
		if cur.Len() > MaxTextBytes {
			break
		}
	}
	flush()
	return lines, nil
}

func endsSpace(s string) bool {
	if s == "" {
		return true
	}
	return unicode.IsSpace(rune(s[len(s)-1]))
}

func startsSpace(s string) bool {
	return s != "" && unicode.IsSpace(rune(s[0]))
}

// pageList lista números de página, con "…" si son muchos.
func pageList(pp []int) string {
	const show = 20
	var parts []string
	for _, p := range pp[:min(len(pp), show)] {
		parts = append(parts, fmt.Sprint(p))
	}
	s := strings.Join(parts, ", ")
	if len(pp) > show {
		s += fmt.Sprintf(", … (%d more)", len(pp)-show)
	}
	return s
}

package doctext

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// MaxSlides es el tope de diapositivas que se leen.
const MaxSlides = 2000

// extractPPTX saca el texto de cada diapositiva en el orden de la
// presentación: título (con "# "), cuerpo, tablas como "| a | b |" y, tras un
// "[notes]", las notas del orador. Pies, fechas y números de página no se
// leen; tampoco el texto de imágenes ni de gráficos.
func extractPPTX(data []byte) (*Doc, error) {
	o, err := openOOXML(PPTX, data)
	if err != nil {
		return nil, err
	}
	main := o.mainPart("ppt/presentation.xml")
	if !o.has(main) {
		return nil, errorf(CodeDamaged, "not a valid PowerPoint file (no presentation part); it may be damaged")
	}
	rels, err := o.rels(main)
	if err != nil {
		return nil, err
	}
	slides, err := pptxSlideList(o, main, rels)
	if err != nil {
		return nil, err
	}
	if len(slides) == 0 {
		return nil, errorf(CodeDamaged, "the PowerPoint file has no slides; it may be damaged")
	}
	total := len(slides)
	shown := min(total, MaxSlides)
	w := newWriter()
	doc := &Doc{Units: total}
	withText := 0
	for i := 0; i < shown; i++ {
		if !w.line(fmt.Sprintf("[slide %d of %d]", i+1, total)) {
			break
		}
		lines, err := pptxLines(o, slides[i], false)
		if err != nil {
			return nil, err
		}
		var notes []string
		srels, err := o.rels(slides[i])
		if err != nil {
			return nil, err
		}
		if np := relTarget(srels, "/notesSlide"); np != "" && o.has(np) {
			if notes, err = pptxLines(o, np, true); err != nil {
				return nil, err
			}
		}
		if len(lines) == 0 && len(notes) == 0 {
			w.line("[no text on this slide]")
			continue
		}
		withText++
		for _, l := range lines {
			if !w.line(l) {
				break
			}
		}
		if len(notes) > 0 {
			w.line("[notes]")
			for _, l := range notes {
				if !w.line(l) {
					break
				}
			}
		}
		if w.full {
			break
		}
	}
	if withText == 0 {
		return nil, errorf(CodeNoText, "the PowerPoint file has no text in its %d slides", total)
	}
	doc.Text = w.String()
	switch {
	case w.full:
		doc.Cut = fmt.Sprintf("text cut at %d bytes", MaxTextBytes)
	case total > shown:
		doc.Cut = fmt.Sprintf("only the first %d of %d slides are read", shown, total)
	}
	return doc, nil
}

// pptxSlideList devuelve las partes de las diapositivas en el orden de
// sldIdLst; si falta, en el orden numérico de sus nombres.
func pptxSlideList(o *ooxml, name string, rels []relationship) ([]string, error) {
	byID := map[string]string{}
	for _, r := range rels {
		if strings.HasSuffix(r.Type, "/slide") && o.has(r.Target) {
			byID[r.ID] = r.Target
		}
	}
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var out []string
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, o.xmlErr(name, err)
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "sldId" {
			// El id de la relación es r:id; el id a secas es un número.
			for _, a := range se.Attr {
				if a.Name.Local == "id" && strings.Contains(a.Name.Space, "relationships") {
					if p, ok := byID[a.Value]; ok {
						out = append(out, p)
					}
				}
			}
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	for _, p := range byID {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := slideNum(out[i]), slideNum(out[j])
		if a != b {
			return a < b
		}
		return out[i] < out[j]
	})
	return out, nil
}

func slideNum(p string) int {
	s := strings.TrimSuffix(p[strings.LastIndexByte(p, '/')+1:], ".xml")
	n, _ := strconv.Atoi(strings.TrimLeft(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"))
	return n
}

// pptxLines lee los párrafos y tablas de una diapositiva o de sus notas
// (notes: solo el cuerpo, no la imagen de la diapositiva ni el número).
func pptxLines(o *ooxml, name string, notes bool) ([]string, error) {
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var (
		lines    []string
		para     strings.Builder
		inText   bool
		inShape  bool
		skip     bool   // forma que no se lee (número, pie, fecha, imagen)
		phType   string // tipo del marcador de posición de la forma
		tbl      [][]string
		row      []string
		cell     []string
		inTable  int
		inCell   bool
		inParaTx bool
		depth    int
	)
	flushPara := func() {
		s := strings.TrimSpace(clean(para.String()))
		para.Reset()
		if s == "" || skip {
			return
		}
		switch {
		case inCell:
			cell = append(cell, s)
		case phType == "title" || phType == "ctrTitle":
			lines = append(lines, "# "+s)
		default:
			lines = append(lines, s)
		}
	}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return lines, nil
		}
		if err != nil {
			return nil, o.xmlErr(name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 512 {
				return nil, errorf(CodeDamaged, "the PowerPoint file is nested too deeply; it may be damaged")
			}
			switch t.Name.Local {
			case "sp", "pic", "graphicFrame":
				if t.Name.Local == "sp" || t.Name.Local == "graphicFrame" {
					inShape = true
					phType = ""
					skip = false
				}
				if t.Name.Local == "pic" {
					skip = true
				}
			case "ph":
				if inShape {
					phType = attr(t, "type")
					switch phType {
					case "sldNum", "ftr", "dt", "hdr":
						skip = true
					case "sldImg":
						skip = true
					}
					// Notas: solo el cuerpo.
					if notes && phType != "body" && phType != "" {
						skip = true
					}
				}
			case "tbl":
				inTable++
				tbl = nil
			case "tr":
				if inTable > 0 {
					row = nil
				}
			case "tc":
				if inTable > 0 {
					inCell, cell = true, nil
				}
			case "p":
				para.Reset()
				inParaTx = true
			case "t":
				if inParaTx {
					inText = true
				}
			case "br":
				if inParaTx {
					para.WriteByte(' ')
				}
			case "tab":
				if inParaTx {
					para.WriteByte('\t')
				}
			}
		case xml.EndElement:
			depth--
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				inParaTx = false
				flushPara()
			case "tc":
				if inCell {
					row = append(row, strings.NewReplacer("|", `\|`).Replace(strings.Join(cell, " ")))
					inCell, cell = false, nil
				}
			case "tr":
				if inTable > 0 && len(row) > 0 {
					tbl = append(tbl, row)
				}
			case "tbl":
				if inTable > 0 {
					inTable--
					if !skip {
						for _, r := range tbl {
							lines = append(lines, "| "+strings.Join(r, " | ")+" |")
						}
					}
					tbl = nil
				}
			case "sp", "graphicFrame":
				inShape, skip, phType = false, false, ""
			case "pic":
				skip = false
			}
		case xml.CharData:
			if inText {
				para.Write(t)
			}
		}
	}
}

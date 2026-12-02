package doctext

import (
	"encoding/xml"
	"errors"
	"io"
	"strconv"
	"strings"
)

// extractDOCX saca el cuerpo de un documento de Word: párrafos (los títulos
// con "#" y las listas con "-") y tablas como "| a | b |". Encabezados, pies,
// notas y comentarios no se leen.
func extractDOCX(data []byte) (*Doc, error) {
	o, err := openOOXML(DOCX, data)
	if err != nil {
		return nil, err
	}
	main := o.mainPart("word/document.xml")
	if !o.has(main) {
		return nil, errorf(CodeDamaged, "not a valid Word file (no document part); it may be damaged")
	}
	rels, err := o.rels(main)
	if err != nil {
		return nil, err
	}
	headings := map[string]int{}
	if styles := relTarget(rels, "/styles"); styles != "" && o.has(styles) {
		if headings, err = docxHeadings(o, styles); err != nil {
			return nil, err
		}
	}
	w := newWriter()
	if err := walkDOCX(o, main, headings, w); err != nil {
		return nil, err
	}
	text := w.String()
	if strings.TrimSpace(text) == "" {
		return nil, errorf(CodeNoText, "the Word document has no text in its body")
	}
	doc := &Doc{Text: text}
	if w.full {
		doc.Cut = "text cut at " + strconv.Itoa(MaxTextBytes) + " bytes"
	}
	return doc, nil
}

// docxHeadings lee styles.xml y devuelve el nivel de título de cada estilo de
// párrafo ("heading N" o con nivel de esquema; "Title" es 1). Los nombres
// internos de los estilos están en inglés aunque Word esté en español.
func docxHeadings(o *ooxml, name string) (map[string]int, error) {
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	levels := map[string]int{}
	var id string
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return levels, nil
		}
		if err != nil {
			return nil, o.xmlErr(name, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "style":
			id = attr(se, "styleId")
		case "name":
			if id == "" {
				continue
			}
			n := strings.ToLower(attr(se, "val"))
			switch {
			case n == "title":
				levels[id] = 1
			case strings.HasPrefix(n, "heading "):
				if lv, err := strconv.Atoi(strings.TrimPrefix(n, "heading ")); err == nil && lv >= 1 {
					levels[id] = min(lv, 6)
				}
			}
		case "outlineLvl":
			if id == "" {
				continue
			}
			if lv, err := strconv.Atoi(attr(se, "val")); err == nil && lv >= 0 && lv < 9 {
				if _, set := levels[id]; !set {
					levels[id] = min(lv+1, 6)
				}
			}
		}
	}
}

// docxPara es un párrafo en construcción.
type docxPara struct {
	text    strings.Builder
	heading int
	list    bool
	level   int // nivel de la lista
}

// docxTable es una tabla en construcción.
type docxTable struct {
	rows [][]string
	row  []string
	cell []string // párrafos de la celda actual
}

func walkDOCX(o *ooxml, name string, headings map[string]int, w *writer) error {
	d, c, err := o.decoder(name)
	if err != nil {
		return err
	}
	defer c.Close()
	var (
		paras  []*docxPara
		tables []*docxTable
		inText bool
		skip   int // dentro de mc:Fallback (repite el contenido de mc:Choice)
		inPPr  int // dentro de w:pPr, donde w:tab define tabulaciones y no es texto
	)
	// emit coloca una línea terminada en la celda abierta o en la salida.
	emit := func(line string) bool {
		if len(tables) > 0 {
			t := tables[len(tables)-1]
			t.cell = append(t.cell, line)
			return true
		}
		return w.line(line)
	}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return o.xmlErr(name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if skip > 0 {
				skip++
				continue
			}
			var p *docxPara
			if len(paras) > 0 {
				p = paras[len(paras)-1]
			}
			switch t.Name.Local {
			case "Fallback":
				skip = 1
			case "p":
				paras = append(paras, &docxPara{})
			case "pPr":
				inPPr++
			case "pStyle":
				if p != nil {
					if lv, ok := headings[attr(t, "val")]; ok {
						p.heading = lv
					}
				}
			case "outlineLvl":
				if p != nil {
					if lv, err := strconv.Atoi(attr(t, "val")); err == nil && lv >= 0 && lv < 9 {
						p.heading = min(lv+1, 6)
					}
				}
			case "numPr":
				if p != nil {
					p.list = true
				}
			case "ilvl":
				if p != nil {
					if lv, err := strconv.Atoi(attr(t, "val")); err == nil && lv >= 0 && lv < 9 {
						p.level = lv
					}
				}
			case "t":
				inText = true
			case "tab":
				if p != nil && inPPr == 0 {
					p.text.WriteByte('\t')
				}
			case "br", "cr":
				if p != nil {
					p.text.WriteByte('\n')
				}
			case "noBreakHyphen":
				if p != nil {
					p.text.WriteByte('-')
				}
			case "tbl":
				tables = append(tables, &docxTable{})
			case "tr":
				if n := len(tables); n > 0 {
					tables[n-1].row = nil
				}
			case "tc":
				if n := len(tables); n > 0 {
					tables[n-1].cell = nil
				}
			}
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			switch t.Name.Local {
			case "t":
				inText = false
			case "pPr":
				inPPr = max(inPPr-1, 0)
			case "p":
				if len(paras) == 0 {
					continue
				}
				p := paras[len(paras)-1]
				paras = paras[:len(paras)-1]
				for _, line := range p.lines() {
					if !emit(line) {
						return nil
					}
				}
			case "tc":
				if n := len(tables); n > 0 {
					tb := tables[n-1]
					tb.row = append(tb.row, cellText(tb.cell))
					tb.cell = nil
				}
			case "tr":
				if n := len(tables); n > 0 {
					tb := tables[n-1]
					if len(tb.rows) < MaxCells {
						tb.rows = append(tb.rows, tb.row)
					}
					tb.row = nil
				}
			case "tbl":
				n := len(tables)
				if n == 0 {
					continue
				}
				tb := tables[n-1]
				tables = tables[:n-1]
				if len(tables) > 0 {
					// Tabla dentro de una celda: se aplana en el texto de la celda.
					for _, r := range tb.rows {
						emit(strings.Join(r, ", "))
					}
					continue
				}
				for i, r := range tb.rows {
					if !w.line("| " + strings.Join(r, " | ") + " |") {
						return nil
					}
					if i == 0 && len(tb.rows) > 1 {
						w.line("|" + strings.Repeat(" --- |", len(r)))
					}
				}
			}
		case xml.CharData:
			if skip == 0 && inText && len(paras) > 0 {
				paras[len(paras)-1].text.Write(t)
			}
		}
	}
}

// lines devuelve las líneas del párrafo con su marca de título o de lista.
func (p *docxPara) lines() []string {
	raw := strings.Split(p.text.String(), "\n")
	var out []string
	for i, l := range raw {
		l = strings.TrimSpace(clean(l))
		if l == "" {
			continue
		}
		if i == 0 || len(out) == 0 {
			switch {
			case p.heading > 0:
				l = strings.Repeat("#", p.heading) + " " + l
			case p.list:
				l = strings.Repeat("  ", p.level) + "- " + l
			}
		}
		out = append(out, l)
	}
	return out
}

// cellText junta los párrafos de una celda en una sola línea.
func cellText(paras []string) string {
	s := strings.Join(paras, " / ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.ReplaceAll(s, "\t", " ")
}

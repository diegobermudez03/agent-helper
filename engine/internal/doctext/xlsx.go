package doctext

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"
)

// extractXLSX saca cada hoja de un libro de Excel como filas numeradas:
// "row 3: Ana | 12 | | 5". Las fórmulas muestran el último valor calculado
// que guardó Excel (sin recalcular); las fechas salen en formato ISO.
func extractXLSX(data []byte, formulas bool) (*Doc, error) {
	o, err := openOOXML(XLSX, data)
	if err != nil {
		return nil, err
	}
	main := o.mainPart("xl/workbook.xml")
	if !o.has(main) {
		return nil, errorf(CodeDamaged, "not a valid Excel file (no workbook part); it may be damaged")
	}
	rels, err := o.rels(main)
	if err != nil {
		return nil, err
	}
	sheets, date1904, err := xlsxWorkbook(o, main, rels)
	if err != nil {
		return nil, err
	}
	if len(sheets) == 0 {
		return nil, errorf(CodeDamaged, "the Excel file has no sheets; it may be damaged")
	}
	x := &xlsxReader{o: o, date1904: date1904, formulas: formulas}
	if p := relTarget(rels, "/sharedStrings"); p != "" && o.has(p) {
		if x.strings, err = xlsxSharedStrings(o, p); err != nil {
			return nil, err
		}
	}
	if p := relTarget(rels, "/styles"); p != "" && o.has(p) {
		if x.formats, err = xlsxStyles(o, p); err != nil {
			return nil, err
		}
	}
	w := newWriter()
	doc := &Doc{Units: len(sheets)}
	for i, s := range sheets {
		head := fmt.Sprintf("[sheet %d of %d: %s]", i+1, len(sheets), s.name)
		if s.hidden {
			head = fmt.Sprintf("[sheet %d of %d: %s (hidden)]", i+1, len(sheets), s.name)
		}
		if !w.line(head) {
			break
		}
		if s.part == "" || !o.has(s.part) {
			w.line("(this sheet is a chart or could not be found)")
			continue
		}
		rows, err := x.sheet(s.part, w)
		if err != nil {
			return nil, err
		}
		if rows == 0 {
			w.line("(empty sheet)")
		}
		if w.full || x.cells >= MaxCells {
			break
		}
	}
	if x.cells == 0 {
		return nil, errorf(CodeNoText, "the Excel file has no values in its %d sheets", len(sheets))
	}
	doc.Text = w.String()
	switch {
	case w.full:
		doc.Cut = fmt.Sprintf("text cut at %d bytes", MaxTextBytes)
	case x.cells >= MaxCells:
		doc.Cut = fmt.Sprintf("only the first %d cells are read", MaxCells)
	}
	if x.wide && doc.Cut == "" {
		doc.Cut = fmt.Sprintf("columns after %d are not shown", MaxColumns)
	}
	return doc, nil
}

type xlsxSheet struct {
	name, part string
	hidden     bool
}

// xlsxWorkbook lee los nombres y el orden de las hojas.
func xlsxWorkbook(o *ooxml, name string, rels []relationship) ([]xlsxSheet, bool, error) {
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, false, err
	}
	defer c.Close()
	targets := map[string]string{}
	for _, r := range rels {
		targets[r.ID] = r.Target
	}
	var sheets []xlsxSheet
	date1904 := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return sheets, date1904, nil
		}
		if err != nil {
			return nil, false, o.xmlErr(name, err)
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "workbookPr":
			v := attr(se, "date1904")
			date1904 = v == "1" || v == "true"
		case "sheet":
			state := attr(se, "state")
			sheets = append(sheets, xlsxSheet{
				name:   clean(attr(se, "name")),
				part:   targets[attr(se, "id")],
				hidden: state == "hidden" || state == "veryHidden",
			})
		}
	}
}

// xlsxSharedStrings lee la tabla de textos compartidos.
func xlsxSharedStrings(o *ooxml, name string) ([]string, error) {
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	var (
		out      []string
		cur      strings.Builder
		inT      bool
		phonetic int // dentro de rPh (lectura fonética, no es el texto)
	)
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, o.xmlErr(name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "si":
				cur.Reset()
			case "t":
				inT = true
			case "rPh":
				phonetic++
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "si":
				out = append(out, cur.String())
			case "t":
				inT = false
			case "rPh":
				phonetic--
			}
		case xml.CharData:
			if inT && phonetic == 0 {
				cur.Write(t)
			}
		}
	}
}

// Formatos de número que importan para mostrar un valor.
type numFormat uint8

const (
	fmtGeneral numFormat = iota
	fmtDate
	fmtDateTime
	fmtTime
	fmtPercent
)

// xlsxStyles devuelve el formato de número de cada estilo de celda.
func xlsxStyles(o *ooxml, name string) ([]numFormat, error) {
	d, c, err := o.decoder(name)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	custom := map[int]numFormat{}
	var out []numFormat
	inCellXfs := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, o.xmlErr(name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "numFmt":
				if id, err := strconv.Atoi(attr(t, "numFmtId")); err == nil {
					custom[id] = classifyFormat(attr(t, "formatCode"))
				}
			case "cellXfs":
				inCellXfs = true
			case "xf":
				if !inCellXfs {
					continue
				}
				id, _ := strconv.Atoi(attr(t, "numFmtId"))
				f, ok := custom[id]
				if !ok {
					f = builtinFormat(id)
				}
				out = append(out, f)
			}
		case xml.EndElement:
			if t.Name.Local == "cellXfs" {
				inCellXfs = false
			}
		}
	}
}

func builtinFormat(id int) numFormat {
	switch {
	case id == 9 || id == 10:
		return fmtPercent
	case id >= 14 && id <= 17, id >= 27 && id <= 31, id >= 34 && id <= 36, id >= 50 && id <= 58:
		return fmtDate
	case id == 22:
		return fmtDateTime
	case id >= 18 && id <= 21, id == 32 || id == 33, id >= 45 && id <= 47:
		return fmtTime
	}
	return fmtGeneral
}

// classifyFormat reconoce fechas, horas y porcentajes en un formato propio.
func classifyFormat(code string) numFormat {
	if strings.EqualFold(code, "general") {
		return fmtGeneral
	}
	// Quita textos entre comillas, caracteres escapados y secciones [..]
	// (colores, monedas), salvo las de tiempo transcurrido como [h].
	var b strings.Builder
	elapsed := false
	for i := 0; i < len(code); i++ {
		switch ch := code[i]; ch {
		case '"':
			j := strings.IndexByte(code[i+1:], '"')
			if j < 0 {
				i = len(code)
			} else {
				i += j + 1
			}
		case '\\', '_', '*':
			i++
		case '[':
			j := strings.IndexByte(code[i:], ']')
			if j < 0 {
				i = len(code)
				continue
			}
			inner := strings.ToLower(code[i+1 : i+j])
			if strings.Trim(inner, "hms") == "" && inner != "" {
				elapsed = true
			}
			i += j
		default:
			b.WriteByte(ch)
		}
	}
	s := strings.ToLower(b.String())
	if i := strings.IndexByte(s, ';'); i >= 0 {
		s = s[:i]
	}
	hasDate := strings.ContainsAny(s, "yd") || (strings.Contains(s, "m") && !strings.ContainsAny(s, "hs"))
	hasTime := strings.ContainsAny(s, "hs") || elapsed
	switch {
	case strings.Contains(s, "%"):
		return fmtPercent
	case hasDate && hasTime:
		return fmtDateTime
	case hasDate && !strings.ContainsAny(s, "0#?"):
		return fmtDate
	case hasTime:
		return fmtTime
	}
	return fmtGeneral
}

type xlsxReader struct {
	o        *ooxml
	strings  []string
	formats  []numFormat
	date1904 bool
	formulas bool // mostrar la fórmula de cada celda que la tiene
	cells    int  // celdas con valor leídas en todo el libro
	wide     bool // alguna fila tenía más de MaxColumns columnas
}

// sheet escribe las filas con algún valor de una hoja y devuelve cuántas.
func (x *xlsxReader) sheet(name string, w *writer) (int, error) {
	d, c, err := x.o.decoder(name)
	if err != nil {
		return 0, err
	}
	defer c.Close()
	var (
		rows    int
		rowNum  int
		row     map[int]string
		maxCol  int
		cellCol int
		cell    struct {
			ref, typ, style, value, formula, inline string
			shared                                  string // si de una fórmula compartida
		}
		masters             = map[string][2]string{} // si → {celda, fórmula} de la principal
		inV, inF, inIS, inT bool
		text                strings.Builder
	)
	flushRow := func() bool {
		if len(row) == 0 {
			return true
		}
		cols := min(maxCol, MaxColumns)
		if maxCol > MaxColumns {
			x.wide = true
		}
		parts := make([]string, cols)
		for i := range cols {
			parts[i] = row[i+1]
		}
		rows++
		return w.line(fmt.Sprintf("row %d: %s", rowNum, strings.Join(parts, " | ")))
	}
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			flushRow()
			return rows, nil
		}
		if err != nil {
			return rows, x.o.xmlErr(name, err)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				if r, err := strconv.Atoi(attr(t, "r")); err == nil && r > 0 {
					rowNum = r
				} else {
					rowNum++
				}
				row, maxCol, cellCol = map[int]string{}, 0, 0
			case "c":
				if col := columnOf(attr(t, "r")); col > 0 {
					cellCol = col
				} else {
					cellCol++
				}
				cell.ref, cell.typ, cell.style = attr(t, "r"), attr(t, "t"), attr(t, "s")
				cell.value, cell.formula, cell.inline, cell.shared = "", "", "", ""
			case "v":
				inV = true
				text.Reset()
			case "f":
				inF = true
				text.Reset()
				if attr(t, "t") == "shared" {
					cell.shared = attr(t, "si")
				}
			case "is":
				inIS = true
			case "t":
				if inIS {
					inT = true
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v":
				inV = false
				cell.value = text.String()
			case "f":
				inF = false
				cell.formula = text.String()
				if cell.shared != "" {
					if m, ok := masters[cell.shared]; ok && cell.formula == "" {
						cell.formula = m[1] + " (shared formula, same as " + m[0] + ")"
					} else if cell.formula != "" {
						masters[cell.shared] = [2]string{cell.ref, cell.formula}
					}
				}
			case "t":
				inT = false
			case "is":
				inIS = false
			case "c":
				v := x.display(cell.typ, cell.style, cell.value, cell.formula, cell.inline)
				if x.formulas && cell.formula != "" {
					v = x.withFormula(cell.ref, cell.typ, cell.style, cell.value, cell.formula, cell.inline)
				}
				if v == "" || row == nil {
					continue
				}
				row[cellCol] = v
				maxCol = max(maxCol, cellCol)
				x.cells++
				if x.cells >= MaxCells {
					flushRow()
					return rows, nil
				}
			case "row":
				if !flushRow() {
					return rows, nil
				}
				row = nil
			}
		case xml.CharData:
			switch {
			case inV || inF:
				text.Write(t)
			case inT:
				cell.inline += string(t)
			}
		}
	}
}

// display convierte el valor guardado de una celda en el texto que se ve.
func (x *xlsxReader) display(typ, style, value, formula, inline string) string {
	var s string
	switch typ {
	case "s":
		if i, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && i >= 0 && i < len(x.strings) {
			s = x.strings[i]
		}
	case "inlineStr":
		s = inline
	case "str", "d":
		s = value
	case "b":
		switch strings.TrimSpace(value) {
		case "1":
			s = "TRUE"
		case "0":
			s = "FALSE"
		}
	case "e":
		s = value
	default:
		s = x.number(style, value)
	}
	if s == "" && formula != "" {
		s = "=" + formula
	}
	s = strings.TrimSpace(clean(s))
	s = strings.NewReplacer("\t", " ", "\r\n", " ⏎ ", "\n", " ⏎ ", "\r", " ⏎ ", "|", `\|`).Replace(s)
	return s
}

// withFormula es la celda en modo fórmulas: "D2: =SUM(B2:C2) → 42" (la
// coordenada, la fórmula y el último valor que guardó Excel, que puede faltar
// si nadie recalculó el libro).
func (x *xlsxReader) withFormula(ref, typ, style, value, formula, inline string) string {
	f := strings.NewReplacer("\t", " ", "\r\n", " ", "\n", " ", "\r", " ", "|", `\|`).Replace(strings.TrimSpace(clean(formula)))
	val := x.display(typ, style, value, "", inline)
	if ref != "" {
		ref += ": "
	}
	if val == "" {
		return ref + "=" + f
	}
	return ref + "=" + f + " → " + val
}

// number da formato a un número según el estilo de la celda.
func (x *xlsxReader) number(style, value string) string {
	value = strings.TrimSpace(value)
	f, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return value
	}
	format := fmtGeneral
	if i, err := strconv.Atoi(style); err == nil && i >= 0 && i < len(x.formats) {
		format = x.formats[i]
	}
	switch format {
	case fmtDate, fmtDateTime, fmtTime:
		if t, ok := excelTime(f, x.date1904); ok {
			switch {
			case format == fmtTime:
				return t.Format("15:04:05")
			case format == fmtDateTime || t.Hour()+t.Minute()+t.Second() > 0:
				return t.Format("2006-01-02 15:04:05")
			default:
				return t.Format("2006-01-02")
			}
		}
	case fmtPercent:
		return formatNumber(f*100) + "%"
	}
	return formatNumber(f)
}

// formatNumber muestra un número con hasta 15 cifras significativas, como
// Excel.
func formatNumber(f float64) string {
	return strconv.FormatFloat(f, 'g', 15, 64)
}

// excelTime convierte un número de serie de Excel en fecha y hora.
func excelTime(serial float64, date1904 bool) (time.Time, bool) {
	if serial < 0 || serial > 2958465 || math.IsNaN(serial) {
		return time.Time{}, false
	}
	base := time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
	if date1904 {
		base = time.Date(1904, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	days := math.Floor(serial)
	secs := math.Round((serial - days) * 86400)
	return base.AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second), true
}

// columnOf devuelve la columna (1 = A) de una referencia como "BC12", o 0.
func columnOf(ref string) int {
	col := 0
	for i := 0; i < len(ref); i++ {
		ch := ref[i]
		switch {
		case ch >= 'A' && ch <= 'Z':
			col = col*26 + int(ch-'A') + 1
		case ch >= 'a' && ch <= 'z':
			col = col*26 + int(ch-'a') + 1
		default:
			return col
		}
		if col > 1<<20 {
			return 0
		}
	}
	return col
}

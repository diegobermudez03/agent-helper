// Package doctext saca el texto de los documentos de oficina más comunes
// (PDF, DOCX, XLSX y PPTX) para que la IA los lea con read_file (ADR-0025).
//
// Extract es una función pura sobre los bytes del archivo: no abre rutas ni
// toca el disco. Como los formatos son complejos y el archivo puede venir de
// cualquier parte, el motor la ejecuta en un proceso hijo (Subprocess) con un
// tiempo máximo: un archivo dañado o malicioso que haga entrar al lector en
// un bucle o dispare la memoria mata al hijo, no al motor. InProcess sirve
// para pruebas y herramientas de desarrollo.
package doctext

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"unicode/utf8"
)

// Kind es el formato de un documento.
type Kind string

const (
	PDF  Kind = "pdf"
	DOCX Kind = "docx"
	XLSX Kind = "xlsx"
	PPTX Kind = "pptx"

	// XLSXFormulas es XLSX mostrando la fórmula de cada celda que la tiene
	// (TASK-060). Es el mismo formato con otra extracción: Detect nunca lo
	// devuelve y la caché de documentos lo distingue por su nombre.
	XLSXFormulas Kind = "xlsx+formulas"
)

// WithFormulas devuelve la variante del formato que muestra fórmulas; solo
// cambia XLSX.
func (k Kind) WithFormulas() Kind {
	if k == XLSX {
		return XLSXFormulas
	}
	return k
}

// Label es el nombre del formato tal como lo ve la IA.
func (k Kind) Label() string {
	switch k {
	case PDF:
		return "PDF"
	case DOCX:
		return "Word"
	case XLSX, XLSXFormulas:
		return "Excel"
	case PPTX:
		return "PowerPoint"
	}
	return string(k)
}

// Límites de la extracción. Son constantes: la IA no puede ampliarlos.
const (
	MaxInputBytes = 32 << 20 // tamaño máximo del archivo
	MaxTextBytes  = 4 << 20  // texto extraído; el resto se corta con aviso
	MaxPages      = 2000     // páginas de un PDF
	MaxCells      = 200_000  // celdas con valor de un libro de Excel
	MaxColumns    = 200      // columnas por fila de Excel
	MaxPartBytes  = 64 << 20 // XML descomprimido de cada parte de un DOCX o XLSX
	MaxLineBytes  = 1000     // las líneas más largas se parten (read_file corta a 2000)
)

// Doc es el texto de un documento, en líneas separadas por "\n". Las marcas
// de estructura ([page N of M], [sheet …], "# " de un título, "| a | b |" de
// una tabla) van en líneas propias.
type Doc struct {
	Kind  Kind   `json:"kind"`
	Units int    `json:"units"` // páginas de un PDF, hojas de un Excel, diapositivas de un PowerPoint; 0 en Word
	Text  string `json:"text"`
	// Cut explica, si no está vacío, por qué falta parte del documento.
	Cut string `json:"cut,omitempty"`
	// Note avisa de algo que la IA debe saber aunque se lea todo el texto
	// (p. ej. páginas de un PDF sin texto).
	Note string `json:"note,omitempty"`
}

// Code clasifica los errores de extracción.
type Code string

const (
	CodeNoText      Code = "no_text"     // documento sin texto (PDF escaneado, libro vacío)
	CodeDamaged     Code = "damaged"     // no se pudo leer el formato
	CodeEncrypted   Code = "encrypted"   // protegido con contraseña
	CodeUnsupported Code = "unsupported" // variante del formato que no se lee
	CodeTooLarge    Code = "too_large"
	CodeTimeout     Code = "timeout"
)

// Error es un error de extracción. Message está en inglés, para la IA.
type Error struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }

func errorf(code Code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Detect dice si un archivo es un documento que este paquete lee, por su
// nombre y sus primeros bytes (head puede ser nil). Un PDF se reconoce por
// su firma al principio aunque tenga otra extensión; un DOCX o XLSX (zips)
// solo por su extensión.
func Detect(name string, head []byte) (Kind, bool) {
	if bytes.HasPrefix(head, []byte("%PDF-")) {
		return PDF, true
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".pdf":
		return PDF, true
	case ".docx", ".docm", ".dotx", ".dotm":
		return DOCX, true
	case ".xlsx", ".xlsm", ".xltx", ".xltm":
		return XLSX, true
	case ".pptx", ".pptm", ".potx", ".potm", ".ppsx", ".ppsm":
		return PPTX, true
	}
	return "", false
}

// unsupported son formatos de oficina conocidos que no se leen, con el
// consejo para la IA.
var unsupported = map[string]string{
	".doc":     "Word 97-2003 (.doc) files are not supported; ask the user to save it as .docx or PDF",
	".xls":     "Excel 97-2003 (.xls) files are not supported; ask the user to save it as .xlsx or CSV",
	".ppt":     "PowerPoint 97-2003 (.ppt) files are not supported; ask the user to save it as .pptx or PDF",
	".odt":     "OpenDocument files are not supported; ask the user to save it as .docx or PDF",
	".ods":     "OpenDocument files are not supported; ask the user to save it as .xlsx or CSV",
	".odp":     "OpenDocument files are not supported; ask the user to save it as PDF",
	".pages":   "Apple Pages files are not supported; ask the user to export it as .docx or PDF",
	".numbers": "Apple Numbers files are not supported; ask the user to export it as .xlsx or CSV",
	".key":     "Apple Keynote files are not supported; ask the user to export it as PDF",
}

// Unsupported devuelve un consejo si name es un formato de oficina que no se
// lee (para usarlo en el error de "archivo binario").
func Unsupported(name string) string {
	return unsupported[strings.ToLower(path.Ext(name))]
}

// pdfStart devuelve dónde empieza la firma "%PDF-" (en los primeros 1024
// bytes, como permiten los lectores) o -1.
func pdfStart(head []byte) int {
	return strings.Index(string(head[:min(len(head), 1024)]), "%PDF-")
}

// Extract saca el texto de data. Nunca entra en pánico: un fallo del lector
// se devuelve como CodeDamaged.
func Extract(kind Kind, data []byte) (doc *Doc, err error) {
	defer func() {
		if r := recover(); r != nil {
			doc, err = nil, errorf(CodeDamaged, "could not read the %s file (%v)", kind.Label(), r)
		}
	}()
	if len(data) > MaxInputBytes {
		return nil, errorf(CodeTooLarge, "file is %d bytes; documents can be up to %d", len(data), MaxInputBytes)
	}
	switch kind {
	case PDF:
		doc, err = extractPDF(data)
	case DOCX:
		doc, err = extractDOCX(data)
	case XLSX:
		doc, err = extractXLSX(data, false)
	case XLSXFormulas:
		doc, err = extractXLSX(data, true)
		kind = XLSX
	case PPTX:
		doc, err = extractPPTX(data)
	default:
		return nil, errorf(CodeUnsupported, "unknown document kind %q", kind)
	}
	if doc != nil {
		doc.Kind = kind
	}
	return doc, err
}

// Extractor extrae el texto respetando ctx. Lo implementan InProcess y
// Subprocess.
type Extractor func(ctx context.Context, kind Kind, data []byte) (*Doc, error)

// InProcess ejecuta Extract en una goroutine y deja de esperarla cuando ctx
// termina. Si el lector se queda en un bucle, la goroutine sigue viva: por
// eso el motor usa Subprocess y esto queda para pruebas.
func InProcess(ctx context.Context, kind Kind, data []byte) (*Doc, error) {
	type result struct {
		doc *Doc
		err error
	}
	ch := make(chan result, 1)
	go func() {
		d, err := Extract(kind, data)
		ch <- result{d, err}
	}()
	select {
	case r := <-ch:
		return r.doc, r.err
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, timeoutError(kind)
		}
		return nil, ctx.Err()
	}
}

func timeoutError(kind Kind) *Error {
	return errorf(CodeTimeout, "reading the %s file took too long; it may be damaged or too complex", kind.Label())
}

// writer junta las líneas del texto con el tope MaxTextBytes.
type writer struct {
	b    strings.Builder
	max  int
	full bool
}

func newWriter() *writer { return &writer{max: MaxTextBytes} }

// line añade una línea (partida si pasa de MaxLineBytes). Devuelve false
// cuando ya no cabe más texto.
func (w *writer) line(s string) bool {
	if w.full {
		return false
	}
	s = strings.TrimRight(s, " \t")
	for _, part := range wrap(s) {
		if w.b.Len()+len(part)+1 > w.max {
			w.full = true
			return false
		}
		w.b.WriteString(part)
		w.b.WriteByte('\n')
	}
	return true
}

func (w *writer) String() string { return w.b.String() }

// wrap parte una línea larga en trozos de hasta MaxLineBytes, por un espacio
// si lo hay y nunca a mitad de una runa.
func wrap(s string) []string {
	if len(s) <= MaxLineBytes {
		return []string{s}
	}
	var parts []string
	for len(s) > MaxLineBytes {
		cut := MaxLineBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		if sp := strings.LastIndexByte(s[:cut], ' '); sp > MaxLineBytes/2 {
			cut = sp + 1
		}
		parts = append(parts, strings.TrimRight(s[:cut], " "))
		s = s[cut:]
	}
	return append(parts, s)
}

// clean quita caracteres de control (salvo el tabulador) y normaliza los
// espacios raros de los documentos.
func clean(s string) string {
	if !strings.ContainsFunc(s, needsClean) {
		return s
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\t':
			return r
		case r == '\u00a0' || r == '\u2007' || r == '\u202f':
			return ' '
		case r == utf8.RuneError || r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == '\ufeff' || r == '\u00ad':
			return -1
		}
		return r
	}, s)
}

func needsClean(r rune) bool {
	return r < 0x20 && r != '\t' || r == 0x7f || (r >= 0x80 && r <= 0xa0) || r == utf8.RuneError || r == '\ufeff' || r == '\u00ad' || r == '\u2007' || r == '\u202f'
}

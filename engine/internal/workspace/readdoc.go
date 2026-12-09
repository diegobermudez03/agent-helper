package workspace

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Lectura de documentos (ADR-0025): read_file devuelve el texto extraído de
// un PDF, DOCX o XLSX como líneas numeradas, igual que un archivo de texto,
// pero sin versión: apply_patch no puede editarlos.
const (
	// MaxExtractDuration es el tiempo máximo para sacar el texto de un
	// documento. El extractor del motor real corre en un proceso hijo que se
	// mata al vencer.
	MaxExtractDuration = 30 * time.Second
	// docCacheEntries y docCacheBytes acotan el texto que se guarda para no
	// extraer el mismo documento en cada llamada al leerlo por partes.
	// Más de 4 porque search_files (TASK-033) recorre carpetas de documentos.
	docCacheEntries = 16
	docCacheBytes   = 8 * doctext.MaxTextBytes
)

// Kinds de error propios de los documentos.
const (
	KindNoText     Kind = "no_text"    // documento sin texto (PDF escaneado)
	KindUnreadable Kind = "unreadable" // dañado, protegido o demasiado complejo
)

// docCache recuerda los últimos documentos extraídos, por contenido.
type docCache struct {
	mu      sync.Mutex
	entries []docEntry // del más antiguo al más reciente
}

type docEntry struct {
	sum [sha256.Size]byte
	doc *doctext.Doc
}

func (c *docCache) get(sum [sha256.Size]byte) *doctext.Doc {
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, e := range c.entries {
		if e.sum == sum {
			c.entries = append(append(c.entries[:i:i], c.entries[i+1:]...), e)
			return e.doc
		}
	}
	return nil
}

func (c *docCache) put(sum [sha256.Size]byte, doc *doctext.Doc) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = append(c.entries, docEntry{sum, doc})
	total := 0
	for _, e := range c.entries {
		total += len(e.doc.Text)
	}
	for len(c.entries) > 1 && (len(c.entries) > docCacheEntries || total > docCacheBytes) {
		total -= len(c.entries[0].doc.Text)
		c.entries = c.entries[1:]
	}
}

// loadDoc devuelve el texto de un documento, de la caché o extrayéndolo con
// el plazo dado. Si ctx se cancela devuelve su error.
func (w *Workspace) loadDoc(ctx context.Context, shown string, kind doctext.Kind, data []byte, limit time.Duration) (*doctext.Doc, error) {
	sum := sha256.Sum256(append([]byte(kind+"\x00"), data...))
	if doc := w.docs.get(sum); doc != nil {
		return doc, nil
	}
	ectx, cancel := context.WithTimeout(ctx, limit)
	doc, err := w.extract(ectx, kind, data)
	cancel()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, docErr(shown, err)
	}
	w.docs.put(sum, doc)
	return doc, nil
}

// readDocument es read_file para un PDF, DOCX, XLSX o PPTX.
func (w *Workspace) readDocument(ctx context.Context, shown string, t target, kind doctext.Kind, a ReadFileArgs) (tools.Output, error) {
	if t.info.Size() > doctext.MaxInputBytes {
		return tools.Output{}, errf(KindTooLarge, shown, "file is %d bytes; %s documents can be up to %d", t.info.Size(), kind.Label(), doctext.MaxInputBytes)
	}
	start := max(a.StartLine, 1)
	if a.EndLine != 0 && a.EndLine < start {
		return tools.Output{}, errf(KindInvalid, shown, "end_line (%d) is before start_line (%d)", a.EndLine, start)
	}
	f, err := t.open()
	if err != nil {
		return tools.Output{}, ioErr(shown, err)
	}
	data, err := io.ReadAll(io.LimitReader(f, doctext.MaxInputBytes+1))
	f.Close()
	if err != nil {
		return tools.Output{}, ioErr(shown, err)
	}
	if len(data) > doctext.MaxInputBytes {
		return tools.Output{}, errf(KindTooLarge, shown, "%s documents can be up to %d bytes", kind.Label(), doctext.MaxInputBytes)
	}
	if a.Formulas {
		kind = kind.WithFormulas()
	}
	doc, err := w.loadDoc(ctx, shown, kind, data, w.extractTime)
	if err != nil {
		return tools.Output{}, err
	}

	lines := strings.Split(strings.TrimSuffix(doc.Text, "\n"), "\n")
	total := len(lines)
	if start > total {
		return tools.Output{}, errf(KindInvalid, shown, "start_line %d is past the end of the document text (%d lines)", start, total)
	}
	budget := tools.BudgetFrom(ctx)
	maxBytes := tools.Cap(MaxReadBytes, budget.OutputBytes)
	end := min(start+tools.Cap(MaxReadLines, budget.ReadLines)-1, total)
	if a.EndLine != 0 {
		end = min(a.EndLine, end)
	}
	var body strings.Builder
	lastShown := start - 1
	for i := start; i <= end; i++ {
		entry := fmt.Sprintf("%d\t%s\n", i, lines[i-1])
		if body.Len()+len(entry) > maxBytes {
			break
		}
		body.WriteString(entry)
		lastShown = i
	}

	truncated := lastShown < total && (a.EndLine == 0 || lastShown < a.EndLine)
	var out strings.Builder
	fmt.Fprintf(&out, "%s (%s document%s; text extracted by agent-helper, read-only: apply_patch cannot change it; lines %d-%d of %d%s)\n",
		shown, kind.Label(), units(doc), start, lastShown, total, moreNote(truncated, lastShown))
	if doc.Note != "" {
		fmt.Fprintf(&out, "[note: %s]\n", doc.Note)
	}
	out.WriteString(body.String())
	if !truncated && doc.Cut != "" && lastShown == total {
		fmt.Fprintf(&out, "[document cut: %s]\n", doc.Cut)
	}
	return tools.Output{Text: out.String(), Truncated: truncated, External: shown, More: moreFrom(truncated, shown, lastShown, a.Formulas)}, nil
}

func units(doc *doctext.Doc) string {
	switch {
	case doc.Kind == doctext.PDF:
		return fmt.Sprintf(", %d pages", doc.Units)
	case doc.Kind == doctext.XLSX:
		return fmt.Sprintf(", %d sheets", doc.Units)
	case doc.Kind == doctext.PPTX:
		return fmt.Sprintf(", %d slides", doc.Units)
	}
	return ""
}

// docErr traduce un error de extracción para la IA.
func docErr(shown string, err error) error {
	var e *doctext.Error
	if !errors.As(err, &e) {
		return errf(KindUnreadable, shown, "could not extract the text: %v", err)
	}
	switch e.Code {
	case doctext.CodeNoText:
		return errf(KindNoText, shown, "%s", e.Message)
	case doctext.CodeTooLarge:
		return errf(KindTooLarge, shown, "%s", e.Message)
	}
	return errf(KindUnreadable, shown, "%s", e.Message)
}

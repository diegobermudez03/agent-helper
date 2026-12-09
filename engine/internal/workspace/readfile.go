package workspace

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/doctext"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// ReadFileArgs son los argumentos de read_file. Las líneas empiezan en 1;
// EndLine 0 significa "hasta donde permitan los límites".
type ReadFileArgs struct {
	Path      string `json:"path"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
	// Formulas pide, en un libro de Excel, la fórmula de cada celda que la
	// tiene (TASK-060). En otros archivos no hace nada.
	Formulas bool `json:"formulas,omitempty"`
}

// ReadFile devuelve un intervalo de líneas numeradas. Si los límites cortan
// el intervalo, Truncated es true, la cabecera dice el start_line siguiente
// y More lo da para read_more.
func (w *Workspace) ReadFile(ctx context.Context, a ReadFileArgs) (tools.Output, error) {
	r, rel, err := w.locate(a.Path)
	if err != nil {
		return tools.Output{}, err
	}
	if r == nil {
		return tools.Output{}, errf(KindIsDir, ".", "is the list of roots; use list_dir")
	}
	t, err := w.resolve(r, rel)
	if err != nil {
		return tools.Output{}, err
	}
	shown := w.display(r, t.rel)
	switch {
	case t.info.IsDir():
		return tools.Output{}, errf(KindIsDir, shown, "is a directory; use list_dir")
	case !t.info.Mode().IsRegular():
		return tools.Output{}, errf(KindNotRegular, shown, "is not a regular file")
	}
	if kind, ok := doctext.Detect(t.rel, nil); ok {
		return w.readDocument(ctx, shown, t, kind, a)
	}
	switch {
	case t.info.Size() > MaxFileBytes:
		return tools.Output{}, errf(KindTooLarge, shown, "file is %d bytes; read_files accepts up to %d", t.info.Size(), MaxFileBytes)
	}

	start := max(a.StartLine, 1)
	if a.EndLine != 0 && a.EndLine < start {
		return tools.Output{}, errf(KindInvalid, shown, "end_line (%d) is before start_line (%d)", a.EndLine, start)
	}
	budget := tools.BudgetFrom(ctx)
	maxBytes := tools.Cap(MaxReadBytes, budget.OutputBytes)
	end := start + tools.Cap(MaxReadLines, budget.ReadLines) - 1
	if a.EndLine != 0 {
		end = min(a.EndLine, end)
	}

	f, err := t.open()
	if err != nil {
		return tools.Output{}, ioErr(shown, err)
	}
	defer f.Close()
	// El hash de todo el archivo da la versión que exige apply_patch.
	hash := sha256.New()
	br := bufio.NewReaderSize(io.TeeReader(io.LimitReader(f, MaxFileBytes+1), hash), 64<<10)
	head, _ := br.Peek(sniffBytes)
	if kind, ok := doctext.Detect(t.rel, head); ok {
		f.Close()
		return w.readDocument(ctx, shown, t, kind, a)
	}
	if bytes.IndexByte(head, 0) >= 0 {
		if advice := doctext.Unsupported(t.rel); advice != "" {
			return tools.Output{}, errf(KindBinary, shown, "binary file; %s", advice)
		}
		return tools.Output{}, errf(KindBinary, shown, "binary file; read_files only returns text, and the text of PDF, Word (.docx), Excel (.xlsx) and PowerPoint (.pptx) files")
	}

	var body strings.Builder
	lastShown, total := 0, 0
	budgetHit := false
	for {
		if total%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return tools.Output{}, err
			}
		}
		line, cut, err := readLine(br)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return tools.Output{}, ioErr(shown, err)
		}
		total++
		if total < start || total > end || budgetHit {
			continue
		}
		entry := fmt.Sprintf("%d\t%s", total, line)
		if cut {
			entry += fmt.Sprintf(" … [line cut at %d bytes]", MaxLineBytes)
		}
		if body.Len()+len(entry)+1 > maxBytes {
			budgetHit = true
			continue
		}
		body.WriteString(entry)
		body.WriteByte('\n')
		lastShown = total
	}

	version := hex.EncodeToString(hash.Sum(nil))[:versionHexChars]
	if total == 0 {
		return tools.Output{Text: fmt.Sprintf("%s (empty file, version %s)\n", shown, version)}, nil
	}
	external := ""
	if w.downloadedFile(t.root, t.rel) {
		external = shown
	}
	if start > total {
		return tools.Output{}, errf(KindInvalid, shown, "start_line %d is past the end of the file (%d lines)", start, total)
	}

	truncated := lastShown < total && (a.EndLine == 0 || lastShown < a.EndLine)
	var out strings.Builder
	fmt.Fprintf(&out, "%s (lines %d-%d of %d, version %s%s)\n", shown, start, lastShown, total, version, moreNote(truncated, lastShown))
	out.WriteString(body.String())
	return tools.Output{Text: out.String(), Truncated: truncated, External: external, More: moreFrom(truncated, shown, lastShown, false)}, nil
}

// moreNote va en la cabecera de un archivo leído hasta un tope: dice desde
// qué línea seguir, sin un aviso al final del texto cortado (TASK-051).
func moreNote(truncated bool, last int) string {
	if !truncated {
		return ""
	}
	return fmt.Sprintf("; more from start_line %d", last+1)
}

// moreFrom son los argumentos de read_more para seguir leyendo el archivo.
func moreFrom(truncated bool, shown string, last int, formulas bool) *tools.More {
	if !truncated {
		return nil
	}
	return &tools.More{Path: shown, StartLine: last + 1, Formulas: formulas}
}

// readLine lee una línea sin el salto final (ni "\r"). Si supera
// MaxLineBytes, devuelve los primeros bytes (sin partir una runa) y descarta
// el resto. Devuelve io.EOF solo cuando no queda nada por leer.
func readLine(br *bufio.Reader) (line []byte, cut bool, err error) {
	var buf []byte
	read := false
	for {
		chunk, err := br.ReadSlice('\n')
		if len(chunk) > 0 {
			read = true
		}
		if room := MaxLineBytes + 1 - len(buf); room > 0 {
			buf = append(buf, chunk[:min(len(chunk), room)]...)
		} else if len(chunk) > 0 {
			cut = true
		}
		switch {
		case err == nil:
			return finishLine(buf, cut)
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if !read {
				return nil, false, io.EOF
			}
			return finishLine(buf, cut)
		default:
			return nil, false, err
		}
	}
}

func finishLine(buf []byte, cut bool) ([]byte, bool, error) {
	buf = bytes.TrimSuffix(buf, []byte("\n"))
	buf = bytes.TrimSuffix(buf, []byte("\r"))
	if len(buf) > MaxLineBytes {
		buf, cut = buf[:MaxLineBytes], true
	}
	if cut {
		buf = trimToRune(buf)
	}
	return buf, cut, nil
}

// trimToRune quita una runa UTF-8 incompleta al final.
func trimToRune(b []byte) []byte {
	for i := 0; i < utf8.UTFMax && len(b) > 0; i++ {
		r, size := utf8.DecodeLastRune(b)
		if r != utf8.RuneError || size != 1 {
			return b
		}
		b = b[:len(b)-1]
	}
	return b
}

package testrun

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// tailLine es una línea ya recortada con su número.
type tailLine struct {
	n    int
	text string
}

// capture guarda la salida en el archivo (hasta un tope) y, al vuelo, cuenta
// líneas, extrae las líneas de fallo y conserva la cola. Así el resultado no
// depende de releer el archivo y la cola es correcta aunque el archivo se
// haya cortado.
type capture struct {
	f        *os.File
	max      int64
	stored   int64
	dropped  int64
	writeErr error

	lines   int    // líneas completas vistas (y la última parcial, tras finish)
	cur     []byte // primeros MaxLineBytes+1 bytes de la línea en curso
	curLen  int    // largo total de la línea en curso
	summary []string
	sumSize int
	sumMore int // líneas de fallo que no cupieron
	okPkgs  int
	noTests int
	tail    []tailLine // anillo de las últimas TailLines
	tailPos int
}

func newCapture(f *os.File, max int64) *capture {
	return &capture{f: f, max: max}
}

func (c *capture) readFrom(r io.Reader) {
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			c.write(buf[:n])
		}
		if err != nil {
			return
		}
	}
}

func (c *capture) write(p []byte) {
	if room := c.max - c.stored; room > 0 && c.writeErr == nil {
		chunk := p[:min(int64(len(p)), room)]
		if _, err := c.f.Write(chunk); err != nil {
			c.writeErr = err
		}
		c.stored += int64(len(chunk))
		c.dropped += int64(len(p) - len(chunk))
	} else {
		c.dropped += int64(len(p))
	}
	for len(p) > 0 {
		i := indexNL(p)
		if i < 0 {
			c.add(p)
			return
		}
		c.add(p[:i])
		c.endLine()
		p = p[i+1:]
	}
}

func indexNL(p []byte) int {
	for i, b := range p {
		if b == '\n' {
			return i
		}
	}
	return -1
}

func (c *capture) add(p []byte) {
	if room := MaxLineBytes + 1 - len(c.cur); room > 0 {
		c.cur = append(c.cur, p[:min(len(p), room)]...)
	}
	c.curLen += len(p)
}

func (c *capture) endLine() {
	c.lines++
	text := strings.TrimSuffix(string(c.cur), "\r")
	if c.curLen > MaxLineBytes {
		text = clipRunes(text, MaxLineBytes) + fmt.Sprintf(" … [line cut at %d bytes]", MaxLineBytes)
	}
	c.cur, c.curLen = c.cur[:0], 0
	c.classify(text)
	l := tailLine{n: c.lines, text: text}
	if len(c.tail) < TailLines {
		c.tail = append(c.tail, l)
	} else {
		c.tail[c.tailPos] = l
		c.tailPos = (c.tailPos + 1) % TailLines
	}
}

// finish cierra la última línea si no terminaba en salto y, si se descartó
// salida, lo anota en el archivo para quien lo lea después.
func (c *capture) finish() {
	if c.curLen > 0 {
		c.endLine()
	}
	if c.dropped > 0 && c.writeErr == nil {
		_, c.writeErr = fmt.Fprintf(c.f, "\n[output cut by the engine after %d bytes; %d more bytes were not stored]\n", c.stored, c.dropped)
	}
}

// classify guarda las líneas que resumen un go test: fallos, pánicos,
// errores de compilación y conteo de paquetes.
func (c *capture) classify(line string) {
	trim := strings.TrimLeft(line, " \t")
	switch {
	case strings.HasPrefix(line, "ok  \t") || strings.HasPrefix(line, "ok \t"):
		c.okPkgs++
		return
	case strings.HasPrefix(line, "?   \t") && strings.HasSuffix(line, "[no test files]"):
		c.noTests++
		return
	case strings.HasPrefix(trim, "--- FAIL"),
		strings.HasPrefix(line, "FAIL"),
		strings.HasPrefix(line, "panic:"),
		strings.HasPrefix(line, "# "):
	default:
		return
	}
	entry := fmt.Sprintf("%d\t%s", c.lines, line)
	if len(c.summary) >= SummaryLines || c.sumSize+len(entry)+1 > SummaryBytes {
		c.sumMore++
		return
	}
	c.summary = append(c.summary, entry)
	c.sumSize += len(entry) + 1
}

// tailLines devuelve la cola en orden, limitada a TailBytes.
func (c *capture) tailLines() []tailLine {
	ordered := make([]tailLine, 0, len(c.tail))
	ordered = append(ordered, c.tail[c.tailPos:]...)
	ordered = append(ordered, c.tail[:c.tailPos]...)
	size, from := 0, len(ordered)
	for from > 0 {
		l := ordered[from-1]
		n := len(l.text) + 8
		if size+n > TailBytes {
			break
		}
		size += n
		from--
	}
	return ordered[from:]
}

// clipRunes recorta s a n bytes sin dejar una runa partida al final.
func clipRunes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return trimPartialRune(s[:n])
}

// trimPartialRune quita una runa UTF-8 incompleta al final.
func trimPartialRune(s string) string {
	for i := 0; i < utf8.UTFMax && len(s) > 0; i++ {
		r, size := utf8.DecodeLastRuneInString(s)
		if r != utf8.RuneError || size != 1 {
			break
		}
		s = s[:len(s)-1]
	}
	return s
}

// format arma el resultado que ve el modelo.
func format(p plan, id string, r result, c *capture) string {
	var b strings.Builder
	fmt.Fprintf(&b, "$ go %s   (in %s)\n", strings.Join(p.argv, " "), p.shownDir)
	switch {
	case r.timedOut:
		fmt.Fprintf(&b, "result: TIMED OUT after %ds; the test processes were killed\n", int(p.timeout.Seconds()))
		if !p.verbose {
			b.WriteString("hint: without verbose, go test only prints a package's output when it finishes; run again with verbose and run to see which test hangs\n")
		}
	case r.exitCode == 0:
		fmt.Fprintf(&b, "result: PASSED (exit code 0) in %.1fs\n", r.duration.Seconds())
	default:
		fmt.Fprintf(&b, "result: FAILED (exit code %d) in %.1fs\n", r.exitCode, r.duration.Seconds())
	}
	if c.okPkgs+c.noTests > 0 {
		fmt.Fprintf(&b, "packages: %d ok, %d without tests\n", c.okPkgs, c.noTests)
	}
	stored := c.lines
	if c.dropped > 0 {
		fmt.Fprintf(&b, "output: %d lines, %s; only the first %s were stored. output_id: %s\n", c.lines, size(c.stored+c.dropped), size(c.stored), id)
		stored = 0 // desconocido: el corte puede caer a mitad de línea
	} else {
		fmt.Fprintf(&b, "output: %d lines, %s. output_id: %s\n", c.lines, size(c.stored), id)
	}
	if len(c.summary) > 0 {
		b.WriteString("\nfailures and errors (line numbers in the full output):\n")
		for _, s := range c.summary {
			b.WriteString(s)
			b.WriteByte('\n')
		}
		if c.sumMore > 0 {
			fmt.Fprintf(&b, "[%d more failure lines; read the full output]\n", c.sumMore)
		}
	}
	tail := c.tailLines()
	if len(tail) == 0 {
		b.WriteString("\n(no output)\n")
		return b.String()
	}
	fmt.Fprintf(&b, "\nlast %d lines (%d-%d):\n", len(tail), tail[0].n, tail[len(tail)-1].n)
	for _, l := range tail {
		fmt.Fprintf(&b, "%d\t%s\n", l.n, l.text)
	}
	if tail[0].n > 1 {
		if stored > 0 {
			fmt.Fprintf(&b, "[earlier lines 1-%d: read_test_output with output_id %q]\n", tail[0].n-1, id)
		} else {
			fmt.Fprintf(&b, "[earlier lines: read_test_output with output_id %q]\n", id)
		}
	}
	return b.String()
}

func size(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KiB", float64(n)/1024)
}

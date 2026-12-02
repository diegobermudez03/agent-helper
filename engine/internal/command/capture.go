package command

import (
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"
)

// capture guarda la salida en el archivo (hasta un tope) y, al vuelo, cuenta
// líneas y conserva las primeras y las últimas. Así el resultado no depende
// de releer el archivo y es correcto aunque el archivo se haya cortado.
type capture struct {
	f        *os.File
	max      int64
	stored   int64
	dropped  int64
	writeErr error

	lines    int    // líneas completas vistas (y la última parcial, tras finish)
	cur      []byte // primeros MaxLineBytes+1 bytes de la línea en curso
	curLen   int    // largo total de la línea en curso
	head     []string
	headSize int
	tail     []string // anillo de las últimas TailLines
	tailPos  int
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
	if c.lines == len(c.head)+1 && len(c.head) < HeadLines && c.headSize+len(text)+1 <= HeadBytes {
		c.head = append(c.head, text)
		c.headSize += len(text) + 1
		return
	}
	if len(c.tail) < TailLines {
		c.tail = append(c.tail, text)
	} else {
		c.tail[c.tailPos] = text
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

// tailLines devuelve la cola en orden, limitada a TailBytes, y el número de
// su primera línea.
func (c *capture) tailLines() ([]string, int) {
	ordered := make([]string, 0, len(c.tail))
	ordered = append(ordered, c.tail[c.tailPos:]...)
	ordered = append(ordered, c.tail[:c.tailPos]...)
	size, from := 0, len(ordered)
	for from > 0 {
		n := len(ordered[from-1]) + 1
		if size+n > TailBytes {
			break
		}
		size += n
		from--
	}
	return ordered[from:], c.lines - (len(ordered) - from) + 1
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
func format(p *Plan, r result, c *capture) (string, bool) {
	var b strings.Builder
	fmt.Fprintf(&b, "$ %s\n(in %s)\n", clipRunes(p.Command, MaxShownCommand)+cutNote(p.Command), p.ShownDir)
	switch {
	case r.interrupted:
		fmt.Fprintf(&b, "result: STOPPED after %.1fs; the task was cancelled or interrupted and the command was killed\n", r.duration.Seconds())
	case r.timedOut:
		fmt.Fprintf(&b, "result: TIMED OUT after %ds; the command and its child processes were killed\n", p.TimeoutSeconds)
	case r.exitCode < 0:
		fmt.Fprintf(&b, "result: killed by a signal after %.1fs\n", r.duration.Seconds())
	default:
		fmt.Fprintf(&b, "result: exit code %d in %.1fs\n", r.exitCode, r.duration.Seconds())
	}
	if p.EndDir != "" && p.EndDir != p.Dir {
		fmt.Fprintf(&b, "the working folder is now %s\n", p.ShownEndDir)
	}
	if c.lines == 0 {
		b.WriteString("(no output)\n")
		return b.String(), false
	}
	if c.dropped > 0 {
		fmt.Fprintf(&b, "output: %d lines, %s; only the first %s were stored. output_id: %s\n", c.lines, size(c.stored+c.dropped), size(c.stored), p.OutputID)
	} else {
		fmt.Fprintf(&b, "output: %d lines, %s. output_id: %s\n", c.lines, size(c.stored), p.OutputID)
	}
	b.WriteString("\n")
	for _, l := range c.head {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	tail, first := c.tailLines()
	cut := first > len(c.head)+1
	if cut {
		fmt.Fprintf(&b, "[lines %d-%d omitted; read them with read_command_output {\"output_id\":%q,\"start_line\":%d}]\n", len(c.head)+1, first-1, p.OutputID, len(c.head)+1)
	}
	for _, l := range tail {
		b.WriteString(l)
		b.WriteByte('\n')
	}
	return b.String(), cut || c.dropped > 0
}

func cutNote(s string) string {
	if len(s) > MaxShownCommand {
		return fmt.Sprintf(" … [command cut here, %s in total]", size(int64(len(s))))
	}
	return ""
}

func size(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	return fmt.Sprintf("%.1f KiB", float64(n)/1024)
}

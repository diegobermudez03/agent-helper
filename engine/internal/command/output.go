package command

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// ReadOutputArgs son los argumentos para leer una salida guardada
// (read_more con un output_id, o el alias read_command_output).
type ReadOutputArgs struct {
	OutputID  string `json:"output_id"`
	StartLine int    `json:"start_line"`
	EndLine   int    `json:"end_line"`
}

// ReadOutput devuelve un intervalo de líneas numeradas de una salida
// guardada. Solo lee la carpeta de salidas de este proyecto.
func (r *Runner) ReadOutput(ctx context.Context, a ReadOutputArgs) (tools.Output, error) {
	if !outputIDPattern.MatchString(a.OutputID) {
		return tools.Output{}, errf(KindInvalid, "output_id %q is not valid; copy it from the run_command result", a.OutputID)
	}
	start := max(a.StartLine, 1)
	if a.EndLine != 0 && a.EndLine < start {
		return tools.Output{}, errf(KindInvalid, "end_line (%d) is before start_line (%d)", a.EndLine, start)
	}
	end := start + ReadLines - 1
	if a.EndLine != 0 {
		end = min(end, a.EndLine)
	}
	f, err := os.Open(filepath.Join(r.cfg.OutputDir, a.OutputID+".log"))
	if errors.Is(err, fs.ErrNotExist) {
		return tools.Output{}, errf(KindNotFound, "output %s does not exist (old outputs are deleted)", a.OutputID)
	}
	if err != nil {
		return tools.Output{}, errf(KindIO, "could not open output %s", a.OutputID)
	}
	defer f.Close()

	br := bufio.NewReaderSize(f, 64<<10)
	var body strings.Builder
	total, last := 0, 0
	full := false
	for {
		if total%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return tools.Output{}, err
			}
		}
		line, cut, _, err := readLine(br)
		if err != nil {
			break
		}
		total++
		if total < start || total > end || full {
			continue
		}
		entry := fmt.Sprintf("%d\t%s", total, line)
		if cut {
			entry += fmt.Sprintf(" … [line cut at %d bytes]", ReadLineBytes)
		}
		if body.Len()+len(entry)+1 > ReadBytes {
			full = true
			continue
		}
		body.WriteString(entry)
		body.WriteByte('\n')
		last = total
	}
	if total == 0 {
		return tools.Output{Text: fmt.Sprintf("output %s is empty\n", a.OutputID)}, nil
	}
	if start > total {
		return tools.Output{}, errf(KindInvalid, "start_line %d is past the end of the output (%d lines)", start, total)
	}
	var out strings.Builder
	fmt.Fprintf(&out, "output %s (lines %d-%d of %d)\n", a.OutputID, start, last, total)
	out.WriteString(body.String())
	truncated := last < total && (a.EndLine == 0 || last < a.EndLine)
	if truncated {
		return tools.Output{Text: out.String(), Truncated: true, More: &tools.More{ID: a.OutputID, StartLine: last + 1}}, nil
	}
	return tools.Output{Text: out.String()}, nil
}

// readLine lee una línea sin el salto final. Si supera ReadLineBytes la
// recorta sin partir una runa. nl dice si la línea terminaba en salto (la
// última de un archivo que se sigue escribiendo puede no tenerlo).
func readLine(br *bufio.Reader) (line string, cut, nl bool, err error) {
	var buf []byte
	read := false
	for {
		chunk, err := br.ReadSlice('\n')
		if len(chunk) > 0 {
			read = true
		}
		if room := ReadLineBytes + 1 - len(buf); room > 0 {
			buf = append(buf, chunk[:min(len(chunk), room)]...)
		} else if len(chunk) > 0 {
			cut = true
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil && !read {
			return "", false, false, err
		}
		nl = len(chunk) > 0 && chunk[len(chunk)-1] == '\n'
		s := strings.TrimSuffix(strings.TrimSuffix(string(buf), "\n"), "\r")
		if len(s) > ReadLineBytes {
			s, cut = s[:ReadLineBytes], true
		}
		if cut {
			s = trimPartialRune(s)
		}
		return s, cut, nl, nil
	}
}

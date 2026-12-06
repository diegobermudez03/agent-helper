package workspace

import (
	"context"
	"fmt"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Topes de read_files (protocolo v2, TASK-019): varias lecturas en una sola
// llamada para gastar menos mensajes del chat.
const (
	MaxReadFilesPaths = 10       // archivos por llamada
	MaxReadFilesBytes = 96 << 10 // salida total de una llamada
)

// ReadFilesArgs son los argumentos de read_files: cada archivo con su
// intervalo de líneas (TASK-051).
type ReadFilesArgs struct {
	Files []ReadFileArgs `json:"files"`
}

// ReadFiles lee varios archivos (cada uno con su intervalo y los límites de
// read_file) y junta las salidas. Un archivo que falla no detiene a los
// demás: su error va en su lugar. Si la salida total llega a
// MaxReadFilesBytes, los archivos que faltan se nombran para leerlos en otra
// llamada. More es el primer archivo que quedó a medias.
func (w *Workspace) ReadFiles(ctx context.Context, a ReadFilesArgs) (tools.Output, error) {
	if len(a.Files) == 0 {
		return tools.Output{}, errf(KindInvalid, "", "files must list at least one file")
	}
	if len(a.Files) > MaxReadFilesPaths {
		return tools.Output{}, errf(KindInvalid, "", "at most %d files per call", MaxReadFilesPaths)
	}
	limit := tools.Cap(MaxReadFilesBytes, tools.BudgetFrom(ctx).OutputBytes)
	var out strings.Builder
	truncated := false
	var more *tools.More
	var skipped, external []string
	for i, f := range a.Files {
		if err := ctx.Err(); err != nil {
			return tools.Output{}, err
		}
		if len(skipped) > 0 {
			skipped = append(skipped, f.Path)
			continue
		}
		var part string
		res, err := w.ReadFile(ctx, f)
		switch {
		case err != nil && ctx.Err() != nil:
			return tools.Output{}, ctx.Err()
		case err != nil:
			part = fmt.Sprintf("== %s: error: %v\n", f.Path, err)
		default:
			part = "== " + res.Text
		}
		if out.Len()+len(part) > limit && i > 0 {
			skipped = append(skipped, f.Path)
			continue
		}
		out.WriteString(part)
		if err == nil {
			truncated = truncated || res.Truncated
			if more == nil {
				more = res.More
			}
			if res.External != "" {
				external = append(external, res.External)
			}
		}
	}
	if len(skipped) > 0 {
		fmt.Fprintf(&out, "[not read, output limit of %d bytes reached: %s; read them in another call]\n", limit, strings.Join(skipped, ", "))
		truncated = true
	}
	return tools.Output{Text: out.String(), Truncated: truncated, External: joinExternal(external), More: more}, nil
}

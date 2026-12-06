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

// ReadFilesArgs son los argumentos de read_files.
type ReadFilesArgs struct {
	Paths []string `json:"paths"`
}

// ReadFiles lee varios archivos enteros (cada uno con los límites de
// read_file) y junta las salidas. Un archivo que falla no detiene a los
// demás: su error va en su lugar. Si la salida total llega a
// MaxReadFilesBytes, los archivos que faltan se nombran para leerlos en otra
// llamada.
func (w *Workspace) ReadFiles(ctx context.Context, a ReadFilesArgs) (tools.Output, error) {
	if len(a.Paths) == 0 {
		return tools.Output{}, errf(KindInvalid, "", "paths must list at least one file")
	}
	if len(a.Paths) > MaxReadFilesPaths {
		return tools.Output{}, errf(KindInvalid, "", "at most %d paths per call", MaxReadFilesPaths)
	}
	limit := tools.Cap(MaxReadFilesBytes, tools.BudgetFrom(ctx).OutputBytes)
	var out strings.Builder
	truncated := false
	var skipped, external []string
	for i, p := range a.Paths {
		if err := ctx.Err(); err != nil {
			return tools.Output{}, err
		}
		if len(skipped) > 0 {
			skipped = append(skipped, p)
			continue
		}
		var part string
		res, err := w.ReadFile(ctx, ReadFileArgs{Path: p})
		switch {
		case err != nil && ctx.Err() != nil:
			return tools.Output{}, ctx.Err()
		case err != nil:
			part = fmt.Sprintf("== %s: error: %v\n", p, err)
		default:
			part = "== " + res.Text
			truncated = truncated || res.Truncated
		}
		if out.Len()+len(part) > limit && i > 0 {
			skipped = append(skipped, p)
			continue
		}
		out.WriteString(part)
		if err == nil && res.External != "" {
			external = append(external, res.External)
		}
	}
	if len(skipped) > 0 {
		fmt.Fprintf(&out, "[not read, output limit of %d bytes reached: %s; read them in another call]\n", limit, strings.Join(skipped, ", "))
		truncated = true
	}
	return tools.Output{Text: out.String(), Truncated: truncated, External: joinExternal(external)}, nil
}

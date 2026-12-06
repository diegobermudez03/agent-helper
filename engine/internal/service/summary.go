package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Topes del resumen de proyecto: corto, porque se pega en un chat web.
const (
	summaryRuns       = 10
	summaryGoalBytes  = 300
	summaryFinalBytes = 600
	summaryFiles      = 20
)

// summary arma el resumen del trabajo hecho en un proyecto (todas sus
// ejecuciones, de cualquier chat y proveedor), para empezar en otro chat sin
// perder el contexto (ADR-0011). Solo usa lo que el motor registró: tareas,
// estado, respuesta final y archivos cambiados con apply_patch.
func (s *Service) summary(ctx context.Context, p api.ProjectParams) (api.SummaryResult, error) {
	text, _, err := s.summaryText(ctx, p.ProjectID)
	return api.SummaryResult{Text: text}, err
}

// summaryText arma el resumen y dice si trae algo útil: la memoria del
// proyecto o ejecuciones anteriores.
func (s *Service) summaryText(ctx context.Context, projectID string) (string, bool, error) {
	pr, err := s.cfg.Store.GetProject(ctx, projectID)
	if err != nil {
		return "", false, err
	}
	return s.contextText(ctx, pr, true, true, "")
}

// contextHeader abre el contexto de trabajo anterior (memoria y tareas).
const contextHeader = "Context from earlier work"

// contextText arma el contexto que acompaña al mensaje del usuario: la
// memoria del proyecto (withMemory) y las tareas anteriores (withHistory).
// Dice si trae algo útil. exclude deja fuera una ejecución (la que pide el
// contexto para un traspaso).
func (s *Service) contextText(ctx context.Context, pr store.Project, withMemory, withHistory bool, exclude string) (string, bool, error) {
	var runs []store.Run
	if withHistory {
		all, err := s.cfg.Store.ProjectRuns(ctx, pr.ID)
		if err != nil {
			return "", false, err
		}
		for _, r := range all {
			if r.ID != exclude {
				runs = append(runs, r)
			}
		}
	}
	withMemory = withMemory && pr.Memory != ""
	var b strings.Builder
	fmt.Fprintf(&b, "%s on project %q with the local engine (possibly with another assistant).\n", contextHeader, pr.Name)
	if withMemory {
		fmt.Fprintf(&b, "Project memory:\n%s\n", pr.Memory)
	}
	if !withHistory {
		return b.String(), withMemory, nil
	}
	if len(runs) == 0 {
		b.WriteString("No earlier tasks.\n")
		return b.String(), withMemory, nil
	}
	if len(runs) > summaryRuns {
		fmt.Fprintf(&b, "%d earlier tasks; the last %d, oldest first (project_history lists them all):\n", len(runs), summaryRuns)
		runs = runs[len(runs)-summaryRuns:]
	} else {
		b.WriteString("Earlier tasks, oldest first:\n")
	}
	for i, r := range runs {
		files, err := s.changedFiles(ctx, r.ID)
		if err != nil {
			return "", false, err
		}
		fmt.Fprintf(&b, "%d. Task: %s\n   Outcome: %s", i+1, oneLine(r.Goal, summaryGoalBytes), r.State)
		if r.FinalText != "" {
			fmt.Fprintf(&b, ". %s", oneLine(r.FinalText, summaryFinalBytes))
		}
		b.WriteString("\n")
		if len(files) > 0 {
			more := ""
			if len(files) > summaryFiles {
				more = fmt.Sprintf(" and %d more", len(files)-summaryFiles)
				files = files[:summaryFiles]
			}
			fmt.Fprintf(&b, "   Files changed: %s%s\n", strings.Join(files, ", "), more)
		}
		if !r.UndoneAt.IsZero() {
			b.WriteString("   " + run.UndoneNote + "\n")
		}
	}
	b.WriteString("Files may have changed since; read them again before editing.\n")
	return b.String(), true, nil
}

// changedFiles son las rutas que la ejecución cambió con apply_patch.
func (s *Service) changedFiles(ctx context.Context, runID string) ([]string, error) {
	acts, err := s.cfg.Store.Actions(ctx, runID)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, a := range acts {
		if a.Tool != run.PatchTool || a.State != store.ActionDone {
			continue
		}
		var res protocol.ToolResult
		var args struct {
			Path string `json:"path"`
		}
		if json.Unmarshal([]byte(a.Result), &res) != nil || res.Status != protocol.ResultOK ||
			json.Unmarshal([]byte(a.Args), &args) != nil || args.Path == "" {
			continue
		}
		if !slices.Contains(files, args.Path) {
			files = append(files, args.Path)
		}
	}
	return files, nil
}

// oneLine junta las líneas de s y la recorta a n bytes.
func oneLine(s string, n int) string {
	return clip(strings.Join(strings.Fields(s), " "), n, "…")
}

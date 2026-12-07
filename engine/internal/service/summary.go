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

// Topes del resumen del chat: corto, porque se pega en un chat web.
const (
	summaryRuns       = 10
	summaryGoalBytes  = 300
	summaryFinalBytes = 600
	summaryFiles      = 20
)

// summary arma el resumen del trabajo hecho en un chat (todas sus
// ejecuciones, de cualquier conversación y proveedor), para seguir en otra
// conversación sin perder el contexto (ADR-0011). Solo usa lo que el motor registró: tareas,
// estado, respuesta final y archivos cambiados con apply_patch.
func (s *Service) summary(ctx context.Context, p api.ChatParams) (api.SummaryResult, error) {
	c, err := s.cfg.Store.GetChat(ctx, p.ChatID)
	if err != nil {
		return api.SummaryResult{}, err
	}
	text, _, err := s.contextText(ctx, c, true, true, "")
	return api.SummaryResult{Text: text}, err
}

// contextHeader abre el contexto de trabajo anterior (memoria y tareas).
const contextHeader = "Context from earlier work"

// contextText arma el contexto que acompaña al mensaje del usuario: la
// memoria del chat (withMemory) y sus tareas anteriores (withHistory).
// Dice si trae algo útil. exclude deja fuera una ejecución (la que pide el
// contexto para un traspaso).
func (s *Service) contextText(ctx context.Context, c store.Chat, withMemory, withHistory bool, exclude string) (string, bool, error) {
	var runs []store.Run
	if withHistory {
		all, err := s.cfg.Store.ListRuns(ctx, c.ID)
		if err != nil {
			return "", false, err
		}
		for _, r := range all {
			if r.ID != exclude {
				runs = append(runs, r)
			}
		}
	}
	withMemory = withMemory && c.Memory != ""
	var b strings.Builder
	fmt.Fprintf(&b, "%s in chat %q with the local engine (possibly with another assistant).\n", contextHeader, c.Title)
	if withMemory {
		fmt.Fprintf(&b, "Chat memory:\n%s\n", c.Memory)
	}
	if !withHistory {
		return b.String(), withMemory, nil
	}
	if len(runs) == 0 {
		b.WriteString("No earlier tasks.\n")
		return b.String(), withMemory, nil
	}
	if len(runs) > summaryRuns {
		fmt.Fprintf(&b, "%d earlier tasks; the last %d, oldest first (chat_history lists them all):\n", len(runs), summaryRuns)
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

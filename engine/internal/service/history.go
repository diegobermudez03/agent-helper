package service

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Tope de projects.history.
const (
	historyDefault = 50
	historyMax     = 200
)

// history devuelve las ejecuciones del proyecto de todos sus chats, de la más
// nueva a la más vieja, con el proveedor del chat y el recuento de acciones.
// Es lo que el panel de la extensión muestra para no llenar el chat de
// mensajes intermedios (ADR-0011).
func (s *Service) history(ctx context.Context, p api.HistoryParams) (api.HistoryResult, error) {
	if _, err := s.cfg.Store.GetProject(ctx, p.ProjectID); err != nil {
		return api.HistoryResult{}, err
	}
	limit := p.Limit
	switch {
	case limit < 0:
		return api.HistoryResult{}, invalid("limit must not be negative")
	case limit == 0:
		limit = historyDefault
	case limit > historyMax:
		limit = historyMax
	}
	runs, err := s.cfg.Store.ProjectRuns(ctx, p.ProjectID)
	if err != nil {
		return api.HistoryResult{}, err
	}
	out := api.HistoryResult{Runs: make([]api.HistoryRun, 0, min(limit, len(runs))), Total: len(runs)}
	slices.Reverse(runs)
	chats := map[string]store.Chat{}
	for _, r := range runs[:min(limit, len(runs))] {
		c, ok := chats[r.ChatID]
		if !ok {
			if c, err = s.cfg.Store.GetChat(ctx, r.ChatID); err != nil {
				return api.HistoryResult{}, err
			}
			chats[r.ChatID] = c
		}
		h := api.HistoryRun{Run: s.runOut(r), Provider: c.Transport, ChatTitle: c.Title}
		acts, err := s.cfg.Store.Actions(ctx, r.ID)
		if err != nil {
			return api.HistoryResult{}, err
		}
		h.Actions = len(acts)
		for _, a := range acts {
			if a.Tool != run.PatchTool || a.State != store.ActionDone {
				continue
			}
			if res := resultOf(a); res != nil {
				switch res.Status {
				case protocol.ResultOK:
					h.ChangesApplied++
				case protocol.ResultDenied:
					h.ChangesDenied++
				}
			}
		}
		out.Runs = append(out.Runs, h)
	}
	return out, nil
}

// resultOf decodifica el resultado guardado de una acción (nil si no tiene).
func resultOf(a store.Action) *protocol.ToolResult {
	var res protocol.ToolResult
	if a.Result == "" || json.Unmarshal([]byte(a.Result), &res) != nil {
		return nil
	}
	return &res
}

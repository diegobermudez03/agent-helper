package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/httpreq"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Deshacer los cambios de archivos de una tarea terminada (ADR-0028). El
// motor guarda las copias al hacer cada cambio (workspace, undo.go); aquí se
// arma la lista de la tarea, se revisa y se revierte.

// errUndoConflict: algo cambió después de la tarea y el usuario no confirmó
// pisarlo.
var errUndoConflict = errors.New("some files changed after this task; confirm to undo anyway (what is there now goes to the trash)")

// pruneEvery es cada cuánto, como mucho, se limpian las copias viejas.
const pruneEvery = time.Hour

func undoDir(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "undo")
}

// pruneUndo borra en segundo plano las copias para deshacer de más de 30
// días o, si ocupan demasiado, las más viejas, y los archivos de las tareas
// (pruneFiles). Nunca los de una tarea en curso.
func (s *Service) pruneUndo() {
	dir := undoDir(s.cfg.DataDir)
	if dir == "" {
		return
	}
	s.mu.Lock()
	if time.Since(s.lastPrune) < pruneEvery {
		s.mu.Unlock()
		return
	}
	s.lastPrune = time.Now()
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		keep := func(runID string) bool {
			r, err := s.cfg.Store.GetRun(context.Background(), runID)
			return err == nil && !r.State.Terminal()
		}
		n, err := workspace.PruneUndo(dir, workspace.UndoMaxAge, workspace.UndoMaxTotal, time.Now(), keep)
		if n > 0 || err != nil {
			s.cfg.Logf("undo copies: removed %d old tasks (%v)", n, err)
		}
		s.pruneFiles(keep)
	}()
}

// undoSteps son los cambios de archivos que hizo la tarea, en orden, y la
// cuenta de lo que no se puede deshacer.
func (s *Service) undoSteps(ctx context.Context, runID string) (steps []workspace.UndoStep, commands, external int, err error) {
	acts, err := s.cfg.Store.Actions(ctx, runID)
	if err != nil {
		return nil, 0, 0, err
	}
	for _, a := range acts {
		res := resultOf(a)
		if a.State != store.ActionDone || res == nil || res.Status != protocol.ResultOK {
			continue
		}
		switch a.Tool {
		case run.PatchTool, DeleteTool, MoveTool:
			st := workspace.UndoStep{ActionID: a.ID, Tool: a.Tool}
			if a.Tool == run.PatchTool {
				p, err := run.ProposalOf(a)
				if err == nil && p.Multi() {
					// Un registro por archivo (TASK-053).
					for i, f := range p.Files {
						steps = append(steps, workspace.UndoStep{ActionID: workspace.PartActionID(a.ID, i+1), Tool: a.Tool, Path: f.Path})
					}
					continue
				}
				if err == nil {
					st.Path = p.Path
				}
			} else if e := EffectView(a); e != nil {
				st.Path = e.Path
			}
			steps = append(steps, st)
		case run.CommandTool:
			commands++
		case httpreq.Tool:
			// Con save_as, el archivo guardado se deshace (TASK-059).
			if e := EffectView(a); e != nil && e.SaveAs != "" {
				steps = append(steps, workspace.UndoStep{ActionID: a.ID, Tool: a.Tool, Path: e.SaveAs})
			}
			external++
		case mcp.CallTool:
			external++
		}
	}
	return steps, commands, external, nil
}

// undoWorkspace abre la carpeta de la tarea con las mismas reglas que sus
// herramientas.
func (s *Service) undoWorkspace(r store.Run) (*workspace.Workspace, error) {
	if r.Workdir == "" {
		return nil, invalid("the task has no folder")
	}
	if _, err := os.Stat(r.Workdir); err != nil {
		return nil, invalid("the task's folder is not available: %v", err)
	}
	if err := workspace.CheckRoot(r.Workdir, s.cfg.Home); err != nil {
		return nil, invalid("%v", err)
	}
	list, err := s.cfg.Store.ListAttachments(context.Background(), r.ChatID)
	if err != nil {
		return nil, err
	}
	var files []workspace.Attached
	for _, a := range list {
		files = append(files, workspace.Attached{Name: a.Name, Path: a.Path})
	}
	return workspace.New([]workspace.RootSpec{{Name: "project", Path: r.Workdir}},
		workspace.Options{Home: s.cfg.Home, UndoDir: undoDir(s.cfg.DataDir), Trash: s.cfg.Trash, Attached: files})
}

func undoItems(items []workspace.UndoItem) []api.UndoItem {
	out := make([]api.UndoItem, 0, len(items))
	for _, it := range items {
		out = append(out, api.UndoItem{ActionID: it.ActionID, Op: it.Op, Path: it.Path, To: it.To, Kind: it.Kind,
			State: it.State, Reason: it.Reason, InTrash: it.InTrash, Error: it.Error})
	}
	return out
}

func (s *Service) undoPreview(ctx context.Context, p api.RunParams) (api.UndoPreview, error) {
	r, err := s.cfg.Store.GetRun(ctx, p.RunID)
	if err != nil {
		return api.UndoPreview{}, err
	}
	steps, commands, external, err := s.undoSteps(ctx, r.ID)
	if err != nil {
		return api.UndoPreview{}, err
	}
	out := api.UndoPreview{RunID: r.ID, Items: []api.UndoItem{}, Commands: commands, External: external}
	switch {
	case !r.State.Terminal():
		out.Blocked = "running"
	case !r.UndoneAt.IsZero():
		out.Blocked = "undone"
	case len(steps) == 0:
		out.Blocked = "nothing"
	}
	if len(steps) == 0 {
		return out, nil
	}
	ws, err := s.undoWorkspace(r)
	if err != nil {
		return api.UndoPreview{}, err
	}
	defer ws.Close()
	items, err := ws.PlanUndo(ctx, r.ID, steps)
	if err != nil {
		return api.UndoPreview{}, err
	}
	out.Items = undoItems(items)
	for _, it := range items {
		switch it.State {
		case workspace.UndoReady:
			out.Ready++
		case workspace.UndoConflict:
			out.Conflicts++
		case workspace.UndoLost:
			out.Lost++
		}
	}
	if out.Blocked == "" && out.Ready+out.Conflicts == 0 {
		out.Blocked = "nothing"
	}
	out.CanUndo = out.Blocked == ""
	return out, nil
}

func (s *Service) undo(ctx context.Context, p api.UndoParams) (api.UndoResult, error) {
	s.mu.Lock()
	if s.undoing[p.RunID] {
		s.mu.Unlock()
		return api.UndoResult{}, invalid("this task is already being undone")
	}
	s.undoing[p.RunID] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.undoing, p.RunID)
		s.mu.Unlock()
	}()

	pre, err := s.undoPreview(ctx, api.RunParams{RunID: p.RunID})
	if err != nil {
		return api.UndoResult{}, err
	}
	switch pre.Blocked {
	case "running":
		return api.UndoResult{}, run.ErrWrongState
	case "undone":
		return api.UndoResult{}, store.ErrAlreadyUndone
	case "nothing":
		return api.UndoResult{}, invalid("this task has no file changes left to undo")
	}
	if pre.Conflicts > 0 && !p.Force {
		return api.UndoResult{}, errUndoConflict
	}
	r, err := s.cfg.Store.GetRun(ctx, p.RunID)
	if err != nil {
		return api.UndoResult{}, err
	}
	steps, _, _, err := s.undoSteps(ctx, r.ID)
	if err != nil {
		return api.UndoResult{}, err
	}
	ws, err := s.undoWorkspace(r)
	if err != nil {
		return api.UndoResult{}, err
	}
	defer ws.Close()
	items, err := ws.Undo(ctx, r.ID, steps, p.Force)
	if err != nil {
		return api.UndoResult{}, err
	}
	var sum api.UndoSummary
	complete := true
	for _, it := range items {
		switch it.State {
		case workspace.UndoUndone:
			sum.Undone++
		case workspace.UndoDone:
			sum.Done++
		case workspace.UndoLost:
			sum.Lost++
		default:
			complete = false
		}
	}
	out := api.UndoResult{Items: undoItems(items), Complete: complete}
	if complete {
		data, _ := json.Marshal(sum)
		if r, err = s.cfg.Store.MarkUndone(ctx, r.ID, string(data)); err != nil {
			return api.UndoResult{}, err
		}
		s.cfg.Logf("run %s: undid %d file changes (%d already as before, %d without a copy)", r.ID, sum.Undone, sum.Done, sum.Lost)
	}
	out.Run = s.runOut(r)
	return out, nil
}

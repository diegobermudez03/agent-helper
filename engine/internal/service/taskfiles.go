package service

import (
	"context"
	"slices"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// runFiles responde a runs.files (TASK-064): lo que la tarea creó o cambió.
// Los cambios de las herramientas salen de los registros de deshacer; lo que
// generaron los comandos, de las carpetas donde corrieron (archivos que
// cambiaron mientras la tarea estaba en marcha). El host abre solo rutas de
// esta lista (host.open_path), así que todo lo que entra aquí pasa por las
// reglas de la carpeta de la tarea: raíces, secretos e ignorados.
func (s *Service) runFiles(ctx context.Context, p api.RunParams) (api.RunFilesResult, error) {
	r, err := s.cfg.Store.GetRun(ctx, p.RunID)
	if err != nil {
		return api.RunFilesResult{}, err
	}
	out := api.RunFilesResult{RunID: r.ID, Files: []api.TaskFile{}}
	steps, _, _, err := s.undoSteps(ctx, r.ID)
	if err != nil {
		return out, err
	}
	dirs, err := s.commandDirs(ctx, r.ID)
	if err != nil {
		return out, err
	}
	if len(steps) == 0 && len(dirs) == 0 {
		return out, nil
	}
	ws, err := s.undoWorkspace(r)
	if err != nil {
		// La carpeta ya no está: no hay nada que abrir.
		return out, nil
	}
	defer ws.Close()
	files := ws.TaskFiles(r.ID, steps)
	if len(dirs) > 0 {
		skip := map[string]bool{}
		for _, f := range files {
			skip[f.Abs] = true
		}
		until := r.FinishedAt
		if until.IsZero() {
			until = time.Now()
		}
		more, partial := ws.CommandFiles(ctx, dirs, r.CreatedAt, until, skip)
		files = append(files, more...)
		out.Partial = partial
	}
	for _, f := range files {
		out.Files = append(out.Files, api.TaskFile{Path: f.Path, Abs: f.Abs, Root: f.Root, Op: f.Op, Exists: f.Exists, Bytes: f.Bytes})
	}
	return out, nil
}

// commandDirs son las carpetas (absolutas) donde corrieron los comandos de
// la tarea que llegaron a ejecutarse.
func (s *Service) commandDirs(ctx context.Context, runID string) ([]string, error) {
	acts, err := s.cfg.Store.Actions(ctx, runID)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, a := range acts {
		if a.Tool != run.CommandTool || a.State != store.ActionDone {
			continue
		}
		if res := resultOf(a); res == nil || res.Status != protocol.ResultOK {
			continue
		}
		plan, err := run.CommandPlanOf(a)
		if err != nil || plan.Dir == "" || slices.Contains(dirs, plan.Dir) {
			continue
		}
		dirs = append(dirs, plan.Dir)
	}
	return dirs, nil
}

package service

import (
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Archivos de las tareas y progreso de los conectores (TASK-056).

// Limpieza de <carpeta de datos>/files: las carpetas de tareas terminadas
// de más de una semana o, si ocupan demasiado, las más viejas.
const (
	filesMaxAge   = 7 * 24 * time.Hour
	filesMaxTotal = 1 << 30
)

func filesDir(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "files")
}

// pruneFiles borra los archivos viejos de tareas terminadas. La llama
// pruneUndo, con su mismo ritmo, en segundo plano.
func (s *Service) pruneFiles(keep func(runID string) bool) {
	dir := filesDir(s.cfg.DataDir)
	if dir == "" {
		return
	}
	n, err := workspace.PruneUndo(dir, filesMaxAge, filesMaxTotal, time.Now(), keep)
	if n > 0 || err != nil {
		s.cfg.Logf("task files: removed %d old tasks (%v)", n, err)
	}
}

// setProgress guarda el último progreso de una llamada MCP en curso (nil al
// terminar). La vista lo da mientras la acción está started.
func (s *Service) setProgress(ref tools.ActionRef, p *mcp.Progress) {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	if p == nil {
		delete(s.progress, ref.ActionID)
		return
	}
	s.progress[ref.ActionID] = api.Progress{Progress: p.Progress, Total: p.Total, Message: p.Message}
}

func (s *Service) progressOf(actionID string) *api.Progress {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	p, ok := s.progress[actionID]
	if !ok {
		return nil
	}
	return &p
}

// mcpReadEffect describe para la tarjeta la lectura de un recurso.
func mcpReadEffect(proposal string) *api.Effect {
	var p mcp.ReadPlan
	if json.Unmarshal([]byte(proposal), &p) != nil {
		return nil
	}
	return &api.Effect{Kind: "mcp", Server: p.Server, Resource: p.URI, ResourceName: p.Name, ResourceMimeType: p.MimeType,
		ReadOnly: true, TimeoutSeconds: p.TimeoutSeconds}
}

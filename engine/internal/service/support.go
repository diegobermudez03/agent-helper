package service

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/metrics"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/support"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
)

// shutdown atiende engine.shutdown (TASK-041, ADR-0030): el host lo pide
// cuando el binario instalado es de otra versión que el motor que corre. Sin
// una tarea en marcha el motor se cierra enseguida (tras responder); con una,
// queda pendiente y se cierra solo cuando terminen.
func (s *Service) shutdown(ctx context.Context, p api.EngineShutdownParams) (api.EngineShutdownResult, error) {
	if s.cfg.Shutdown == nil {
		return api.EngineShutdownResult{}, invalid("this engine cannot be restarted by a client")
	}
	busy, err := s.busy(ctx)
	if err != nil {
		return api.EngineShutdownResult{}, err
	}
	s.mu.Lock()
	first := !s.draining
	s.draining = true
	s.mu.Unlock()
	if !busy {
		s.cfg.Logf("engine: stopping so that version %s replaces %s", p.Version, version.Engine)
		// La respuesta sale antes de que se cierren las conexiones.
		time.AfterFunc(100*time.Millisecond, s.cfg.Shutdown)
		return api.EngineShutdownResult{Stopping: true}, nil
	}
	if first {
		s.cfg.Logf("engine: version %s is installed; stopping when the tasks in progress finish", p.Version)
		go s.drain()
	}
	return api.EngineShutdownResult{Pending: true}, nil
}

// drain espera a que no haya tareas en marcha y cierra el motor.
func (s *Service) drain() {
	t := time.NewTicker(s.cfg.DrainEvery)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
		}
		busy, err := s.busy(s.ctx)
		if err != nil {
			s.cfg.Logf("engine: pending stop: %v", err)
			continue
		}
		if !busy {
			s.cfg.Logf("engine: no tasks in progress; stopping to update")
			s.cfg.Shutdown()
			return
		}
	}
}

// busy dice si hay una tarea en marcha: una ejecución que el motor está
// avanzando, una que se está deshaciendo, o una sin terminar que cambió hace
// poco (esperando al chat o una aprobación). Una ejecución que espera desde
// hace más de BusyWithin no frena la actualización: su estado está en la
// base y sigue igual tras el reinicio (ADR-0005).
func (s *Service) busy(ctx context.Context) (bool, error) {
	if n := s.activeDrivers(); n > 0 {
		return true, nil
	}
	s.mu.Lock()
	undoing := len(s.undoing) > 0
	s.mu.Unlock()
	if undoing {
		return true, nil
	}
	runs, err := s.cfg.Store.RunsInState(ctx, store.RunCreated, store.RunRunning, store.RunAwaitingApproval, store.RunAwaitingReply)
	if err != nil {
		return false, err
	}
	for _, r := range runs {
		if time.Since(r.UpdatedAt) < s.cfg.BusyWithin {
			return true, nil
		}
	}
	return false, nil
}

func (s *Service) activeDrivers() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, st := range s.drivers {
		if st.active {
			n++
		}
	}
	return n
}

// supportReport atiende support.report: versiones, sistema, estado del motor
// y últimas líneas de error de los registros, sin datos personales.
func (s *Service) supportReport(ctx context.Context, _ struct{}) (api.SupportReport, error) {
	rep := api.SupportReport{
		License: s.licenseSummary(ctx),
		Engine:  version.Engine, Protocol: protocol.Version, Extension: version.Extension,
		Go: runtime.Version(), OS: runtime.GOOS, OSVersion: osVersion(), Arch: runtime.GOARCH,
		UptimeSec: int64(time.Since(s.started) / time.Second),
		Keyring:   s.cfg.KeyringName, Trash: s.cfg.Trash != nil, Shell: filepath.Base(command.UserShell(os.Environ())),
		Active: s.activeDrivers(), Runs: map[string]int{},
	}
	py := s.cfg.PyEnv.Status()
	rep.Python = api.PythonEnvSummary{State: string(py.State), Version: py.Version, Error: py.Error}
	node := s.cfg.NodeEnv.Status()
	rep.Node = api.PythonEnvSummary{State: string(node.State), Version: node.Version, Error: node.Error}
	if rep.Keyring == "" {
		rep.Keyring = "memory"
	}
	s.mu.Lock()
	rep.RestartPending = s.draining
	s.mu.Unlock()
	var err error
	if rep.Schema, err = s.cfg.Store.SchemaVersion(ctx); err != nil {
		return rep, err
	}
	chats, runs, err := s.cfg.Store.Counts(ctx)
	if err != nil {
		return rep, err
	}
	rep.Chats = chats
	for st, n := range runs {
		rep.Runs[string(st)] = n
	}
	servers, err := s.cfg.Store.ListMCPServers(ctx)
	if err != nil {
		return rep, err
	}
	// La carpeta personal del motor y la del usuario del sistema (difieren
	// si el motor corre con --home): ninguna de las dos va en el informe.
	realHome, _ := os.UserHomeDir()
	red := support.Redactor{Home: support.HomeVariants(s.cfg.Home, realHome)}
	if u, err := user.Current(); err == nil {
		red.User = u.Username
	}
	if red.User == "" && s.cfg.Home != "" {
		red.User = filepath.Base(s.cfg.Home)
	}
	if red.Texts, err = s.cfg.Store.RecentGoals(ctx, 100); err != nil {
		return rep, err
	}
	rep.MCPServers = len(servers)
	for _, m := range servers {
		if m.Enabled {
			rep.MCPEnabled++
		}
		if s.mcp.Status(m.ID).Running {
			rep.MCPRunning++
		}
		// Los valores de los conectores nunca salen, aunque un registro los
		// haya copiado: nombre, variables de entorno y secretos.
		red.Names = append(red.Names, m.Name)
		for _, v := range m.Env {
			red.Secrets = append(red.Secrets, v)
		}
		for _, name := range m.SecretNames {
			if v, err := s.keys.Get(secretKey(m.ID, name)); err == nil {
				red.Secrets = append(red.Secrets, v)
			}
		}
	}
	for _, path := range s.cfg.LogFiles {
		lines, err := support.Errors(path, red)
		l := api.SupportLog{File: filepath.Base(path), Lines: lines}
		if err != nil {
			l.Error = red.Line(err.Error())
		}
		if l.Lines == nil {
			l.Lines = []string{}
		}
		rep.Logs = append(rep.Logs, l)
	}
	if rep.Logs == nil {
		rep.Logs = []api.SupportLog{}
	}
	return rep, nil
}

// metrics atiende metrics.get (TASK-048, ADR-0040): números por tarea y por
// sitio y plan, sin textos de las tareas.
func (s *Service) metrics(ctx context.Context, p api.MetricsParams) (api.Metrics, error) {
	if p.ChatID != "" {
		if _, err := s.cfg.Store.GetChat(ctx, p.ChatID); err != nil {
			return api.Metrics{}, err
		}
	}
	return metrics.Collect(ctx, s.cfg.Store, p.ChatID)
}

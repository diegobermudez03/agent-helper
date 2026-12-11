package service

import (
	"context"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
)

// shutdown atiende engine.shutdown (TASK-041, ADR-0030): el host lo pide
// cuando el binario instalado es de otra versiÃ³n que el motor que corre. Sin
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

// busy dice si hay una tarea en marcha: una ejecuciÃ³n que el motor estÃ¡
// avanzando, una que se estÃ¡ deshaciendo, o una sin terminar que cambiÃ³ hace
// poco (esperando al chat o una aprobaciÃ³n). Una ejecuciÃ³n que espera desde
// hace mÃ¡s de BusyWithin no frena la actualizaciÃ³n: su estado estÃ¡ en la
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

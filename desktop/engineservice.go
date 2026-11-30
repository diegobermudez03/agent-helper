package main

import (
	"context"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/desktop/internal/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// EngineService expone el motor al frontend. Mantiene una conexión con
// agentd y la rehace si se cae.
type EngineService struct {
	mu     sync.Mutex
	client *ipc.Client
	status enginelink.Status
}

// Status conecta con el motor (lanzándolo si no corre), comprueba que
// responda y devuelve su versión.
func (s *EngineService) Status(ctx context.Context) (enginelink.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if s.client != nil {
		if err := s.client.Call(ctx, ipc.MethodPing, nil, nil); err == nil {
			st := s.status
			st.Launched = false
			return st, nil
		}
		s.client.Close()
		s.client = nil
	}
	c, st, err := enginelink.Connect(ctx, enginelink.Config{Client: "desktop/" + AppVersion})
	if err != nil {
		return enginelink.Status{}, err
	}
	s.client, s.status = c, st
	return st, nil
}

// ServiceShutdown cierra la conexión. El motor sigue corriendo.
func (s *EngineService) ServiceShutdown() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client != nil {
		s.client.Close()
		s.client = nil
	}
	return nil
}

var _ application.ServiceShutdown = (*EngineService)(nil)

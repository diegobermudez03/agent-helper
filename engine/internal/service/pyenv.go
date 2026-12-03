package service

import (
	"context"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
)

// envStatus atiende env.status: el estado del Python incluido (ADR-0031).
func (s *Service) envStatus(_ context.Context, _ struct{}) (api.EnvStatus, error) {
	return api.EnvStatus{Python: pythonEnvOut(s.cfg.PyEnv.Status())}, nil
}

// envRepair atiende env.repair: rehace el Python incluido en segundo plano
// (con la vida del motor, no la de la petición) y devuelve el estado nuevo.
func (s *Service) envRepair(_ context.Context, _ struct{}) (api.EnvStatus, error) {
	if !s.cfg.PyEnv.Available() {
		return api.EnvStatus{}, invalid("this installation has no bundled Python")
	}
	if err := s.cfg.PyEnv.Repair(s.ctx); err != nil {
		return api.EnvStatus{}, err
	}
	s.cfg.Logf("pyenv: repair requested")
	return api.EnvStatus{Python: pythonEnvOut(s.cfg.PyEnv.Status())}, nil
}

func pythonEnvOut(st pyenv.Status) api.PythonEnv {
	return api.PythonEnv{
		State: string(st.State), Phase: string(st.Phase), Step: st.Step, Steps: st.Steps,
		Usable: st.Usable, Version: st.Version, Libraries: pyenv.LibraryNames(),
		Error: st.Error, Network: st.Network, Detail: st.Detail,
	}
}

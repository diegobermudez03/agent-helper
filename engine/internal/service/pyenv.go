package service

import (
	"context"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/nodeenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
)

// envStatus atiende env.status: el estado del Python (ADR-0031) y del Node
// (ADR-0035) incluidos.
func (s *Service) envStatus(_ context.Context, _ struct{}) (api.EnvStatus, error) {
	return s.envOut(), nil
}

// envRepair atiende env.repair: rehace un componente en segundo plano (con la
// vida del motor, no la de la petición) y devuelve el estado nuevo.
func (s *Service) envRepair(_ context.Context, req api.EnvRepairRequest) (api.EnvStatus, error) {
	switch req.Component {
	case "", api.EnvPython:
		if !s.cfg.PyEnv.Available() {
			return api.EnvStatus{}, invalid("this installation has no bundled Python")
		}
		if err := s.cfg.PyEnv.Repair(s.ctx); err != nil {
			return api.EnvStatus{}, err
		}
		s.cfg.Logf("pyenv: repair requested")
	case api.EnvNode:
		if !s.cfg.NodeEnv.Available() {
			return api.EnvStatus{}, invalid("this installation has no bundled Node.js")
		}
		if err := s.cfg.NodeEnv.Repair(s.ctx); err != nil {
			return api.EnvStatus{}, err
		}
		s.cfg.Logf("nodeenv: repair requested")
	default:
		return api.EnvStatus{}, invalid("unknown component (python or node)")
	}
	return s.envOut(), nil
}

func (s *Service) envOut() api.EnvStatus {
	return api.EnvStatus{Python: pythonEnvOut(s.cfg.PyEnv.Status()), Node: nodeEnvOut(s.cfg.NodeEnv.Status())}
}

func pythonEnvOut(st pyenv.Status) api.PythonEnv {
	return api.PythonEnv{
		State: string(st.State), Phase: string(st.Phase), Step: st.Step, Steps: st.Steps,
		Usable: st.Usable, Version: st.Version, Libraries: pyenv.LibraryNames(),
		Error: st.Error, Network: st.Network, Detail: st.Detail,
	}
}

func nodeEnvOut(st nodeenv.Status) api.NodeEnv {
	return api.NodeEnv{
		State: string(st.State), Phase: string(st.Phase), Step: st.Step, Steps: st.Steps,
		Downloaded: st.Downloaded, Total: st.Total, Usable: st.Usable, Version: st.Version,
		Error: st.Error, Network: st.Network, Detail: st.Detail,
	}
}

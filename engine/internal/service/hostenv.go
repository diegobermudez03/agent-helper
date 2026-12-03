package service

import (
	"os"
	"sync"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/hostenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
)

// hostEnvText detecta el equipo una vez por arranque, la primera vez que una
// ejecución lo pide (TASK-042). El estado del Python incluido (ADR-0031) se
// lee en cada llamada: cambia mientras se prepara.
func hostEnvText(py *pyenv.Env) func() string {
	var once sync.Once
	var info hostenv.Info
	return func() string {
		once.Do(func() {
			info = hostenv.Detect(hostenv.SystemProbe(command.UserShell(os.Environ())))
		})
		i := info
		if py.Available() {
			st := py.Status()
			i.Bundled = &hostenv.Bundled{Usable: st.Usable, Preparing: st.State == pyenv.StatePreparing || st.State == pyenv.StateMissing,
				Version: st.Version, Libraries: pyenv.LibraryNames(), Error: st.Error}
		}
		return i.Describe()
	}
}

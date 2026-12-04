package service

import (
	"os"
	"sync"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/hostenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/nodeenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
)

// bundledEnv es el entorno incluido: Python (ADR-0031) y Node (ADR-0035).
// Cualquiera puede ser nil.
type bundledEnv struct {
	py   *pyenv.Env
	node *nodeenv.Env
}

// pathDirs son las carpetas que van primero en el PATH de comandos y
// servidores MCP.
func (b bundledEnv) pathDirs() []string {
	var dirs []string
	if d := b.py.BinDir(); d != "" {
		dirs = append(dirs, d)
	}
	return append(dirs, b.node.PathDirs()...)
}

// vars son sus variables de entorno.
func (b bundledEnv) vars() []string {
	return append(b.py.Vars(), b.node.Vars()...)
}

// hostEnvText detecta el equipo una vez por arranque, la primera vez que una
// ejecución lo pide (TASK-042). El estado del Python y del Node incluidos se
// lee en cada llamada: cambia mientras se preparan.
func hostEnvText(py *pyenv.Env, node *nodeenv.Env) func() string {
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
		if node.Available() {
			st := node.Status()
			i.Node = &hostenv.BundledNode{Usable: st.Usable, Preparing: st.State == nodeenv.StatePreparing || st.State == nodeenv.StateMissing,
				Version: st.Version, Error: st.Error}
		}
		return i.Describe()
	}
}

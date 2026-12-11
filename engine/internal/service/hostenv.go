package service

import (
	"os"
	"sync"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/hostenv"
)

// hostEnvText detecta el equipo una vez por arranque, la primera vez que una
// ejecución lo pide (TASK-042). Desde ADR-0053 el motor no prepara ningún
// entorno: describe el que ya tiene el usuario.
func hostEnvText() func() string {
	var once sync.Once
	var info hostenv.Info
	return func() string {
		once.Do(func() {
			info = hostenv.Detect(hostenv.SystemProbe(command.UserShell(os.Environ())))
		})
		return info.Describe()
	}
}

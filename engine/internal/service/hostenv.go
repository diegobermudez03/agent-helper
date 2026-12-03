package service

import (
	"os"
	"sync"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/hostenv"
)

// hostEnvText detecta el equipo una vez por arranque, la primera vez que una
// ejecución lo pide (TASK-042).
func hostEnvText() func() string {
	var once sync.Once
	var text string
	return func() string {
		once.Do(func() {
			text = hostenv.Detect(hostenv.SystemProbe(command.UserShell(os.Environ()))).Describe()
		})
		return text
	}
}

package run

import (
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Recuperación del protocolo (TASK-050, ADR-0039). En la beta, ChatGPT gratis
// acabó respondiendo en prosa que no tenía herramientas: las instrucciones
// iban una vez al empezar el ciclo y, cuando el chat olvidó el principio, la
// corrección corta no bastaba. Si una respuesta no trae ningún bloque del
// protocolo o pide una herramienta que no existe, la corrección lleva las
// instrucciones completas, una sola vez por ejecución. Si vuelve a fallar, la
// corrección es la corta; el panel ve los errores seguidos
// (api.Run.FormatErrorsInRow) y el usuario decide si sigue.

// webPrompt indica si el modelo de la ejecución recibe el prompt del chat
// del usuario (adaptador manual y sesión asistida): los modelos locales
// reciben el suyo y no necesitan recuperación.
func (d *driver) webPrompt() bool {
	_, ok := d.model.(*model.Manual)
	return ok
}

// lostProtocol indica si el error es de los que muestran que la IA dejó de
// seguir el protocolo (no un descuido de formato). Desde el protocolo v4 una
// respuesta sin bloque de llamadas ya no es un error, es el final del ciclo:
// lo único que queda es pedir una herramienta que no existe.
func lostProtocol(c protocol.Code) bool {
	return c == protocol.CodeUnknownTool
}

// contractFeedback es la corrección que recibe la IA tras un error de
// formato: las instrucciones completas la primera vez que pierde el
// protocolo en la ejecución, la corta en los demás casos.
func (d *driver) contractFeedback(ce *protocol.ContractError) (string, error) {
	if !lostProtocol(ce.Code) || !d.webPrompt() {
		return ce.Feedback(), nil
	}
	used, err := d.recoveryUsed()
	if err != nil || used {
		return ce.Feedback(), err
	}
	hostEnv := ""
	if d.r.cfg.HostEnv != nil {
		hostEnv = d.r.cfg.HostEnv()
	}
	return RecoveryFeedback(ce.Message, WebSystemPromptEnv(d.env.Tools.Definitions(), d.webEnv(hostEnv))), nil
}

// webEnv reúne dónde trabaja la ejecución para las instrucciones del chat.
func (d *driver) webEnv(hostEnv string) WebEnv {
	return WebEnv{Host: hostEnv, Workdir: d.run.Workdir, Map: d.run.Context}
}

// recoveryUsed indica si la ejecución ya recibió las instrucciones por una
// recuperación.
func (d *driver) recoveryUsed() (bool, error) {
	steps, err := d.st.Steps(d.bg, d.run.ID)
	if err != nil {
		return false, err
	}
	for _, st := range steps {
		if st.Kind == store.StepContractError && strings.HasPrefix(st.Feedback, recoveryMark) {
			return true, nil
		}
	}
	return false, nil
}

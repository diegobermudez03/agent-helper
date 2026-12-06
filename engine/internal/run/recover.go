package run

import (
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Recuperación del protocolo (TASK-050, ADR-0039). En la beta, ChatGPT gratis
// acabó respondiendo en prosa que no tenía herramientas: las instrucciones
// iban una vez por conversación y, cuando el chat olvidó el principio, la
// corrección corta no bastaba. Si una respuesta a un chat web no trae ningún
// bloque del protocolo o pide una herramienta que no existe, la corrección
// lleva las instrucciones completas, una vez por conversación del proveedor.
// Si vuelve a fallar, la corrección es la corta; el panel ve los errores
// seguidos (api.Run.FormatErrorsInRow) y ofrece seguir en una conversación
// nueva o en otro chat.

// lostProtocol indica si el error es de los que muestran que la IA dejó de
// seguir el protocolo (no un descuido de formato).
func lostProtocol(c protocol.Code) bool {
	return c == protocol.CodeNoJSON || c == protocol.CodeUnknownTool
}

// contractFeedback es la corrección que recibe la IA tras un error de
// formato: las instrucciones completas la primera vez que pierde el
// protocolo en la conversación, la corta en los demás casos.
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
	return RecoveryFeedback(ce.Message, WebSystemPromptEnv(d.env.Tools.Definitions(), hostEnv)), nil
}

// recoveryUsed indica si la conversación actual del proveedor ya recibió las
// instrucciones por una recuperación: en esta ejecución desde su último
// traspaso o, si siguió en la conversación de antes (intro corta), en las
// ejecuciones anteriores del chat que siguieron en ella.
func (d *driver) recoveryUsed() (bool, error) {
	used, began, err := d.recoveredIn(d.run)
	if err != nil || used || began || d.run.ChatID == "" {
		return used, err
	}
	runs, err := d.st.ListRuns(d.bg, d.run.ChatID)
	if err != nil {
		return false, err
	}
	cur := -1
	for i, r := range runs {
		if r.ID == d.run.ID {
			cur = i
		}
	}
	for i, n := cur-1, 0; i >= 0 && n < maxGuardRuns; i, n = i-1, n+1 {
		used, began, err := d.recoveredIn(runs[i])
		if err != nil || used || began {
			return used, err
		}
	}
	return false, nil
}

// recoveredIn mira los pasos de r que están en su última conversación: si
// alguno fue una recuperación (used) y si esa conversación empezó en r
// (began: instrucciones completas al empezar o un traspaso).
func (d *driver) recoveredIn(r store.Run) (used, began bool, err error) {
	from := 0 // pasos de la conversación: N > from
	began = r.Intro != store.IntroShort
	hs, err := d.st.Handoffs(d.bg, r.ID)
	if err != nil {
		return false, false, err
	}
	if len(hs) > 0 {
		from, began = hs[len(hs)-1].Step, true
	}
	steps, err := d.st.Steps(d.bg, r.ID)
	if err != nil {
		return false, false, err
	}
	for _, st := range steps {
		if st.N > from && st.Kind == store.StepContractError && strings.HasPrefix(st.Feedback, recoveryMark) {
			return true, began, nil
		}
	}
	return false, began, nil
}

// quotaApplies indica si el cupo de mensajes que dio la extensión al empezar
// el ciclo vale para el mensaje actual: no, si la tarea pasó a otro sitio a
// mitad del ciclo (TASK-040), que tiene su propio cupo.
func (d *driver) quotaApplies() (bool, error) {
	if d.limits.MessagesLeft == nil {
		return false, nil
	}
	if d.run.HandoffReason == store.HandoffSwitch && d.run.HandoffStep > 0 {
		return false, nil
	}
	hs, err := d.st.Handoffs(d.bg, d.run.ID)
	if err != nil {
		return false, err
	}
	for _, h := range hs {
		if h.Reason == store.HandoffSwitch && h.Step > 0 {
			return false, nil
		}
	}
	return true, nil
}

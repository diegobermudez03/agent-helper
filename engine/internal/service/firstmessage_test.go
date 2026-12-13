package service

import (
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/hostenv"
)

// firstMessageBytes es el tamaño medido del primer mensaje de un ciclo, con
// un pedido de un byte y la descripción de un equipo Windows: instrucciones,
// equipo, carpeta con su mapa y herramientas. Es lo que cuesta empezar cada
// ciclo en el chat del usuario. TASK-048 lo vigila.
//
// El protocolo v4 (TASK-091) lo bajó de 10 395 a 7003 bytes (−33 %): el
// catálogo de herramientas pasó de 6511 a 3352 (cada herramienta se presenta
// con tools.Definition.Brief, una línea; help da la descripción completa) y
// las instrucciones perdieron el bloque @final, los topes de memoria y las
// frases de traspaso, y se reescribieron para trabajo en código.
//
// Si cambias el texto que el motor envía al chat, actualiza el número y di
// en la ficha cuánto cuesta el cambio.
const firstMessageBytes = 7003

// firstMessageCeiling es el techo del reenfoque (ADR-0053): 7 KB. No sube.
const firstMessageCeiling = 7 << 10

// fixedHostEnv es la descripción del equipo de la prueba, sin depender del
// equipo que la corre.
func fixedHostEnv() string {
	return hostenv.Info{
		OS: "Windows", Version: "11 24H2", Shell: "PowerShell",
		Present: []string{"curl", "git"},
		Absent:  []string{"libreoffice", "pandoc"},
	}.Describe()
}

func TestFirstMessageSize(t *testing.T) {
	h := newHarnessWith(t, 0, func(c *Config) { c.HostEnv = fixedHostEnv })
	r := h.startRun("assisted:chatgpt", "x")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	got := len(d.Run.PendingPrompt)
	if !strings.Contains(d.Run.PendingPrompt, "The user's computer: Windows 11 24H2") {
		t.Fatalf("the first message lacks the computer:\n%s", d.Run.PendingPrompt)
	}
	p := d.Run.PendingPrompt
	tools := len(p) - strings.Index(p, "\nTools (args;")
	t.Logf("first message: %d bytes (computer %d, tools %d, rest %d)", got, len(fixedHostEnv()), tools, got-tools-len(fixedHostEnv()))
	if got > firstMessageCeiling {
		t.Errorf("the first message is %d bytes, over the %d-byte ceiling of the refocus (ADR-0053)", got, firstMessageCeiling)
	}
	if diff := float64(got-firstMessageBytes) / float64(firstMessageBytes); diff > 0.10 || diff < -0.10 {
		t.Fatalf("the first message is %d bytes; firstMessageBytes says %d (%+.0f%%). If the change is intended, update firstMessageBytes and say in the task what the change costs", got, firstMessageBytes, diff*100)
	}
}

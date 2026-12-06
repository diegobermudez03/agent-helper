package run

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Limits son los topes de una ejecución. Se fijan al crearla y se guardan con
// ella; el motor los verifica, el modelo no puede cambiarlos.
type Limits struct {
	// MaxSteps: respuestas del modelo (válidas o no) por ejecución.
	MaxSteps int `json:"max_steps"`
	// MaxActiveMs: tiempo en marcha. No cuenta las esperas de aprobación ni
	// el tiempo con el proceso detenido.
	MaxActiveMs int64 `json:"max_active_ms"`
	// MaxToolOutputBytes: tamaño de cada resultado de herramienta que ve el
	// modelo; lo demás se recorta con aviso.
	MaxToolOutputBytes int `json:"max_tool_output_bytes"`
	// MaxTranscriptBytes: tamaño total del historial enviado al modelo.
	MaxTranscriptBytes int `json:"max_transcript_bytes"`
	// MaxContractRetries: correcciones seguidas antes de pausar.
	MaxContractRetries int `json:"max_contract_retries"`
	// MaxWrites: parches aplicados por ejecución.
	MaxWrites int `json:"max_writes"`

	// Presupuesto del chat (TASK-050): lo fija el servicio según el sitio y
	// el plan. Cero = sin presupuesto (el tope de cada herramienta).
	//
	// MaxReadLines: líneas por lectura de un archivo.
	MaxReadLines int `json:"max_read_lines,omitempty"`
	// MaxSearchResults: coincidencias por búsqueda.
	MaxSearchResults int `json:"max_search_results,omitempty"`
	// MessagesLeft: mensajes que le quedaban al sitio en su ventana de uso
	// al empezar el ciclo, contando el primero (lo estima la extensión; nil
	// = sin cupo conocido). La IA lo sabe en cada mensaje, descontados los
	// ya enviados.
	MessagesLeft *int `json:"messages_left,omitempty"`
}

// budget es el presupuesto de lectura que reciben las herramientas.
func (l Limits) budget() tools.Budget {
	return tools.Budget{ReadLines: l.MaxReadLines, SearchResults: l.MaxSearchResults, OutputBytes: l.MaxToolOutputBytes}
}

// DefaultLimits son los límites cuando el llamador no indica otros.
func DefaultLimits() Limits {
	return Limits{
		MaxSteps:           100, // un ciclo en un chat web puede necesitar muchos pasos (ADR-0018)
		MaxActiveMs:        (15 * time.Minute).Milliseconds(),
		MaxToolOutputBytes: 96 << 10, // lo que no cabe en un mensaje se lee con read_output
		MaxTranscriptBytes: 2 << 20,
		MaxContractRetries: 2,
		MaxWrites:          20,
	}
}

// Topes absolutos: ningún llamador puede pasar de aquí.
var hardLimits = Limits{
	MaxSteps:           500,
	MaxActiveMs:        (4 * time.Hour).Milliseconds(),
	MaxToolOutputBytes: 1 << 20,
	MaxTranscriptBytes: 16 << 20,
	MaxContractRetries: 10,
	MaxWrites:          200,
}

// withDefaults completa los campos en cero con los valores por defecto.
// MaxContractRetries y MaxWrites en cero son válidos solo si se piden
// explícitamente con -1 (se traduce a 0).
func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxSteps == 0 {
		l.MaxSteps = d.MaxSteps
	}
	if l.MaxActiveMs == 0 {
		l.MaxActiveMs = d.MaxActiveMs
	}
	if l.MaxToolOutputBytes == 0 {
		l.MaxToolOutputBytes = d.MaxToolOutputBytes
	}
	if l.MaxTranscriptBytes == 0 {
		l.MaxTranscriptBytes = d.MaxTranscriptBytes
	}
	switch l.MaxContractRetries {
	case 0:
		l.MaxContractRetries = d.MaxContractRetries
	case -1:
		l.MaxContractRetries = 0
	}
	switch l.MaxWrites {
	case 0:
		l.MaxWrites = d.MaxWrites
	case -1:
		l.MaxWrites = 0
	}
	return l
}

// Validate comprueba que cada límite esté dentro de los topes del motor.
func (l Limits) Validate() error {
	check := func(name string, v, lo, hi int64) error {
		if v < lo || v > hi {
			return fmt.Errorf("run: limit %s = %d is out of range [%d, %d]", name, v, lo, hi)
		}
		return nil
	}
	h := hardLimits
	if l.MessagesLeft != nil {
		if err := check("messages_left", int64(*l.MessagesLeft), 0, 100000); err != nil {
			return err
		}
	}
	for _, c := range []struct {
		name      string
		v, lo, hi int64
	}{
		{"max_steps", int64(l.MaxSteps), 1, int64(h.MaxSteps)},
		{"max_active_ms", l.MaxActiveMs, 1, h.MaxActiveMs},
		{"max_tool_output_bytes", int64(l.MaxToolOutputBytes), 1 << 10, int64(h.MaxToolOutputBytes)},
		{"max_transcript_bytes", int64(l.MaxTranscriptBytes), 16 << 10, int64(h.MaxTranscriptBytes)},
		{"max_contract_retries", int64(l.MaxContractRetries), 0, int64(h.MaxContractRetries)},
		{"max_writes", int64(l.MaxWrites), 0, int64(h.MaxWrites)},
		{"max_read_lines", int64(l.MaxReadLines), 0, 100000},
		{"max_search_results", int64(l.MaxSearchResults), 0, 100000},
	} {
		if err := check(c.name, c.v, c.lo, c.hi); err != nil {
			return err
		}
	}
	return nil
}

func parseLimits(raw string) (Limits, error) {
	var l Limits
	if err := json.Unmarshal([]byte(raw), &l); err != nil {
		return Limits{}, fmt.Errorf("run: stored limits: %w", err)
	}
	return l, l.Validate()
}

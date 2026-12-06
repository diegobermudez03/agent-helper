package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/model"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
)

// Providers resuelve el proveedor guardado en un chat ("assisted:<sitio>",
// "ollama:<modelo>" o "script:<nombre>") en un modelo.
type Providers struct {
	// OllamaURL es el servidor de Ollama; vacío usa model.DefaultOllamaURL.
	OllamaURL string
	// ScriptsDir habilita modelos simulados para desarrollo y pruebas: cada
	// <nombre>.json de la carpeta es el proveedor "script:<nombre>". Vacío
	// los desactiva.
	ScriptsDir string
	// ScriptDelay simula la latencia de los modelos simulados.
	ScriptDelay time.Duration
	// HTTP consulta la lista de modelos de Ollama; nil usa uno con timeout corto.
	HTTP *http.Client
	// ConversationOverride fija el tamaño de conversación de todos los chats
	// web (solo desarrollo y pruebas; 0 = el de cada sitio).
	ConversationOverride int
}

const (
	kindAssisted = "assisted"
	kindOllama   = "ollama"
	kindScript   = "script"
)

// assistedSites son los chats web con sesión asistida (ADR-0011): el usuario
// pulsa enviar en cada mensaje. Claude queda fuera por sus términos
// (ADR-0010).
//
// maxMessage es el tope inicial de cada mensaje al chat (bytes). Ningún sitio
// publica el suyo (docs/research/limites-planes-gratuitos.md): son valores
// conservadores que bajan solos si el sitio rechaza un mensaje por largo
// (runs.message_too_long). Gemini gratis tiene ~32k tokens de contexto, así
// que sus mensajes van más cortos.
//
// free y paid son el presupuesto del sitio en su plan gratuito y en uno de
// pago (ADR-0026, TASK-050); paid nil = el sitio no tiene plan de pago para
// el chat web.
var assistedSites = []struct {
	name, label string
	maxMessage  int
	free, paid  *SiteBudget
}{
	{"chatgpt", "ChatGPT", 24000, &SiteBudget{64000, 250, 30, 20 << 10}, &SiteBudget{128000, 0, 0, 0}},
	{"gemini", "Gemini", 16000, &SiteBudget{64000, 200, 25, 14 << 10}, &SiteBudget{320000, 0, 0, 0}},
	{"deepseek", "DeepSeek", 24000, &SiteBudget{160000, 0, 0, 0}, nil},
}

// SiteBudget es lo que cabe en un chat web según su contexto estimado
// (TASK-050). Cero = sin tope propio (el del motor o la herramienta).
//
// Conversation es el tamaño de una conversación (texto enviado y recibido)
// con el que el motor sigue en una nueva con un traspaso (ADR-0023), antes
// de que el sitio olvide el principio (las instrucciones) o la rechace.
// Ninguno está medido aún (lo mide el banco de TASK-048): ChatGPT gratis,
// ~16-27k tokens según la fuente; Gemini gratis, ~32k tokens; DeepSeek,
// ~128k tokens; ChatGPT Plus, ~32-54k tokens; Google AI Plus, 128k (Pro y
// Ultra, 1M). Con ~3-4 bytes por token y margen para lo que el sitio añade
// (instrucciones propias, razonamiento), cada tope queda bastante por debajo
// del contexto.
//
// ReadLines, SearchResults y OutputBytes acotan cada lectura, búsqueda y
// resultado en los chats de contexto pequeño: un resultado debe caber en un
// mensaje (maxMessage, menos el texto del motor) y no comerse una parte
// grande de la conversación. Leer de más cuesta contexto; leer de menos,
// mensajes (otra lectura): los valores son provisionales hasta medirlos con
// el banco.
type SiteBudget struct {
	Conversation  int
	ReadLines     int
	SearchResults int
	OutputBytes   int
}

// apply baja los topes de lectura de una ejecución al presupuesto del sitio
// (los de la configuración del motor, si son menores, se quedan).
func (b SiteBudget) apply(l run.Limits) run.Limits {
	if b.ReadLines > 0 && (l.MaxReadLines == 0 || b.ReadLines < l.MaxReadLines) {
		l.MaxReadLines = b.ReadLines
	}
	if b.SearchResults > 0 && (l.MaxSearchResults == 0 || b.SearchResults < l.MaxSearchResults) {
		l.MaxSearchResults = b.SearchResults
	}
	if b.OutputBytes > 0 {
		out := l.MaxToolOutputBytes
		if out == 0 {
			out = run.DefaultLimits().MaxToolOutputBytes
		}
		l.MaxToolOutputBytes = min(out, b.OutputBytes)
	}
	return l
}

// MaxMessageBytes es el tope de cada mensaje para el proveedor (0 = sin
// tope: modelos locales y simulados reciben el historial completo).
func (p *Providers) MaxMessageBytes(spec string) int {
	kind, name, _ := strings.Cut(spec, ":")
	if kind != kindAssisted {
		return 0
	}
	for _, s := range assistedSites {
		if s.name == name {
			return s.maxMessage
		}
	}
	return 0
}

// ConversationBytes es el tamaño de conversación del proveedor con el que el
// motor pasa a una nueva (0 = nunca: modelos locales y simulados reciben el
// historial completo en cada llamada). paid pide el del plan de pago del
// sitio, si lo tiene. ConversationOverride lo reemplaza para los chats web.
func (p *Providers) ConversationBytes(spec string, paid bool) int {
	return p.Budget(spec, paid).Conversation
}

// Budget es el presupuesto del proveedor en el plan indicado (paid: el de
// pago, si el sitio lo tiene). Modelos locales y simulados: sin presupuesto.
// ConversationOverride reemplaza el tamaño de conversación de los chats web.
func (p *Providers) Budget(spec string, paid bool) SiteBudget {
	kind, name, _ := strings.Cut(spec, ":")
	if kind != kindAssisted {
		return SiteBudget{}
	}
	for _, s := range assistedSites {
		if s.name != name {
			continue
		}
		b := *s.free
		if paid && s.paid != nil {
			b = *s.paid
		}
		if p.ConversationOverride > 0 {
			b.Conversation = p.ConversationOverride
		}
		return b
	}
	return SiteBudget{}
}

func (p *Providers) ollamaURL() string {
	if p.OllamaURL == "" {
		return model.DefaultOllamaURL
	}
	return strings.TrimRight(p.OllamaURL, "/")
}

// List devuelve los proveedores disponibles ahora. Si Ollama no responde,
// lo explica en el aviso y no devuelve modelos de Ollama.
func (p *Providers) List(ctx context.Context) api.ProvidersResult {
	var out api.ProvidersResult
	for _, s := range assistedSites {
		out.Providers = append(out.Providers, api.Provider{ID: kindAssisted + ":" + s.name, Label: s.label + " · asistido", Kind: kindAssisted, Available: true})
	}
	names, err := p.ollamaModels(ctx)
	if err != nil {
		out.Notice = fmt.Sprintf("Ollama no responde en %s (%v). Ábrelo para usar modelos locales.", p.ollamaURL(), err)
	} else if len(names) == 0 {
		out.Notice = "Ollama está corriendo pero no tiene modelos descargados (ollama pull <modelo>)."
	}
	for _, n := range names {
		out.Providers = append(out.Providers, api.Provider{ID: kindOllama + ":" + n, Label: "Ollama · " + n, Kind: kindOllama, Available: true})
	}
	for _, n := range p.scripts() {
		out.Providers = append(out.Providers, api.Provider{ID: kindScript + ":" + n, Label: "Simulado · " + n, Kind: kindScript, Available: true})
	}
	return out
}

func (p *Providers) ollamaModels(ctx context.Context) ([]string, error) {
	client := p.HTTP
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Second}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.ollamaURL()+"/api/tags", nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.Unwrap(err) // sin repetir la URL
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
		return nil, err
	}
	var names []string
	for _, m := range body.Models {
		if m.Name != "" {
			names = append(names, m.Name)
		}
	}
	sort.Strings(names)
	return names, nil
}

func (p *Providers) scripts() []string {
	if p.ScriptsDir == "" {
		return nil
	}
	entries, err := os.ReadDir(p.ScriptsDir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if n, ok := strings.CutSuffix(e.Name(), ".json"); ok && e.Type().IsRegular() && n != "" {
			names = append(names, n)
		}
	}
	return names
}

// Check valida un proveedor antes de guardarlo en un chat o de iniciar una
// ejecución. No exige que Ollama esté corriendo: si no responde, la ejecución
// queda en pausa con el error y se puede reanudar.
func (p *Providers) Check(spec string) error {
	_, err := p.Model(spec)
	return err
}

// Model construye el modelo de un proveedor.
func (p *Providers) Model(spec string) (model.Model, error) {
	kind, name, ok := strings.Cut(spec, ":")
	if !ok || name == "" {
		return nil, fmt.Errorf("provider %q must look like assisted:<site>, ollama:<model> or script:<name>", spec)
	}
	switch kind {
	case kindAssisted:
		for _, s := range assistedSites {
			if s.name == name {
				return model.Assisted(), nil
			}
		}
		return nil, fmt.Errorf("unknown assisted site %q", name)
	case kindOllama:
		return &model.Ollama{Model: name, BaseURL: p.ollamaURL()}, nil
	case kindScript:
		if p.ScriptsDir == "" {
			return nil, errors.New("scripted providers are disabled (start agentd serve with --scripts)")
		}
		if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
			return nil, fmt.Errorf("invalid script name %q", name)
		}
		f, err := os.Open(filepath.Join(p.ScriptsDir, name+".json"))
		if err != nil {
			return nil, fmt.Errorf("script %q: %w", name, err)
		}
		defer f.Close()
		replies, err := model.LoadScript(f)
		if err != nil {
			return nil, err
		}
		return &model.Scripted{Replies: replies, Delay: p.ScriptDelay}, nil
	}
	return nil, fmt.Errorf("unknown provider kind %q", kind)
}

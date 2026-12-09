package service

import (
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/hostenv"
	"github.com/diegobermudez03/agent-helper/engine/internal/pyenv"
)

// firstMessageBytes es el tamaño medido del primer mensaje de un ciclo en un
// chat web nuevo, con un pedido de un byte, sin memoria y con la
// descripción del equipo de una instalación del kit en macOS (Python y Node
// incluidos): instrucciones, equipo y herramientas. Es lo que cuesta empezar
// cada conversación del proveedor (y cada traspaso). TASK-048 lo vigila para
// que el protocolo v3 (TASK-049 a 051) se mida contra él: si cambia más de un
// 10 %, actualízalo aquí y en docs/validacion/banco-protocolo.md. v2: 8110
// bytes; v3 con bloques (TASK-049): 8884 (+774, el contrato con sus dos
// ejemplos nuevos); v3 con la tarjeta y help (TASK-050): 9581 (+697: quién
// es la IA, la regla de rechazos, la línea de la tarjeta y la herramienta
// help); v3 con estado explícito (TASK-051): 9591 (+10: sale read_file y
// read_output, entra read_more, read_files con rangos y run_command sin
// carpeta persistente); apply_patch con files (TASK-053): 9848 (+257: la
// firma de files y una frase); carpetas grandes (TASK-052): 10408 (+560:
// find_files ~250, include_ignored y la nota de ignorados en list_dir y
// search_files ~150, el mapa de la carpeta de la prueba, que tiene un solo
// archivo, ~120, y una pista en las instrucciones); procesos en segundo
// plano (TASK-054): 10711 (+303: process_read, process_stop y la frase de
// background en run_command, que pierde dos frases repetidas en las
// instrucciones); la IA propone conectores (TASK-055): 11324 (+613:
// mcp_search ~150, mcp_propose ~320 y la frase de cómo se añaden en las
// instrucciones ~140); MCP completo (TASK-056): 11651 (+327: mcp_read ~310
// y la frase de http_request sobre los binarios guardados); memoria por
// secciones (TASK-058): 11835 (+184: las secciones, que solo se mandan las
// que cambian, Decisions solo crece y el tope de cada una); solo chats
// (TASK-068): 11837 (+2: chat_history en vez de project_history y la
// memoria "del chat"); chats híbridos (TASK-071): 12150 (+313: las
// reglas valen solo para los mensajes con marca; lo demás es contexto);
// web legible (TASK-059): 12317 (+167: "as" y "save_as" en http_request y
// la frase de que no sirve para buscar en la web).
// La petición del nombre del chat (@title, TASK-069) suma 224 bytes solo al
// primer mensaje de un chat nuevo del panel: la prueba usa un chat ya
// nombrado y no los cuenta.
// PowerPoint y fórmulas (TASK-060): 12539 (+222: ".pptx" en las descripciones
// de lectura y búsqueda, `formulas` en read_files y read_more).
const firstMessageBytes = 12539

// fixedHostEnv es la descripción del equipo de la prueba: la de un Mac con
// el kit instalado, sin depender del equipo que corre la prueba.
func fixedHostEnv() string {
	return hostenv.Info{
		OS: "macOS", Version: "26.1", Shell: "zsh",
		Present: []string{"curl", "git", "python3", "sips", "textutil"},
		Absent:  []string{"libreoffice", "node", "pandoc", "pdftotext"},
		Bundled: &hostenv.Bundled{Usable: true, Version: "3.13.9", Libraries: pyenv.LibraryNames()},
		Node:    &hostenv.BundledNode{Usable: true, Version: "26.14.0"},
	}.Describe()
}

func TestFirstMessageSize(t *testing.T) {
	h := newHarnessWith(t, 0, func(c *Config) { c.HostEnv = fixedHostEnv })
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "x")
	d := h.waitState(r.ID, api.RunAwaitingReply)
	got := len(d.Run.PendingPrompt)
	if !strings.Contains(d.Run.PendingPrompt, "The user's computer: macOS 26.1") {
		t.Fatalf("the first message lacks the computer:\n%s", d.Run.PendingPrompt)
	}
	p := d.Run.PendingPrompt
	tools := len(p) - strings.Index(p, "\nTools (args;")
	t.Logf("first message: %d bytes (computer %d, tools %d, rest %d)", got, len(fixedHostEnv()), tools, got-tools-len(fixedHostEnv()))
	if diff := float64(got-firstMessageBytes) / float64(firstMessageBytes); diff > 0.10 || diff < -0.10 {
		t.Fatalf("the first message is %d bytes; firstMessageBytes says %d (%+.0f%%). If the change is intended, update firstMessageBytes and docs/validacion/banco-protocolo.md", got, firstMessageBytes, diff*100)
	}
}

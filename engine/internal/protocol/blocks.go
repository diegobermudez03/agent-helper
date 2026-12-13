package protocol

import (
	"regexp"
	"strings"
)

// Bloques con nombre (TASK-049, ADR-0018). El texto largo de un argumento va
// en un bloque cercado, sin escapar nada, en vez de dentro de una cadena
// JSON:
//
//	~~~~
//	@b1
//	# Notas
//	Cualquier texto: "comillas", barras invertidas y cercas ``` anidadas.
//	~~~~
//
// La etiqueta va en la primera línea dentro del bloque porque es lo que
// sobrevive en todos los chats: algunos muestran el bloque sin conservar la
// etiqueta de la cerca (el lenguaje).
//
// Desde el protocolo v4 (TASK-091) no hay etiquetas reservadas: @<nombre> es
// siempre el texto que una llamada usa con "<campo>_block":"<nombre>". La
// respuesta final es prosa y no va en un bloque.

// fenceRE: cerca de apertura o cierre, de tres o más ` o ~, con hasta tres
// espacios delante (CommonMark).
var fenceRE = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")

// labelRE: línea de etiqueta dentro de un bloque.
var labelRE = regexp.MustCompile(`^[ \t]*@([A-Za-z][A-Za-z0-9_-]{0,31})[ \t]*$`)

// block es un bloque cercado con nombre.
type block struct {
	label   string // el nombre del bloque
	content string
	closed  bool
}

// line es una línea del texto con su salto de línea (si lo tiene).
type line struct {
	text  string // sin el salto
	start int    // posición en el texto
	end   int    // después del salto
}

func splitLines(s string) []line {
	var out []line
	for i := 0; i < len(s); {
		j := strings.IndexByte(s[i:], '\n')
		if j < 0 {
			out = append(out, line{text: strings.TrimSuffix(s[i:], "\r"), start: i, end: len(s)})
			break
		}
		out = append(out, line{text: strings.TrimSuffix(s[i:i+j], "\r"), start: i, end: i + j + 1})
		i += j + 1
	}
	return out
}

// fence describe una línea de cerca.
type fence struct {
	char byte
	n    int
	info string
}

func parseFence(s string) (fence, bool) {
	m := fenceRE.FindStringSubmatch(s)
	if m == nil {
		return fence{}, false
	}
	f := fence{char: m[1][0], n: len(m[1]), info: strings.TrimSpace(m[2])}
	if f.char == '`' && strings.Contains(f.info, "`") {
		return fence{}, false // CommonMark: no es una cerca
	}
	return f, true
}

// scanBlocks separa los bloques con nombre del resto del texto. rest es el
// texto sin esos bloques (cada uno queda como una línea vacía): ahí se buscan
// los objetos JSON, para que un JSON de ejemplo dentro del contenido de un
// archivo nunca se tome por una llamada. Los bloques sin etiqueta
// (```json, código suelto) se quedan en rest tal cual.
//
// Dentro de un bloque con etiqueta, una cerca del mismo carácter, al menos
// tan larga, con lenguaje (```python) abre un bloque anidado y la siguiente cerca vacía lo
// cierra: así una respuesta escrita con ``` por fuera y por dentro no se
// corta en la primera cerca interior. Un bloque sin cerrar llega hasta el
// final del texto (closed = false).
func scanBlocks(text string) (blocks []block, rest string) {
	lines := splitLines(text)
	var b strings.Builder
	for i := 0; i < len(lines); i++ {
		open, ok := parseFence(lines[i].text)
		if !ok {
			b.WriteString(text[lines[i].start:lines[i].end])
			continue
		}
		// Etiqueta: primera línea no vacía dentro del bloque, o la cerca.
		label, body := "", i+1
		for j := i + 1; j < len(lines); j++ {
			if strings.TrimSpace(lines[j].text) == "" {
				continue
			}
			if m := labelRE.FindStringSubmatch(lines[j].text); m != nil {
				label, body = m[1], j+1 // los nombres conservan mayúsculas
			}
			break
		}
		if label == "" {
			// Sin nombre: bloque normal de CommonMark. Queda en rest, salvo
			// si su cerca nombra un lenguaje que no es json: ahí nunca va
			// una llamada, y un ejemplo del protocolo dentro de un ```go de
			// la respuesta final no debe tomarse por una (protocolo v4, donde
			// la respuesta final ya no va en un bloque).
			end := len(lines)
			for j := i + 1; j < len(lines); j++ {
				if f, ok := parseFence(lines[j].text); ok && f.char == open.char && f.n >= open.n && f.info == "" {
					end = j
					break
				}
			}
			last := min(end, len(lines)-1)
			if lang := strings.ToLower(firstWord(open.info)); lang == "" || lang == "json" {
				b.WriteString(text[lines[i].start:lines[last].end])
			} else {
				b.WriteString("\n")
			}
			i = last
			continue
		}
		var nested []int
		end := len(lines)
		for j := body; j < len(lines); j++ {
			f, ok := parseFence(lines[j].text)
			if !ok || f.char != open.char {
				continue
			}
			if f.info != "" {
				// Solo una cerca que podría cerrar el bloque abre uno
				// anidado: una más corta nunca lo cierra (CommonMark).
				if f.n >= open.n {
					nested = append(nested, f.n)
				}
				continue
			}
			if k := len(nested) - 1; k >= 0 && f.n >= nested[k] {
				nested = nested[:k]
				continue
			}
			if f.n >= open.n {
				end = j
				break
			}
		}
		blk := block{label: label, closed: end < len(lines)}
		if body < end {
			blk.content = text[lines[body].start:lines[end-1].end]
		}
		blocks = append(blocks, blk)
		b.WriteString("\n")
		i = min(end, len(lines)-1)
	}
	return blocks, b.String()
}

// firstWord es la primera palabra del texto de una cerca (el lenguaje).
func firstWord(info string) string {
	w, _, _ := strings.Cut(info, " ")
	return w
}

// collectNamed reúne los bloques de una respuesta por nombre.
func collectNamed(blocks []block) map[string][]block {
	named := map[string][]block{}
	for _, b := range blocks {
		named[b.label] = append(named[b.label], b)
	}
	return named
}

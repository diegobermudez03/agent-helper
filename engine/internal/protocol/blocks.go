package protocol

import (
	"regexp"
	"strings"
)

// Bloques del protocolo v3 (TASK-049, ADR-0018). Un texto largo va en un
// bloque cercado, sin escapar nada, en vez de dentro de una cadena JSON:
//
//	~~~~
//	@final
//	Respuesta en Markdown, con "comillas", \n y cercas ``` anidadas.
//	~~~~
//
// La etiqueta va en la primera línea dentro del bloque porque es lo que
// sobrevive en todos los chats: algunos muestran el bloque sin conservar la
// etiqueta de la cerca (el lenguaje). También se acepta en la cerca
// (~~~~final) para final, memory y notes, como llega cuando el texto es el
// que escribió el modelo (adaptador manual, modelos locales).
//
// Etiquetas: @final (respuesta final), @memory (memoria del proyecto),
// @notes (notas de traspaso) y @<nombre> (un texto que una llamada usa con
// "<campo>_block":"<nombre>").

const (
	labelFinal  = "final"
	labelMemory = "memory"
	labelNotes  = "notes"
	labelTitle  = "title"
)

// fenceRE: cerca de apertura o cierre, de tres o más ` o ~, con hasta tres
// espacios delante (CommonMark).
var fenceRE = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})(.*)$")

// labelRE: línea de etiqueta dentro de un bloque.
var labelRE = regexp.MustCompile(`^[ \t]*@([A-Za-z][A-Za-z0-9_-]{0,31})[ \t]*$`)

// block es un bloque cercado con etiqueta.
type block struct {
	label   string // final, memory, notes o el nombre
	content string
	closed  bool
}

// named indica si la etiqueta es un nombre para un campo *_block.
func (b block) named() bool {
	return !isReserved(b.label)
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

// infoLabel: final, memory o notes escritos en la cerca (~~~~final).
func infoLabel(info string) string {
	word, _, _ := strings.Cut(info, " ")
	switch w := strings.ToLower(word); w {
	case labelFinal, labelMemory, labelNotes, labelTitle:
		return w
	}
	return ""
}

// scanBlocks separa los bloques con etiqueta del resto del texto. rest es el
// texto sin esos bloques (cada uno queda como una línea vacía): ahí se buscan
// los objetos JSON, para que un JSON de ejemplo dentro de una respuesta final
// o de un archivo nunca se tome por una llamada. Los bloques sin etiqueta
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
				label, body = strings.ToLower(m[1]), j+1
				if !isReserved(label) {
					label = m[1] // los nombres conservan mayúsculas
				}
			}
			break
		}
		if label == "" {
			label = infoLabel(open.info)
		}
		if label == "" {
			// Sin etiqueta: bloque normal de CommonMark, queda en rest.
			end := len(lines)
			for j := i + 1; j < len(lines); j++ {
				if f, ok := parseFence(lines[j].text); ok && f.char == open.char && f.n >= open.n && f.info == "" {
					end = j
					break
				}
			}
			last := min(end, len(lines)-1)
			b.WriteString(text[lines[i].start:lines[last].end])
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

func isReserved(label string) bool {
	return label == labelFinal || label == labelMemory || label == labelNotes || label == labelTitle
}

// trimBlock quita las líneas vacías del principio y los espacios del final:
// así llega el texto de una respuesta final o de la memoria.
func trimBlock(s string) string {
	return strings.TrimRight(strings.TrimLeft(s, "\r\n"), " \t\r\n")
}

// blockSet reúne los bloques de una respuesta por etiqueta.
type blockSet struct {
	final, memory, notes, title *block
	named                       map[string][]block
}

func collectBlocks(blocks []block) blockSet {
	s := blockSet{named: map[string][]block{}}
	for i := range blocks {
		b := &blocks[i]
		switch b.label {
		case labelFinal:
			if s.final == nil {
				s.final = b
			}
		case labelMemory:
			if s.memory == nil {
				s.memory = b
			}
		case labelNotes:
			if s.notes == nil {
				s.notes = b
			}
		case labelTitle:
			if s.title == nil {
				s.title = b
			}
		default:
			s.named[b.label] = append(s.named[b.label], *b)
		}
	}
	return s
}

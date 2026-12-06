// Package memsec lee y escribe la memoria de un proyecto por secciones
// (TASK-058, ADR-0026).
//
// La memoria sigue siendo un texto Markdown (así viaja en el contexto, en el
// archivo exportado y en la edición a mano), con cuatro secciones conocidas:
// Goal, State, Decisions y Next steps. Lo que no está en ninguna (texto antes
// de la primera, memorias de antes de TASK-058, notas a mano) es la parte
// libre, Other, que va delante y sin título.
//
// La IA manda solo las secciones que cambian; Merge las pone sobre la
// memoria guardada y conserva las demás. Decisions solo crece: una versión
// más corta (Shrinks) la confirma la persona en el panel.
package memsec

import (
	"regexp"
	"strings"
)

// Nombres de las secciones, en el orden en que se escriben.
const (
	Other     = "Other"
	Goal      = "Goal"
	State     = "State"
	Decisions = "Decisions"
	NextSteps = "Next steps"
)

// Names son las secciones en el orden canónico (Other, sin título, primero).
var Names = []string{Other, Goal, State, Decisions, NextSteps}

// Limits es el tope en bytes de cada sección. La suma (con títulos) cabe en
// protocol.MaxMemoryBytes (16 KB).
var Limits = map[string]int{
	Other:     2 << 10,
	Goal:      1 << 10,
	State:     4 << 10,
	Decisions: 6 << 10,
	NextSteps: 2 << 10,
}

// Memory son las secciones de una memoria. Una sección ausente del mapa no
// se mandó (en una actualización) o está vacía (en una memoria guardada).
type Memory map[string]string

// header reconoce el título de una sección: "## Goal", "# Next steps:",
// "**Decisions**", "Decisions:" o "Goal: texto" (el resto de la línea es su
// primera línea). Sin distinguir mayúsculas.
var header = regexp.MustCompile(`(?i)^\s*(?:(#{1,6})\s*)?(\*\*|__)?\s*(goal|state|decisions|next[ _-]?steps)\s*(?:\*\*|__)?\s*(:?)\s*(?:\*\*|__)?\s*(.*)$`)

// sectionOf devuelve el nombre de la sección que abre la línea y el texto que
// la sigue en la misma línea, o "" si la línea no es un título.
func sectionOf(line string) (string, string) {
	m := header.FindStringSubmatch(line)
	if m == nil {
		return "", ""
	}
	hashes, bold, colon, rest := m[1], m[2], m[4], strings.TrimSpace(m[5])
	// Un título necesita una marca: almohadillas, negrita o dos puntos.
	// "State of the art" no lo es; "State: ok" sí.
	if hashes == "" && bold == "" && colon == "" {
		return "", ""
	}
	// Con almohadillas o negrita y texto detrás sin dos puntos, es prosa
	// ("## Goal setting"), no un título.
	if colon == "" && rest != "" {
		return "", ""
	}
	name := map[string]string{"goal": Goal, "state": State, "decisions": Decisions}[strings.ToLower(m[3])]
	if name == "" {
		name = NextSteps
	}
	return name, rest
}

// Parse separa un texto en secciones. Las secciones vacías no aparecen. Si
// una sección se repite, sus partes se juntan. found dice si el texto trae
// al menos un título de sección (aunque esté vacía).
func Parse(text string) (m Memory, found bool) {
	m = Memory{}
	parts := map[string][]string{}
	cur := Other
	inFence := false
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
		}
		if !inFence {
			if name, rest := sectionOf(line); name != "" {
				cur, found = name, true
				if _, ok := parts[cur]; !ok {
					parts[cur] = []string{}
				}
				if rest != "" {
					parts[cur] = append(parts[cur], rest)
				}
				continue
			}
		}
		parts[cur] = append(parts[cur], line)
	}
	for name, lines := range parts {
		if s := strings.TrimSpace(strings.Join(lines, "\n")); s != "" {
			m[name] = s
		} else if name != Other {
			m[name] = ""
		}
	}
	return m, found
}

// Render escribe la memoria en su forma canónica: Other sin título y las
// demás con "## <nombre>", en el orden de Names, sin las vacías.
func Render(m Memory) string {
	var b strings.Builder
	for _, name := range Names {
		s := strings.TrimSpace(m[name])
		if s == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		if name != Other {
			b.WriteString("## " + name + "\n")
		}
		b.WriteString(s)
	}
	return b.String()
}

// Update es el resultado de poner una actualización de la IA sobre la
// memoria guardada.
type Update struct {
	// Text es la memoria que se guarda ya: las secciones nuevas, salvo una
	// Decisions más corta (que conserva la de antes).
	Text string
	// Proposal es la memoria con la Decisions más corta, para que la
	// persona la confirme; "" si no hace falta.
	Proposal string
	// Changed son las secciones que cambian en Text.
	Changed []string
}

// Merge pone la actualización de la IA sobre la memoria guardada. Una
// actualización con títulos cambia solo las secciones que trae (una sección
// con título y sin texto se vacía); sin ningún título, reemplaza la parte
// libre (Other), como hacía una memoria entera antes de TASK-058 sin
// perder las secciones. Si la memoria guardada no tiene secciones, una
// actualización sin títulos la reemplaza entera.
func Merge(stored, update string) Update {
	old, oldFound := Parse(stored)
	upd, found := Parse(update)
	next := Memory{}
	for k, v := range old {
		next[k] = v
	}
	switch {
	case found:
		for k, v := range upd {
			if k == Other && strings.TrimSpace(v) == "" {
				continue
			}
			next[k] = v
		}
	case oldFound:
		next[Other] = upd[Other]
	default:
		next = upd
	}
	u := Update{}
	if Shrinks(old[Decisions], next[Decisions]) {
		u.Proposal = Render(next)
		next[Decisions] = old[Decisions]
	}
	u.Text = Render(next)
	u.Changed = Diff(stored, u.Text)
	if u.Proposal == u.Text {
		u.Proposal = ""
	}
	return u
}

// Shrinks dice si la sección Decisions nueva es más corta que la guardada:
// tiene menos líneas con texto o menos del 90 % de sus bytes. Reescribir una
// decisión con otras palabras de largo parecido no cuenta.
func Shrinks(old, next string) bool {
	old, next = strings.TrimSpace(old), strings.TrimSpace(next)
	if old == "" {
		return false
	}
	return lines(next) < lines(old) || len(next)*10 < len(old)*9
}

func lines(s string) int {
	n := 0
	for _, l := range strings.Split(s, "\n") {
		if strings.TrimSpace(l) != "" {
			n++
		}
	}
	return n
}

// Diff devuelve las secciones que cambian de a a b, en el orden de Names.
func Diff(a, b string) []string {
	ma, _ := Parse(a)
	mb, _ := Parse(b)
	var out []string
	for _, name := range Names {
		if strings.TrimSpace(ma[name]) != strings.TrimSpace(mb[name]) {
			out = append(out, name)
		}
	}
	return out
}

// TooLong devuelve la primera sección de la actualización que pasa de su
// tope, con su tamaño y el tope, o "" si todas caben.
func TooLong(update string) (string, int, int) {
	m, _ := Parse(update)
	for _, name := range Names {
		if n := len(m[name]); n > Limits[name] {
			return name, n, Limits[name]
		}
	}
	return "", 0, 0
}

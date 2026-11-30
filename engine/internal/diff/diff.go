// Package diff produce diffs unificados por líneas, legibles para la UI y
// para el modelo.
//
// Algoritmo: se recortan las líneas comunes del principio y del final y el
// resto se compara con Myers (O((N+M)·D)). Si las diferencias superan
// MaxEdits, el tramo central se muestra como un único reemplazo: el diff
// sigue siendo correcto, solo menos fino.
package diff

import (
	"fmt"
	"strings"
)

// Context es el número de líneas de contexto alrededor de cada cambio.
const Context = 3

// MaxEdits acota el trabajo de Myers (y su memoria, O(D²)).
const MaxEdits = 1000

// Stats resume un diff.
type Stats struct {
	Added   int
	Removed int
	Hunks   int
}

// Unified devuelve el diff unificado de oldText a newText con cabeceras
// "--- oldName" y "+++ newName". Usa "/dev/null" como nombre para indicar un
// archivo nuevo o borrado. Sin cambios devuelve "" y Stats vacío.
func Unified(oldName, newName, oldText, newText string) (string, Stats) {
	a, b := SplitLines(oldText), SplitLines(newText)
	ops := Lines(a, b)
	hunks := group(ops, Context)
	if len(hunks) == 0 {
		return "", Stats{}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s\n+++ %s\n", oldName, newName)
	var st Stats
	st.Hunks = len(hunks)
	for _, h := range hunks {
		fmt.Fprintf(&sb, "@@ -%s +%s @@\n", rangeStr(h.aStart, h.aLen), rangeStr(h.bStart, h.bLen))
		for _, op := range h.ops {
			var prefix byte
			var line string
			switch op.Kind {
			case Equal:
				prefix, line = ' ', a[op.A]
			case Delete:
				prefix, line = '-', a[op.A]
				st.Removed++
			case Insert:
				prefix, line = '+', b[op.B]
				st.Added++
			}
			sb.WriteByte(prefix)
			sb.WriteString(strings.TrimSuffix(line, "\n"))
			sb.WriteByte('\n')
			if !strings.HasSuffix(line, "\n") {
				sb.WriteString("\\ No newline at end of file\n")
			}
		}
	}
	return sb.String(), st
}

// rangeStr sigue el formato de GNU diff: "l,n", "l" si n == 1 y "l-1,0" si
// el tramo está vacío (l es la línea anterior).
func rangeStr(start, n int) string {
	switch n {
	case 0:
		return fmt.Sprintf("%d,0", start)
	case 1:
		return fmt.Sprintf("%d", start+1)
	}
	return fmt.Sprintf("%d,%d", start+1, n)
}

// SplitLines corta el texto en líneas que conservan su "\n". La última línea
// puede no tenerlo.
func SplitLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.SplitAfter(s, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// OpKind es el tipo de una operación de edición.
type OpKind int

const (
	Equal OpKind = iota
	Delete
	Insert
)

// Op es una línea del diff. A es el índice en la entrada vieja (Equal,
// Delete) y B en la nueva (Equal, Insert).
type Op struct {
	Kind OpKind
	A, B int
}

// Lines calcula la secuencia de operaciones que transforma a en b.
func Lines(a, b []string) []Op {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ops := make([]Op, 0, len(a)+len(b))
	for i := range pre {
		ops = append(ops, Op{Equal, i, i})
	}
	ops = append(ops, myers(a[pre:len(a)-suf], b[pre:len(b)-suf], pre, pre)...)
	for i := range suf {
		ops = append(ops, Op{Equal, len(a) - suf + i, len(b) - suf + i})
	}
	return ops
}

// myers devuelve el script de edición más corto entre a y b; offA y offB se
// suman a los índices. Si hace falta más de MaxEdits, reemplaza todo.
func myers(a, b []string, offA, offB int) []Op {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return replaceAll(n, m, offA, offB)
	}
	maxD := min(n+m, MaxEdits)
	off := maxD + 1
	v := make([]int, 2*maxD+3)
	var trace [][]int
	found := -1
	for d := 0; d <= maxD && found < 0; d++ {
		trace = append(trace, append([]int(nil), v[off-d-1:off+d+2]...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1]
			} else {
				x = v[off+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				found = d
				break
			}
		}
	}
	if found < 0 {
		return replaceAll(n, m, offA, offB)
	}

	// Recorre la traza hacia atrás. trace[d] guarda v antes del paso d,
	// recortado a las diagonales [-d-1, d+1].
	var rev []Op
	x, y := n, m
	for d := found; d > 0; d-- {
		prev := trace[d]
		get := func(k int) int { return prev[k+d+1] }
		k := x - y
		var pk int
		if k == -d || (k != d && get(k-1) < get(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := get(pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
			rev = append(rev, Op{Equal, offA + x, offB + y})
		}
		if pk == k+1 {
			y--
			rev = append(rev, Op{Insert, -1, offB + y})
		} else {
			x--
			rev = append(rev, Op{Delete, offA + x, -1})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, Op{Equal, offA + x, offB + y})
	}
	ops := make([]Op, len(rev))
	for i, op := range rev {
		ops[len(rev)-1-i] = op
	}
	return ops
}

func replaceAll(n, m, offA, offB int) []Op {
	ops := make([]Op, 0, n+m)
	for i := range n {
		ops = append(ops, Op{Delete, offA + i, -1})
	}
	for j := range m {
		ops = append(ops, Op{Insert, -1, offB + j})
	}
	return ops
}

type hunk struct {
	aStart, aLen int
	bStart, bLen int
	ops          []Op
}

// group reúne los cambios en hunks con ctx líneas de contexto. Dos cambios
// separados por 2·ctx líneas iguales o menos quedan en el mismo hunk.
func group(ops []Op, ctx int) []hunk {
	var hunks []hunk
	i := 0
	for i < len(ops) {
		for i < len(ops) && ops[i].Kind == Equal {
			i++
		}
		if i == len(ops) {
			break
		}
		start := max(i-ctx, 0)
		end := extend(ops, i, ctx)
		hunks = append(hunks, makeHunk(ops, start, end))
		i = end
	}
	return hunks
}

// extend avanza desde un cambio en i hasta el final de su hunk: absorbe los
// cambios separados por 2·ctx líneas iguales o menos y añade ctx finales.
func extend(ops []Op, i, ctx int) int {
	for {
		for i < len(ops) && ops[i].Kind != Equal {
			i++
		}
		j := i
		for j < len(ops) && ops[j].Kind == Equal {
			j++
		}
		if j == len(ops) || j-i > 2*ctx {
			return min(i+ctx, j)
		}
		i = j
	}
}

// makeHunk arma el hunk ops[first:end]. Si un lado no tiene líneas, su
// posición es la cantidad de líneas anteriores (convención de GNU diff).
func makeHunk(all []Op, first, end int) hunk {
	h := hunk{ops: all[first:end]}
	for _, op := range all[:first] {
		if op.Kind != Insert {
			h.aStart++
		}
		if op.Kind != Delete {
			h.bStart++
		}
	}
	for _, op := range h.ops {
		if op.Kind != Insert {
			h.aLen++
		}
		if op.Kind != Delete {
			h.bLen++
		}
	}
	return h
}

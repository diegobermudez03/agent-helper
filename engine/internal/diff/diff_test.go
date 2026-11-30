package diff

import (
	"fmt"
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
)

func TestUnifiedGolden(t *testing.T) {
	cases := []struct {
		name, old, new, want string
		stats                Stats
	}{
		{
			name: "sin cambios",
			old:  "a\nb\n", new: "a\nb\n",
		},
		{
			name:  "cambio en medio con contexto",
			old:   "1\n2\n3\n4\n5\n6\n7\n8\n9\n",
			new:   "1\n2\n3\n4\nCINCO\n6\n7\n8\n9\n",
			want:  "--- a/f\n+++ b/f\n@@ -2,7 +2,7 @@\n 2\n 3\n 4\n-5\n+CINCO\n 6\n 7\n 8\n",
			stats: Stats{Added: 1, Removed: 1, Hunks: 1},
		},
		{
			name: "archivo nuevo",
			old:  "", new: "x\ny\n",
			want:  "--- a/f\n+++ b/f\n@@ -0,0 +1,2 @@\n+x\n+y\n",
			stats: Stats{Added: 2, Hunks: 1},
		},
		{
			name: "vaciar archivo",
			old:  "x\n", new: "",
			want:  "--- a/f\n+++ b/f\n@@ -1 +0,0 @@\n-x\n",
			stats: Stats{Removed: 1, Hunks: 1},
		},
		{
			name: "inserción al inicio",
			old:  "a\nb\nc\nd\ne\n", new: "0\na\nb\nc\nd\ne\n",
			want:  "--- a/f\n+++ b/f\n@@ -1,3 +1,4 @@\n+0\n a\n b\n c\n",
			stats: Stats{Added: 1, Hunks: 1},
		},
		{
			name: "sin salto final",
			old:  "a\nb", new: "a\nc",
			want:  "--- a/f\n+++ b/f\n@@ -1,2 +1,2 @@\n a\n-b\n\\ No newline at end of file\n+c\n\\ No newline at end of file\n",
			stats: Stats{Added: 1, Removed: 1, Hunks: 1},
		},
		{
			name: "se añade salto final",
			old:  "a", new: "a\n",
			want:  "--- a/f\n+++ b/f\n@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+a\n",
			stats: Stats{Added: 1, Removed: 1, Hunks: 1},
		},
		{
			name: "dos hunks separados",
			old:  numbered(1, 20), new: strings.Replace(strings.Replace(numbered(1, 20), "2\n", "dos\n", 1), "19\n", "diecinueve\n", 1),
			want:  "--- a/f\n+++ b/f\n@@ -1,5 +1,5 @@\n 1\n-2\n+dos\n 3\n 4\n 5\n@@ -16,5 +16,5 @@\n 16\n 17\n 18\n-19\n+diecinueve\n 20\n",
			stats: Stats{Added: 2, Removed: 2, Hunks: 2},
		},
		{
			name: "cambios cercanos se unen",
			old:  numbered(1, 12), new: strings.Replace(strings.Replace(numbered(1, 12), "3\n", "tres\n", 1), "9\n", "nueve\n", 1),
			want:  "--- a/f\n+++ b/f\n@@ -1,12 +1,12 @@\n 1\n 2\n-3\n+tres\n 4\n 5\n 6\n 7\n 8\n-9\n+nueve\n 10\n 11\n 12\n",
			stats: Stats{Added: 2, Removed: 2, Hunks: 1},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, st := Unified("a/f", "b/f", tc.old, tc.new)
			if got != tc.want {
				t.Fatalf("diff:\n%s\nwant:\n%s", got, tc.want)
			}
			if st != tc.stats {
				t.Fatalf("stats = %+v, want %+v", st, tc.stats)
			}
		})
	}
}

func numbered(from, to int) string {
	var sb strings.Builder
	for i := from; i <= to; i++ {
		sb.WriteString(strconv.Itoa(i) + "\n")
	}
	return sb.String()
}

// TestRoundTripAndMinimal aplica el diff al texto viejo y comprueba que da el
// nuevo, y que la cantidad de cambios es mínima (comparada con LCS).
func TestRoundTripAndMinimal(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for i := range 500 {
		a := randomLines(rng)
		b := mutate(rng, a)
		old, new := strings.Join(a, ""), strings.Join(b, "")
		if rng.IntN(5) == 0 && old != "" {
			old = strings.TrimSuffix(old, "\n")
		}
		d, st := Unified("a", "b", old, new)
		got, err := apply(old, d)
		if err != nil {
			t.Fatalf("caso %d: %v\nold=%q\nnew=%q\ndiff:\n%s", i, err, old, new, d)
		}
		if got != new {
			t.Fatalf("caso %d: aplicar el diff no reconstruye el texto nuevo\nold=%q\nnew=%q\ngot=%q\ndiff:\n%s", i, old, new, got, d)
		}
		la, lb := SplitLines(old), SplitLines(new)
		lcs := lcsLen(la, lb)
		if st.Removed != len(la)-lcs || st.Added != len(lb)-lcs {
			t.Fatalf("caso %d: diff no mínimo: %+v, lcs=%d, len=%d/%d", i, st, lcs, len(la), len(lb))
		}
	}
}

func randomLines(rng *rand.Rand) []string {
	n := rng.IntN(30)
	out := make([]string, n)
	for i := range out {
		out[i] = string(rune('a'+rng.IntN(5))) + "\n"
	}
	return out
}

func mutate(rng *rand.Rand, a []string) []string {
	b := append([]string(nil), a...)
	for range rng.IntN(6) {
		switch rng.IntN(3) {
		case 0:
			if len(b) > 0 {
				i := rng.IntN(len(b))
				b = append(b[:i], b[i+1:]...)
			}
		case 1:
			i := rng.IntN(len(b) + 1)
			b = append(b[:i], append([]string{string(rune('a'+rng.IntN(7))) + "\n"}, b[i:]...)...)
		case 2:
			if len(b) > 0 {
				b[rng.IntN(len(b))] = "z\n"
			}
		}
	}
	return b
}

func lcsLen(a, b []string) int {
	dp := make([][]int, len(a)+1)
	for i := range dp {
		dp[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	return dp[0][0]
}

// apply es un aplicador estricto de diffs unificados, solo para pruebas.
func apply(old, d string) (string, error) {
	if d == "" {
		return old, nil
	}
	src := SplitLines(old)
	lines := strings.SplitAfter(d, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "--- ") || !strings.HasPrefix(lines[1], "+++ ") {
		return "", fmt.Errorf("cabeceras inválidas")
	}
	var out []string
	pos := 0
	i := 2
	for i < len(lines) {
		var as, al, bs, bl int
		if _, err := fmt.Sscanf(normalizeHeader(lines[i]), "@@ -%d,%d +%d,%d @@", &as, &al, &bs, &bl); err != nil {
			return "", fmt.Errorf("hunk inválido %q: %v", lines[i], err)
		}
		start := as - 1
		if al == 0 {
			start = as
		}
		if start < pos {
			return "", fmt.Errorf("hunks desordenados")
		}
		out = append(out, src[pos:start]...)
		pos = start
		i++
		gotA, gotB := 0, 0
		for i < len(lines) && !strings.HasPrefix(lines[i], "@@") {
			l := lines[i]
			text := l[1:]
			if i+1 < len(lines) && strings.HasPrefix(lines[i+1], `\ No newline`) {
				text = strings.TrimSuffix(text, "\n")
				i++
			}
			switch l[0] {
			case ' ', '-':
				if pos >= len(src) || src[pos] != text {
					return "", fmt.Errorf("contexto no coincide en línea %d", pos+1)
				}
				if l[0] == ' ' {
					out = append(out, text)
					gotB++
				}
				pos++
				gotA++
			case '+':
				out = append(out, text)
				gotB++
			default:
				return "", fmt.Errorf("línea inválida %q", l)
			}
			i++
		}
		if gotA != al || gotB != bl {
			return "", fmt.Errorf("longitudes del hunk no coinciden: %d/%d vs %d/%d", gotA, gotB, al, bl)
		}
	}
	out = append(out, src[pos:]...)
	return strings.Join(out, ""), nil
}

// normalizeHeader convierte "@@ -3 +3 @@" en "@@ -3,1 +3,1 @@".
func normalizeHeader(h string) string {
	parts := strings.Fields(h)
	if len(parts) < 4 {
		return h
	}
	for _, i := range []int{1, 2} {
		if !strings.Contains(parts[i], ",") {
			parts[i] += ",1"
		}
	}
	return strings.Join(parts[:4], " ")
}

func TestMyersFallbackStillCorrect(t *testing.T) {
	// Más de MaxEdits diferencias: el tramo central se reemplaza entero.
	var a, b strings.Builder
	for i := range MaxEdits + 50 {
		fmt.Fprintf(&a, "a%d\n", i)
		fmt.Fprintf(&b, "b%d\n", i)
	}
	d, st := Unified("a", "b", "keep\n"+a.String()+"end\n", "keep\n"+b.String()+"end\n")
	if st.Added != MaxEdits+50 || st.Removed != MaxEdits+50 || st.Hunks != 1 {
		t.Fatalf("stats = %+v", st)
	}
	got, err := apply("keep\n"+a.String()+"end\n", d)
	if err != nil || got != "keep\n"+b.String()+"end\n" {
		t.Fatalf("fallback no reconstruye: %v", err)
	}
}

func BenchmarkLargeFileSmallChange(b *testing.B) {
	old := numbered(1, 200000)
	new := strings.Replace(old, "\n100000\n", "\ncien mil\n", 1)
	for b.Loop() {
		Unified("a", "b", old, new)
	}
}

package memsec

import (
	"slices"
	"strings"
	"testing"
)

func TestParseHeaders(t *testing.T) {
	text := "Notas sueltas.\n\n## Goal\nTienda en línea\n\n**State:** carrito hecho\nfalta pagar\n\nDecisions:\n- Go en el motor\n- SQLite\n\n# next steps\n1. pagos\n\n## Goal setting is prose\n```\n## State\n```"
	m, found := Parse(text)
	if !found {
		t.Fatal("no headers found")
	}
	want := Memory{
		Other:     "Notas sueltas.",
		Goal:      "Tienda en línea",
		State:     "carrito hecho\nfalta pagar",
		Decisions: "- Go en el motor\n- SQLite",
		NextSteps: "1. pagos\n\n## Goal setting is prose\n```\n## State\n```",
	}
	for _, k := range Names {
		if m[k] != want[k] {
			t.Errorf("%s = %q, want %q", k, m[k], want[k])
		}
	}
	if _, found := Parse("State of the art: none.\nJust prose"); found {
		t.Error("prose taken as a header")
	}
}

func TestRenderRoundTrip(t *testing.T) {
	m := Memory{Goal: "g", Decisions: "- d", Other: "free"}
	text := Render(m)
	if text != "free\n\n## Goal\ng\n\n## Decisions\n- d" {
		t.Fatalf("render = %q", text)
	}
	back, _ := Parse(text)
	if Render(back) != text {
		t.Fatalf("round trip changed: %q", Render(back))
	}
}

func TestMergeKeepsOtherSections(t *testing.T) {
	stored := Render(Memory{Goal: "tienda", State: "carrito", Decisions: "- Go\n- SQLite", NextSteps: "pagos"})
	u := Merge(stored, "## State\ncarrito y pagos\n\n## Next steps\nenvíos")
	m, _ := Parse(u.Text)
	if m[Goal] != "tienda" || m[Decisions] != "- Go\n- SQLite" || m[State] != "carrito y pagos" || m[NextSteps] != "envíos" {
		t.Fatalf("merged = %q", u.Text)
	}
	if u.Proposal != "" {
		t.Fatalf("unexpected proposal %q", u.Proposal)
	}
	if !slices.Equal(u.Changed, []string{State, NextSteps}) {
		t.Fatalf("changed = %v", u.Changed)
	}
}

func TestMergeShorterDecisionsIsProposal(t *testing.T) {
	stored := Render(Memory{Goal: "tienda", Decisions: "- Go\n- SQLite\n- sin cgo"})
	u := Merge(stored, "## Decisions\n- Go\n\n## State\nlisto")
	m, _ := Parse(u.Text)
	if m[Decisions] != "- Go\n- SQLite\n- sin cgo" || m[State] != "listo" {
		t.Fatalf("saved = %q", u.Text)
	}
	p, _ := Parse(u.Proposal)
	if p[Decisions] != "- Go" || p[State] != "listo" || p[Goal] != "tienda" {
		t.Fatalf("proposal = %q", u.Proposal)
	}
	// Crecer o reescribir con largo parecido no pide confirmación.
	if u := Merge(stored, "## Decisions\n- Go 1.23\n- SQLite (modernc)\n- sin cgo\n- launchd"); u.Proposal != "" {
		t.Fatalf("growing decisions became a proposal")
	}
	if u := Merge(stored, "## Decisions\n- Go!\n- SQLite\n- no cgo"); u.Proposal != "" {
		t.Fatalf("rewording became a proposal")
	}
	// Vaciarla también es acortarla.
	if u := Merge(stored, "## Decisions\n"); u.Proposal == "" {
		t.Fatalf("emptying decisions was saved")
	}
}

func TestMergeWithoutHeaders(t *testing.T) {
	// Memoria sin secciones (anterior a TASK-058): se reemplaza entera.
	if u := Merge("vieja", "nueva"); u.Text != "nueva" {
		t.Fatalf("legacy replace = %q", u.Text)
	}
	// Con secciones guardadas, el texto sin títulos va a la parte libre.
	stored := Render(Memory{Goal: "g", Decisions: "- d"})
	u := Merge(stored, "algo suelto")
	m, _ := Parse(u.Text)
	if m[Goal] != "g" || m[Decisions] != "- d" || m[Other] != "algo suelto" {
		t.Fatalf("free text merge = %q", u.Text)
	}
	// Secciones nuevas sobre una memoria vieja sin secciones: la vieja queda
	// como parte libre.
	u = Merge("notas de antes", "## Goal\ng")
	m, _ = Parse(u.Text)
	if m[Other] != "notas de antes" || m[Goal] != "g" {
		t.Fatalf("legacy + sections = %q", u.Text)
	}
}

func TestTooLong(t *testing.T) {
	if name, _, _ := TooLong("## Goal\n" + strings.Repeat("x", 100)); name != "" {
		t.Fatalf("short goal too long: %s", name)
	}
	name, n, limit := TooLong("## Goal\n" + strings.Repeat("x", Limits[Goal]+1))
	if name != Goal || n != Limits[Goal]+1 || limit != Limits[Goal] {
		t.Fatalf("TooLong = %s %d %d", name, n, limit)
	}
	total := 0
	for _, l := range Limits {
		total += l
	}
	if total+64 > 16<<10 {
		t.Fatalf("section limits add up to %d, over the memory limit", total)
	}
}

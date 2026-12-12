package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// ADR-0053 rehace la base desde cero: hay una sola migración, la base. Ya no
// quedan bases viejas que migrar, así que lo que se comprueba es que la base
// se crea entera y que aplicarla otra vez no cambia nada.

func mustMigrations(t *testing.T) []migration {
	t.Helper()
	ms, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	return ms
}

// La cadena de migraciones es solo la base.
func TestOnlyBaseMigration(t *testing.T) {
	ms := mustMigrations(t)
	if len(ms) != 1 || ms[0].version != 1 || ms[0].name != "0001_init.sql" {
		t.Fatalf("migraciones = %+v", ms)
	}
}

// Una base nueva trae las cinco tablas del esquema y ninguna de las que
// ADR-0053 retira.
func TestBaseMigrationCreatesSchema(t *testing.T) {
	ctx := context.Background()
	s, _ := openTest(t)
	rows, err := s.db.QueryContext(ctx, `SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(names, ",")
	want := "actions,mcp_servers,run_events,runs,settings,steps"
	if got != want {
		t.Fatalf("tablas = %q, se esperaba %q", got, want)
	}
	if v, err := s.SchemaVersion(ctx); err != nil || v != 1 {
		t.Fatalf("version = %d, %v", v, err)
	}
}

// Aplicar la base es idempotente: abrir dos veces no repite la migración ni
// pierde datos.
func TestBaseMigrationIsIdempotent(t *testing.T) {
	ctx := context.Background()
	file := filepath.Join(t.TempDir(), "idem.db")
	s, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.CreateRun(ctx, NewRun{Provider: "script:demo", Goal: "x", Limits: "{}", Workdir: "/w"})
	if err != nil {
		t.Fatal(err)
	}
	s.Close()

	s2, err := Open(ctx, file, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	if v, _ := s2.SchemaVersion(ctx); v != 1 {
		t.Fatalf("version tras reabrir = %d", v)
	}
	got, err := s2.GetRun(ctx, r.ID)
	if err != nil || got.Goal != "x" || got.Workdir != "/w" || got.Provider != "script:demo" {
		t.Fatalf("run = %+v, %v", got, err)
	}
}

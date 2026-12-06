package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mapOf(t *testing.T, dir string) string {
	t.Helper()
	w, err := New([]RootSpec{{Name: "p", Path: dir}}, Options{Home: "-"})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	text, err := w.FolderMap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func TestFolderMapRepository(t *testing.T) {
	_, dir := bigTree(t, true)
	write(t, filepath.Join(dir, "AGENTS.md"), "reglas\n")
	write(t, filepath.Join(dir, "readme.txt"), "hola\n")
	write(t, filepath.Join(dir, ".env"), "SECRET=1\n")
	write(t, filepath.Join(dir, "src", "lib", "a", "b.txt"), "x\n")
	text := mapOf(t, dir)
	if len(text) > MaxMapBytes {
		t.Fatalf("mapa de %d bytes", len(text))
	}
	for _, want := range []string{
		"Kind: a git repository.",
		"src/ (3 files, 3 folders)\n", // app.txt, generated/real.txt y lib/a/b.txt; __pycache__ se ignora
		"  lib/ (1 file, 1 folder)\n",
		"Instructions files here: AGENTS.md, readme.txt. Read them before changing anything.",
		"Files at the top: .gitignore, AGENTS.md, keep.log, readme.txt\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("falta %q en:\n%s", want, text)
		}
	}
	for _, bad := range []string{"node_modules/", "dist/", ".venv/", "__pycache__", ".env", "debug.log", "\ngenerated/", ".git/"} {
		if strings.Contains(text, bad) {
			t.Errorf("el mapa incluye %q:\n%s", bad, text)
		}
	}
}

func TestFolderMapKinds(t *testing.T) {
	docs := t.TempDir()
	for i := range 8 {
		write(t, filepath.Join(docs, "tesis", fmt.Sprintf("cap%d.pdf", i)), "%PDF")
	}
	write(t, filepath.Join(docs, "notas.docx"), "x")
	write(t, filepath.Join(docs, "script.py"), "x")
	if text := mapOf(t, docs); !strings.Contains(text, "Kind: documents") || strings.Contains(text, "Instructions files") {
		t.Errorf("documentos:\n%s", text)
	}
	mixed := t.TempDir()
	write(t, filepath.Join(mixed, "a.go"), "x")
	write(t, filepath.Join(mixed, "b.pdf"), "x")
	if text := mapOf(t, mixed); !strings.Contains(text, "Kind: mixed.") {
		t.Errorf("mixta:\n%s", text)
	}
	empty := t.TempDir()
	if err := os.MkdirAll(filepath.Join(empty, "node_modules", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if text := mapOf(t, empty); text != "" {
		t.Errorf("una carpeta vacía (o solo con ignorados) no lleva mapa:\n%s", text)
	}
}

func TestFolderMapFitsWithManyEntries(t *testing.T) {
	dir := t.TempDir()
	for i := range 60 {
		for j := range 12 {
			write(t, filepath.Join(dir, fmt.Sprintf("carpeta-con-nombre-largo-%02d", i), fmt.Sprintf("sub-%02d", j), "f.txt"), "x")
		}
		write(t, filepath.Join(dir, fmt.Sprintf("archivo-de-la-raiz-%02d.txt", i)), "x")
	}
	text := mapOf(t, dir)
	if len(text) > MaxMapBytes || !strings.Contains(text, "more folders") || !strings.Contains(text, "780 files in 780 folders") {
		t.Fatalf("mapa de %d bytes:\n%s", len(text), text)
	}
}

// El mapa de una carpeta de 20 000 archivos se calcula en menos de 2 s
// (TASK-052).
func TestFolderMap20000Files(t *testing.T) {
	if testing.Short() {
		t.Skip("crea 20 000 archivos")
	}
	dir := t.TempDir()
	for i := range 200 {
		sub := filepath.Join(dir, fmt.Sprintf("m%03d", i/20), fmt.Sprintf("d%03d", i))
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
		for j := range 100 {
			if err := os.WriteFile(filepath.Join(sub, fmt.Sprintf("f%03d.txt", j)), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	start := time.Now()
	text := mapOf(t, dir)
	took := time.Since(start)
	t.Logf("20 000 archivos: %s, %d bytes", took, len(text))
	if took > 2*time.Second {
		t.Errorf("el mapa tardó %s", took)
	}
	if !strings.Contains(text, "20000 files in 210 folders") || strings.Contains(text, "counts stopped early") {
		t.Errorf("conteos:\n%s", text)
	}
}

// En la carpeta personal el mapa no entra en las carpetas (avisos de
// permisos de macOS) ni muestra lo oculto.
func TestFolderMapHomeIsShallow(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, "Documents", "tesis", "cap1.pdf"), "x")
	write(t, filepath.Join(home, "Desktop", "foto.png"), "x")
	write(t, filepath.Join(home, ".ssh", "id_ed25519"), "x")
	write(t, filepath.Join(home, "Library", "x"), "x")
	write(t, filepath.Join(home, "notas.txt"), "x")
	w, err := New([]RootSpec{{Name: "p", Path: home}}, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	text, err := w.FolderMap(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "user's home folder") || !strings.Contains(text, "Desktop/, Documents/\n") || !strings.Contains(text, "Files at the top: 1") {
		t.Errorf("mapa de la carpeta personal:\n%s", text)
	}
	for _, bad := range []string{"tesis", ".ssh", "Library", "cap1"} {
		if strings.Contains(text, bad) {
			t.Errorf("incluye %q:\n%s", bad, text)
		}
	}
}

package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnchoredSecretPatterns(t *testing.T) {
	d, err := NewDenylist([]string{"/.*", "/Library", "!/.env.example"})
	if err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]bool{
		".ssh":                     true,
		".ssh/config":              true,
		".zsh_history":             true,
		".env.example":             false,
		"library/keychains/x":      true, // macOS ignora mayúsculas
		"code/.gitignore":          false,
		"code/app/.github/ci.yml":  false,
		"code/Library/readme.txt":  false,
		"Documents/notes/todo.txt": false,
	} {
		if got := d.Match(rel); got != want {
			t.Errorf("Match(%q) = %v, want %v", rel, got, want)
		}
	}
}

func TestCheckRoot(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	for _, d := range []string{"code/app", ".ssh", "Library/Keychains", ".config/gh", ".dotfiles", "Documents"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	home, _ = filepath.EvalSymlinks(home)
	base = filepath.Dir(home)
	other := t.TempDir()
	for dir, ok := range map[string]bool{
		home:                                     true,
		filepath.Join(home, "code/app"):          true,
		filepath.Join(home, "Documents"):         true,
		filepath.Join(home, ".dotfiles"):         true, // oculta pero elegida a propósito
		other:                                    true, // fuera de la personal
		filepath.Join(home, ".ssh"):              false,
		filepath.Join(home, "Library"):           false,
		filepath.Join(home, "Library/Keychains"): false,
		filepath.Join(home, ".config/gh"):        false,
		base:                                     false, // contiene la personal
		"/":                                      false,
		"relativo":                               false,
	} {
		err := CheckRoot(dir, home)
		if (err == nil) != ok {
			t.Errorf("CheckRoot(%s) = %v, want ok=%v", dir, err, ok)
		}
	}
}

// Con la carpeta personal como raíz se excluyen sus zonas sensibles; con otra
// raíz, las carpetas del mismo nombre más abajo siguen visibles.
func TestHomeRootHidesSensitiveAreas(t *testing.T) {
	home := t.TempDir()
	write(t, filepath.Join(home, ".ssh", "id_rsa"), "KEY\n")
	write(t, filepath.Join(home, ".config", "gh", "hosts.yml"), "oauth_token: KEY\n")
	write(t, filepath.Join(home, "Library", "Cookies", "c.txt"), "KEY\n")
	write(t, filepath.Join(home, "code", "app", "Library", "readme.txt"), "public KEY docs\n")
	write(t, filepath.Join(home, "code", "app", ".github", "ci.yml"), "name: KEY ci\n")

	w, err := New([]RootSpec{{Name: "p", Path: home}}, Options{Home: home})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	for _, p := range []string{".ssh/id_rsa", ".config/gh/hosts.yml", "Library/Cookies/c.txt"} {
		if _, err := w.ReadFile(ctx, ReadFileArgs{Path: p}); !IsDenied(err) {
			t.Errorf("read %s: %v", p, err)
		}
	}
	for _, p := range []string{"code/app/Library/readme.txt", "code/app/.github/ci.yml"} {
		if _, err := w.ReadFile(ctx, ReadFileArgs{Path: p}); err != nil {
			t.Errorf("read %s: %v", p, err)
		}
	}
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "KEY"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.Text, "KEY") != 2 || strings.Contains(out.Text, "oauth") || strings.Contains(out.Text, "Cookies") {
		t.Fatalf("search = %s", out.Text)
	}
	// Symlink dentro de un proyecto hacia la zona sensible: también se niega.
	symlink(t, "../../.ssh/id_rsa", filepath.Join(home, "code", "app", "key"))
	if _, err := w.ReadFile(ctx, ReadFileArgs{Path: "code/app/key"}); !IsDenied(err) {
		t.Errorf("symlink to ~/.ssh: %v", err)
	}

	// La misma carpeta como raíz cuando no es la personal: solo la lista
	// general (aquí .ssh sigue excluida, Library no).
	w2, err := New([]RootSpec{{Name: "p", Path: home}}, Options{Home: "-"})
	if err != nil {
		t.Fatal(err)
	}
	defer w2.Close()
	if _, err := w2.ReadFile(ctx, ReadFileArgs{Path: "Library/Cookies/c.txt"}); err != nil {
		t.Errorf("non-home root: %v", err)
	}
	if _, err := w2.ReadFile(ctx, ReadFileArgs{Path: ".ssh/id_rsa"}); !IsDenied(err) {
		t.Errorf("non-home root .ssh: %v", err)
	}
}

func TestSearchStopsAfterMaxDirs(t *testing.T) {
	root := t.TempDir()
	for i := range MaxSearchDirs + 10 {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("d%05d", i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	w, err := New([]RootSpec{{Name: "p", Path: root}}, Options{Home: "-"})
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	out, err := w.SearchFiles(ctx, SearchArgs{Query: "x"})
	if err != nil {
		t.Fatal(err)
	}
	if !out.Truncated || !strings.Contains(out.Text, fmt.Sprintf("visiting %d folders", MaxSearchDirs)) {
		t.Fatalf("search = %+v", out)
	}
	w.searchTime = 0
	out, _ = w.SearchFiles(ctx, SearchArgs{Query: "x"})
	if !out.Truncated || !strings.Contains(out.Text, "searching for") {
		t.Fatalf("search with no time = %+v", out)
	}
}

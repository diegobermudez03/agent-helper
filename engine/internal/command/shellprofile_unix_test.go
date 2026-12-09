//go:build unix

package command

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellChoice(t *testing.T) {
	if got := pickShell([]string{"SHELL=/bin/sh"}); got != "/bin/sh" {
		t.Errorf("SHELL=/bin/sh → %s", got)
	}
	// Una shell que no es POSIX (fish) o relativa no se usa.
	for _, s := range []string{"SHELL=/usr/local/bin/fish", "SHELL=zsh", ""} {
		if got := pickShell([]string{s}); got == "/usr/local/bin/fish" || got == "zsh" || !filepath.IsAbs(got) {
			t.Errorf("%q → %s", s, got)
		}
	}
}

// La shell real del usuario, con perfil (como la usa el motor).
func TestLoginZsh(t *testing.T) {
	if !isExec("/bin/zsh") {
		t.Skip("no zsh")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir() // perfil vacío: no lee el del equipo
	r, err := New(Config{Workdir: root, Home: home, OutputDir: filepath.Join(t.TempDir(), "o"), Shell: "/bin/zsh", Login: true,
		Env: []string{"PATH=/usr/bin:/bin", "HOME=" + home, "ZDOTDIR=" + home}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := r.Prepare(Args{Command: "cd d && echo $ZSH_NAME; [[ -o login ]] && echo login"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Run(context.Background(), p)
	if err != nil || !strings.Contains(out.Text, "zsh") || !strings.Contains(out.Text, "login") {
		t.Fatalf("%v %+v\n%s", err, p, out.Text)
	}
}

// PathFirst gana aunque el perfil reescriba el PATH (como path_helper en
// macOS), y una ruta con espacios y comillas no rompe el guion (ADR-0031).
func TestPathFirstAfterProfile(t *testing.T) {
	if !isExec("/bin/zsh") {
		t.Skip("no zsh")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	home := t.TempDir()
	write(t, filepath.Join(home, ".zprofile"), "PATH=/usr/bin:/bin; export PATH\n")
	bin := filepath.Join(t.TempDir(), "Application Support", "it's", "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "python3"), []byte("#!/bin/sh\necho bundled \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := New(Config{Workdir: root, Home: home, OutputDir: filepath.Join(t.TempDir(), "o"), Shell: "/bin/zsh", Login: true,
		Env: []string{"PATH=/opt/elsewhere:/usr/bin:/bin", "HOME=" + home, "ZDOTDIR=" + home}, PathFirst: []string{bin}})
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Prepare(Args{Command: `python3 -c x; echo "PATH=$PATH"`})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Run(context.Background(), p)
	if err != nil || !strings.Contains(out.Text, "bundled -c x") || !strings.Contains(out.Text, "PATH="+bin+":/usr/bin:/bin") {
		t.Fatalf("%v\n%s", err, out.Text)
	}
}

//go:build windows

package pyenv

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/shim"
)

// fakePyEnv convierte el binario de prueba en el Python de mentira: en
// Windows el guion de bin/ llama a python.exe, que tiene que ser un
// ejecutable de verdad (TASK-043).
const fakePyEnv = "AH_FAKE_PYTHON"

func TestMain(m *testing.M) {
	if os.Getenv(fakePyEnv) == "1" {
		fmt.Println("fakepy " + strings.Join(os.Args[1:], " "))
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// writeFakePython copia el binario de prueba: con fakePyEnv en el entorno
// imprime sus argumentos como lo haría el guion de shell de Unix.
func writeFakePython(path string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o700)
}

// fakePyEnvVars son las variables que necesita el Python de mentira.
func fakePyEnvVars() []string { return []string{fakePyEnv + "=1"} }

// shimPath es la ruta del guion name dentro de bin, con su extensión.
func shimPath(bin, name string) string { return filepath.Join(bin, shim.File(name)) }

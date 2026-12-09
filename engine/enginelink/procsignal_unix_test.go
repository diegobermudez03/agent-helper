//go:build unix

package enginelink

import (
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// termProc pide al proceso que termine; procAlive dice si sigue vivo.
func termProc(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }

func procAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// gracefulTerm: termProc pide al proceso que termine y le da tiempo a
// limpiar (en Windows no hay forma de pedirlo).
const gracefulTerm = true

// countServing cuenta los agentd que sirven dir.
func countServing(t *testing.T, dir string) int {
	t.Helper()
	out, _ := exec.Command("pgrep", "-f", "agentd serve --dir "+dir).Output()
	return len(strings.Fields(string(out)))
}

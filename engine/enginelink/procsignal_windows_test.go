//go:build windows

package enginelink

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// termProc termina el proceso (Windows no tiene SIGTERM); procAlive dice si
// sigue vivo.
func termProc(pid int) error {
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}

func procAlive(pid int) bool {
	const processQueryLimitedInformation = 0x1000
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	var code uint32
	if err := syscall.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	return code == 259 // STILL_ACTIVE
}

// gracefulTerm: en Windows no hay forma de pedirle al proceso que termine,
// así que muere de golpe y deja el socket (lo borra el motor siguiente).
const gracefulTerm = false

// countServing cuenta los agentd que sirven dir.
func countServing(t *testing.T, dir string) int {
	t.Helper()
	ps := `Get-CimInstance Win32_Process -Filter "Name='` + AgentdName + `'" | ForEach-Object { $_.CommandLine }`
	out, err := exec.Command("powershell.exe", "-NoLogo", "-NonInteractive", "-NoProfile", "-Command", ps).Output()
	if err != nil {
		t.Fatalf("listar procesos: %v", err)
	}
	n := 0
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "serve") && strings.Contains(line, dir) {
			n++
		}
	}
	return n
}

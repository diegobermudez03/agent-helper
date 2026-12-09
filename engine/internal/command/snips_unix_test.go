//go:build unix

package command

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// defaultShell es la shell con la que corren las pruebas: sh sin perfil, para
// no depender de la del equipo.
const defaultShell = "/bin/sh"

// snips son los trozos de guion que cada shell escribe distinto (TASK-043).
var snips = shellSnips{
	True: "true",
	Pwd:  "pwd",
	CdPwd: func(dir string) string {
		return "cd " + dir + " && pwd"
	},
	Env:       "env",
	ReadStdin: `read x; echo "got=[$x] status=$?"`,
	TopWords: func(data, out string) string {
		return "sort " + data + " | uniq -c | sort -rn | head -1 > " + out +
			" && cat " + out + "; echo to-stderr >&2; exit 3"
	},
	Lines: func(n int) string {
		return fmt.Sprintf(`i=1; while [ $i -le %d ]; do echo "line $i"; i=$((i+1)); done`, n)
	},
	LinesThenFail: func(n int) string {
		return fmt.Sprintf(`i=1; while [ $i -le %d ]; do echo "line $i"; i=$((i+1)); done; echo boom >&2; exit 1`, n)
	},
	TwoLines: `printf 'a\nb\n'`,
	LongLine: `printf 'é%.0s' $(seq 1 3000); echo; printf 'no newline at end'`,
	Echo:     func(s string) string { return "echo " + s },
	// El hijo ignora SIGINT: hace falta el SIGKILL del grupo.
	SpawnThenWait: func(pidFile string) string {
		return `trap '' INT; (trap '' INT; sleep 300) & echo $! > ` + pidFile + `; echo started; wait`
	},
	EchoSpawnWait: func(pidFile string) string {
		return `echo partial; sleep 300 & echo $! > ` + pidFile + `; wait`
	},
	SpawnThenExit: func(pidFile string) string {
		return `sleep 300 & echo $! > ` + pidFile + `; echo done`
	},
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// waitGone espera a que el proceso desaparezca (puede quedar zombi unos ms
// hasta que launchd/init lo recoja).
func waitGone(t *testing.T, pid int) {
	t.Helper()
	for range 100 {
		if !alive(pid) {
			return
		}
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
		if strings.HasPrefix(strings.TrimSpace(string(out)), "Z") {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("process %d is still alive", pid)
}

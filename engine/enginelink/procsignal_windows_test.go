//go:build windows

package enginelink

import (
	"os"
	"syscall"
)

// termProc termina el proceso (Windows no tiene SIGTERM); procAlive dice si
// sigue vivo. La adaptación real de Windows llega con TASK-043 a TASK-045.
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

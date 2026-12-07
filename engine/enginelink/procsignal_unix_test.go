//go:build unix

package enginelink

import "syscall"

// termProc pide al proceso que termine; procAlive dice si sigue vivo.
func termProc(pid int) error { return syscall.Kill(pid, syscall.SIGTERM) }

func procAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }

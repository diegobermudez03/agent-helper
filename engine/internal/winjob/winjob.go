//go:build windows

// Package winjob agrupa un proceso y todo lo que lance en un Job Object de
// Windows, el equivalente del grupo de procesos de Unix (ADR-0052): al
// terminar el trabajo mueren también sus hijos y sus nietos.
//
// El trabajo se marca con JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE: si el motor
// muere de golpe, Windows cierra sus descriptores y mata lo que quedara
// corriendo. Por eso en Windows un comando en segundo plano no sobrevive al
// motor (en Unix sí, y el motor siguiente lo mata al arrancar).
//
// El trabajo se asigna justo después de arrancar el proceso: Go no deja
// pasar un trabajo a CreateProcess. Un nieto creado en ese instante se
// escaparía; en la práctica el proceso líder (PowerShell) tarda mucho más en
// ejecutar nada.
package winjob

import (
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// jobs guarda el trabajo de cada comando vivo.
var jobs sync.Map // *exec.Cmd -> windows.Handle

// Prepare marca el proceso antes de arrancarlo: sin ventana de consola y en
// su propio grupo (lo que permitiría un Ctrl-Break si el motor tuviera
// consola; no la tiene, ver ADR-0052).
func Prepare(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NEW_PROCESS_GROUP
	cmd.SysProcAttr.HideWindow = true
}

// Assign crea el trabajo y mete en él al proceso recién arrancado. Un error
// no es fatal: sin trabajo solo se puede matar al líder.
func Assign(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		windows.CloseHandle(job)
		return
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		windows.CloseHandle(job)
		return
	}
	jobs.Store(cmd, job)
}

// Kill mata el trabajo entero y suelta su descriptor. Si no hubo trabajo,
// mata al menos al líder, para que Wait vuelva.
func Kill(cmd *exec.Cmd) {
	if v, ok := jobs.LoadAndDelete(cmd); ok {
		job := v.(windows.Handle)
		windows.TerminateJobObject(job, 1)
		windows.CloseHandle(job)
	}
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

// StartTime es la hora de creación del proceso en nanosegundos, para
// distinguir un pid reutilizado por otro programa.
func StartTime(pid int) (int64, bool) {
	if pid <= 0 {
		return 0, false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(h)
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return 0, false
	}
	return creation.Nanoseconds(), true
}

// KillOrphan mata un proceso que dejó vivo un motor anterior, comprobando
// antes que el pid sigue siendo el mismo proceso. En Windows casi nunca hay
// nada que matar (ver arriba): queda como red de seguridad. Dice si mató
// algo.
func KillOrphan(pid int, start int64) bool {
	if pid <= 0 {
		return false
	}
	if now, ok := StartTime(pid); !ok || (start != 0 && now != start) {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1) == nil
}

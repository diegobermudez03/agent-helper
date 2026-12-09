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

// KillOrphan mata un proceso que dejó vivo un motor anterior y todo lo que
// cuelgue de él, comprobando antes que el pid sigue siendo el mismo proceso.
//
// Normalmente no hay nada que matar: al morir el motor, Windows cierra el
// descriptor de su Job Object y mata a los suyos. Queda para el caso en que
// no se pudiera crear el trabajo. Dice si mató algo.
func KillOrphan(pid int, start int64) bool {
	if pid <= 0 {
		return false
	}
	now, ok := StartTime(pid)
	if !ok || (start != 0 && now != start) {
		return false
	}
	// Los descendientes primero: si muriera antes el líder, su pid podría
	// reutilizarse y el árbol quedaría sin dueño.
	for _, child := range descendants(pid, now) {
		terminate(child)
	}
	return terminate(pid)
}

func terminate(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	return windows.TerminateProcess(h, 1) == nil
}

// descendants lista los procesos que cuelgan de pid. Solo cuenta un hijo
// creado después que su padre: Windows reutiliza los pid y un proceso sin
// relación podría heredar el número del padre.
func descendants(pid int, start int64) []int {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)
	children := map[int][]int{}
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ParentProcessID != 0 && e.ProcessID != e.ParentProcessID {
			children[int(e.ParentProcessID)] = append(children[int(e.ParentProcessID)], int(e.ProcessID))
		}
	}
	var out []int
	var walk func(parent int, parentStart int64)
	walk = func(parent int, parentStart int64) {
		for _, c := range children[parent] {
			cs, ok := StartTime(c)
			if !ok || cs < parentStart {
				continue
			}
			out = append(out, c)
			walk(c, cs)
		}
	}
	walk(pid, start)
	// De las hojas hacia la raíz.
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

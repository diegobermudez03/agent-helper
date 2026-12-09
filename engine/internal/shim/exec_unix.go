//go:build !windows

package shim

import "os/exec"

// Command prepara la ejecución de name con args. Fuera de Windows no hay
// nada especial que hacer.
func Command(name string, args ...string) *exec.Cmd { return exec.Command(name, args...) }

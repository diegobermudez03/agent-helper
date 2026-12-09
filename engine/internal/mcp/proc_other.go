//go:build !unix && !windows

package mcp

import "os/exec"

func newProcessGroup(*exec.Cmd) {}

func afterStart(*exec.Cmd) {}

func terminateGroup(cmd *exec.Cmd) { killGroup(cmd) }

func killGroup(cmd *exec.Cmd) {
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

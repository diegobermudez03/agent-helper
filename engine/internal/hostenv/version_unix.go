//go:build !windows

package hostenv

import (
	"os/exec"
	"strings"
)

func osVersion(goos string) string {
	if goos != "darwin" {
		return ""
	}
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

//go:build windows

package hostenv

import (
	"os/exec"
	"regexp"
)

var verRe = regexp.MustCompile(`\d+\.\d+\.\d+(\.\d+)?`)

func osVersion(string) string {
	out, err := exec.Command("cmd", "/c", "ver").Output()
	if err != nil {
		return ""
	}
	return verRe.FindString(string(out))
}

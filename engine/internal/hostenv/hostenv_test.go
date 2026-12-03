package hostenv

import (
	"errors"
	"strings"
	"testing"
)

func probe(goos string, have map[string]string, devTools bool) Probe {
	return Probe{
		GOOS:    goos,
		Version: func() string { return "15.1" },
		LookPath: func(n string) (string, error) {
			if p, ok := have[n]; ok {
				return p, nil
			}
			return "", errors.New("not found")
		},
		DevTools: func() bool { return devTools },
		Shell:    "zsh",
	}
}

func TestDetectMacOS(t *testing.T) {
	info := Detect(probe("darwin", map[string]string{
		"git": "/usr/bin/git", "node": "/opt/homebrew/bin/node", "curl": "/usr/bin/curl",
		"python3": "/usr/bin/python3", "sips": "/usr/bin/sips", "textutil": "/usr/bin/textutil",
	}, false))
	text := info.Describe()
	for _, want := range []string{"macOS 15.1", "run_command uses zsh", "node", "sips", "textutil", "curl"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in %q", want, text)
		}
	}
	// Sin herramientas de desarrollo, git y python3 de /usr/bin no cuentan.
	avail := strings.SplitN(text, "Not installed", 2)
	if strings.Contains(avail[0], "python3") || strings.Contains(avail[0], "git") {
		t.Errorf("stubs counted as present: %q", text)
	}
	if strings.Contains(text, "powershell") {
		t.Errorf("windows-only tool listed on macOS: %q", text)
	}
}

func TestDetectMacOSWithDevTools(t *testing.T) {
	info := Detect(probe("darwin", map[string]string{"python3": "/usr/bin/python3", "git": "/usr/bin/git"}, true))
	if !has(info.Present, "python3") || !has(info.Present, "git") {
		t.Errorf("present = %v", info.Present)
	}
}

func TestDetectWindows(t *testing.T) {
	p := probe("windows", map[string]string{"git": `C:\Git\git.exe`, "powershell": `C:\Windows\powershell.exe`}, false)
	p.Shell = "bash.exe"
	info := Detect(p)
	if info.OS != "Windows" || !has(info.Present, "powershell") || !has(info.Present, "git") {
		t.Errorf("info = %+v", info)
	}
	if has(info.Present, "sips") || has(info.Absent, "sips") || has(info.Absent, "textutil") {
		t.Errorf("macOS-only tools listed on Windows: %+v", info)
	}
}

func TestDescribeHasNoPaths(t *testing.T) {
	p := probe("darwin", map[string]string{"git": "/Users/someone/bin/git"}, true)
	p.Shell = "/Users/someone/bin/zsh"
	text := Detect(p).Describe()
	if strings.Contains(text, "/") || strings.Contains(text, "someone") {
		t.Errorf("path leaked: %q", text)
	}
}

func TestSystemProbeDoesNotPanic(t *testing.T) {
	if Detect(SystemProbe("/bin/sh")).OS == "" {
		t.Error("empty OS")
	}
}

func has(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

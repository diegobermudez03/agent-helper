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

// Con el Python incluido, python3 se describe con él (nunca como ausente
// ni como el del sistema) en sus tres estados.
func TestDescribeBundledPython(t *testing.T) {
	libs := []string{"openpyxl", "python-docx"}
	for _, c := range []struct {
		b    Bundled
		want []string
	}{
		{Bundled{Usable: true, Version: "3.13.9", Libraries: libs}, []string{"python3 and python run Python 3.13.9 included", "openpyxl, python-docx", "pip install", "uvx"}},
		{Bundled{Preparing: true, Libraries: libs}, []string{"still being installed", "openpyxl, python-docx"}},
		{Bundled{Error: "no internet connection while downloading Python", Libraries: libs}, []string{"could not be installed (no internet connection while downloading Python)", "Repair"}},
	} {
		info := Detect(probe("darwin", map[string]string{"python3": "/usr/bin/python3"}, false))
		b := c.b
		info.Bundled = &b
		text := info.Describe()
		for _, w := range c.want {
			if !strings.Contains(text, w) {
				t.Errorf("%+v: missing %q in %q", c.b, w, text)
			}
		}
		if strings.Contains(text, "Not installed (do not try them): python3") || strings.Contains(text, ", python3") {
			t.Errorf("python3 listed as a system tool: %q", text)
		}
		if strings.Contains(text, "/") {
			t.Errorf("path in %q", text)
		}
	}
}

// Con el Node incluido, node se describe con él (nunca como ausente ni como
// el del sistema) en sus tres estados; sin él, sigue la detección.
func TestDescribeBundledNode(t *testing.T) {
	for _, c := range []struct {
		n    BundledNode
		want []string
	}{
		{BundledNode{Usable: true, Version: "26.14.0"}, []string{"node, npm and npx run Node.js 26.14.0 included", "npx -y <package>"}},
		{BundledNode{Preparing: true}, []string{"still being installed"}},
		{BundledNode{Error: "no internet connection while downloading Node.js"}, []string{"could not be installed (no internet connection while downloading Node.js)", "Repair under Node.js"}},
	} {
		for _, system := range []map[string]string{{}, {"node": "/opt/homebrew/bin/node"}} {
			info := Detect(probe("darwin", system, true))
			n := c.n
			info.Node = &n
			text := info.Describe()
			for _, w := range c.want {
				if !strings.Contains(text, w) {
					t.Errorf("%+v: missing %q in %q", c.n, w, text)
				}
			}
			for _, line := range strings.Split(text, "\n") {
				if (strings.HasPrefix(line, "Available:") || strings.HasPrefix(line, "Not installed")) && strings.Contains(line, "node") {
					t.Errorf("node listed as a system tool: %q", line)
				}
			}
			if strings.Contains(text, "/") {
				t.Errorf("path in %q", text)
			}
		}
	}
	if text := Detect(probe("darwin", map[string]string{}, true)).Describe(); !strings.Contains(text, "node") {
		t.Errorf("without the bundled Node, node must be listed as absent: %q", text)
	}
}

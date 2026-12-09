package enginelink

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// launchers son los lanzadores que se prueban: el de la plataforma y el
// directo, que queda como respaldo sin sesión gráfica.
// La integración continua (AGENTD_CI=1) no tiene sesión gráfica de launchd:
// ahí solo se prueba el directo. La batería local sigue probando los dos.
var launchers = func() []string {
	if os.Getenv("AGENTD_CI") != "" {
		return []string{"direct"}
	}
	return []string{"", "direct"}
}()

func unloadJob(dir string) {
	_ = exec.Command(launchctl, "bootout", "gui/"+strconv.Itoa(os.Getuid())+"/"+JobLabel(dir)).Run()
}

// checkLaunched comprueba que el motor de launchd no es hijo del cliente (no
// hereda su marca de cuarentena) y que el directo sí lo es.
func checkLaunched(t *testing.T, launcher string, s Status) {
	t.Helper()
	out, err := exec.Command("ps", "-o", "ppid=", "-p", strconv.Itoa(s.PID)).Output()
	if err != nil {
		t.Fatalf("ps: %v", err)
	}
	ppid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	switch launcher {
	case "":
		if s.Via != "launchd" || ppid != 1 {
			t.Errorf("launchd: via %q, parent %d (want launchd, 1)", s.Via, ppid)
		}
	case "direct":
		if s.Via != "direct" || ppid != os.Getpid() {
			t.Errorf("direct: via %q, parent %d (want direct, %d)", s.Via, ppid, os.Getpid())
		}
	}
}

func TestPlistIsValid(t *testing.T) {
	dir := t.TempDir()
	body := plist(JobLabel(dir), []string{"/a b/agentd", "serve", "--dir", "/x & <y>"}, []string{"HOME=/h\"q", "EMPTY=", "A=b=c"}, "/l/agentd.log")
	p := filepath.Join(dir, "x.plist")
	if err := os.WriteFile(p, body, 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("plutil", "-lint", p).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %v %s\n%s", err, out, body)
	}
	out, err := exec.Command("plutil", "-extract", "EnvironmentVariables.A", "raw", p).Output()
	if err != nil || strings.TrimSpace(string(out)) != "b=c" {
		t.Errorf("A = %q %v", out, err)
	}
	out, err = exec.Command("plutil", "-extract", "ProgramArguments.3", "raw", p).Output()
	if err != nil || strings.TrimSpace(string(out)) != "/x & <y>" {
		t.Errorf("arg = %q %v", out, err)
	}
}

func TestParseList(t *testing.T) {
	m := parseList("PID\tStatus\tLabel\n123\t0\t" + LabelPrefix + "a\n-\t5\t" + LabelPrefix + "b\n-\t-9\t" + LabelPrefix + "c\n9\t0\tcom.apple.x\n")
	if len(m) != 3 || m[LabelPrefix+"a"].pid != 123 || m[LabelPrefix+"b"] != (jobEntry{0, 5}) || m[LabelPrefix+"c"].status != -9 {
		t.Errorf("%+v", m)
	}
}

// Un motor que falla al arrancar bajo launchd da un error con el código, no
// una espera hasta el plazo.
func TestLaunchdReportsCrash(t *testing.T) {
	if os.Getenv("AGENTD_CI") != "" {
		t.Skip("AGENTD_CI: no launchd session in CI")
	}
	dir := engineDir(t)
	bad := filepath.Join(t.TempDir(), AgentdName)
	if err := os.WriteFile(bad, []byte("#!/bin/sh\necho boom >&2\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now()
	_, _, err := Connect(ctx, Config{Dir: dir, Agentd: bad, StartTimeout: 15 * time.Second})
	if err == nil || !strings.Contains(err.Error(), "exit status 3") || time.Since(start) > 10*time.Second {
		t.Fatalf("err = %v after %s", err, time.Since(start))
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "agentd.log")); !strings.Contains(string(log), "boom") {
		t.Errorf("log = %q", log)
	}
}

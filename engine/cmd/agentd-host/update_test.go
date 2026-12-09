package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// buildVersion compila agentd (y el host si host) con la versión dada y lo
// deja en bin como lo haría una instalación nueva: archivo nuevo en el mismo
// lugar (rename), sin tocar el que ya corre.
func buildVersion(t *testing.T, bin, ver string, host bool) {
	t.Helper()
	pkgs := []string{"./cmd/agentd"}
	if host {
		pkgs = append(pkgs, "./cmd/agentd-host")
	}
	tmp := t.TempDir()
	ld := "-X github.com/diegobermudez03/agent-helper/engine/internal/version.Engine=" + ver +
		" -X github.com/diegobermudez03/agent-helper/engine/internal/version.Extension=0.99.0"
	args := append([]string{"build", "-ldflags", ld, "-o", tmp + "/"}, pkgs...)
	cmd := exec.Command("go", args...)
	cmd.Dir = "../.."
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s: %v\n%s", ver, err, out)
	}
	for _, name := range []string{enginelink.AgentdName, "agentd-host" + exeSuffix} {
		if name == "agentd-host"+exeSuffix && !host {
			continue
		}
		dst := filepath.Join(bin, name)
		// Windows no deja reemplazar un ejecutable en marcha, pero sí
		// apartarlo: se mueve el viejo y se pone el nuevo en su sitio
		// (el instalador hará lo mismo, ADR-0052).
		if _, err := os.Stat(dst); err == nil {
			old := dst + ".old" + strconv.FormatInt(time.Now().UnixNano(), 36)
			if err := os.Rename(dst, old); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Remove(old) })
		}
		if err := os.Rename(filepath.Join(tmp, name), dst); err != nil {
			t.Fatal(err)
		}
	}
}

func helloVia(t *testing.T, bin, dir string) (*hostProc, nmhost.HelloResult) {
	t.Helper()
	h := startHost(t, bin, dir)
	var hello nmhost.HelloResult
	if e := h.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion, Client: "test-ext/1"}, &hello); e != nil {
		t.Fatalf("hello: %v", e)
	}
	return h, hello
}

func alive(pid int) bool { return procAlive(pid) }

// TASK-041: un motor viejo vivo y un binario nuevo instalado. Sin tareas en
// marcha, el siguiente contacto lo reinicia; con una tarea, espera a que
// termine.
func TestHostRestartsOutdatedEngine(t *testing.T) {
	bin := t.TempDir()
	buildVersion(t, bin, "1.0.0", true)
	base, err := tmpdir.Make("nmhu")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	dir := filepath.Join(base, "engine")
	// El motor corre como trabajo de launchd: al terminar se descarga, si no
	// queda registrado con un binario que ya no existe.
	t.Cleanup(func() { enginelink.UnloadJob(dir) })
	project := filepath.Join(base, "proj")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AGENTD_KEYRING", "memory")
	t.Setenv("AGENTD_TRASH", "off")
	// Carpeta personal falsa: en Windows la temporal cuelga de AppData, que
	// el motor rechaza con razón como carpeta de trabajo (TASK-043).
	t.Setenv("AGENTD_HOME", base)
	var pids []int
	t.Cleanup(func() {
		for _, pid := range pids {
			termProc(pid)
		}
	})

	h1, hello := helloVia(t, bin, dir)
	if hello.Engine != "1.0.0" || hello.Installed != "1.0.0" || hello.Extension != "0.99.0" || hello.UpdatePending || hello.Restarted {
		t.Fatalf("first hello = %+v", hello)
	}
	old := hello.PID
	pids = append(pids, old)
	// Chrome no puede pedir el cierre del motor.
	if e := h1.call(api.MethodEngineShutdown, nil, nil); e == nil || e.Code != nmhost.CodeNotAllowed {
		t.Fatalf("engine.shutdown through the host: %v", e)
	}
	h1.close()

	// 1. Sin tareas: se instala 1.0.1 y el siguiente host lo reinicia.
	buildVersion(t, bin, "1.0.1", true)
	if !alive(old) {
		t.Fatal("the old engine died before the next contact")
	}
	h2, hello := helloVia(t, bin, dir)
	if hello.Engine != "1.0.1" || hello.PID == old || !hello.Restarted || hello.UpdatePending {
		t.Fatalf("hello after update = %+v", hello)
	}
	pids = append(pids, hello.PID)
	waitGone(t, old)
	cur := hello.PID

	// 2. Con una tarea esperando al chat: se instala 1.0.2 y el motor espera.
	var c api.ChatDetail
	if e := h2.call(api.MethodChatsCreate, api.CreateChatParams{Workdir: project, Title: "t", Provider: "assisted:chatgpt"}, &c); e != nil {
		t.Fatal(e)
	}
	var r api.Run
	if e := h2.call(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "di hola"}, &r); e != nil {
		t.Fatal(e)
	}
	waitRun(t, h2, r.ID, api.RunAwaitingReply)
	h2.close()

	buildVersion(t, bin, "1.0.2", false) // solo el motor: el host sigue en 1.0.1
	h3, hello := helloVia(t, bin, dir)
	if hello.Engine != "1.0.1" || hello.PID != cur || !hello.UpdatePending || hello.Installed != "1.0.2" {
		t.Fatalf("hello during a task = %+v", hello)
	}
	var info nmhost.HelloResult
	if e := h3.call(nmhost.MethodInfo, nil, &info); e != nil || !info.UpdatePending || info.PID != cur {
		t.Fatalf("host.info during a task = %+v, %v", info, e)
	}
	time.Sleep(6 * time.Second) // más que la revisión del cierre pendiente
	if !alive(cur) {
		t.Fatal("the engine stopped in the middle of a task")
	}

	// Al terminar la tarea, el motor se cierra solo y el host lanza 1.0.2.
	if e := h3.call(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil); e != nil {
		t.Fatal(e)
	}
	waitGone(t, cur)
	deadline := time.Now().Add(20 * time.Second)
	for {
		info = nmhost.HelloResult{}
		e := h3.call(nmhost.MethodInfo, nil, &info)
		if e == nil && info.Engine == "1.0.2" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("host.info after the task = %+v, %v", info, e)
		}
		time.Sleep(100 * time.Millisecond)
	}
	pids = append(pids, info.PID)
	if info.UpdatePending || info.PID == cur {
		t.Errorf("info = %+v", info)
	}
	// La tarea cancelada sigue en la base del motor nuevo.
	var d api.RunDetail
	if e := h3.call(api.MethodRunsGet, api.RunParams{RunID: r.ID}, &d); e != nil || d.Run.State != api.RunCancelled {
		t.Errorf("run after restart = %+v, %v", d.Run, e)
	}
	h3.close()

	logb, _ := os.ReadFile(filepath.Join(dir, LogName))
	for _, want := range []string{"stopped for the installed 1.0.1", "will stop for the installed 1.0.2"} {
		if !strings.Contains(string(logb), want) {
			t.Errorf("host log lacks %q:\n%s", want, logb)
		}
	}
}

func waitGone(t *testing.T, pid int) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for alive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("engine %d is still running", pid)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func waitRun(t *testing.T, h *hostProc, id, state string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var d api.RunDetail
		if e := h.call(api.MethodRunsGet, api.RunParams{RunID: id}, &d); e == nil && d.Run.State == state {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("run %s did not reach %s", id, state)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

package main

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/internal/nmhost"
	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// build compila agentd y agentd-host en la misma carpeta, como quedan
// instalados: el host encuentra el motor junto a su ejecutable.
func build(t *testing.T) string {
	t.Helper()
	bin := t.TempDir()
	for _, pkg := range []string{"./cmd/agentd", "./cmd/agentd-host"} {
		cmd := exec.Command("go", "build", "-o", bin+"/", pkg)
		cmd.Dir = "../.."
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", pkg, err, out)
		}
	}
	return bin
}

type hostProc struct {
	t   *testing.T
	cmd *exec.Cmd
	in  io.WriteCloser
	out io.Reader
	id  uint64
}

func startHost(t *testing.T, bin, dir string) *hostProc {
	t.Helper()
	cmd := exec.Command(filepath.Join(bin, "agentd-host"), "chrome-extension://abcdefghijklmnopabcdefghijklmnop/")
	cmd.Env = append(os.Environ(), "AGENT_HELPER_DIR="+dir, "AGENTD_PATH=")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return &hostProc{t: t, cmd: cmd, in: in, out: out}
}

func (h *hostProc) call(method string, params any, out any) *ipc.Error {
	h.t.Helper()
	h.id++
	b, _ := json.Marshal(map[string]any{"id": h.id, "method": method, "params": params})
	if err := nmhost.WriteMessage(h.in, b); err != nil {
		h.t.Fatal(err)
	}
	raw, err := nmhost.ReadMessage(h.out, nmhost.MaxToChrome)
	if err != nil {
		h.t.Fatalf("%s: %v", method, err)
	}
	var r ipc.Response
	if err := json.Unmarshal(raw, &r); err != nil || r.ID != h.id {
		h.t.Fatalf("%s: response %s (%v)", method, raw, err)
	}
	if r.Error == nil && out != nil {
		if err := json.Unmarshal(r.Result, out); err != nil {
			h.t.Fatal(err)
		}
	}
	return r.Error
}

// close cierra stdin como Chrome al cerrar el puerto y espera la salida.
func (h *hostProc) close() {
	h.t.Helper()
	h.in.Close()
	done := make(chan error, 1)
	go func() { done <- h.cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			h.t.Errorf("host exit: %v", err)
		}
	case <-time.After(5 * time.Second):
		h.t.Error("host did not exit after stdin closed")
	}
}

func TestHostLaunchesEngineAndSurvivesChrome(t *testing.T) {
	bin := build(t)
	base, err := tmpdir.Make("nmhi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	dir := filepath.Join(base, "engine")
	// El motor corre como trabajo de launchd: al terminar se descarga, si no
	// queda registrado con un binario que ya no existe.
	t.Cleanup(func() { enginelink.UnloadJob(dir) })
	picker := writeFixedPicker(t, base)
	t.Setenv(PickerEnv, picker)

	h1 := startHost(t, bin, dir)
	var hello nmhost.HelloResult
	if e := h1.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion, Client: "test-ext/1"}, &hello); e != nil {
		t.Fatalf("hello: %v", e)
	}
	if !hello.Launched || hello.PID <= 0 || hello.Protocol != ipc.ProtocolVersion {
		t.Fatalf("hello = %+v", hello)
	}
	pid := hello.PID
	t.Cleanup(func() {
		termProc(pid)
		for i := 0; i < 200 && procAlive(pid); i++ {
			time.Sleep(25 * time.Millisecond)
		}
	})
	if e := h1.call("ping", nil, nil); e != nil {
		t.Fatalf("ping: %v", e)
	}
	// Un método real del motor a través del host.
	var providers json.RawMessage
	if e := h1.call("providers.list", nil, &providers); e != nil || !strings.Contains(string(providers), "assisted:chatgpt") {
		t.Errorf("providers.list = %s, %v", providers, e)
	}
	// El diálogo de carpetas lo atiende el host.
	var picked nmhost.PickFolderResult
	if e := h1.call(nmhost.MethodPickFolder, nmhost.PickFolderParams{Prompt: "x"}, &picked); e != nil || picked.Path != base {
		t.Errorf("pick_folder = %+v, %v", picked, e)
	}
	// host.open_path pregunta al motor real por los archivos de la tarea: una
	// tarea que no existe no abre nada (TASK-064).
	if e := h1.call(nmhost.MethodOpenPath, nmhost.OpenPathParams{RunID: "run_nope", Path: picker}, nil); e == nil || e.Code != "not_found" {
		t.Errorf("open_path of an unknown task: %+v", e)
	}
	if e := h1.call(nmhost.MethodOpenPath, map[string]string{"path": picker}, nil); e == nil || e.Code != ipc.CodeBadRequest {
		t.Errorf("open_path without a task: %+v", e)
	}
	h1.close()

	// El motor sigue vivo tras cerrarse el host, y otro host lo reutiliza.
	if !procAlive(pid) {
		t.Fatalf("engine %d died with the host", pid)
	}
	h2 := startHost(t, bin, dir)
	var hello2 nmhost.HelloResult
	if e := h2.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion, Client: "test-ext/1"}, &hello2); e != nil {
		t.Fatalf("second hello: %v", e)
	}
	if hello2.Launched || hello2.PID != pid {
		t.Errorf("second hello = %+v, want reuse of %d", hello2, pid)
	}
	h2.close()

	// El registro del host queda en el directorio del motor, no en stdout.
	logb, err := os.ReadFile(filepath.Join(dir, LogName))
	if err != nil || !strings.Contains(string(logb), "chrome-extension://abcdefghijklmnopabcdefghijklmnop/") {
		t.Errorf("host log: %v\n%s", err, logb)
	}
	// Windows no tiene bits de permiso: el registro lo protege la lista de
	// control de acceso de la carpeta del motor (ADR-0052).
	if info, err := os.Stat(filepath.Join(dir, LogName)); err == nil && runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("host log mode %v", info.Mode().Perm())
	}
}

func TestVersionFlag(t *testing.T) {
	bin := build(t)
	out, err := exec.Command(filepath.Join(bin, "agentd-host"), "--version").Output()
	if err != nil || !strings.Contains(string(out), nmhost.HostName) {
		t.Errorf("--version: %v %s", err, out)
	}
}

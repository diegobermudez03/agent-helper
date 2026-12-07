package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
)

// Sin tareas en marcha, engine.shutdown cierra el motor enseguida.
func TestShutdownIdle(t *testing.T) {
	var stopped atomic.Int32
	h := newHarnessWith(t, 0, func(c *Config) { c.Shutdown = func() { stopped.Add(1) } })
	var res api.EngineShutdownResult
	h.must(api.MethodEngineShutdown, api.EngineShutdownParams{Version: "9.9.9"}, &res)
	if !res.Stopping || res.Pending {
		t.Fatalf("result = %+v", res)
	}
	waitFor(t, func() bool { return stopped.Load() == 1 })
}

// Con una tarea esperando al chat, el cierre queda pendiente hasta que
// termina; una que espera desde hace más de BusyWithin no lo frena.
func TestShutdownWaitsForTask(t *testing.T) {
	var stopped atomic.Int32
	h := newHarnessWith(t, 0, func(c *Config) {
		c.Shutdown = func() { stopped.Add(1) }
		c.DrainEvery = 20 * time.Millisecond
	})
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, "crea notes.txt")
	h.waitState(r.ID, api.RunAwaitingReply)

	var res api.EngineShutdownResult
	h.must(api.MethodEngineShutdown, api.EngineShutdownParams{Version: "9.9.9"}, &res)
	if res.Stopping || !res.Pending {
		t.Fatalf("result = %+v", res)
	}
	var rep api.SupportReport
	h.must(api.MethodSupportReport, nil, &rep)
	if !rep.RestartPending {
		t.Errorf("report does not show the pending restart: %+v", rep)
	}
	// Pedirlo otra vez no lanza otra espera.
	h.must(api.MethodEngineShutdown, api.EngineShutdownParams{Version: "9.9.9"}, &res)
	time.Sleep(100 * time.Millisecond)
	if stopped.Load() != 0 {
		t.Fatal("the engine stopped during a task")
	}

	h.must(api.MethodRunsCancel, api.RunParams{RunID: r.ID}, nil)
	waitFor(t, func() bool { return stopped.Load() == 1 })
	time.Sleep(100 * time.Millisecond)
	if n := stopped.Load(); n != 1 {
		t.Fatalf("shutdown called %d times", n)
	}

	// Una tarea olvidada (sin cambios desde hace más que BusyWithin) no cuenta.
	h2 := newHarnessWith(t, 0, func(c *Config) { c.Shutdown = func() {}; c.BusyWithin = time.Nanosecond })
	_, c2 := h2.chat("assisted:chatgpt")
	r2 := h2.startRun(c2.ID, "crea notes.txt")
	h2.waitState(r2.ID, api.RunAwaitingReply)
	h2.must(api.MethodEngineShutdown, api.EngineShutdownParams{}, &res)
	if !res.Stopping {
		t.Fatalf("stale task blocked the restart: %+v", res)
	}
}

func TestShutdownUnsupported(t *testing.T) {
	h := newHarness(t, 0)
	if err := h.call(api.MethodEngineShutdown, api.EngineShutdownParams{}, nil); err == nil || !strings.Contains(err.Error(), "cannot be restarted") {
		t.Fatalf("err = %v", err)
	}
}

// El informe no lleva rutas de la carpeta personal, texto de mensajes ni
// valores de secretos, aunque estén en los registros.
func TestSupportReportPrivacy(t *testing.T) {
	const (
		goal   = "resume el extracto del banco de mi tía Rosa"
		secret = "valor-secreto-del-conector-123"
		envVal = "cuenta-personal-456"
		name   = "Banco de Rosa"
	)
	var logs []string
	h := newHarnessWith(t, 0, func(c *Config) {
		dir := c.DataDir
		logs = []string{filepath.Join(dir, "agentd.log"), filepath.Join(dir, "agentd-host.log"), filepath.Join(dir, "none.log")}
		c.LogFiles = logs
		c.KeyringName = "memory"
	})
	_, c := h.chat("assisted:chatgpt")
	r := h.startRun(c.ID, goal)
	d := h.waitState(r.ID, api.RunAwaitingReply)
	h.must(api.MethodMCPSave, api.SaveMCPParams{Name: name, Command: "/bin/false", Env: map[string]string{"CUENTA": envVal}, Secrets: map[string]*string{"TOKEN": ptr(secret)}}, nil)

	reply := "Voy a leer el archivo del préstamo de Rosa."
	h.reply(d, reply, api.RunAwaitingReply)
	file := filepath.Join(h.home, "Documentos", "Banco", "extracto.pdf")
	write := func(path string, lines ...string) {
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(logs[0],
		"agentd: resuming run "+r.ID+" (running)",
		"agentd: run "+r.ID+" stopped: open "+file+": permission denied",
		"agentd: mcp "+name+": start failed: TOKEN="+secret+" CUENTA="+envVal,
		`agentd: run x stopped: invalid reply: "`+reply+`"`,
		"agentd: run y failed: "+goal,
	)
	// El motor corre con una carpeta personal falsa: la real del usuario del
	// sistema tampoco puede salir en el informe.
	realHome, _ := os.UserHomeDir()
	write(logs[1], "agentd-host: connect to engine: dial unix "+filepath.Join(h.home, "x.sock")+": connection refused",
		"agentd-host: launch failed: open "+filepath.Join(realHome, "Escritorio", "nomina.pdf")+": permission denied")

	var rep api.SupportReport
	h.must(api.MethodSupportReport, nil, &rep)
	if rep.Engine != version.Engine || rep.Schema == 0 || rep.Chats != 1 || rep.Runs[api.RunAwaitingReply] != 1 || rep.MCPServers != 1 || rep.Keyring != "memory" || rep.OS == "" {
		t.Fatalf("report = %+v", rep)
	}
	if len(rep.Logs) != 3 || len(rep.Logs[0].Lines) != 4 || len(rep.Logs[1].Lines) != 2 || rep.Logs[2].Error != "" || len(rep.Logs[2].Lines) != 0 {
		t.Fatalf("logs = %+v", rep.Logs)
	}
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(rep); err != nil {
		t.Fatal(err)
	}
	all := b.String()
	for _, leak := range []string{h.home, filepath.Base(h.base), "extracto", secret, envVal, name, "Rosa", "préstamo", "resuming", realHome, "nomina"} {
		if strings.Contains(all, leak) {
			t.Errorf("report contains %q:\n%s", leak, all)
		}
	}
	for _, want := range []string{"launch failed: open <ruta>: permission denied", "<ruta>", "<secreto>", "<conector>", "connection refused"} {
		if !strings.Contains(all, want) {
			t.Errorf("report lacks %q:\n%s", want, all)
		}
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met in time")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

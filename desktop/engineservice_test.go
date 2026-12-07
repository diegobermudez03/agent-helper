package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/enginelink"
)

// TestServiceAgainstRealEngine recorre lo que hace la UI con un agentd real
// lanzado por la app: proyecto, dos chats, ejecución con diff, cambio de chat,
// aprobación y reconexión tras reiniciar el motor.
func TestServiceAgainstRealEngine(t *testing.T) {
	base, err := os.MkdirTemp("/tmp", "desk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	// En macOS el motor corre como trabajo de launchd (ADR-0032): matarlo no
	// basta, hay que descargarlo.
	t.Cleanup(func() { enginelink.UnloadJob(filepath.Join(base, "engine")) })
	bin := filepath.Join(base, "agentd")
	if out, err := exec.Command("go", "build", "-o", bin, "github.com/diegobermudez03/agent-helper/engine/cmd/agentd").CombinedOutput(); err != nil {
		t.Fatalf("build agentd: %v\n%s", err, out)
	}
	project := filepath.Join(base, "proj")
	scripts := filepath.Join(base, "scripts")
	for _, d := range []string{project, scripts} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, body string) {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(project, "main.go"), "package main\n")
	write(filepath.Join(scripts, "patch.json"), `[
		{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"notes.txt","base_version":"new","content":"hola\n"}}]},
		{"type":"final","text":"Listo."}]`)
	write(filepath.Join(scripts, "final.json"), `[{"type":"final","text":"Respuesta directa."}]`)
	t.Setenv("AGENTD_PATH", bin)
	t.Setenv("AGENT_HELPER_DIR", filepath.Join(base, "engine"))
	t.Setenv("AGENTD_SCRIPTS", scripts) // el motor lanzado hereda el entorno

	ctx := context.Background()
	s := &EngineService{}
	t.Cleanup(func() { s.ServiceShutdown() })
	st, err := s.Status(ctx)
	if err != nil || !st.Launched {
		t.Fatalf("status = %+v, %v", st, err)
	}
	t.Cleanup(func() { syscall.Kill(s.status.PID, syscall.SIGTERM) })

	prov, err := s.Providers(ctx)
	scripted := 0
	for _, pr := range prov.Providers {
		if pr.Kind == "script" {
			scripted++
		}
	}
	if err != nil || scripted != 2 { // más los modelos de Ollama, si corre
		t.Fatalf("providers = %+v, %v", prov, err)
	}
	chatA, err := s.CreateChat(ctx, project, "A", "script:patch")
	if err != nil {
		t.Fatal(err)
	}
	chatB, err := s.CreateChat(ctx, project, "B", "script:final")
	if err != nil {
		t.Fatal(err)
	}

	wait := func(runID, want string) api.RunDetail {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			d, err := s.GetRun(ctx, runID)
			if err != nil {
				t.Fatal(err)
			}
			if d.Run.State == want && !d.Run.Driving {
				return d
			}
			if time.Now().After(deadline) {
				t.Fatalf("run %s is %s (%s), want %s", runID, d.Run.State, d.Run.Reason, want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}

	runA, err := s.StartRun(ctx, chatA.ID, "crea notes.txt")
	if err != nil {
		t.Fatal(err)
	}
	d := wait(runA.ID, api.RunAwaitingApproval)
	act := d.Actions[0]
	if act.Proposal == nil || !strings.Contains(act.Proposal.Diff, "+hola") {
		t.Fatalf("action = %+v", act)
	}
	runB, err := s.StartRun(ctx, chatB.ID, "pregunta")
	if err != nil {
		t.Fatal(err)
	}
	if dB := wait(runB.ID, api.RunCompleted); dB.Run.ChatID != chatB.ID {
		t.Fatalf("run B = %+v", dB.Run)
	}
	chats, err := s.Chats(ctx)
	active := map[string]string{}
	for _, c := range chats {
		active[c.ID] = c.ActiveRunID
	}
	if err != nil || len(chats) != 2 || active[chatA.ID] != runA.ID || active[chatB.ID] != "" {
		t.Fatalf("chats = %+v, %v", chats, err)
	}
	if _, err := s.Decide(ctx, runA.ID, act.ID, true); err != nil {
		t.Fatal(err)
	}
	if d := wait(runA.ID, api.RunCompleted); d.Run.ChatID != chatA.ID || d.Run.FinalText != "Listo." {
		t.Fatalf("run A = %+v", d.Run)
	}
	if b, err := os.ReadFile(filepath.Join(project, "notes.txt")); err != nil || string(b) != "hola\n" {
		t.Fatalf("notes.txt = %q, %v", b, err)
	}

	// El motor se reinicia (actualización, cierre de sesión…): la app
	// reconecta, lo vuelve a lanzar y encuentra los mismos datos.
	old := s.status.PID
	if err := syscall.Kill(old, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	for i := 0; syscall.Kill(old, 0) == nil; i++ {
		if i > 400 {
			t.Fatal("engine did not stop")
		}
		time.Sleep(25 * time.Millisecond)
	}
	runs, err := s.Runs(ctx, chatA.ID)
	if err != nil || len(runs) != 1 || runs[0].State != api.RunCompleted {
		t.Fatalf("runs after restart = %+v, %v", runs, err)
	}
	if s.status.PID == old {
		t.Fatal("did not reconnect to a new engine")
	}
	t.Cleanup(func() { syscall.Kill(s.status.PID, syscall.SIGTERM) })
	// Un método que cambia algo, con la conexión caída, comprueba antes con
	// ping y reconecta sin enviar dos veces.
	if err := syscall.Kill(s.status.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if _, err := s.StartRun(ctx, chatB.ID, "otra"); err != nil {
		t.Fatalf("start after restart: %v", err)
	}
	t.Cleanup(func() { syscall.Kill(s.status.PID, syscall.SIGTERM) })
	runs, err = s.Runs(ctx, chatB.ID)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs of B = %+v, %v", runs, err)
	}
	if _, err := s.Cancel(ctx, "run_nope"); err == nil || !strings.Contains(err.Error(), api.CodeNotFound) {
		t.Fatalf("cancel unknown run: %v", err)
	}
}

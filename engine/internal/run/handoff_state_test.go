//go:build unix

package run

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// TASK-058: el traspaso lleva el estado que mantiene el motor (archivos
// cambiados, último comando con su código de salida, procesos en marcha),
// el action_id de cada llamada y los extractos que la IA citó en sus notas.
// En la conversación nueva, read_more con un action_id de la anterior
// devuelve el resultado guardado sin volver a leer el archivo.
func TestHandoffCarriesEngineStateAndRereadsWithoutRepeating(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO: uno\n// línea tres\n")
	h.procs = command.NewProcs(filepath.Join(t.TempDir(), "procs"), t.Logf)
	t.Cleanup(h.procs.Close)
	h.setMode(store.PermissionNoAsk)
	c := newChatSim(h)
	c.r.cfg.OnEvent = func(e Event) {
		if e.Kind == EventState && e.Run.State.Terminal() {
			h.procs.StopRun(e.Run.ID)
		}
	}
	run := c.start(StartRequest{ConversationBudget: 3000, MaxMessageBytes: 24000})
	readID := ""
	actionOf := func(tool string) string {
		acts, _ := h.st.Actions(ctx, run.ID)
		for _, a := range acts {
			if a.Tool == tool {
				return a.ID
			}
		}
		t.Fatalf("no %s action", tool)
		return ""
	}
	var handoff string
	phase := 0
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch {
		case strings.Contains(prompt, "write notes for yourself"):
			if phase == 1 {
				readID = actionOf("read_files")
				return mustJSON(map[string]string{"type": "notes", "text": "- falta cambiar el TODO\n@excerpt " + readID + " 2-9\n@excerpt act_00ff 1-2"})
			}
			return mustJSON(map[string]string{"type": "notes", "text": "- sigue"})
		case phase == 0:
			phase = 1
			return turn(
				tc("read_files", obj{"files": []obj{{"path": "a.go"}}}),
				tc("apply_patch", patchArgs(h, "a.go", "// línea tres", "// línea 3")),
				tc("run_command", obj{"command": "sleep 300", "background": true, "wait_seconds": 0}),
				tc("run_command", obj{"command": "echo probando; exit 3"}),
			)
		case phase == 1:
			phase = 2
			handoff = prompt
			return turn(tc("read_more", obj{"id": readID}))
		case phase == 2:
			phase = 3
			res := resultsIn(t, prompt)
			if len(res) != 1 || res[0].Status != "ok" || !strings.Contains(res[0].Output, "// TODO: uno") {
				t.Fatalf("read_more = %+v", res)
			}
			return finalWithMemory("Listo.", "## State\nhecho")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	if phase != 3 {
		t.Fatalf("phase = %d", phase)
	}
	cmdID := ""
	acts, _ := h.st.Actions(ctx, run.ID)
	reads := 0
	for _, a := range acts {
		if a.Tool == "read_files" {
			reads++
		}
		if a.Tool == "run_command" && strings.Contains(a.Args, "exit 3") {
			cmdID = a.ID
		}
	}
	if reads != 1 {
		t.Fatalf("read_more volvió a leer el archivo: %d read_files", reads)
	}
	for _, want := range []string{
		"- step 1 [" + readID + "]: read_files",
		"State kept by the engine:\n- Files changed in this task: a.go\n",
		"- Last command: echo probando; exit 3 → exit_code 3 (step 1) [" + cmdID + "]\n",
		"- Running in the background (read them with process_read, stop them with process_stop): ",
		": sleep 300\n",
		"- falta cambiar el TODO\n[excerpt of " + readID + " (read_files), lines 2-3]\n2\t// TODO: uno\n3\t// línea tres\n[end of excerpt]\n",
		"[end of excerpt]\n[excerpt act_00ff: no saved result with that action_id in this task]",
	} {
		if !strings.Contains(handoff, want) {
			t.Errorf("el traspaso no trae %q", want)
		}
	}
	if t.Failed() || testing.Verbose() {
		t.Logf("traspaso:\n%s", handoff)
	}
}

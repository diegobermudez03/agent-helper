package run

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// finishedRun registra una tarea terminada en el chat, con su respuesta.
func finishedRun(t *testing.T, st *store.Store, chatID, goal, answer string) store.Run {
	t.Helper()
	ctx := context.Background()
	r, err := st.CreateRun(ctx, store.NewRun{ChatID: chatID, Goal: goal, Limits: "{}", Workdir: "/tmp"})
	if err != nil {
		t.Fatal(err)
	}
	r.State = store.RunRunning
	if err := st.SaveRun(ctx, &r, store.RunCreated); err != nil {
		t.Fatal(err)
	}
	r.State, r.FinalText = store.RunCompleted, answer
	if err := st.SaveRun(ctx, &r, store.RunRunning); err != nil {
		t.Fatal(err)
	}
	return r
}

// TASK-034: chat_history (project_history hasta TASK-068) da a la IA todas
// las tareas anteriores del chat (no solo las 10 del contexto), de la más
// nueva a la más vieja y en páginas, filtra por palabras, muestra una tarea
// entera con sus llamadas, no lista la tarea en curso y nunca muestra otros
// chats. La IA la llama como cualquier herramienta de lectura; el nombre
// viejo sigue valiendo sin anunciarse.
func TestChatHistory(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	h.write("a.go", "package a\n// TODO\n")
	h.setMode(store.PermissionAcceptEdits)
	c := newChatSim(h)

	// Tarea 1, con llamadas: lee y cambia a.go.
	run := c.start(StartRequest{Goal: "arregla el login de a.go"})
	run = c.drive(run.ID, func(n int, _ string) string {
		if n == 1 {
			return turn(tc("read_files", obj{"files": []obj{{"path": "a.go"}}}), tc("apply_patch", patchArgs(h, "a.go", "// TODO", "// login ok")))
		}
		return finalWithMemory("Arreglé el login en a.go.", "Goal: login")
	})
	h.want(run, store.RunCompleted, "")
	// Tareas 2 a 13, sin llamadas.
	for i := 2; i <= 13; i++ {
		finishedRun(t, h.st, h.chat.ID, fmt.Sprintf("tarea número %d", i), fmt.Sprintf("respuesta %d", i))
	}
	// Otro chat con una tarea que no debe verse.
	otherChat, err := h.st.CreateChat(ctx, store.NewChat{Title: "otro", Transport: "assisted:gemini", Workdir: h.root})
	if err != nil {
		t.Fatal(err)
	}
	finishedRun(t, h.st, otherChat.ID, "tarea secreta del otro chat", "secreto")

	// Tarea 14, en curso: pide el historial.
	c.prompts = nil
	run = c.start(StartRequest{Goal: "¿qué se hizo antes?", MaxMessageBytes: 24000})
	run = c.drive(run.ID, func(n int, prompt string) string {
		switch n {
		case 1:
			if !strings.Contains(prompt, "- chat_history {") || strings.Contains(prompt, "project_history") {
				t.Fatalf("el prompt no lista chat_history (o anuncia el nombre viejo):\n%s", prompt)
			}
			return turn(tc("chat_history", obj{}), tc("chat_history", obj{"offset": 10}),
				tc("chat_history", obj{"query": "LOGIN a.go"}), tc("project_history", obj{"task": 1}),
				tc("chat_history", obj{"task": 14}), tc("chat_history", obj{"task": 99}))
		case 2:
			res := resultsIn(t, prompt)
			if len(res) != 6 {
				t.Fatalf("resultados = %+v", res)
			}
			first, second, query, detail := res[0].Output, res[1].Output, res[2].Output, res[3].Output
			for _, want := range []string{`Chat "chat": 13 earlier tasks`, "Newest first, 1-10:", "#13 ", "Task: tarea número 13", "Answer: respuesta 13",
				"#4 ", `More: chat_history {"offset":10}.`, `One task in full: chat_history {"task":<n>}.`} {
				if !strings.Contains(first, want) {
					t.Errorf("primera página sin %q:\n%s", want, first)
				}
			}
			if strings.Contains(first, "#3 ") || strings.Contains(first, "#14") || strings.Contains(first, "secret") {
				t.Errorf("primera página:\n%s", first)
			}
			if !strings.Contains(second, "Newest first, 11-13:") || !strings.Contains(second, "#1 ") || strings.Contains(second, "More:") ||
				!strings.Contains(second, "changed: a.go") {
				t.Errorf("segunda página:\n%s", second)
			}
			if !strings.Contains(query, `1 of its 13 earlier tasks match "LOGIN a.go"`) || !strings.Contains(query, "Task: arregla el login de a.go") ||
				strings.Contains(query, "#2 ") {
				t.Errorf("búsqueda:\n%s", query)
			}
			for _, want := range []string{"Task #1 (", `chat "chat"`, "completed after 2 replies", "Message:\narregla el login de a.go\n",
				"Answer:\nArreglé el login en a.go.\n", "- step 1: read_files", "- step 1: apply_patch", "Files changed: a.go"} {
				if !strings.Contains(detail, want) {
					t.Errorf("detalle sin %q:\n%s", want, detail)
				}
			}
			if !strings.Contains(res[4].Error, "task 14 is the current task") || !strings.Contains(res[5].Error, "no task 99 in this chat") {
				t.Errorf("errores: %+v / %+v", res[4], res[5])
			}
			if strings.Contains(prompt, "secret") {
				t.Errorf("se ve otro chat:\n%s", prompt)
			}
			return final("Antes se arregló el login.")
		}
		t.Fatalf("mensaje %d de más:\n%s", n, prompt)
		return ""
	})
	h.want(run, store.RunCompleted, "")
	acts := h.actions(run.ID)
	for _, a := range acts[:4] {
		if a.Proposal != "" || a.AutoApproved {
			t.Fatalf("chat_history pasó por aprobación: %+v", a)
		}
	}

	// Otro chat y un chat sin tareas anteriores.
	out, err := h.r.chatHistory(ctx, store.Run{ID: "run_x", ChatID: otherChat.ID}, historyArgs{})
	if err != nil || !strings.Contains(out.Text, `Chat "otro": 1 earlier tasks`) {
		t.Fatalf("otro chat: %q, %v", out.Text, err)
	}
	emptyChat, _ := h.st.CreateChat(ctx, store.NewChat{Title: "vacío", Transport: "assisted:chatgpt"})
	only := finishedRun(t, h.st, emptyChat.ID, "única", "")
	if out, err = h.r.chatHistory(ctx, only, historyArgs{}); err != nil || !strings.Contains(out.Text, "has no earlier tasks") {
		t.Fatalf("sin tareas: %q, %v", out.Text, err)
	}
}

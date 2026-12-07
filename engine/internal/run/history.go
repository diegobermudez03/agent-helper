package run

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// HistoryTool da a la IA las tareas anteriores del chat bajo demanda
// (TASK-034, ADR-0026): el contexto inicial trae solo las últimas; con esta
// herramienta lee todas, de cualquier conversación o asistente, con su
// respuesta y sus llamadas. Solo lee el chat de la ejecución (ADR-0043).
// OldHistoryTool es su nombre hasta TASK-068: se acepta sin anunciarlo.
const (
	HistoryTool    = "chat_history"
	OldHistoryTool = "project_history"
)

// Topes de chat_history.
const (
	historyPageDefault  = 10
	historyPageMax      = 20
	historyGoalLine     = 240
	historyFinalLine    = 400
	historyLineFiles    = 8
	historyGoalBytes    = 8 << 10
	historyFinalBytes   = 8 << 10
	historyCallsBytes   = 16 << 10
	historyDetailFiles  = 50
	historyQueryMaxSize = 200
)

type historyArgs struct {
	Task   int    `json:"task"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
	Query  string `json:"query"`
}

// historyDef es chat_history para una ejecución: lista las tareas de su chat
// (sin ella misma) o muestra una entera. Con hidden, el nombre viejo.
func (r *Runner) historyDef(run store.Run, name string, hidden bool) tools.Definition {
	return tools.Definition{
		Name:        name,
		Hidden:      hidden,
		Description: "Earlier tasks of this chat, from any conversation or assistant (your context shows only the last few). Without task: a page of tasks, newest first, with their number, outcome and answer; query keeps the tasks whose message or answer contain all its words. With task: that task in full, with its tool calls.",
		Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
			"task":   {Type: "integer", Description: "Task number from the list: shows that task in full.", Minimum: tools.Ptr(1.0)},
			"offset": {Type: "integer", Description: "Tasks to skip, newest first. Default 0.", Minimum: tools.Ptr(0.0)},
			"limit":  {Type: "integer", Description: fmt.Sprintf("Tasks per page. Default %d.", historyPageDefault), Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(historyPageMax))},
			"query":  {Type: "string", Description: "Words to look for in the task's message or answer.", MaxLength: tools.Ptr(historyQueryMaxSize)},
		}},
		Run: tools.Typed(func(ctx context.Context, a historyArgs) (tools.Output, error) {
			return r.chatHistory(ctx, run, a)
		}),
	}
}

// historyTask es una tarea del chat con su número (1 = la más vieja).
type historyTask struct {
	n   int
	run store.Run
}

func (r *Runner) chatHistory(ctx context.Context, cur store.Run, a historyArgs) (tools.Output, error) {
	st := r.cfg.Store
	p, err := st.GetChat(ctx, cur.ChatID)
	if err != nil {
		return tools.Output{}, err
	}
	runs, err := st.ListRuns(ctx, cur.ChatID)
	if err != nil {
		return tools.Output{}, err
	}
	var tasks []historyTask
	for i, run := range runs {
		if run.ID != cur.ID {
			tasks = append(tasks, historyTask{n: i + 1, run: run})
		}
	}
	total := len(tasks)
	chats := map[string]store.Chat{}
	chatOf := func(id string) store.Chat {
		if c, ok := chats[id]; ok {
			return c
		}
		c, err := st.GetChat(ctx, id)
		if err != nil {
			c = store.Chat{ID: id}
		}
		chats[id] = c
		return c
	}
	if a.Task > 0 {
		i := slices.IndexFunc(tasks, func(t historyTask) bool { return t.n == a.Task })
		if i < 0 {
			if a.Task <= len(runs) && runs[a.Task-1].ID == cur.ID {
				return tools.Output{}, fmt.Errorf("task %d is the current task", a.Task)
			}
			return tools.Output{}, fmt.Errorf("no task %d in this chat (it has %d tasks)", a.Task, len(runs))
		}
		return r.historyDetail(ctx, tasks[i], chatOf(tasks[i].run.ChatID))
	}

	slices.Reverse(tasks) // la más nueva primero
	words := strings.Fields(strings.ToLower(a.Query))
	if len(words) > 0 {
		tasks = slices.DeleteFunc(tasks, func(t historyTask) bool {
			text := strings.ToLower(t.run.Goal + "\n" + t.run.FinalText)
			for _, w := range words {
				if !strings.Contains(text, w) {
					return true
				}
			}
			return false
		})
	}
	limit := a.Limit
	if limit <= 0 {
		limit = historyPageDefault
	}
	limit = min(limit, historyPageMax)
	var b strings.Builder
	switch {
	case total <= 0:
		fmt.Fprintf(&b, "Chat %q has no earlier tasks.\n", p.Title)
		return tools.Output{Text: b.String()}, nil
	case len(words) > 0:
		fmt.Fprintf(&b, "Chat %q: %d of its %d earlier tasks match %q.", p.Title, len(tasks), total, a.Query)
	default:
		fmt.Fprintf(&b, "Chat %q: %d earlier tasks (the current one is not listed).", p.Title, total)
	}
	if a.Offset >= len(tasks) {
		if len(tasks) > 0 {
			fmt.Fprintf(&b, " Offset %d is past the end.\n", a.Offset)
		} else {
			b.WriteString("\n")
		}
		return tools.Output{Text: b.String()}, nil
	}
	page := tasks[a.Offset:min(len(tasks), a.Offset+limit)]
	fmt.Fprintf(&b, " Newest first, %d-%d:\n", a.Offset+1, a.Offset+len(page))
	for _, t := range page {
		files, err := r.changedFilesOf(ctx, t.run.ID)
		if err != nil {
			return tools.Output{}, err
		}
		c := chatOf(t.run.ChatID)
		fmt.Fprintf(&b, "#%d %s · %s · %s", t.n, t.run.CreatedAt.Format("2006-01-02"), providerName(c.Transport), t.run.State)
		if len(files) > 0 {
			more := ""
			if len(files) > historyLineFiles {
				more = fmt.Sprintf(" +%d", len(files)-historyLineFiles)
				files = files[:historyLineFiles]
			}
			fmt.Fprintf(&b, " · changed: %s%s", strings.Join(files, ", "), more)
		}
		if !t.run.UndoneAt.IsZero() {
			b.WriteString(" · undone by the user")
		}
		fmt.Fprintf(&b, "\n  Task: %s\n", oneLine(t.run.Goal, historyGoalLine))
		if t.run.FinalText != "" {
			fmt.Fprintf(&b, "  Answer: %s\n", oneLine(t.run.FinalText, historyFinalLine))
		}
	}
	if end := a.Offset + len(page); end < len(tasks) {
		next := fmt.Sprintf(`{"offset":%d`, end)
		if a.Query != "" {
			next += fmt.Sprintf(`,"query":%q`, a.Query)
		}
		fmt.Fprintf(&b, "More: chat_history %s}. ", next)
	}
	b.WriteString(`One task in full: chat_history {"task":<n>}.` + "\n")
	return tools.Output{Text: b.String()}, nil
}

// historyDetail muestra una tarea entera: mensaje, respuesta, llamadas y
// archivos cambiados.
func (r *Runner) historyDetail(ctx context.Context, t historyTask, c store.Chat) (tools.Output, error) {
	acts, err := r.cfg.Store.Actions(ctx, t.run.ID)
	if err != nil {
		return tools.Output{}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Task #%d (%s, chat %q with %s; %s after %d replies)\n", t.n, t.run.CreatedAt.Format("2006-01-02 15:04"),
		c.Title, providerName(c.Transport), t.run.State, t.run.StepCount)
	b.WriteString("Message:\n")
	b.WriteString(clip(t.run.Goal, historyGoalBytes, "\n[message truncated]"))
	b.WriteString("\n")
	if t.run.FinalText != "" {
		b.WriteString("Answer:\n")
		b.WriteString(clip(t.run.FinalText, historyFinalBytes, "\n[answer truncated]"))
		b.WriteString("\n")
	}
	b.WriteString("Tool calls, oldest first:\n")
	b.WriteString(doneList(acts, historyCallsBytes, false))
	if files := changedPaths(acts); len(files) > 0 {
		more := ""
		if len(files) > historyDetailFiles {
			more = fmt.Sprintf(" and %d more", len(files)-historyDetailFiles)
			files = files[:historyDetailFiles]
		}
		fmt.Fprintf(&b, "Files changed: %s%s\n", strings.Join(files, ", "), more)
	}
	if !t.run.UndoneAt.IsZero() {
		b.WriteString(UndoneNote + "\n")
	}
	b.WriteString("Files may have changed since; read them again before editing.\n")
	return tools.Output{Text: b.String()}, nil
}

// UndoneNote dice a la IA que el usuario deshizo los cambios de archivos de
// una tarea (ADR-0028).
const UndoneNote = "The user undid this task's file changes afterwards (commands it ran were not undone)."

func (r *Runner) changedFilesOf(ctx context.Context, runID string) ([]string, error) {
	acts, err := r.cfg.Store.Actions(ctx, runID)
	if err != nil {
		return nil, err
	}
	return changedPaths(acts), nil
}

// providerName es el nombre corto del proveedor de un chat
// ("assisted:chatgpt" → "chatgpt").
func providerName(transport string) string {
	if _, name, ok := strings.Cut(transport, ":"); ok && name != "" {
		return name
	}
	if transport == "" {
		return "unknown assistant"
	}
	return transport
}

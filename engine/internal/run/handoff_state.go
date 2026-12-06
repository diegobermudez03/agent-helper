package run

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Estado que mantiene el motor y extractos citados en el traspaso
// (TASK-058, ADR-0026).
//
// El traspaso ya no depende solo del resumen de la IA: el motor añade lo que
// sabe sin preguntarle (archivos cambiados, último comando con su código de
// salida, acciones que esperan aprobación, procesos en marcha, conectores
// usados) y cada llamada de la lista lleva su action_id, para que la IA lea
// su resultado guardado con read_more sin repetir la herramienta. En las
// notas, la IA puede citar un resultado por action_id y rango de líneas con
// una línea "@excerpt"; el traspaso pega esas líneas.

// Topes de los extractos citados en las notas.
const (
	excerptBytes      = 3 << 10
	excerptTotalBytes = 6 << 10
	stateCommandBytes = 200
	stateServers      = 10
)

// excerptLine reconoce una cita en las notas: "@excerpt act_1a2b 10-40",
// "@excerpt act_1a2b lines 10-40", "@excerpt act_1a2b 12" o sin rango (todo
// el resultado, con tope).
var excerptLine = regexp.MustCompile(`(?i)^\s*@excerpt\s+(act_[0-9a-f]+)(?:\s+(?:lines?\s+)?(\d+)(?:\s*[-–]\s*(\d+))?)?\s*$`)

// excerptHelp es lo que dice la petición de notas sobre las citas.
func excerptHelp() string {
	return `To carry part of a tool result over, write a line "@excerpt <action_id> <first line>-<last line>" (the action_id is in the results; for a file read, the file's line numbers): the engine pastes those lines of the saved result there (a few KB in all).`
}

// excerptBudget es el total de los extractos de un traspaso: 6 KiB, o un
// sexto del tope de mensaje del sitio si es menor (en Gemini gratis, ~2,6 KiB:
// el traspaso ya lleva las instrucciones completas).
func excerptBudget(maxMessage int) int {
	if maxMessage > 0 {
		return min(excerptTotalBytes, maxMessage/6)
	}
	return excerptTotalBytes
}

// expandExcerpts reemplaza cada línea "@excerpt" de las notas por las líneas
// citadas del resultado guardado de esa acción de la ejecución, en budget
// bytes como mucho entre todas.
func expandExcerpts(notes string, acts []store.Action, budget int) string {
	if !strings.Contains(strings.ToLower(notes), "@excerpt") {
		return notes
	}
	byID := map[string]store.Action{}
	for _, a := range acts {
		byID[a.ID] = a
	}
	lines := strings.Split(notes, "\n")
	for i, l := range lines {
		m := excerptLine.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		id := m[1]
		a, ok := byID[id]
		res := decodeResult(a)
		if !ok || res == nil {
			lines[i] = fmt.Sprintf("[excerpt %s: no saved result with that action_id in this task]", id)
			continue
		}
		text := res.Output
		if text == "" {
			text = res.Error
		}
		all := strings.Split(strings.TrimRight(text, "\n"), "\n")
		from, to := 1, len(all)
		if m[2] != "" {
			from, _ = strconv.Atoi(m[2])
			to = from
			if m[3] != "" {
				to, _ = strconv.Atoi(m[3])
			}
		}
		picked := pickLines(all, from, to)
		if len(picked) == 0 {
			lines[i] = fmt.Sprintf("[excerpt %s: lines %d-%d are not in the result]", id, from, to)
			continue
		}
		body := strings.Join(picked, "\n")
		limit := min(excerptBytes, budget)
		if limit < 200 {
			lines[i] = fmt.Sprintf("[excerpt %s omitted: the excerpts reached their limit; read it with read_more {\"id\":%q}]", id, id)
			continue
		}
		body = clip(body, limit, "\n[excerpt truncated]")
		budget -= len(body)
		lines[i] = fmt.Sprintf("[excerpt of %s (%s), lines %d-%d]\n%s\n[end of excerpt]", id, a.Tool, from, min(to, from+len(picked)-1), body)
	}
	return strings.Join(lines, "\n")
}

// numbered reconoce una línea numerada de un resultado ("12\ttexto", como
// las de read_files y read_more).
var numbered = regexp.MustCompile(`^(\d+)\t`)

// pickLines elige las líneas from..to de un resultado. Si el resultado trae
// líneas numeradas (un archivo leído), el rango son esos números, los que ve
// la IA; si no, las líneas del resultado contadas desde 1.
func pickLines(all []string, from, to int) []string {
	from = max(from, 1)
	if to < from {
		return nil
	}
	var out []string
	hasNumbers := false
	for _, l := range all {
		m := numbered.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		hasNumbers = true
		if n, _ := strconv.Atoi(m[1]); n >= from && n <= to {
			out = append(out, l)
		}
	}
	if hasNumbers {
		return out
	}
	if from > len(all) {
		return nil
	}
	return all[from-1 : min(to, len(all))]
}

// engineState son las líneas del estado que mantiene el motor para el
// traspaso: archivos cambiados, último comando, acciones esperando
// aprobación, procesos en segundo plano y conectores usados. Las que no
// aplican no salen.
func (d *driver) engineState(acts []store.Action) string {
	var b strings.Builder
	if files := changedPaths(acts); len(files) > 0 {
		more := ""
		if len(files) > handoffFiles {
			more = fmt.Sprintf(" and %d more", len(files)-handoffFiles)
			files = files[:handoffFiles]
		}
		fmt.Fprintf(&b, "- Files changed in this task: %s%s\n", strings.Join(files, ", "), more)
	}
	if line := lastCommand(acts); line != "" {
		b.WriteString("- Last command: " + line + "\n")
	}
	var waiting []string
	for _, a := range acts {
		if a.State == store.ActionAwaitingApproval {
			waiting = append(waiting, fmt.Sprintf("%s %s [%s]", a.Tool, oneLine(a.Args, handoffArgsBytes), a.ID))
		}
	}
	if len(waiting) > 0 {
		b.WriteString("- Waiting for the user's approval: " + strings.Join(waiting, "; ") + "\n")
	}
	if d.env != nil && d.env.Background != nil {
		if procs := d.env.Background(); len(procs) > 0 {
			b.WriteString("- Running in the background (read them with process_read, stop them with process_stop): " + strings.Join(procs, "; ") + "\n")
		}
	}
	if servers := usedServers(acts); len(servers) > 0 {
		b.WriteString("- Connectors used: " + strings.Join(servers, ", ") + "\n")
	}
	if b.Len() == 0 {
		return ""
	}
	return "\nState kept by the engine:\n" + b.String()
}

// lastCommand describe el último comando de terminal que terminó (no uno en
// segundo plano): el comando, su código de salida y su action_id.
func lastCommand(acts []store.Action) string {
	for i := len(acts) - 1; i >= 0; i-- {
		a := acts[i]
		if a.Tool != CommandTool {
			continue
		}
		res := decodeResult(a)
		if res == nil {
			continue
		}
		var args struct {
			Command    string `json:"command"`
			Cwd        string `json:"cwd"`
			Background bool   `json:"background"`
		}
		if json.Unmarshal([]byte(a.Args), &args) != nil || args.Background || args.Command == "" {
			continue
		}
		where := ""
		if args.Cwd != "" {
			where = " in " + oneLine(args.Cwd, 80)
		}
		outcome := string(res.Status)
		switch {
		case res.Status != protocol.ResultOK && res.Error != "":
			outcome += ": " + oneLine(res.Error, handoffErrorBytes)
		case res.TimedOut:
			outcome = "timed out"
		case res.ExitCode != nil:
			outcome = fmt.Sprintf("exit_code %d", *res.ExitCode)
		}
		return fmt.Sprintf("%s%s → %s (step %d) [%s]", oneLine(args.Command, stateCommandBytes), where, outcome, a.Step, a.ID)
	}
	return ""
}

// usedServers son los conectores (servidores MCP) a los que la tarea llamó
// o de los que leyó, en el orden en que aparecieron.
func usedServers(acts []store.Action) []string {
	var out []string
	for _, a := range acts {
		if a.Tool != "mcp_call" && a.Tool != "mcp_read" {
			continue
		}
		var args struct {
			Server string `json:"server"`
		}
		if json.Unmarshal([]byte(a.Args), &args) != nil || args.Server == "" || slices.Contains(out, args.Server) {
			continue
		}
		if len(out) == stateServers {
			out = append(out, "…")
			break
		}
		out = append(out, args.Server)
	}
	return out
}

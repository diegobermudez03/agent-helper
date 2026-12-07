// Package metrics resume las tareas del motor en números (TASK-048,
// ADR-0040): una fila por tarea y totales por sitio y plan. Lo usan
// "agentd stats" y metrics.get (Panel → Ayuda → Copiar métricas).
//
// Nada de lo que sale lleva texto de las tareas: ni el pedido, ni respuestas,
// ni nombres de proyectos o archivos, ni rutas. Los motivos van como su
// código (la parte antes de ":" de store.Run.Reason) y solo si es un código.
package metrics

import (
	"context"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/protocol"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/version"
)

// Collect lee las métricas de la base (de un proyecto si projectID no es
// vacío) y arma el resumen.
func Collect(ctx context.Context, st *store.Store, projectID string) (api.Metrics, error) {
	rows, err := st.Metrics(ctx, projectID)
	if err != nil {
		return api.Metrics{}, err
	}
	return Build(rows), nil
}

// Build arma el resumen a partir de las filas del almacén.
func Build(rows []store.TaskMetrics) api.Metrics {
	out := api.Metrics{Engine: version.Engine, Protocol: protocol.Version, Tasks: []api.TaskMetrics{}, Totals: []api.MetricsTotal{}}
	type key struct {
		site string
		paid bool
	}
	totals := map[key]*api.MetricsTotal{}
	var order []key
	for _, r := range rows {
		web := strings.HasPrefix(r.Site(), "assisted:")
		t := api.TaskMetrics{Run: r.RunID, StartedAt: r.CreatedAt.UnixMilli(), Site: Site(r.Site()), Web: web, Paid: r.Paid && web,
			Result: string(r.State), Reason: reasonCode(r.Reason), Sites: []string{}}
		for _, p := range r.Providers {
			t.Sites = append(t.Sites, Site(p))
		}
		if len(t.Sites) == 0 {
			t.Sites = append(t.Sites, t.Site)
		}
		t.MetricsCounts = api.MetricsCounts{Messages: r.Messages(), TooLong: r.TooLong, SentBytes: r.SentBytes, ReplyBytes: r.ReplyBytes,
			FormatErrors: map[string]int{}, MemoryReminders: r.MemoryReminders, Notes: r.Notes, Handoffs: map[string]int{},
			Actions: r.Actions, AutoApproved: r.AutoApproved, ApprovalsAsked: r.ApprovalsAsked, ApprovalsRejected: r.ApprovalsRejected,
			ApprovalStops: r.ApprovalStops, ActiveMs: r.ActiveMs}
		if r.Resent {
			t.Resends = 1
		}
		for code, n := range r.FormatErrors {
			if code == "" {
				code = "unknown"
			}
			t.FormatErrors[code] += n
		}
		maps.Copy(t.Handoffs, r.Handoffs)
		out.Tasks = append(out.Tasks, t)

		k := key{t.Site, t.Paid}
		tot := totals[k]
		if tot == nil {
			tot = &api.MetricsTotal{Site: k.site, Web: t.Web, Paid: k.paid, MetricsCounts: api.MetricsCounts{FormatErrors: map[string]int{}, Handoffs: map[string]int{}}}
			totals[k] = tot
			order = append(order, k)
		}
		tot.Tasks++
		if r.State == store.RunCompleted {
			tot.Completed++
		}
		add(&tot.MetricsCounts, t.MetricsCounts)
	}
	slices.SortStableFunc(order, func(a, b key) int {
		if c := strings.Compare(a.site, b.site); c != 0 {
			return c
		}
		if a.paid == b.paid {
			return 0
		}
		if a.paid {
			return 1
		}
		return -1
	})
	for _, k := range order {
		out.Totals = append(out.Totals, *totals[k])
	}
	out.Text = Text(out)
	return out
}

func add(dst *api.MetricsCounts, src api.MetricsCounts) {
	dst.Messages += src.Messages
	dst.TooLong += src.TooLong
	dst.SentBytes += src.SentBytes
	dst.ReplyBytes += src.ReplyBytes
	for k, v := range src.FormatErrors {
		dst.FormatErrors[k] += v
	}
	dst.MemoryReminders += src.MemoryReminders
	dst.Notes += src.Notes
	dst.Resends += src.Resends
	for k, v := range src.Handoffs {
		dst.Handoffs[k] += v
	}
	dst.Actions += src.Actions
	dst.AutoApproved += src.AutoApproved
	dst.ApprovalsAsked += src.ApprovalsAsked
	dst.ApprovalsRejected += src.ApprovalsRejected
	dst.ApprovalStops += src.ApprovalStops
	dst.ActiveMs += src.ActiveMs
}

// Site es el nombre corto de un proveedor: el sitio de un chat web
// ("assisted:chatgpt" → "chatgpt") o el tipo de modelo ("ollama", "script",
// "manual"), sin el nombre del modelo.
func Site(provider string) string {
	kind, name, ok := strings.Cut(provider, ":")
	switch {
	case provider == "":
		return "unknown"
	case kind == "assisted" && ok && isCode(name):
		return name
	case isCode(kind):
		return kind
	}
	return "other"
}

var codeRE = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)

func isCode(s string) bool { return codeRE.MatchString(s) }

// reasonCode es el código de un motivo ("contract: 3 invalid replies…" →
// "contract"), o "other" si no empieza con uno.
func reasonCode(reason string) string {
	if reason == "" {
		return ""
	}
	code, _, _ := strings.Cut(reason, ":")
	if code = strings.TrimSpace(code); isCode(code) {
		return code
	}
	return "other"
}

// Text escribe el resumen como tablas Markdown: una fila por tarea y una
// por sitio y plan.
func Text(m api.Metrics) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Métricas de Agent Helper · motor %s · protocolo %d\n\n", m.Engine, m.Protocol)
	fmt.Fprintf(&b, "Totales por sitio y plan (%d tareas)\n\n", len(m.Tasks))
	b.WriteString("| Sitio | Plan | Tareas | Completadas | Mensajes | Msj/tarea | Rechazos por largo | KB enviados | KB recibidos | Errores de formato | Recordatorios de memoria | Notas | Reenvíos | Traspasos | Acciones | Aprobaciones pedidas/rechazadas (pausas) | Tiempo activo |\n")
	b.WriteString("|---|---|---:|---:|---:|---:|---:|---:|---:|---|---:|---:|---:|---|---:|---|---:|\n")
	for _, t := range m.Totals {
		per := "-"
		if t.Tasks > 0 {
			per = fmt.Sprintf("%.1f", float64(t.Messages)/float64(t.Tasks))
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %d | %d | %s | %d | %s | %s | %s | %d | %d | %d | %s | %d | %d/%d (%d) | %s |\n",
			t.Site, plan(t.Web, t.Paid), t.Tasks, t.Completed, t.Messages, per, t.TooLong, kb(t.SentBytes), kb(t.ReplyBytes),
			counted(t.FormatErrors), t.MemoryReminders, t.Notes, t.Resends, counted(t.Handoffs), t.Actions, t.ApprovalsAsked, t.ApprovalsRejected, t.ApprovalStops, dur(t.ActiveMs))
	}
	b.WriteString("\nTareas\n\n")
	b.WriteString("| Tarea | Inicio | Sitio | Plan | Resultado | Mensajes | Rechazos por largo | KB enviados | KB recibidos | Errores de formato | Recordatorios de memoria | Notas | Reenvíos | Traspasos | Acciones | Aprobaciones pedidas/rechazadas (pausas) | Tiempo activo |\n")
	b.WriteString("|---|---|---|---|---|---:|---:|---:|---:|---|---:|---:|---:|---|---:|---|---:|\n")
	for _, t := range m.Tasks {
		result := t.Result
		if t.Reason != "" && t.Result != string(store.RunCompleted) {
			result += " (" + t.Reason + ")"
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %d | %d | %s | %s | %s | %d | %d | %d | %s | %d | %d/%d (%d) | %s |\n",
			t.Run, time.UnixMilli(t.StartedAt).Format("2006-01-02 15:04"), strings.Join(t.Sites, " → "), plan(t.Web, t.Paid), result,
			t.Messages, t.TooLong, kb(t.SentBytes), kb(t.ReplyBytes), counted(t.FormatErrors), t.MemoryReminders, t.Notes, t.Resends,
			counted(t.Handoffs), t.Actions, t.ApprovalsAsked, t.ApprovalsRejected, t.ApprovalStops, dur(t.ActiveMs))
	}
	return b.String()
}

func plan(web, paid bool) string {
	if !web {
		return "-"
	}
	if paid {
		return "pago"
	}
	return "gratis"
}

func kb(n int64) string { return fmt.Sprintf("%.1f", float64(n)/1024) }

// counted escribe "3 (no_json 2, invalid_args 1)", o "0".
func counted(m map[string]int) string {
	total := 0
	keys := slices.Sorted(maps.Keys(m))
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		if m[k] == 0 {
			continue
		}
		total += m[k]
		parts = append(parts, fmt.Sprintf("%s %d", k, m[k]))
	}
	if total == 0 {
		return "0"
	}
	return fmt.Sprintf("%d (%s)", total, strings.Join(parts, ", "))
}

func dur(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}

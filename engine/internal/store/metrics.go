package store

import (
	"context"
	"slices"
	"time"
)

// Métricas por tarea (TASK-048, ADR-0040): lo que guarda el motor de cada
// mensaje al chat web y lo que se cuenta de pasos, acciones y traspasos.

// Valores de Exchange.Outcome.
const (
	ExchangeReply   = "reply"    // el chat respondió
	ExchangeTooLong = "too_long" // el sitio rechazó el mensaje por largo
)

// Exchange es un mensaje del motor a un chat web.
type Exchange struct {
	Step       int // StepCount del texto enviado
	Provider   string
	Paid       bool
	SentBytes  int
	ReplyBytes int
	Outcome    string
	At         time.Time
}

// addExchange registra el texto pendiente de r, enviado a provider.
func (tx *Tx) addExchange(ctx context.Context, r Run, provider string, replyBytes int, outcome string) error {
	_, err := tx.q.ExecContext(ctx, `INSERT INTO exchanges (run_id, step, provider, paid, sent_bytes, reply_bytes, outcome, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, r.ID, r.StepCount, provider, r.PaidPlan, len(r.PendingPrompt), replyBytes, outcome, tx.s.ms())
	return err
}

// AddTooLong registra que el sitio rechazó por largo el texto pendiente de r
// (r tal como estaba al rechazarlo, con PendingPrompt).
func (tx *Tx) AddTooLong(ctx context.Context, r Run) error {
	provider := r.SwitchProvider()
	if provider == "" {
		if err := tx.q.QueryRowContext(ctx, `SELECT transport FROM chats WHERE id = ?`, r.ChatID).Scan(&provider); err != nil {
			return err
		}
	}
	return tx.addExchange(ctx, r, provider, 0, ExchangeTooLong)
}

// Exchanges devuelve los mensajes de una ejecución a chats web, en orden.
func (s *Store) Exchanges(ctx context.Context, runID string) ([]Exchange, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT step, provider, paid, sent_bytes, reply_bytes, outcome, created_at FROM exchanges WHERE run_id = ? ORDER BY id`, runID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Exchange
	for rows.Next() {
		var e Exchange
		var at int64
		if err := rows.Scan(&e.Step, &e.Provider, &e.Paid, &e.SentBytes, &e.ReplyBytes, &e.Outcome, &at); err != nil {
			return nil, err
		}
		e.At = time.UnixMilli(at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// TaskMetrics son los números de una ejecución, sin textos: ni el pedido, ni
// las respuestas, ni rutas.
type TaskMetrics struct {
	RunID  string
	ChatID string
	// Transport es el proveedor actual del chat de la tarea: el sitio de la
	// tarea cuando no hay mensajes registrados (modelos locales y tareas de
	// antes de las métricas).
	Transport string
	// Providers son los sitios a los que fueron sus mensajes, en orden de
	// aparición (más de uno si siguió en otro chat, TASK-040).
	Providers []string
	// Paid: el primer mensaje fue a un plan de pago (o, sin mensajes, la
	// tarea se creó con uno).
	Paid       bool
	State      RunState
	Reason     string
	Steps      int // respuestas de la IA procesadas
	Replies    int // mensajes al chat que tuvieron respuesta
	TooLong    int // mensajes que el sitio rechazó por largo
	SentBytes  int64
	ReplyBytes int64
	// FormatErrors cuenta los errores de formato por código ("" = de antes
	// de las métricas, sin código).
	FormatErrors    map[string]int
	MemoryReminders int
	// Resent: el ciclo reenvió las instrucciones completas tras mensajes
	// de fuera del protocolo (ADR-0044).
	Resent bool
	Notes  int // respuestas a peticiones de notas (ADR-0026)
	// Handoffs cuenta los traspasos hechos por motivo.
	Handoffs          map[string]int
	Actions           int
	AutoApproved      int
	ApprovalsAsked    int
	ApprovalsRejected int
	// ApprovalStops son los pasos en que el motor esperó al usuario: con
	// "Aprobar todo" (TASK-053) una pausa cubre varias acciones.
	ApprovalStops int
	ActiveMs      int64
	CreatedAt     time.Time
	FinishedAt    time.Time // cero si no terminó
}

// Messages son los mensajes que la tarea gastó del chat: cada respuesta
// procesada es un paso, y una respuesta recibida que aún no se procesó solo
// está en Replies. Con modelos locales o tareas de antes de las métricas, sus
// pasos.
func (m TaskMetrics) Messages() int { return max(m.Steps, m.Replies) }

// Site es el sitio de la tarea: el de su primer mensaje o el de su chat.
func (m TaskMetrics) Site() string {
	if len(m.Providers) > 0 {
		return m.Providers[0]
	}
	return m.Transport
}

// Metrics devuelve las métricas de las ejecuciones (de un chat si chatID no
// es vacío), de la más vieja a la más nueva.
func (s *Store) Metrics(ctx context.Context, chatID string) ([]TaskMetrics, error) {
	where, args := "", []any{}
	if chatID != "" {
		where, args = ` WHERE r.chat_id = ?`, []any{chatID}
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.chat_id, coalesce(c.transport, ''), r.paid_plan, r.state, r.reason, r.step_count, r.active_ms,
			r.created_at, r.finished_at, r.resent
		FROM runs r LEFT JOIN chats c ON c.id = r.chat_id`+where+` ORDER BY r.created_at, r.rowid`, args...)
	if err != nil {
		return nil, err
	}
	var out []TaskMetrics
	idx := map[string]int{}
	for rows.Next() {
		var m TaskMetrics
		var created int64
		var finished *int64
		if err := rows.Scan(&m.RunID, &m.ChatID, &m.Transport, &m.Paid, &m.State, &m.Reason, &m.Steps, &m.ActiveMs, &created, &finished, &m.Resent); err != nil {
			rows.Close()
			return nil, err
		}
		m.CreatedAt = time.UnixMilli(created)
		if finished != nil {
			m.FinishedAt = time.UnixMilli(*finished)
		}
		m.FormatErrors, m.Handoffs = map[string]int{}, map[string]int{}
		idx[m.RunID] = len(out)
		out = append(out, m)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	scope := ""
	if chatID != "" {
		scope = ` WHERE run_id IN (SELECT id FROM runs WHERE chat_id = ?)`
	}
	each := func(q string, scan func(m *TaskMetrics, rows interface{ Scan(...any) error }) error) error {
		rows, err := s.db.QueryContext(ctx, q, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			cols := &prefixed{id: &id}
			var m TaskMetrics
			if err := scan(&m, cols.with(rows)); err != nil {
				return err
			}
			if i, ok := idx[id]; ok {
				merge(&out[i], m)
			}
		}
		return rows.Err()
	}
	// Mensajes al chat, en orden: sitios, plan del primero, bytes y rechazos.
	if err := each(`SELECT run_id, provider, paid, sent_bytes, reply_bytes, outcome FROM exchanges`+scope+` ORDER BY id`,
		func(m *TaskMetrics, r interface{ Scan(...any) error }) error {
			var provider, outcome string
			var paid bool
			var sent, reply int64
			if err := r.Scan(&provider, &paid, &sent, &reply, &outcome); err != nil {
				return err
			}
			m.Providers, m.Paid, m.SentBytes, m.ReplyBytes = []string{provider}, paid, sent, reply
			if outcome == ExchangeTooLong {
				m.TooLong = 1
			} else {
				m.Replies = 1
			}
			return nil
		}); err != nil {
		return nil, err
	}
	if err := each(`SELECT run_id, kind, code, count(*) FROM steps`+scope+` GROUP BY run_id, kind, code`,
		func(m *TaskMetrics, r interface{ Scan(...any) error }) error {
			var kind StepKind
			var code string
			var n int
			if err := r.Scan(&kind, &code, &n); err != nil {
				return err
			}
			switch kind {
			case StepContractError:
				m.FormatErrors = map[string]int{code: n}
			case StepMemoryReminder:
				m.MemoryReminders = n
			case StepNotes:
				m.Notes = n
			}
			return nil
		}); err != nil {
		return nil, err
	}
	if err := each(`SELECT run_id, reason, count(*) FROM handoffs`+scope+` GROUP BY run_id, reason`,
		func(m *TaskMetrics, r interface{ Scan(...any) error }) error {
			var reason string
			var n int
			if err := r.Scan(&reason, &n); err != nil {
				return err
			}
			m.Handoffs = map[string]int{reason: n}
			return nil
		}); err != nil {
		return nil, err
	}
	if err := each(`SELECT run_id, count(*), sum(auto_approved), sum(approval <> ''), sum(approval = 'rejected'), count(DISTINCT CASE WHEN approval <> '' THEN step END) FROM actions`+scope+` GROUP BY run_id`,
		func(m *TaskMetrics, r interface{ Scan(...any) error }) error {
			return r.Scan(&m.Actions, &m.AutoApproved, &m.ApprovalsAsked, &m.ApprovalsRejected, &m.ApprovalStops)
		}); err != nil {
		return nil, err
	}
	return out, nil
}

// merge suma a dst lo que trae una fila de una consulta agrupada (src).
func merge(dst *TaskMetrics, src TaskMetrics) {
	for _, p := range src.Providers {
		if len(dst.Providers) == 0 {
			dst.Paid = src.Paid // el plan del primer mensaje
		}
		if !slices.Contains(dst.Providers, p) {
			dst.Providers = append(dst.Providers, p)
		}
	}
	dst.Replies += src.Replies
	dst.TooLong += src.TooLong
	dst.SentBytes += src.SentBytes
	dst.ReplyBytes += src.ReplyBytes
	for k, v := range src.FormatErrors {
		dst.FormatErrors[k] += v
	}
	dst.MemoryReminders += src.MemoryReminders
	dst.Notes += src.Notes
	for k, v := range src.Handoffs {
		dst.Handoffs[k] += v
	}
	dst.Actions += src.Actions
	dst.AutoApproved += src.AutoApproved
	dst.ApprovalsAsked += src.ApprovalsAsked
	dst.ApprovalsRejected += src.ApprovalsRejected
	dst.ApprovalStops += src.ApprovalStops
}

// prefixed lee la primera columna (el id de la ejecución) y pasa las demás a
// quien escanea.
type prefixed struct {
	id   *string
	rows interface{ Scan(...any) error }
}

func (p *prefixed) with(rows interface{ Scan(...any) error }) *prefixed {
	p.rows = rows
	return p
}

func (p *prefixed) Scan(dest ...any) error {
	return p.rows.Scan(append([]any{p.id}, dest...)...)
}

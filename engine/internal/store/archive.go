package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/internal/memsec"
	"github.com/diegobermudez03/agent-helper/engine/internal/projfile"
)

// Exportar e importar chats (TASK-032, ADR-0038; un chat desde TASK-068).

// ExportChat lee el chat con su memoria y sus tareas terminadas (pasos,
// acciones, transiciones y traspasos) en la forma del archivo exportado. Las
// tareas sin terminar no van (Manifest.Skipped las cuenta). No incluye la
// carpeta de trabajo ni los adjuntos; las rutas que haya en los textos las
// reemplaza quien llama (projfile.Archive.Rewrite).
func (s *Store) ExportChat(ctx context.Context, id string) (*projfile.Archive, error) {
	c, err := s.GetChat(ctx, id)
	if err != nil {
		return nil, err
	}
	const ref = "c1"
	pc := projfile.Chat{Ref: ref, Title: c.Title, TitleSource: string(c.TitleSource), Provider: c.Transport, Memory: c.Memory,
		MemoryRev: c.MemoryRev, PermissionMode: string(c.PermissionMode), Conversation: c.Conversation,
		ConversationBytes: c.ConversationBytes, CreatedAt: c.CreatedAt.UnixMilli()}
	if !c.MemoryUpdatedAt.IsZero() {
		pc.MemoryUpdatedAt = c.MemoryUpdatedAt.UnixMilli()
	}
	for k, v := range c.MemorySectionTimes {
		if pc.MemorySectionTimes == nil {
			pc.MemorySectionTimes = map[string]int64{}
		}
		pc.MemorySectionTimes[k] = v.UnixMilli()
	}
	a := &projfile.Archive{Manifest: projfile.Manifest{Name: c.Title}, Chats: []projfile.Chat{pc}}
	runs, err := s.ListRuns(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if !r.State.Terminal() {
			a.Manifest.Skipped++
			continue
		}
		out, err := s.exportRun(ctx, r, ref, "r"+strconv.Itoa(len(a.Runs)+1))
		if err != nil {
			return nil, err
		}
		a.Runs = append(a.Runs, out)
	}
	return a, nil
}

func (s *Store) exportRun(ctx context.Context, r Run, chatRef, ref string) (projfile.Run, error) {
	out := projfile.Run{Ref: ref, Chat: chatRef, Goal: r.Goal, Context: r.Context, Limits: r.Limits, State: string(r.State), Reason: r.Reason,
		StepCount: r.StepCount, Retries: r.Retries, ActiveMs: r.ActiveMs, FinalText: r.FinalText, Intro: r.Intro, OutsideMessages: r.OutsideMessages, Resent: r.Resent, MaxMessageBytes: r.MaxMessageBytes,
		MemoryBaseRev: r.MemoryBaseRev, MemorySavedRev: r.MemorySavedRev, MemoryProposal: r.MemoryProposal, ConversationBudget: r.ConversationBudget,
		HandoffStep: r.HandoffStep, HandoffReason: r.HandoffReason, HandoffProvider: r.HandoffProvider, NotesStep: r.NotesStep, HandoffNotes: r.HandoffNotes,
		UndoResult: r.UndoResult, PaidPlan: r.PaidPlan, CreatedAt: r.CreatedAt.UnixMilli(), UpdatedAt: r.UpdatedAt.UnixMilli(),
		Steps: []projfile.Step{}, Actions: []projfile.Action{}, Events: []projfile.Event{}}
	if !r.UndoneAt.IsZero() {
		out.UndoneAt = r.UndoneAt.UnixMilli()
	}
	if !r.FinishedAt.IsZero() {
		out.FinishedAt = r.FinishedAt.UnixMilli()
	}
	steps, err := s.Steps(ctx, r.ID)
	if err != nil {
		return out, err
	}
	for _, st := range steps {
		out.Steps = append(out.Steps, projfile.Step{N: st.N, Kind: string(st.Kind), Raw: st.Raw, Feedback: st.Feedback, Code: st.Code, CreatedAt: st.CreatedAt.UnixMilli()})
	}
	acts, err := s.Actions(ctx, r.ID)
	if err != nil {
		return out, err
	}
	for _, ac := range acts {
		out.Actions = append(out.Actions, projfile.Action{Step: ac.Step, Idx: ac.Idx, Tool: ac.Tool, Args: ac.Args, State: string(ac.State),
			Proposal: ac.Proposal, Result: ac.Result, AutoApproved: ac.AutoApproved, Guard: ac.Guard, Approval: ac.Approval,
			CreatedAt: ac.CreatedAt.UnixMilli(), UpdatedAt: ac.UpdatedAt.UnixMilli()})
	}
	evs, err := s.Events(ctx, r.ID)
	if err != nil {
		return out, err
	}
	for _, e := range evs {
		out.Events = append(out.Events, projfile.Event{At: e.At.UnixMilli(), From: string(e.From), To: string(e.To), Reason: e.Reason})
	}
	hs, err := s.Handoffs(ctx, r.ID)
	if err != nil {
		return out, err
	}
	for _, h := range hs {
		out.Handoffs = append(out.Handoffs, projfile.Handoff{Step: h.Step, Conversation: h.Conversation, Reason: h.Reason, PrevBytes: h.PrevBytes,
			NotesBytes: h.NotesBytes, Provider: h.Provider, FromProvider: h.FromProvider, CreatedAt: h.At.UnixMilli()})
	}
	exs, err := s.Exchanges(ctx, r.ID)
	if err != nil {
		return out, err
	}
	for _, e := range exs {
		out.Exchanges = append(out.Exchanges, projfile.Exchange{Step: e.Step, Provider: e.Provider, Paid: e.Paid, SentBytes: e.SentBytes,
			ReplyBytes: e.ReplyBytes, Outcome: e.Outcome, CreatedAt: e.At.UnixMilli()})
	}
	return out, nil
}

// ImportTarget dice cómo queda un chat importado: su nombre, su carpeta
// (Chat.Workdir) y la ruta absoluta que quedan fijada en sus tareas (la
// carpeta efectiva del chat). Own: Workdir es la carpeta propia que el motor
// creó para el chat (Chat.OwnWorkdir).
type ImportTarget struct {
	Title      string
	Workdir    string
	RunWorkdir string
	Own        bool
}

// ImportChats crea un chat nuevo por cada chat del archivo (projfile.Decode
// ya lo comprobó), con su memoria y sus tareas, todo en una transacción y con
// ids nuevos. targets va en el orden de a.Chats. El modo de permisos queda en
// el global sea cual sea el del archivo: quien importa lo elige. El origen
// (Chat.Origin, ADR-0044) no viaja: un chat importado es de origen panel,
// para que salga en "Chats recientes" y se pueda seguir.
func (s *Store) ImportChats(ctx context.Context, a *projfile.Archive, targets []ImportTarget) ([]Chat, error) {
	if len(targets) != len(a.Chats) {
		return nil, errors.New("store: one import target per chat")
	}
	out := make([]Chat, 0, len(a.Chats))
	err := s.Update(ctx, func(tx *Tx) error {
		refs := map[string]int{}
		for i, pc := range a.Chats {
			t := targets[i]
			if t.Title == "" {
				return errors.New("store: chat needs a title")
			}
			if t.RunWorkdir == "" {
				return errors.New("store: imported runs need a workdir")
			}
			src := TitleSource(pc.TitleSource)
			if src == "" || t.Title != pc.Title {
				src = TitleUser
			}
			c := Chat{ID: NewID("chat"), Title: t.Title, TitleSource: src, Transport: pc.Provider, Workdir: t.Workdir,
				Memory: pc.Memory, MemoryRev: pc.MemoryRev, Conversation: max(pc.Conversation, 1),
				ConversationBytes: pc.ConversationBytes, CreatedAt: time.UnixMilli(s.ms())}
			var memAt sql.NullInt64
			if pc.MemoryUpdatedAt > 0 {
				memAt = sql.NullInt64{Int64: pc.MemoryUpdatedAt, Valid: true}
				c.MemoryUpdatedAt = time.UnixMilli(pc.MemoryUpdatedAt)
			}
			for k, v := range pc.MemorySectionTimes {
				if slices.Contains(memsec.Names, k) && v > 0 {
					if c.MemorySectionTimes == nil {
						c.MemorySectionTimes = map[string]time.Time{}
					}
					c.MemorySectionTimes[k] = time.UnixMilli(v)
				}
			}
			if t.Own {
				c.OwnWorkdir = t.Workdir
			}
			if _, err := tx.q.ExecContext(ctx, `INSERT INTO chats (id, title, title_source, transport, workdir, own_workdir, memory, memory_rev, memory_updated_at,
					memory_section_times, conversation, conversation_bytes, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, c.Title, c.TitleSource, c.Transport, c.Workdir, c.OwnWorkdir, c.Memory, c.MemoryRev, memAt,
				encodeSectionTimes(c.MemorySectionTimes), c.Conversation, c.ConversationBytes, c.CreatedAt.UnixMilli()); err != nil {
				return err
			}
			refs[pc.Ref] = i
			out = append(out, c)
		}
		for _, r := range a.Runs {
			i := refs[r.Chat]
			if err := tx.importRun(ctx, out[i].ID, targets[i].RunWorkdir, r); err != nil {
				return fmt.Errorf("task %s: %w", r.Ref, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (tx *Tx) importRun(ctx context.Context, chatID, workdir string, r projfile.Run) error {
	id := NewID("run")
	intro := r.Intro
	if intro == "" {
		intro = IntroFull
	}
	if _, err := tx.q.ExecContext(ctx, `INSERT INTO runs (id, chat_id, goal, limits, context, workdir, state, reason, step_count, retries,
			active_ms, final_text, intro, outside_messages, resent, max_message_bytes, memory_base_rev, memory_saved_rev, memory_proposal, conversation_budget, handoff_step,
			handoff_reason, handoff_provider, notes_step, handoff_notes, undone_at, undo_result, paid_plan, created_at, updated_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, chatID, r.Goal, r.Limits, r.Context, workdir, r.State, r.Reason, r.StepCount, r.Retries,
		r.ActiveMs, r.FinalText, intro, r.OutsideMessages, r.Resent && intro == IntroFull, r.MaxMessageBytes, r.MemoryBaseRev, r.MemorySavedRev, r.MemoryProposal, r.ConversationBudget, r.HandoffStep,
		r.HandoffReason, r.HandoffProvider, r.NotesStep, r.HandoffNotes, nullMs(r.UndoneAt), r.UndoResult, r.PaidPlan, r.CreatedAt, r.UpdatedAt, nullMs(r.FinishedAt)); err != nil {
		return err
	}
	for _, e := range r.Events {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO run_events (run_id, at, from_state, to_state, reason) VALUES (?, ?, ?, ?, ?)`,
			id, e.At, e.From, e.To, e.Reason); err != nil {
			return err
		}
	}
	for _, st := range r.Steps {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO steps (run_id, n, kind, raw, feedback, code, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, st.N, st.Kind, st.Raw, st.Feedback, st.Code, st.CreatedAt); err != nil {
			return err
		}
	}
	for _, ac := range r.Actions {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO actions (id, run_id, step, idx, tool, args, state, proposal, result, auto_approved, guard, approval, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, NewID("act"), id, ac.Step, ac.Idx, ac.Tool, ac.Args, ac.State,
			nullStr(ac.Proposal), nullStr(ac.Result), ac.AutoApproved, ac.Guard, ac.Approval, ac.CreatedAt, ac.UpdatedAt); err != nil {
			return err
		}
	}
	for _, h := range r.Handoffs {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO handoffs (chat_id, run_id, step, conversation, reason, prev_bytes, notes_bytes, provider, from_provider, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, chatID, id, h.Step, h.Conversation, h.Reason, h.PrevBytes, h.NotesBytes, h.Provider, h.FromProvider, h.CreatedAt); err != nil {
			return err
		}
	}
	for _, e := range r.Exchanges {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO exchanges (run_id, step, provider, paid, sent_bytes, reply_bytes, outcome, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, e.Step, e.Provider, e.Paid, e.SentBytes, e.ReplyBytes, e.Outcome, e.CreatedAt); err != nil {
			return err
		}
	}
	return nil
}

func nullMs(ms int64) sql.NullInt64 { return sql.NullInt64{Int64: ms, Valid: ms > 0} }

func nullStr(s string) sql.NullString { return sql.NullString{String: s, Valid: s != ""} }

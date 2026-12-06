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

// Exportar e importar proyectos (TASK-032, ADR-0038).

// ExportProject lee el proyecto con sus chats y sus tareas terminadas (pasos,
// acciones, transiciones y traspasos) en la forma del archivo de proyecto.
// Las tareas sin terminar no van (Manifest.Skipped las cuenta). No incluye la
// carpeta de trabajo ni los adjuntos; las rutas que haya en los textos las
// reemplaza quien llama (projfile.Archive.Rewrite).
func (s *Store) ExportProject(ctx context.Context, id string) (*projfile.Archive, error) {
	p, err := s.GetProject(ctx, id)
	if err != nil {
		return nil, err
	}
	a := &projfile.Archive{Project: projfile.Project{Name: p.Name, Memory: p.Memory, MemoryRev: p.MemoryRev,
		PermissionMode: string(p.PermissionMode), CreatedAt: p.CreatedAt.UnixMilli()}}
	if !p.MemoryUpdatedAt.IsZero() {
		a.Project.MemoryUpdatedAt = p.MemoryUpdatedAt.UnixMilli()
	}
	for k, v := range p.MemorySectionTimes {
		if a.Project.MemorySectionTimes == nil {
			a.Project.MemorySectionTimes = map[string]int64{}
		}
		a.Project.MemorySectionTimes[k] = v.UnixMilli()
	}
	chats, err := s.ListChats(ctx, id)
	if err != nil {
		return nil, err
	}
	refs := map[string]string{}
	for i, c := range chats {
		ref := "c" + strconv.Itoa(i+1)
		refs[c.ID] = ref
		a.Chats = append(a.Chats, projfile.Chat{Ref: ref, Title: c.Title, Provider: c.Transport, Conversation: c.Conversation,
			ConversationBytes: c.ConversationBytes, CreatedAt: c.CreatedAt.UnixMilli()})
	}
	runs, err := s.ProjectRuns(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, r := range runs {
		if !r.State.Terminal() {
			a.Manifest.Skipped++
			continue
		}
		out, err := s.exportRun(ctx, r, refs[r.ChatID], "r"+strconv.Itoa(len(a.Runs)+1))
		if err != nil {
			return nil, err
		}
		a.Runs = append(a.Runs, out)
	}
	return a, nil
}

func (s *Store) exportRun(ctx context.Context, r Run, chatRef, ref string) (projfile.Run, error) {
	out := projfile.Run{Ref: ref, Chat: chatRef, Goal: r.Goal, Context: r.Context, Limits: r.Limits, State: string(r.State), Reason: r.Reason,
		StepCount: r.StepCount, Retries: r.Retries, ActiveMs: r.ActiveMs, FinalText: r.FinalText, Intro: r.Intro, MaxMessageBytes: r.MaxMessageBytes,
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

// ImportProject crea un proyecto nuevo con el contenido de un archivo
// (projfile.Decode ya lo comprobó), todo en una transacción y con ids nuevos.
// name es el nombre del proyecto nuevo; workdir, su carpeta (” = la
// personal); runWorkdir, la ruta absoluta que quedan fijada en las tareas
// importadas (la carpeta efectiva del proyecto nuevo). El modo de permisos
// queda en "ask" sea cual sea el del archivo: quien importa lo elige.
func (s *Store) ImportProject(ctx context.Context, a *projfile.Archive, name, workdir, runWorkdir string) (Project, error) {
	if name == "" {
		return Project{}, errors.New("store: project needs a name")
	}
	if runWorkdir == "" {
		return Project{}, errors.New("store: imported runs need a workdir")
	}
	p := Project{ID: NewID("prj"), Name: name, Workdir: workdir, Memory: a.Project.Memory, MemoryRev: a.Project.MemoryRev,
		PermissionMode: PermissionAsk, CreatedAt: time.UnixMilli(s.ms())}
	var memAt sql.NullInt64
	if a.Project.MemoryUpdatedAt > 0 {
		memAt = sql.NullInt64{Int64: a.Project.MemoryUpdatedAt, Valid: true}
		p.MemoryUpdatedAt = time.UnixMilli(a.Project.MemoryUpdatedAt)
	}
	for k, v := range a.Project.MemorySectionTimes {
		if slices.Contains(memsec.Names, k) && v > 0 {
			if p.MemorySectionTimes == nil {
				p.MemorySectionTimes = map[string]time.Time{}
			}
			p.MemorySectionTimes[k] = time.UnixMilli(v)
		}
	}
	err := s.Update(ctx, func(tx *Tx) error {
		if _, err := tx.q.ExecContext(ctx, `INSERT INTO projects (id, name, workdir, memory, memory_rev, memory_updated_at, permission_mode, created_at, memory_section_times)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, p.ID, p.Name, p.Workdir, p.Memory, p.MemoryRev, memAt, p.PermissionMode, p.CreatedAt.UnixMilli(), encodeSectionTimes(p.MemorySectionTimes)); err != nil {
			return err
		}
		chats := map[string]string{}
		for _, c := range a.Chats {
			id := NewID("chat")
			chats[c.Ref] = id
			conv := max(c.Conversation, 1)
			if _, err := tx.q.ExecContext(ctx, `INSERT INTO chats (id, project_id, title, transport, conversation, conversation_bytes, created_at)
				VALUES (?, ?, ?, ?, ?, ?, ?)`, id, p.ID, c.Title, c.Provider, conv, c.ConversationBytes, c.CreatedAt); err != nil {
				return err
			}
		}
		for _, r := range a.Runs {
			if err := tx.importRun(ctx, p.ID, chats[r.Chat], runWorkdir, r); err != nil {
				return fmt.Errorf("task %s: %w", r.Ref, err)
			}
		}
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return p, nil
}

func (tx *Tx) importRun(ctx context.Context, projectID, chatID, workdir string, r projfile.Run) error {
	id := NewID("run")
	intro := r.Intro
	if intro == "" {
		intro = IntroFull
	}
	if _, err := tx.q.ExecContext(ctx, `INSERT INTO runs (id, project_id, chat_id, goal, limits, context, workdir, state, reason, step_count, retries,
			active_ms, final_text, intro, max_message_bytes, memory_base_rev, memory_saved_rev, memory_proposal, conversation_budget, handoff_step,
			handoff_reason, handoff_provider, notes_step, handoff_notes, undone_at, undo_result, paid_plan, created_at, updated_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, projectID, chatID, r.Goal, r.Limits, r.Context, workdir, r.State, r.Reason, r.StepCount, r.Retries,
		r.ActiveMs, r.FinalText, intro, r.MaxMessageBytes, r.MemoryBaseRev, r.MemorySavedRev, r.MemoryProposal, r.ConversationBudget, r.HandoffStep,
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

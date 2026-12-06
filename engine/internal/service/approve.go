package service

import (
	"context"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/run"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Aprobar por intención (TASK-053, ADR-0021): aprobar un paso entero,
// reglas de confianza para comandos y la vista de un parche de varios
// archivos.

// whyGuard: el comando pide aprobación por la guarda (ADR-0029) y no admite
// regla mientras tanto.
const whyGuard = "guard"

// maxViewSetDiff es lo que se muestra, sumando todos los archivos, del diff
// de un parche de varios archivos.
const maxViewSetDiff = 1 << 20

func (s *Service) decide(ctx context.Context, p api.DecideParams) (api.Run, error) {
	if p.Approve {
		p.Reason = ""
	}
	if p.Approve {
		if err := s.rejectConnectorApproval(ctx, p.RunID, p.ActionID); err != nil {
			return api.Run{}, err
		}
	}
	if p.Trust != nil {
		if !p.Approve {
			return api.Run{}, invalid("trust goes only with approve")
		}
		rule, err := s.runner.Trust(ctx, p.RunID, p.ActionID, p.Trust.Scope, p.Trust.Match)
		if err != nil {
			return api.Run{}, err
		}
		s.cfg.Logf("run %s: new %s command rule (%s) in %q", p.RunID, rule.Match, p.Trust.Scope, rule.ShownDir)
	}
	if err := s.runner.Decide(ctx, p.RunID, p.ActionID, p.Approve, p.Reason); err != nil {
		return api.Run{}, err
	}
	return s.afterDecision(ctx, p.RunID)
}

func (s *Service) decideAll(ctx context.Context, p api.DecideAllParams) (api.Run, error) {
	if len(p.ActionIDs) == 0 || len(p.ActionIDs) > 200 {
		return api.Run{}, invalid("action_ids must have between 1 and 200 actions")
	}
	if err := s.rejectConnectorApproval(ctx, p.RunID, p.ActionIDs...); err != nil {
		return api.Run{}, err
	}
	if err := s.runner.DecideAll(ctx, p.RunID, p.ActionIDs); err != nil {
		return api.Run{}, err
	}
	return s.afterDecision(ctx, p.RunID)
}

// afterDecision sigue la ejecución cuando el usuario decidió todo lo que
// esperaba. Mientras quede algo por decidir del paso, la ejecución sigue en
// awaiting_approval y no se ejecuta nada: las acciones de un paso corren en
// orden y solo cuando están todas decididas (TASK-053).
func (s *Service) afterDecision(ctx context.Context, runID string) (api.Run, error) {
	waiting, err := s.runner.Awaiting(ctx, runID)
	if err != nil {
		return api.Run{}, err
	}
	if len(waiting) == 0 {
		return s.continueRun(ctx, runID)
	}
	r, err := s.cfg.Store.GetRun(ctx, runID)
	if err != nil {
		return api.Run{}, err
	}
	return s.runOut(r), nil
}

func (s *Service) rules(ctx context.Context, p api.RulesParams) (api.RulesResult, error) {
	if _, err := s.cfg.Store.GetProject(ctx, p.ProjectID); err != nil {
		return api.RulesResult{}, err
	}
	list, err := s.cfg.Store.TrustRules(ctx, p.ProjectID)
	if err != nil {
		return api.RulesResult{}, err
	}
	out := api.RulesResult{Rules: make([]api.TrustRule, 0, len(list))}
	for _, r := range list {
		out.Rules = append(out.Rules, api.TrustRule{ID: r.ID, RunID: r.RunID, Match: r.Match, Command: r.Command, Dir: r.Dir,
			ShownDir: r.ShownDir, CreatedAt: r.CreatedAt.UnixMilli()})
	}
	return out, nil
}

func (s *Service) removeRule(ctx context.Context, p api.RemoveRuleParams) (struct{}, error) {
	if strings.TrimSpace(p.RuleID) == "" {
		return struct{}{}, invalid("rule_id is required")
	}
	return struct{}{}, s.cfg.Store.RemoveTrustRule(ctx, p.ProjectID, p.RuleID)
}

// trustView añade a la vista de un comando que espera aprobación las reglas
// que admite.
func trustView(c *api.Command, a store.Action) {
	if a.Guard != "" {
		c.TrustWhy = whyGuard
		return
	}
	o := run.TrustOptions(a)
	c.TrustExact, c.TrustPrefix, c.TrustWhy = o.Exact, o.Prefix, o.Why
}

// proposalView es la vista de un parche, de uno o de varios archivos.
func proposalView(p *workspace.Proposal) *api.Proposal {
	if !p.Multi() {
		return &api.Proposal{
			Path: p.Path, Create: p.Create, Diff: clip(p.Diff, maxViewDiff, "\n[diff truncated]\n"),
			Added: p.Stats.Added, Removed: p.Stats.Removed, DiffTruncated: len(p.Diff) > maxViewDiff,
		}
	}
	out := &api.Proposal{Path: p.Label(), Added: p.Stats.Added, Removed: p.Stats.Removed}
	budget := maxViewSetDiff
	for _, f := range p.Files {
		limit := min(maxViewDiff, max(budget, 0))
		out.Files = append(out.Files, api.ProposalFile{Path: f.Path, Create: f.Create, Diff: clip(f.Diff, limit, "\n[diff truncated]\n"),
			Added: f.Stats.Added, Removed: f.Stats.Removed, DiffTruncated: len(f.Diff) > limit})
		budget -= min(len(f.Diff), limit)
	}
	return out
}

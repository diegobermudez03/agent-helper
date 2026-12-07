package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/trust"
)

// Aprobar por intención (TASK-053, ADR-0021): el usuario aprueba juntas las
// acciones de un paso (DecideAll) y permite comandos con reglas de confianza
// (Trust). Toda aprobación sigue pasando por awaitOrApprove; aquí solo se
// registran las decisiones.

// ErrInvalid: la petición no tiene sentido para esa acción (p. ej. una regla
// para un comando que no la admite).
var ErrInvalid = errors.New("invalid request")

// Alcances de una regla de confianza.
const (
	ScopeRun  = "run"  // hasta que termine la tarea
	ScopeChat = "chat" // siempre en el chat
	// ScopeProject es el nombre de ScopeChat hasta TASK-068; se acepta igual.
	ScopeProject = "project"
)

// DecideAll aprueba de una vez las acciones ids, que esperan aprobación en la
// ejecución. No cubre las que tienen guarda (ADR-0029): esas se deciden una
// por una. Se aplican en orden al reanudar; si una falla, las siguientes no
// corren (skipAfter).
func (r *Runner) DecideAll(ctx context.Context, runID string, ids []string) error {
	if len(ids) == 0 {
		return fmt.Errorf("%w: no actions to approve", ErrInvalid)
	}
	run, err := r.cfg.Store.GetRun(ctx, runID)
	if err != nil {
		return err
	}
	if run.State != store.RunAwaitingApproval {
		return fmt.Errorf("%w: run %s is %s, not %s", ErrWrongState, runID, run.State, store.RunAwaitingApproval)
	}
	var acts []store.Action
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		_, a, err := r.actionFor(ctx, runID, id, store.RunAwaitingApproval, store.ActionAwaitingApproval)
		if err != nil {
			return err
		}
		if a.Guard != "" {
			return fmt.Errorf("%w: action %s asks because the AI read outside content; decide it on its own", ErrInvalid, id)
		}
		acts = append(acts, a)
	}
	err = r.cfg.Store.Update(ctx, func(tx *store.Tx) error {
		for i := range acts {
			acts[i].State, acts[i].Approval = store.ActionApproved, store.ApprovalApproved
			if err := tx.SaveAction(ctx, &acts[i], store.ActionAwaitingApproval); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i := range acts {
		r.emit(Event{Kind: EventActionDone, Run: run, Action: &acts[i]})
	}
	return nil
}

// Trust guarda una regla de confianza con el comando de la acción actionID
// (que espera aprobación) y aprueba las demás acciones de la ejecución que
// esperan y coinciden con ella. La acción misma se decide aparte (Decide).
// match es trust.Exact o trust.Prefix; scope, ScopeRun o ScopeChat.
func (r *Runner) Trust(ctx context.Context, runID, actionID, scope, match string) (store.TrustRule, error) {
	if scope == ScopeProject {
		scope = ScopeChat
	}
	if scope != ScopeRun && scope != ScopeChat {
		return store.TrustRule{}, fmt.Errorf("%w: scope must be %q or %q", ErrInvalid, ScopeRun, ScopeChat)
	}
	run, a, err := r.actionFor(ctx, runID, actionID, store.RunAwaitingApproval, store.ActionAwaitingApproval)
	if err != nil {
		return store.TrustRule{}, err
	}
	if a.Tool != CommandTool {
		return store.TrustRule{}, fmt.Errorf("%w: only commands admit a rule", ErrInvalid)
	}
	if a.Guard != "" {
		return store.TrustRule{}, fmt.Errorf("%w: this command asks because the AI read outside content; it does not admit a rule now", ErrInvalid)
	}
	plan, err := CommandPlanOf(a)
	if err != nil {
		return store.TrustRule{}, err
	}
	opts := trust.For(plan.Command)
	pattern := ""
	switch match {
	case trust.Exact:
		pattern = opts.Exact
	case trust.Prefix:
		pattern = opts.Prefix
	default:
		return store.TrustRule{}, fmt.Errorf("%w: match must be %q or %q", ErrInvalid, trust.Exact, trust.Prefix)
	}
	if pattern == "" {
		return store.TrustRule{}, fmt.Errorf("%w: this command does not admit a %s rule (%s)", ErrInvalid, match, opts.Why)
	}
	rule := store.TrustRule{ChatID: run.ChatID, Match: match, Command: pattern, Dir: plan.Dir, ShownDir: plan.ShownDir}
	if scope == ScopeRun {
		rule.RunID = runID
	}
	if rule, err = r.cfg.Store.AddTrustRule(ctx, rule); err != nil {
		if errors.Is(err, store.ErrTooManyTrustRules) {
			return store.TrustRule{}, fmt.Errorf("%w: %v; remove some in Permissions", ErrInvalid, err)
		}
		return store.TrustRule{}, err
	}
	waiting, err := r.Awaiting(ctx, runID)
	if err != nil {
		return rule, err
	}
	for _, b := range waiting {
		if b.ID == actionID || b.Tool != CommandTool || b.Guard != "" {
			continue
		}
		bp, err := CommandPlanOf(b)
		if err != nil || !ruleMatches(rule, runID, bp.Dir, bp.Command) {
			continue
		}
		setRule(bp, rule)
		b.Proposal, b.State, b.Approval = mustJSON(bp), store.ActionApproved, store.ApprovalApproved
		if err := r.cfg.Store.SaveAction(ctx, &b, store.ActionAwaitingApproval); err != nil {
			return rule, err
		}
		r.emit(Event{Kind: EventActionDone, Run: run, Action: &b})
	}
	return rule, nil
}

// TrustOptions dice qué reglas admite el comando de una acción.
func TrustOptions(a store.Action) trust.Options {
	if a.Tool != CommandTool {
		return trust.Options{}
	}
	p, err := CommandPlanOf(a)
	if err != nil {
		return trust.Options{}
	}
	return trust.For(p.Command)
}

func ruleMatches(rule store.TrustRule, runID, dir, cmd string) bool {
	return (rule.RunID == "" || rule.RunID == runID) && rule.Dir == dir && trust.Matches(rule.Match, rule.Command, cmd)
}

// setRule anota en el plan la regla que lo aprobó.
func setRule(p *command.Plan, rule store.TrustRule) {
	p.Rule, p.RuleMatch, p.RuleScope = rule.Command, rule.Match, ScopeChat
	if rule.RunID != "" {
		p.RuleScope = ScopeRun
	}
}

// applyRule aprueba un comando que coincide con una regla de confianza del
// chat (o de esta tarea) y anota la regla en su plan.
func (d *driver) applyRule(a *store.Action) (bool, error) {
	if a.Tool != CommandTool {
		return false, nil
	}
	plan, err := CommandPlanOf(*a)
	if err != nil {
		return false, nil
	}
	rules, err := d.st.TrustRules(d.bg, d.run.ChatID)
	if err != nil {
		return false, err
	}
	for _, rule := range rules {
		if ruleMatches(rule, d.run.ID, plan.Dir, plan.Command) {
			setRule(plan, rule)
			a.Proposal = mustJSON(plan)
			return true, nil
		}
	}
	return false, nil
}

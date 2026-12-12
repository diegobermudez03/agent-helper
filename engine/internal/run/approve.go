package run

import (
	"context"
	"errors"
	"fmt"

	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Aprobar por intención (TASK-053, ADR-0021): el usuario aprueba juntas las
// acciones de un paso (DecideAll). Toda aprobación sigue pasando por
// awaitOrApprove; aquí solo se registran las decisiones.

// ErrInvalid: la petición no tiene sentido para esa acción.
var ErrInvalid = errors.New("invalid request")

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

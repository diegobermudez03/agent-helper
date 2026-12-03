package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Effect es una herramienta con efectos que pasa por propuesta (ADR-0021):
// el motor prepara el plan, lo guarda con la acción, lo decide con el modo de
// permisos del proyecto (o con el usuario) y solo entonces lo ejecuta. Así el
// usuario aprueba exactamente lo que va a pasar, y tras un corte el motor sabe
// qué se aprobó.
type Effect interface {
	// Prepare valida los argumentos (ya validados contra el esquema) y
	// devuelve el plan, serializable. No cambia nada.
	Prepare(ctx context.Context, args json.RawMessage) (any, error)
	// Execute hace lo que dice el plan (lo que devolvió Prepare, en JSON).
	Execute(ctx context.Context, plan json.RawMessage) (Output, error)
	// Status dice, tras un corte durante Execute, si el efecto ya ocurrió.
	Status(ctx context.Context, plan json.RawMessage) (EffectState, error)
}

// EffectState es lo que Status sabe de un plan tras un corte.
type EffectState string

const (
	EffectApplied    EffectState = "applied"     // ya ocurrió: no repetir
	EffectNotApplied EffectState = "not_applied" // no ocurrió: ejecutar es seguro
	EffectUnknown    EffectState = "unknown"     // hay que preguntar al usuario
)

// TypedEffect arma un Effect con argumentos y plan tipados. status puede ser
// nil: entonces un corte siempre deja el resultado en EffectUnknown.
func TypedEffect[A, P any](
	prepare func(context.Context, A) (*P, error),
	execute func(context.Context, *P) (Output, error),
	status func(context.Context, *P) (EffectState, error),
) Effect {
	return typedEffect[A, P]{prepare, execute, status}
}

type typedEffect[A, P any] struct {
	prepare func(context.Context, A) (*P, error)
	execute func(context.Context, *P) (Output, error)
	status  func(context.Context, *P) (EffectState, error)
}

func (e typedEffect[A, P]) Prepare(ctx context.Context, raw json.RawMessage) (any, error) {
	var a A
	if err := json.Unmarshal(integralNumbers(raw), &a); err != nil {
		return nil, &ArgsError{Path: "args", Msg: "invalid arguments: " + err.Error()}
	}
	return e.prepare(ctx, a)
}

func (e typedEffect[A, P]) plan(raw json.RawMessage) (*P, error) {
	var p P
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("tools: stored plan: %w", err)
	}
	return &p, nil
}

func (e typedEffect[A, P]) Execute(ctx context.Context, raw json.RawMessage) (Output, error) {
	p, err := e.plan(raw)
	if err != nil {
		return Output{}, err
	}
	return e.execute(ctx, p)
}

func (e typedEffect[A, P]) Status(ctx context.Context, raw json.RawMessage) (EffectState, error) {
	if e.status == nil {
		return EffectUnknown, nil
	}
	p, err := e.plan(raw)
	if err != nil {
		return EffectUnknown, nil
	}
	return e.status(ctx, p)
}

// ErrNeedsApproval es lo que devuelve el Run de una herramienta con Effect si
// alguien la ejecuta directamente, sin pasar por la propuesta.
var ErrNeedsApproval = errors.New("this action needs the user's approval and there is no approval channel; describe it to the user instead")

// ActionRef identifica la acción que se está ejecutando. El bucle la pone en
// el contexto de Execute (y de apply_patch) para que una herramienta guarde
// lo necesario para deshacerla junto a esa acción (ADR-0028).
type ActionRef struct {
	RunID    string
	ActionID string
}

type actionKey struct{}

// WithAction devuelve ctx con la acción ref.
func WithAction(ctx context.Context, ref ActionRef) context.Context {
	return context.WithValue(ctx, actionKey{}, ref)
}

// ActionFrom devuelve la acción del contexto, si la hay.
func ActionFrom(ctx context.Context) (ActionRef, bool) {
	ref, ok := ctx.Value(actionKey{}).(ActionRef)
	return ref, ok && ref.RunID != "" && ref.ActionID != ""
}

package tools

import "context"

// Budget son los topes de lectura de una ejecución según el chat donde
// trabaja la IA (TASK-050): un chat con poco contexto recibe lecturas más
// cortas. Cero = el tope propio de la herramienta. Solo bajan los topes de
// cada herramienta, nunca los suben.
type Budget struct {
	// ReadLines: líneas por llamada a read_file (y por archivo en read_files).
	ReadLines int
	// SearchResults: coincidencias por llamada a search_files (por defecto y
	// como máximo).
	SearchResults int
	// OutputBytes: tamaño de la salida de una lectura o una búsqueda; lo que
	// no cabe se nombra para pedirlo en otra llamada.
	OutputBytes int
}

type budgetKey struct{}

// WithBudget devuelve ctx con el presupuesto b.
func WithBudget(ctx context.Context, b Budget) context.Context {
	return context.WithValue(ctx, budgetKey{}, b)
}

// BudgetFrom devuelve el presupuesto del contexto (cero si no hay).
func BudgetFrom(ctx context.Context) Budget {
	b, _ := ctx.Value(budgetKey{}).(Budget)
	return b
}

// Cap es min(limit, budget) si budget > 0; si no, limit.
func Cap(limit, budget int) int {
	if budget > 0 && budget < limit {
		return budget
	}
	return limit
}

package service

import "encoding/json"

// jsonText escapa s como iría dentro de una cadena JSON, sin las comillas:
// las rutas de Windows llevan "\" y romperían un guion escrito a mano
// (TASK-043).
func jsonText(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return s
	}
	return string(b[1 : len(b)-1])
}

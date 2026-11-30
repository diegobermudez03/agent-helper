package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
)

// Typed adapta una función con argumentos tipados a Handler. Los argumentos
// ya llegan validados contra el esquema; un fallo al decodificarlos se
// devuelve como *ArgsError.
func Typed[A any](fn func(context.Context, A) (Output, error)) Handler {
	return func(ctx context.Context, raw json.RawMessage) (Output, error) {
		var a A
		if err := json.Unmarshal(integralNumbers(raw), &a); err != nil {
			return Output{}, &ArgsError{Path: "args", Msg: "invalid arguments: " + err.Error()}
		}
		return fn(ctx, a)
	}
}

// integralNumbers reescribe números como 37.0 o 1e2 a enteros (el esquema los
// acepta como integer, pero encoding/json no los decodifica en un int).
func integralNumbers(raw json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if dec.Decode(&obj) != nil {
		return raw
	}
	for k, v := range obj {
		n, ok := v.(json.Number)
		if !ok {
			continue
		}
		if _, err := n.Int64(); err == nil {
			continue
		}
		if f, err := n.Float64(); err == nil && f == math.Trunc(f) && math.Abs(f) <= 1<<53 {
			obj[k] = int64(f)
		}
	}
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}

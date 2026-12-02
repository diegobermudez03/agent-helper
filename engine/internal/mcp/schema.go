package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Validación de argumentos contra el inputSchema de una herramienta MCP.
//
// Decisión (ADR-0022): validador propio y permisivo, como el de tools
// (TASK-002). Comprueba lo que suele romper una llamada (tipos, campos
// obligatorios, propiedades de más si el esquema las prohíbe, enum, límites)
// con mensajes que la IA puede corregir sin gastar un mensaje en la llamada
// fallida al servidor. Lo que no entiende ($ref, formatos, patrones) no lo
// rechaza: el servidor valida igual.

const maxSchemaDepth = 32

// ValidateArgs comprueba args (un objeto JSON) contra schema. Un esquema
// vacío o inválido acepta cualquier objeto.
func ValidateArgs(schema json.RawMessage, args json.RawMessage) error {
	v, err := decode(args)
	if err != nil {
		return fmt.Errorf("arguments: invalid JSON")
	}
	if _, ok := v.(map[string]any); !ok {
		return fmt.Errorf("arguments: expected an object, got %s", kind(v))
	}
	s, ok := parseSchema(schema)
	if !ok {
		return nil
	}
	return validate("arguments", s, v, 0)
}

func decode(raw json.RawMessage) (any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return map[string]any{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, fmt.Errorf("trailing data")
	}
	return v, nil
}

func parseSchema(raw json.RawMessage) (map[string]any, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, false
	}
	v, err := decode(raw)
	if err != nil {
		return nil, false
	}
	s, ok := v.(map[string]any)
	return s, ok
}

func validate(path string, s map[string]any, v any, depth int) error {
	if depth > maxSchemaDepth {
		return nil
	}
	if c, ok := s["const"]; ok && !equalJSON(c, v) {
		return fmt.Errorf("%s: must be %s", path, compact(c))
	}
	if e, ok := s["enum"].([]any); ok && len(e) > 0 {
		found := false
		for _, x := range e {
			found = found || equalJSON(x, v)
		}
		if !found {
			parts := make([]string, 0, len(e))
			for _, x := range e {
				parts = append(parts, compact(x))
			}
			return fmt.Errorf("%s: must be one of: %s", path, strings.Join(parts, ", "))
		}
	}
	if types := typesOf(s); len(types) > 0 {
		match := false
		for _, t := range types {
			match = match || isType(t, v)
		}
		if !match {
			return fmt.Errorf("%s: expected %s, got %s", path, strings.Join(types, " or "), kind(v))
		}
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if alts, ok := s[key].([]any); ok && len(alts) > 0 {
			var first error
			ok := false
			for _, a := range alts {
				as, isObj := a.(map[string]any)
				if !isObj {
					ok = true
					break
				}
				if err := validate(path, as, v, depth+1); err == nil {
					ok = true
					break
				} else if first == nil {
					first = err
				}
			}
			if !ok {
				return fmt.Errorf("%s: does not match any allowed form (first: %v)", path, first)
			}
		}
	}
	if all, ok := s["allOf"].([]any); ok {
		for _, a := range all {
			if as, isObj := a.(map[string]any); isObj {
				if err := validate(path, as, v, depth+1); err != nil {
					return err
				}
			}
		}
	}
	switch x := v.(type) {
	case map[string]any:
		return validateObject(path, s, x, depth)
	case []any:
		if n, ok := num(s["minItems"]); ok && float64(len(x)) < n {
			return fmt.Errorf("%s: needs at least %s items", path, fmtNum(n))
		}
		if n, ok := num(s["maxItems"]); ok && float64(len(x)) > n {
			return fmt.Errorf("%s: allows at most %s items", path, fmtNum(n))
		}
		if items, ok := s["items"].(map[string]any); ok {
			for i, it := range x {
				if err := validate(fmt.Sprintf("%s[%d]", path, i), items, it, depth+1); err != nil {
					return err
				}
			}
		}
	case string:
		n := float64(utf8.RuneCountInString(x))
		if m, ok := num(s["minLength"]); ok && n < m {
			return fmt.Errorf("%s: needs at least %s characters", path, fmtNum(m))
		}
		if m, ok := num(s["maxLength"]); ok && n > m {
			return fmt.Errorf("%s: allows at most %s characters", path, fmtNum(m))
		}
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return fmt.Errorf("%s: number out of range", path)
		}
		if m, ok := num(s["minimum"]); ok && f < m {
			return fmt.Errorf("%s: must be >= %s", path, fmtNum(m))
		}
		if m, ok := num(s["maximum"]); ok && f > m {
			return fmt.Errorf("%s: must be <= %s", path, fmtNum(m))
		}
		if m, ok := num(s["exclusiveMinimum"]); ok && f <= m {
			return fmt.Errorf("%s: must be > %s", path, fmtNum(m))
		}
		if m, ok := num(s["exclusiveMaximum"]); ok && f >= m {
			return fmt.Errorf("%s: must be < %s", path, fmtNum(m))
		}
	}
	return nil
}

func validateObject(path string, s map[string]any, obj map[string]any, depth int) error {
	props, _ := s["properties"].(map[string]any)
	if req, ok := s["required"].([]any); ok {
		for _, r := range req {
			name, _ := r.(string)
			if _, present := obj[name]; name != "" && !present {
				return fmt.Errorf("%s: missing required property %q", path, name)
			}
		}
	}
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if ps, ok := props[k].(map[string]any); ok {
			if err := validate(path+"."+k, ps, obj[k], depth+1); err != nil {
				return err
			}
			continue
		}
		if _, known := props[k]; known {
			continue
		}
		switch ap := s["additionalProperties"].(type) {
		case bool:
			if !ap {
				return fmt.Errorf("%s: unknown property %q (allowed: %s)", path, k, strings.Join(sortedKeys(props), ", "))
			}
		case map[string]any:
			if err := validate(path+"."+k, ap, obj[k], depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func typesOf(s map[string]any) []string {
	switch t := s["type"].(type) {
	case string:
		return []string{t}
	case []any:
		out := make([]string, 0, len(t))
		for _, x := range t {
			if str, ok := x.(string); ok {
				out = append(out, str)
			}
		}
		return out
	}
	return nil
}

func isType(t string, v any) bool {
	switch t {
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "null":
		return v == nil
	case "number":
		_, ok := v.(json.Number)
		return ok
	case "integer":
		n, ok := v.(json.Number)
		if !ok {
			return false
		}
		if _, err := strconv.ParseInt(n.String(), 10, 64); err == nil {
			return true
		}
		f, err := n.Float64()
		return err == nil && f == math.Trunc(f) && math.Abs(f) <= 1<<53
	}
	return true // tipo desconocido: no se rechaza
}

func kind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	}
	return "unknown"
}

func num(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

func equalJSON(a, b any) bool {
	if na, ok := a.(json.Number); ok {
		nb, ok := b.(json.Number)
		if !ok {
			return false
		}
		fa, e1 := na.Float64()
		fb, e2 := nb.Float64()
		return e1 == nil && e2 == nil && fa == fb
	}
	return compact(a) == compact(b)
}

func compact(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "?"
	}
	return string(b)
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// Signature resume un inputSchema en una línea, con la misma notación que las
// herramientas propias: {path*: string, mode: "a"|"b", items: [string]}.
func Signature(schema json.RawMessage) string {
	s, ok := parseSchema(schema)
	if !ok {
		return "{}"
	}
	return signature(s, 0)
}

func signature(s map[string]any, depth int) string {
	if depth > 3 {
		return "…"
	}
	if e, ok := s["enum"].([]any); ok && len(e) > 0 {
		parts := make([]string, 0, len(e))
		for i, x := range e {
			if i == 8 {
				parts = append(parts, "…")
				break
			}
			parts = append(parts, compact(x))
		}
		return strings.Join(parts, "|")
	}
	if c, ok := s["const"]; ok {
		return compact(c)
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if alts, ok := s[key].([]any); ok && len(alts) > 0 {
			parts := make([]string, 0, len(alts))
			for _, a := range alts {
				if as, ok := a.(map[string]any); ok {
					parts = append(parts, signature(as, depth+1))
				}
			}
			return strings.Join(parts, "|")
		}
	}
	types := typesOf(s)
	props, hasProps := s["properties"].(map[string]any)
	switch {
	case hasProps || (len(types) == 1 && types[0] == "object"):
		if len(props) == 0 {
			return "{…}"
		}
		required := map[string]bool{}
		if req, ok := s["required"].([]any); ok {
			for _, r := range req {
				if name, ok := r.(string); ok {
					required[name] = true
				}
			}
		}
		parts := make([]string, 0, len(props))
		for _, name := range sortedKeys(props) {
			mark := ""
			if required[name] {
				mark = "*"
			}
			sub := "any"
			if ps, ok := props[name].(map[string]any); ok {
				sub = signature(ps, depth+1)
			}
			parts = append(parts, name+mark+": "+sub)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	case len(types) == 1 && types[0] == "array":
		if items, ok := s["items"].(map[string]any); ok {
			return "[" + signature(items, depth+1) + "]"
		}
		return "[any]"
	case len(types) > 0:
		return strings.Join(types, "|")
	}
	return "any"
}

package tools

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Schema es el subconjunto de JSON Schema que usan los argumentos de las
// herramientas. Se serializa tal cual para enviarlo al modelo y el motor lo
// valida con Validate. Los objetos son siempre estrictos: no admiten
// propiedades fuera de Properties.
//
// Decisión (TASK-002): validación propia mínima en lugar de una librería de
// JSON Schema. Las herramientas solo necesitan este subconjunto, el motor no
// suma dependencias y los mensajes de error se redactan para que el modelo
// pueda corregirse.
type Schema struct {
	Type        string             `json:"type"` // object, string, integer, number, boolean, array
	Description string             `json:"description,omitempty"`
	Properties  map[string]*Schema `json:"properties,omitempty"`
	Required    []string           `json:"required,omitempty"`
	Items       *Schema            `json:"items,omitempty"`
	Enum        []string           `json:"enum,omitempty"`
	Minimum     *float64           `json:"minimum,omitempty"`
	Maximum     *float64           `json:"maximum,omitempty"`
	MinLength   *int               `json:"minLength,omitempty"`
	MaxLength   *int               `json:"maxLength,omitempty"`
	MaxItems    *int               `json:"maxItems,omitempty"`
	// Values hace del objeto un mapa: claves libres (sin Properties) y cada
	// valor con este esquema. MaxItems limita entonces el número de claves.
	Values *Schema `json:"-"`
	// Free hace del objeto un valor JSON libre: cualquier clave, cualquier
	// valor (p. ej. los argumentos de una herramienta MCP, que valida su
	// propio esquema).
	Free bool `json:"-"`
}

// MarshalJSON añade "additionalProperties": false a los objetos (o el esquema
// de los valores de un mapa) para que el modelo vea la misma regla que aplica
// el motor.
func (s Schema) MarshalJSON() ([]byte, error) {
	type plain Schema
	if s.Type != "object" {
		return json.Marshal(plain(s))
	}
	if s.Free {
		return json.Marshal(struct {
			plain
			AdditionalProperties bool `json:"additionalProperties"`
		}{plain: plain(s), AdditionalProperties: true})
	}
	if s.Values != nil {
		max := s.MaxItems
		s.MaxItems = nil // en JSON Schema, maxItems es de arrays
		return json.Marshal(struct {
			plain
			MaxProperties        *int    `json:"maxProperties,omitempty"`
			AdditionalProperties *Schema `json:"additionalProperties"`
		}{plain: plain(s), MaxProperties: max, AdditionalProperties: s.Values})
	}
	return json.Marshal(struct {
		plain
		AdditionalProperties bool `json:"additionalProperties"`
	}{plain: plain(s)})
}

var validTypes = []string{"object", "string", "integer", "number", "boolean", "array"}

// check revisa que el esquema esté bien formado al registrarlo.
func (s *Schema) check(path string) error {
	if s == nil {
		return fmt.Errorf("%s: nil schema", path)
	}
	if !slices.Contains(validTypes, s.Type) {
		return fmt.Errorf("%s: unsupported type %q", path, s.Type)
	}
	if len(s.Enum) > 0 && s.Type != "string" {
		return fmt.Errorf("%s: enum is only supported for strings", path)
	}
	switch s.Type {
	case "object":
		if s.Free {
			if len(s.Properties) > 0 || len(s.Required) > 0 || s.Values != nil {
				return fmt.Errorf("%s: a free object cannot have properties or values", path)
			}
			return nil
		}
		if s.Values != nil {
			if len(s.Properties) > 0 || len(s.Required) > 0 {
				return fmt.Errorf("%s: a map (values) cannot have properties", path)
			}
			return s.Values.check(path + "{}")
		}
		for _, r := range s.Required {
			if _, ok := s.Properties[r]; !ok {
				return fmt.Errorf("%s: required property %q is not defined", path, r)
			}
		}
		for name, p := range s.Properties {
			if err := p.check(path + "." + name); err != nil {
				return err
			}
		}
	case "array":
		if s.Items == nil {
			return fmt.Errorf("%s: array without items", path)
		}
		return s.Items.check(path + "[]")
	}
	return nil
}

// ArgsError describe un argumento que no cumple el esquema.
type ArgsError struct {
	Path string // por ejemplo "args.start_line"
	Msg  string
}

func (e *ArgsError) Error() string { return e.Path + ": " + e.Msg }

// Validate comprueba un valor JSON contra el esquema. path es el prefijo de los
// mensajes de error.
func (s *Schema) Validate(path string, raw json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return &ArgsError{Path: path, Msg: "invalid JSON"}
	}
	if dec.More() {
		return &ArgsError{Path: path, Msg: "trailing data after value"}
	}
	return s.validate(path, v)
}

func (s *Schema) validate(path string, v any) error {
	switch s.Type {
	case "object":
		obj, ok := v.(map[string]any)
		if !ok {
			return typeErr(path, "object", v)
		}
		// Orden estable de mensajes: primero desconocidas, luego faltantes, luego valores.
		keys := make([]string, 0, len(obj))
		for k := range obj {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if s.Free {
			return nil
		}
		if s.Values != nil {
			if s.MaxItems != nil && len(keys) > *s.MaxItems {
				return &ArgsError{Path: path, Msg: fmt.Sprintf("at most %d entries allowed", *s.MaxItems)}
			}
			for _, k := range keys {
				if err := s.Values.validate(path+"."+k, obj[k]); err != nil {
					return err
				}
			}
			return nil
		}
		for _, k := range keys {
			if _, ok := s.Properties[k]; !ok {
				return &ArgsError{Path: path, Msg: fmt.Sprintf("unknown property %q (allowed: %s)", k, strings.Join(s.propertyNames(), ", "))}
			}
		}
		for _, r := range s.Required {
			if _, ok := obj[r]; !ok {
				return &ArgsError{Path: path, Msg: fmt.Sprintf("missing required property %q", r)}
			}
		}
		for _, k := range keys {
			if err := s.Properties[k].validate(path+"."+k, obj[k]); err != nil {
				return err
			}
		}
	case "array":
		arr, ok := v.([]any)
		if !ok {
			return typeErr(path, "array", v)
		}
		if s.MaxItems != nil && len(arr) > *s.MaxItems {
			return &ArgsError{Path: path, Msg: fmt.Sprintf("at most %d items allowed", *s.MaxItems)}
		}
		for i, item := range arr {
			if err := s.Items.validate(fmt.Sprintf("%s[%d]", path, i), item); err != nil {
				return err
			}
		}
	case "string":
		str, ok := v.(string)
		if !ok {
			return typeErr(path, "string", v)
		}
		n := utf8.RuneCountInString(str)
		if s.MinLength != nil && n < *s.MinLength {
			return &ArgsError{Path: path, Msg: fmt.Sprintf("must have at least %d characters", *s.MinLength)}
		}
		if s.MaxLength != nil && n > *s.MaxLength {
			return &ArgsError{Path: path, Msg: fmt.Sprintf("must have at most %d characters", *s.MaxLength)}
		}
		if len(s.Enum) > 0 && !slices.Contains(s.Enum, str) {
			return &ArgsError{Path: path, Msg: fmt.Sprintf("must be one of: %s", strings.Join(s.Enum, ", "))}
		}
	case "integer", "number":
		num, ok := v.(json.Number)
		if !ok {
			return typeErr(path, s.Type, v)
		}
		f, err := num.Float64()
		if err != nil || math.IsInf(f, 0) {
			return &ArgsError{Path: path, Msg: "number out of range"}
		}
		if s.Type == "integer" {
			// Se acepta 37.0 (algunos modelos lo emiten) pero no 37.5.
			if _, err := strconv.ParseInt(num.String(), 10, 64); err != nil && (f != math.Trunc(f) || math.Abs(f) > 1<<53) {
				return &ArgsError{Path: path, Msg: "expected integer, got " + num.String()}
			}
		}
		if s.Minimum != nil && f < *s.Minimum {
			return &ArgsError{Path: path, Msg: fmt.Sprintf("must be >= %s", fmtNum(*s.Minimum))}
		}
		if s.Maximum != nil && f > *s.Maximum {
			return &ArgsError{Path: path, Msg: fmt.Sprintf("must be <= %s", fmtNum(*s.Maximum))}
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return typeErr(path, "boolean", v)
		}
	default:
		return errors.New("tools: schema type not checked at registration: " + s.Type)
	}
	return nil
}

func (s *Schema) propertyNames() []string {
	names := make([]string, 0, len(s.Properties))
	for k := range s.Properties {
		names = append(names, k)
	}
	slices.Sort(names)
	return names
}

func typeErr(path, want string, v any) error {
	return &ArgsError{Path: path, Msg: fmt.Sprintf("expected %s, got %s", want, jsonKind(v))}
}

func jsonKind(v any) string {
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

func fmtNum(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// Ptr es un ayudante para los campos opcionales del esquema.
func Ptr[T any](v T) *T { return &v }

// Signature resume el esquema en una línea para prompts cortos (chats web):
// {path*: string, start_line: integer}, [T], "a"|"b". El asterisco marca los
// campos obligatorios.
func (s *Schema) Signature() string {
	if s == nil {
		return "any"
	}
	switch {
	case len(s.Enum) > 0:
		quoted := make([]string, len(s.Enum))
		for i, e := range s.Enum {
			quoted[i] = strconv.Quote(e)
		}
		return strings.Join(quoted, "|")
	case s.Type == "array":
		return "[" + s.Items.Signature() + "]"
	case s.Type == "object" && s.Free:
		return "{…}"
	case s.Type == "object" && s.Values != nil:
		return "{string: " + s.Values.Signature() + "}"
	case s.Type == "object":
		parts := make([]string, 0, len(s.Properties))
		for _, name := range s.propertyNames() {
			mark := ""
			if slices.Contains(s.Required, name) {
				mark = "*"
			}
			parts = append(parts, name+mark+": "+s.Properties[name].Signature())
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	return s.Type
}

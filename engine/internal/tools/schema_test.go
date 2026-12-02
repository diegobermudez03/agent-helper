package tools

import (
	"encoding/json"
	"testing"
)

// TASK-023: un objeto libre acepta cualquier objeto JSON (los argumentos de
// una herramienta MCP, que valida su propio esquema) y no admite propiedades.
func TestFreeObject(t *testing.T) {
	s := &Schema{Type: "object", Required: []string{"args"}, Properties: map[string]*Schema{
		"args": {Type: "object", Free: true},
	}}
	if err := s.check("args"); err != nil {
		t.Fatal(err)
	}
	for _, ok := range []string{`{"args":{}}`, `{"args":{"a":[1,{"b":null}],"c":"x"}}`} {
		if err := s.Validate("args", json.RawMessage(ok)); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	if err := s.Validate("args", json.RawMessage(`{"args":[1]}`)); err == nil {
		t.Error("array accepted as a free object")
	}
	b, _ := json.Marshal(s.Properties["args"])
	if string(b) != `{"type":"object","additionalProperties":true}` {
		t.Errorf("marshal = %s", b)
	}
	if got := s.Signature(); got != "{args*: {…}}" {
		t.Errorf("signature = %s", got)
	}
	bad := &Schema{Type: "object", Free: true, Properties: map[string]*Schema{"x": {Type: "string"}}}
	if err := bad.check("x"); err == nil {
		t.Error("free object with properties accepted")
	}
}

package tools

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func objectSchema(props map[string]*Schema, required ...string) *Schema {
	return &Schema{Type: "object", Properties: props, Required: required}
}

func TestRegister(t *testing.T) {
	tests := []struct {
		name    string
		def     Definition
		wantErr string
	}{
		{name: "válida", def: Definition{Name: "read_file", Params: objectSchema(map[string]*Schema{"path": {Type: "string"}}, "path")}},
		{name: "nombre inválido", def: Definition{Name: "Read-File", Params: objectSchema(nil)}, wantErr: "invalid name"},
		{name: "sin esquema", def: Definition{Name: "a"}, wantErr: "object schema"},
		{name: "esquema no objeto", def: Definition{Name: "a", Params: &Schema{Type: "string"}}, wantErr: "object schema"},
		{name: "requerido sin definir", def: Definition{Name: "a", Params: objectSchema(nil, "path")}, wantErr: `required property "path"`},
		{name: "tipo no soportado", def: Definition{Name: "a", Params: objectSchema(map[string]*Schema{"x": {Type: "null"}})}, wantErr: "unsupported type"},
		{name: "array sin items", def: Definition{Name: "a", Params: objectSchema(map[string]*Schema{"x": {Type: "array"}})}, wantErr: "array without items"},
		{name: "enum en entero", def: Definition{Name: "a", Params: objectSchema(map[string]*Schema{"x": {Type: "integer", Enum: []string{"1"}}})}, wantErr: "enum"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := NewRegistry().Register(tc.def)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestRegisterDuplicate(t *testing.T) {
	r := NewRegistry()
	def := Definition{Name: "list_dir", Params: objectSchema(nil)}
	if err := r.Register(def); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(def); err == nil {
		t.Fatal("se esperaba error por duplicado")
	}
}

func TestValidateArgs(t *testing.T) {
	r := NewRegistry()
	err := r.Register(Definition{
		Name: "search_files",
		Params: objectSchema(map[string]*Schema{
			"query": {Type: "string", MinLength: Ptr(1), MaxLength: Ptr(10)},
			"mode":  {Type: "string", Enum: []string{"literal", "regex"}},
			"limit": {Type: "integer", Minimum: Ptr(1.0), Maximum: Ptr(100.0)},
			"globs": {Type: "array", Items: &Schema{Type: "string"}, MaxItems: Ptr(2)},
			"case":  {Type: "boolean"},
			"score": {Type: "number"},
		}, "query"),
	})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		args    string
		wantErr string
	}{
		{args: `{"query":"foo","mode":"regex","limit":5,"globs":["*.go"],"case":true,"score":0.5}`},
		{args: `{"query":"ñandú"}`},
		{args: `{"query":""}`, wantErr: "args.query: must have at least 1 characters"},
		{args: `{"query":"01234567890"}`, wantErr: "at most 10 characters"},
		{args: `{"query":"a","mode":"fuzzy"}`, wantErr: "must be one of: literal, regex"},
		{args: `{"query":"a","limit":101}`, wantErr: "must be <= 100"},
		{args: `{"query":"a","limit":1e2}`},
		{args: `{"query":"a","limit":99999999999999999999}`, wantErr: "expected integer"},
		{args: `{"query":"a","globs":["a","b","c"]}`, wantErr: "at most 2 items"},
		{args: `{"query":"a","globs":["a",1]}`, wantErr: "args.globs[1]: expected string, got number"},
		{args: `{"query":"a","case":"yes"}`, wantErr: "expected boolean, got string"},
		{args: `{"query":null}`, wantErr: "expected string, got null"},
		{args: `{"query":"a"} {}`, wantErr: "trailing data"},
		{args: `{"query":`, wantErr: "invalid JSON"},
	}
	for _, tc := range tests {
		t.Run(tc.args, func(t *testing.T) {
			err := r.ValidateArgs("search_files", json.RawMessage(tc.args))
			if tc.wantErr == "" {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var ae *ArgsError
			if !errors.As(err, &ae) || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("err = %v, want ArgsError con %q", err, tc.wantErr)
			}
		})
	}
	if err := r.ValidateArgs("nope", json.RawMessage(`{}`)); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("err = %v, want ErrUnknownTool", err)
	}
}

func TestSchemaMarshalIsStrict(t *testing.T) {
	s := objectSchema(map[string]*Schema{"path": {Type: "string"}}, "path")
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, part := range []string{`"type":"object"`, `"additionalProperties":false`, `"required":["path"]`} {
		if !strings.Contains(got, part) {
			t.Errorf("%s no contiene %s", got, part)
		}
	}
	if strings.Count(got, "additionalProperties") != 1 {
		t.Errorf("solo los objetos llevan additionalProperties: %s", got)
	}
}

func TestDefinitionsSorted(t *testing.T) {
	r := NewRegistry()
	for _, n := range []string{"read_file", "apply_patch", "list_dir"} {
		if err := r.Register(Definition{Name: n, Params: objectSchema(nil)}); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, d := range r.Definitions() {
		names = append(names, d.Name)
	}
	if strings.Join(names, ",") != "apply_patch,list_dir,read_file" {
		t.Fatalf("orden = %v", names)
	}
}

func TestExecute(t *testing.T) {
	r := NewRegistry()
	var got string
	err := r.Register(Definition{
		Name:   "echo",
		Params: objectSchema(map[string]*Schema{"msg": {Type: "string"}}),
		Run: func(_ context.Context, args json.RawMessage) (Output, error) {
			got = string(args)
			return Output{Text: "ok", Truncated: true}, nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Register(Definition{Name: "catalog_only", Params: objectSchema(nil)}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	out, err := r.Execute(ctx, "echo", json.RawMessage(`{"msg":"hi"}`))
	if err != nil || out.Text != "ok" || !out.Truncated || got != `{"msg":"hi"}` {
		t.Fatalf("out = %+v, err = %v, args = %s", out, err, got)
	}
	if _, err := r.Execute(ctx, "echo", nil); err != nil || got != "{}" {
		t.Fatalf("args nil: err = %v, args = %s", err, got)
	}
	var ae *ArgsError
	if _, err := r.Execute(ctx, "echo", json.RawMessage(`{"msg":1}`)); !errors.As(err, &ae) {
		t.Fatalf("err = %v, want ArgsError", err)
	}
	if _, err := r.Execute(ctx, "nope", nil); !errors.Is(err, ErrUnknownTool) {
		t.Fatalf("err = %v, want ErrUnknownTool", err)
	}
	if _, err := r.Execute(ctx, "catalog_only", nil); !errors.Is(err, ErrNotExecutable) {
		t.Fatalf("err = %v, want ErrNotExecutable", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Execute(cctx, "echo", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestSchemaSignature(t *testing.T) {
	s := &Schema{Type: "object", Required: []string{"path"}, Properties: map[string]*Schema{
		"path":  {Type: "string"},
		"lines": {Type: "array", Items: &Schema{Type: "object", Required: []string{"a"}, Properties: map[string]*Schema{"a": {Type: "integer"}}}},
		"mode":  {Type: "string", Enum: []string{"literal", "regex"}},
	}}
	if got, want := s.Signature(), `{lines: [{a*: integer}], mode: "literal"|"regex", path*: string}`; got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}

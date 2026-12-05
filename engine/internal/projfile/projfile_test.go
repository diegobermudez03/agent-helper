package projfile

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func sample() *Archive {
	return &Archive{
		Manifest: Manifest{AppVersion: "0.1.0", ExportedAt: 5},
		Project:  Project{Name: "Tienda", Memory: "notas", MemoryRev: 2, PermissionMode: "no_ask", CreatedAt: 1},
		Chats:    []Chat{{Ref: "c1", Title: "chat", Provider: "assisted:chatgpt", Conversation: 2, ConversationBytes: 900, CreatedAt: 1}},
		Runs: []Run{{Ref: "r1", Chat: "c1", Goal: "haz algo", Limits: "{}", State: "completed", StepCount: 2, Intro: "full", HandoffStep: -1, NotesStep: -1,
			Steps:    []Step{{N: 1, Kind: "turn", Raw: "{}"}, {N: 2, Kind: "final", Raw: "{}"}},
			Actions:  []Action{{Step: 1, Idx: 0, Tool: "read_file", Args: `{"path":"a"}`, State: "done", Result: `{"status":"ok"}`}},
			Events:   []Event{{At: 1, From: "", To: "created"}},
			Handoffs: []Handoff{{Step: 1, Conversation: 2, Reason: "budget", PrevBytes: 70000, NotesBytes: 10}},
		}},
	}
}

func TestEncodeDecodeRoundTrip(t *testing.T) {
	a := sample()
	var buf bytes.Buffer
	if err := Encode(&buf, a); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if got.Manifest.Format != Format || got.Manifest.Version != Version || got.Manifest.Name != "Tienda" || got.Manifest.Runs != 1 || got.Manifest.Chats != 1 {
		t.Fatalf("manifest = %+v", got.Manifest)
	}
	got.Manifest, a.Manifest = Manifest{}, Manifest{}
	if !reflect.DeepEqual(got, a) {
		t.Fatalf("round trip:\n got %+v\nwant %+v", got, a)
	}
}

func TestDecodeChecksContent(t *testing.T) {
	for name, spoil := range map[string]func(*Archive){
		"sin nombre":        func(a *Archive) { a.Project.Name = " " },
		"modo desconocido":  func(a *Archive) { a.Project.PermissionMode = "todo" },
		"tarea en curso":    func(a *Archive) { a.Runs[0].State = "running" },
		"chat repetido":     func(a *Archive) { a.Chats = append(a.Chats, a.Chats[0]) },
		"paso repetido":     func(a *Archive) { a.Runs[0].Steps[1].N = 1 },
		"tipo de paso":      func(a *Archive) { a.Runs[0].Steps[0].Kind = "otro" },
		"acción sin paso":   func(a *Archive) { a.Runs[0].Actions[0].Step = 7 },
		"estado de acción":  func(a *Archive) { a.Runs[0].Actions[0].State = "rara" },
		"contador negativo": func(a *Archive) { a.Runs[0].StepCount = -1 },
	} {
		a := sample()
		spoil(a)
		var buf bytes.Buffer
		if err := Encode(&buf, a); err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(buf.Bytes()); !errors.Is(err, ErrDamaged) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Decode(make([]byte, MaxFileBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("too large: %v", err)
	}
}

func TestReplacer(t *testing.T) {
	r := &Replacer{}
	r.Add("/Users/ana", "~")
	r.Add("/Users/ana/proyectos/tienda", "<project folder>")
	r.Add(`C:\Users\ana`, "~")
	r.Add("/", "nada") // se ignora
	for in, want := range map[string]string{
		"en /Users/ana/proyectos/tienda/main.go":   "en <project folder>/main.go",
		"/Users/ana/proyectos/tienda":              "<project folder>",
		"/Users/ana/Downloads y /Users/anabel/x":   "~/Downloads y /Users/anabel/x",
		"/Users/ana.bak /Users/ana-2 /Users/ana_x": "/Users/ana.bak /Users/ana-2 /Users/ana_x",
		`"cwd":"/Users/ana"`:                       `"cwd":"~"`,
		`C:\Users\ana\Desktop`:                     `~\Desktop`,
		"sin rutas":                                "sin rutas",
	} {
		if got := r.Replace(in); got != want {
			t.Errorf("Replace(%q) = %q, want %q", in, got, want)
		}
	}
	// Dentro de un JSON las barras invertidas van dobles.
	js, _ := json.Marshal(map[string]string{"dir": `C:\Users\ana\Desktop`})
	if got := r.Replace(string(js)); got != `{"dir":"~\\Desktop"}` {
		t.Errorf("JSON: %s", got)
	}
}

func TestRewriteTouchesFreeText(t *testing.T) {
	a := sample()
	a.Runs[0].FinalText = "X"
	a.Runs[0].Actions[0].Result = "X"
	a.Runs[0].Steps[0].Raw = "X"
	a.Project.Memory = "X"
	a.Rewrite(func(s string) string {
		if s == "X" {
			return "Y"
		}
		return s
	})
	if a.Runs[0].FinalText != "Y" || a.Runs[0].Actions[0].Result != "Y" || a.Runs[0].Steps[0].Raw != "Y" || a.Project.Memory != "Y" {
		t.Fatalf("rewrite = %+v", a)
	}
	if a.Runs[0].Ref != "r1" || a.Runs[0].State != "completed" || a.Chats[0].Provider != "assisted:chatgpt" {
		t.Fatal("rewrite changed structural fields")
	}
}

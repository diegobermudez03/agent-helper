package projfile

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"testing"
)

func sample() *Archive {
	return &Archive{
		Manifest: Manifest{AppVersion: "0.1.0", ExportedAt: 5},
		Chats: []Chat{{Ref: "c1", Title: "Tienda", TitleSource: "ai", Provider: "assisted:chatgpt", Memory: "notas", MemoryRev: 2,
			PermissionMode: "no_ask", Conversation: 2, ConversationBytes: 900, CreatedAt: 1}},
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
		"sin nombre":        func(a *Archive) { a.Chats[0].Title = " " },
		"modo desconocido":  func(a *Archive) { a.Chats[0].PermissionMode = "todo" },
		"origen del nombre": func(a *Archive) { a.Chats[0].TitleSource = "otro" },
		"sin chats":         func(a *Archive) { a.Chats, a.Runs = nil, nil },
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
	a.Chats[0].Memory = "X"
	a.Rewrite(func(s string) string {
		if s == "X" {
			return "Y"
		}
		return s
	})
	if a.Runs[0].FinalText != "Y" || a.Runs[0].Actions[0].Result != "Y" || a.Runs[0].Steps[0].Raw != "Y" || a.Chats[0].Memory != "Y" {
		t.Fatalf("rewrite = %+v", a)
	}
	if a.Runs[0].Ref != "r1" || a.Runs[0].State != "completed" || a.Chats[0].Provider != "assisted:chatgpt" {
		t.Fatal("rewrite changed structural fields")
	}
}

// encodeV1 escribe un archivo de proyecto como lo hacía un motor de antes de
// TASK-068 (versión 1): el proyecto con su memoria y sus chats sin memoria.
func encodeV1(t *testing.T, p Project, chats []Chat, runs []Run) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, v := range map[string]any{
		ManifestName: Manifest{Format: Format, Version: 1, Name: p.Name, Chats: len(chats), Runs: len(runs)},
		ProjectName:  map[string]any{"project": p, "chats": chats, "runs": runs},
	} {
		f, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.NewEncoder(f).Encode(v); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TASK-068: un archivo de proyecto (versión 1) se lee como chats: cada chat
// del proyecto recibe una copia de su memoria y de su modo de permisos.
func TestDecodeV1CopiesProjectMemoryToChats(t *testing.T) {
	p := Project{Name: "Tienda", Memory: "## Goal\nvender", MemoryRev: 4, MemoryUpdatedAt: 9, MemorySectionTimes: map[string]int64{"Goal": 9},
		PermissionMode: "accept_edits", CreatedAt: 1}
	chats := []Chat{{Ref: "c1", Title: "uno", Provider: "assisted:chatgpt", Conversation: 1}, {Ref: "c2", Title: "dos", Provider: "assisted:gemini", Conversation: 2}}
	runs := []Run{{Ref: "r1", Chat: "c2", Goal: "x", Limits: "{}", State: "completed", Intro: "full", HandoffStep: -1, NotesStep: -1}}
	a, err := Decode(encodeV1(t, p, chats, runs))
	if err != nil {
		t.Fatal(err)
	}
	if a.Manifest.Version != 1 || a.Manifest.Name != "Tienda" || len(a.Chats) != 2 || len(a.Runs) != 1 {
		t.Fatalf("archivo = %+v", a)
	}
	for _, c := range a.Chats {
		if c.Memory != p.Memory || c.MemoryRev != 4 || c.MemoryUpdatedAt != 9 || c.MemorySectionTimes["Goal"] != 9 ||
			c.PermissionMode != "accept_edits" || c.TitleSource != "user" {
			t.Fatalf("chat %s = %+v", c.Ref, c)
		}
	}
	a.Chats[0].MemorySectionTimes["Goal"] = 1
	if a.Chats[1].MemorySectionTimes["Goal"] != 9 {
		t.Fatal("los chats comparten el mapa de tiempos")
	}
	// Un proyecto en Preguntar deja los chats con el modo global.
	p.PermissionMode = "ask"
	if a, err = Decode(encodeV1(t, p, chats, nil)); err != nil || a.Chats[0].PermissionMode != "" {
		t.Fatalf("ask: %+v, %v", a, err)
	}
	// Sin nombre de proyecto sigue siendo un archivo dañado.
	p.Name = ""
	if _, err := Decode(encodeV1(t, p, chats, nil)); !errors.Is(err, ErrDamaged) {
		t.Fatalf("sin nombre: %v", err)
	}
}

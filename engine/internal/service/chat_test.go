package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// homeScript recorre la carpeta personal: la lista, intenta leer zonas
// sensibles y lee un archivo de otra carpeta del usuario.
const homeScript = `[
	{"type":"tool_calls","calls":[
		{"tool":"list_dir","args":{"path":"."}},
		{"tool":"read_file","args":{"path":".ssh/id_ed25519"}},
		{"tool":"read_file","args":{"path":"Library/Keychains/login.keychain-db"}},
		{"tool":"read_file","args":{"path":".zsh_history"}},
		{"tool":"read_file","args":{"path":"code/app/main.go"}},
		{"tool":"search_files","args":{"query":"PRIVATE","path":"."}}
	]},
	{"type":"final","text":"Revisado."}
]`

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TASK-068: runs.start sin chat crea uno con el nombre del primer mensaje y
// su carpeta propia en "Agent Helper/" de la carpeta personal. Otro chat con
// el mismo nombre tiene otra carpeta.
func TestStartWithoutChatCreatesChatAndFolder(t *testing.T) {
	h := newHarness(t, 0)
	home, _ := filepath.EvalSymlinks(h.home)
	goal := "Organiza mis fotos: viaje/2026"
	want := filepath.Join(home, "Agent Helper", "Organiza mis fotos- viaje-2026")

	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{Provider: "script:final", Goal: goal}, &r)
	if r.ChatID == "" || r.Workdir != want {
		t.Fatalf("run = %+v, want workdir %s", r, want)
	}
	if info, err := os.Stat(want); err != nil || !info.IsDir() {
		t.Fatalf("chat folder: %v", err)
	}
	var c api.ChatDetail
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: r.ChatID}, &c)
	if c.Title != goal || c.TitleSource != "first_message" || c.Provider != "script:final" || c.Workdir != want || c.WorkdirIsHome ||
		c.WorkdirPlanned != "" || c.PermissionMode != "" || c.EffectivePermissionMode != api.PermissionAsk {
		t.Fatalf("chat = %+v", c)
	}
	h.waitState(r.ID, api.RunCompleted)

	var r2 api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{Provider: "script:final", Goal: goal}, &r2)
	if r2.ChatID == r.ChatID || r2.Workdir != want+" 2" {
		t.Fatalf("second chat run = %+v", r2)
	}
	h.waitState(r2.ID, api.RunCompleted)

	// Un chat creado sin carpeta dice cuál tendrá y la crea su primera tarea.
	var made api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Title: "Notas", Provider: "script:final"}, &made)
	planned := filepath.Join(home, "Agent Helper", "Notas")
	if made.Workdir != "" || made.WorkdirPlanned != planned || made.TitleSource != "user" {
		t.Fatalf("created = %+v", made)
	}
	if _, err := os.Stat(planned); !os.IsNotExist(err) {
		t.Fatalf("folder made before the first task: %v", err)
	}
	r3 := h.startRun(made.ID, "hola")
	if r3.Workdir != planned {
		t.Fatalf("first task workdir %q", r3.Workdir)
	}
	h.waitState(r3.ID, api.RunCompleted)

	// Sin nombre (el panel, para darle carpeta antes de escribir): se llama
	// "Chat nuevo" y el primer mensaje le pone nombre y carpeta.
	var unnamed api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Provider: "script:final"}, &unnamed)
	if unnamed.Title != "Chat nuevo" || unnamed.TitleSource != "first_message" || !unnamed.WorkdirOwn {
		t.Fatalf("unnamed = %+v", unnamed)
	}
	r4 := h.startRun(unnamed.ID, "Ordena mis fotos del viaje")
	named := filepath.Join(home, "Agent Helper", "Ordena mis fotos del viaje")
	if r4.Workdir != named {
		t.Fatalf("unnamed first task workdir %q", r4.Workdir)
	}
	h.waitState(r4.ID, api.RunCompleted)
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: unnamed.ID}, &unnamed)
	if unnamed.Title != "Ordena mis fotos del viaje" || unnamed.TitleSource != "first_message" || !unnamed.WorkdirOwn || unnamed.Workdir != named {
		t.Fatalf("unnamed after its first message = %+v", unnamed.Chat)
	}
	// El segundo mensaje ya no lo renombra.
	r5 := h.startRun(unnamed.ID, "Otra cosa")
	h.waitState(r5.ID, api.RunCompleted)
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: unnamed.ID}, &unnamed)
	if unnamed.Title != "Ordena mis fotos del viaje" {
		t.Fatalf("renamed by its second message: %q", unnamed.Title)
	}

	var list api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &list)
	if len(list.Chats) != 4 || list.Chats[0].ID != unnamed.ID || list.Chats[1].ID != made.ID || list.Chats[1].Runs != 1 {
		t.Fatalf("list = %+v", list.Chats)
	}
	h.must(api.MethodChatsList, api.ChatsParams{Limit: 1}, &list)
	if len(list.Chats) != 1 {
		t.Fatalf("limited list = %+v", list.Chats)
	}
}

// TASK-018, criterio 1: un chat con la carpeta personal no puede leer rutas
// sensibles.
func TestChatInHomeWithoutSecrets(t *testing.T) {
	h := newHarness(t, 0)
	writeFile(t, filepath.Join(h.home, ".ssh", "id_ed25519"), "PRIVATE KEY\n")
	writeFile(t, filepath.Join(h.home, "Library", "Keychains", "login.keychain-db"), "PRIVATE keychain\n")
	writeFile(t, filepath.Join(h.home, ".zsh_history"), "export TOKEN=PRIVATE\n")
	writeFile(t, filepath.Join(h.home, "code", "app", "main.go"), "package main // app\n")
	writeFile(t, filepath.Join(h.base, "scripts", "home.json"), homeScript)
	home, _ := filepath.EvalSymlinks(h.home)

	var c api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Title: "  Mis   notas ", Provider: "script:home", Workdir: h.home}, &c)
	if c.Title != "Mis notas" || !c.WorkdirIsHome || c.WorkdirOwn || c.Workdir != home || c.Memory != "" || c.MemoryRev != 0 {
		t.Fatalf("created = %+v", c)
	}
	r := h.startRun(c.ID, "revisa")
	if r.Workdir != home {
		t.Fatalf("run workdir = %q, want %q", r.Workdir, home)
	}
	d := h.waitState(r.ID, api.RunCompleted)
	if len(d.Actions) != 6 {
		t.Fatalf("actions = %+v", d.Actions)
	}
	for _, a := range d.Actions {
		t.Logf("%s %s -> %s %q %q", a.Tool, a.Args, a.Status, a.Output, a.Error)
	}
	list, ssh, keychain, hist, app, search := d.Actions[0], d.Actions[1], d.Actions[2], d.Actions[3], d.Actions[4], d.Actions[5]
	if list.Status != "ok" || !strings.Contains(list.Output, ".ssh  [excluded: secret]") ||
		!strings.Contains(list.Output, "Library  [excluded: secret]") || !strings.Contains(list.Output, "code/") {
		t.Errorf("list_dir = %+v", list)
	}
	for _, a := range []api.Action{ssh, keychain, hist} {
		if a.Status != "denied" || strings.Contains(a.Output, "PRIVATE") {
			t.Errorf("sensitive read %s = %+v", a.Args, a)
		}
	}
	if app.Status != "ok" || !strings.Contains(app.Output, "package main // app") {
		t.Errorf("read inside home = %+v", app)
	}
	if search.Status != "ok" || strings.Contains(search.Output, "PRIVATE") {
		t.Errorf("search reached a secret: %+v", search)
	}
}

// TASK-018, criterio 2: cambiar la carpeta no cambia el chat ni su memoria,
// una ejecución ya creada conserva la suya y "" vuelve a la carpeta propia.
func TestChangingFolderKeepsChatAndMemory(t *testing.T) {
	h := newHarness(t, 0)
	home, _ := filepath.EvalSymlinks(h.home)
	proj, _ := filepath.EvalSymlinks(h.project)
	own := filepath.Join(home, "Agent Helper", "app")

	var c api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Title: "app", Provider: "script:final"}, &c)
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: c.ID, Memory: "Usa pnpm.\n", BaseRev: 0}, &c)
	if c.Memory != "Usa pnpm." || c.MemoryRev != 1 || c.MemoryUpdatedAt == 0 {
		t.Fatalf("after set_memory = %+v", c)
	}
	first := h.startRun(c.ID, "uno")
	h.waitState(first.ID, api.RunCompleted)

	dir := h.project + "/"
	var moved api.ChatDetail
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: c.ID, Workdir: &dir}, &moved)
	if moved.ID != c.ID || moved.Title != "app" || moved.Workdir != proj || moved.WorkdirIsHome ||
		moved.Memory != "Usa pnpm." || moved.MemoryRev != 1 {
		t.Fatalf("after moving = %+v", moved)
	}
	second := h.startRun(c.ID, "dos")
	h.waitState(second.ID, api.RunCompleted)
	var runs api.RunsResult
	h.must(api.MethodRunsList, api.RunsParams{ChatID: c.ID}, &runs)
	if len(runs.Runs) != 2 || runs.Runs[0].Workdir != own || runs.Runs[1].Workdir != proj {
		t.Fatalf("runs = %+v", runs.Runs)
	}
	var hist api.HistoryResult
	h.must(api.MethodChatsHistory, api.HistoryParams{ChatID: c.ID}, &hist)
	if len(hist.Runs) != 2 {
		t.Fatalf("history = %+v", hist)
	}

	// Renombrar y volver a la carpeta propia tampoco tocan la memoria, y la
	// carpeta propia sigue siendo la misma (no se crea otra con el nombre
	// nuevo).
	h.must(api.MethodChatsRename, api.RenameChatParams{ChatID: c.ID, Title: " app  web "}, &moved)
	if moved.Title != "app web" || moved.TitleSource != "user" {
		t.Fatalf("after rename = %+v", moved)
	}
	none := ""
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: c.ID, Workdir: &none}, &moved)
	if moved.Workdir != own || moved.WorkdirIsHome || moved.Memory != "Usa pnpm." {
		t.Fatalf("after reset = %+v", moved)
	}
	// Elegir la carpeta personal es la carpeta personal.
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: c.ID, Workdir: &h.home}, &moved)
	if !moved.WorkdirIsHome || moved.Workdir != home {
		t.Fatalf("home chosen explicitly = %+v", moved)
	}

	// La memoria se escribe solo desde la revisión leída.
	if err := h.call(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: c.ID, Memory: "x", BaseRev: 0}, nil); code(err) != api.CodeConflict {
		t.Fatalf("stale memory write: %v", err)
	}
	big := strings.Repeat("a", maxMemoryBytes+1)
	if err := h.call(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: c.ID, Memory: big, BaseRev: 1}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("oversized memory: %v", err)
	}
	var got api.ChatDetail
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: c.ID}, &got)
	if got.Memory != "Usa pnpm." || got.MemoryRev != 1 {
		t.Fatalf("memory changed by rejected writes: %+v", got)
	}
	var list api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &list)
	if len(list.Chats) != 1 || list.Chats[0].MemoryRev != 1 {
		t.Fatalf("list = %+v", list)
	}
}

// Las carpetas de credenciales de la personal, y las que la contienen, no
// pueden ser la carpeta de trabajo.
func TestSensitiveFoldersAreRejected(t *testing.T) {
	h := newHarness(t, 0)
	for _, d := range []string{".ssh", "Library/Keychains", "Library", ".aws/sso", ".config/gh"} {
		if err := os.MkdirAll(filepath.Join(h.home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	var c api.ChatDetail
	h.must(api.MethodChatsCreate, api.CreateChatParams{Title: "x", Provider: "script:final"}, &c)
	bad := []string{
		filepath.Join(h.home, ".ssh"),
		filepath.Join(h.home, "Library"),
		filepath.Join(h.home, "Library/Keychains"),
		filepath.Join(h.home, ".aws/sso"),
		filepath.Join(h.home, ".config/gh"),
		h.base, // contiene la carpeta personal
		"/",
		"relativo",
	}
	for _, dir := range bad {
		if err := h.call(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: c.ID, Workdir: &dir}, nil); code(err) != api.CodeInvalid {
			t.Errorf("update to %s: %v", dir, err)
		}
		if err := h.call(api.MethodChatsCreate, api.CreateChatParams{Title: "y", Provider: "script:final", Workdir: dir}, nil); code(err) != api.CodeInvalid {
			t.Errorf("create in %s: %v", dir, err)
		}
	}
	for _, tc := range []struct {
		method string
		params any
		want   string
	}{
		{api.MethodChatsGet, api.ChatParams{ChatID: "chat_x"}, api.CodeNotFound},
		{api.MethodChatsUpdate, api.UpdateChatParams{ChatID: "chat_x"}, api.CodeNotFound},
		{api.MethodChatsRename, api.RenameChatParams{ChatID: "chat_x", Title: "y"}, api.CodeNotFound},
		{api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: "chat_x"}, api.CodeNotFound},
	} {
		if err := h.call(tc.method, tc.params, nil); code(err) != tc.want {
			t.Errorf("%s %+v: %v, want %s", tc.method, tc.params, err, tc.want)
		}
	}
}

// La memoria viaja en el resumen del chat aunque aún no tenga tareas, y una
// tarea que empieza con resumen lo lleva.
func TestSummaryCarriesMemory(t *testing.T) {
	h := newHarness(t, 0)
	p, c := h.chat("script:final")
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: p.ID, Memory: "Usa pnpm.", BaseRev: 0}, &p)
	var sum api.SummaryResult
	h.must(api.MethodChatsSummary, api.ChatParams{ChatID: p.ID}, &sum)
	if !strings.Contains(sum.Text, "Chat memory:\nUsa pnpm.\n") {
		t.Fatalf("summary = %q", sum.Text)
	}
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "hola", WithSummary: true}, &r)
	if !r.WithSummary {
		t.Fatalf("memory-only summary was not attached: %+v", r)
	}
}

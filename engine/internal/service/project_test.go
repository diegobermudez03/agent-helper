package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// homeScript recorre la carpeta personal: la lista, intenta leer zonas
// sensibles y lee un archivo de un proyecto del usuario.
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

// TASK-018, criterio 1: un proyecto sin carpeta elegida trabaja desde la
// carpeta personal y no puede leer rutas sensibles.
func TestProjectWithoutFolderWorksFromHomeWithoutSecrets(t *testing.T) {
	h := newHarness(t, 0)
	writeFile(t, filepath.Join(h.home, ".ssh", "id_ed25519"), "PRIVATE KEY\n")
	writeFile(t, filepath.Join(h.home, "Library", "Keychains", "login.keychain-db"), "PRIVATE keychain\n")
	writeFile(t, filepath.Join(h.home, ".zsh_history"), "export TOKEN=PRIVATE\n")
	writeFile(t, filepath.Join(h.home, "code", "app", "main.go"), "package main // app\n")
	writeFile(t, filepath.Join(h.base, "scripts", "home.json"), homeScript)
	home, _ := filepath.EvalSymlinks(h.home)

	var p api.ProjectDetail
	h.must(api.MethodProjectsCreate, api.CreateProjectParams{Name: "  Mis notas "}, &p)
	if p.Name != "Mis notas" || !p.WorkdirIsHome || p.Workdir != home || p.Root != home || p.Memory != "" || p.MemoryRev != 0 {
		t.Fatalf("created = %+v", p)
	}
	var c api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{ProjectID: p.ID, Title: "t", Provider: "script:home"}, &c)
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

// TASK-018, criterio 2: cambiar la carpeta no cambia el proyecto ni su
// memoria, y una ejecución ya creada conserva la suya.
func TestChangingFolderKeepsProjectAndMemory(t *testing.T) {
	h := newHarness(t, 0)
	home, _ := filepath.EvalSymlinks(h.home)
	proj, _ := filepath.EvalSymlinks(h.project)

	var p api.ProjectDetail
	h.must(api.MethodProjectsCreate, api.CreateProjectParams{Name: "app"}, &p)
	h.must(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "Usa pnpm.\n", BaseRev: 0}, &p)
	if p.Memory != "Usa pnpm." || p.MemoryRev != 1 || p.MemoryUpdatedAt == 0 {
		t.Fatalf("after set_memory = %+v", p)
	}
	var c api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{ProjectID: p.ID, Title: "t", Provider: "script:final"}, &c)
	first := h.startRun(c.ID, "uno")
	h.waitState(first.ID, api.RunCompleted)

	dir := h.project + "/"
	var moved api.ProjectDetail
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, Workdir: &dir}, &moved)
	if moved.ID != p.ID || moved.Name != "app" || moved.Workdir != proj || moved.WorkdirIsHome ||
		moved.Memory != "Usa pnpm." || moved.MemoryRev != 1 {
		t.Fatalf("after moving = %+v", moved)
	}
	second := h.startRun(c.ID, "dos")
	h.waitState(second.ID, api.RunCompleted)
	var runs api.RunsResult
	h.must(api.MethodRunsList, api.RunsParams{ChatID: c.ID}, &runs)
	if len(runs.Runs) != 2 || runs.Runs[0].Workdir != home || runs.Runs[1].Workdir != proj {
		t.Fatalf("runs = %+v", runs.Runs)
	}
	var hist api.HistoryResult
	h.must(api.MethodProjectsHistory, api.HistoryParams{ProjectID: p.ID}, &hist)
	if len(hist.Runs) != 2 {
		t.Fatalf("history = %+v", hist)
	}

	// Renombrar y volver a la carpeta personal tampoco tocan la memoria.
	name, none := "app web", ""
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, Name: &name, Workdir: &none}, &moved)
	if moved.Name != "app web" || !moved.WorkdirIsHome || moved.Workdir != home || moved.Memory != "Usa pnpm." {
		t.Fatalf("after reset = %+v", moved)
	}
	// Elegir la carpeta personal explícitamente equivale a no elegir.
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, Workdir: &h.home}, &moved)
	if !moved.WorkdirIsHome {
		t.Fatalf("home chosen explicitly = %+v", moved)
	}

	// La memoria se escribe solo desde la revisión leída.
	if err := h.call(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "x", BaseRev: 0}, nil); code(err) != api.CodeConflict {
		t.Fatalf("stale memory write: %v", err)
	}
	big := strings.Repeat("a", maxMemoryBytes+1)
	if err := h.call(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: big, BaseRev: 1}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("oversized memory: %v", err)
	}
	var got api.ProjectDetail
	h.must(api.MethodProjectsGet, api.ProjectParams{ProjectID: p.ID}, &got)
	if got.Memory != "Usa pnpm." || got.MemoryRev != 1 {
		t.Fatalf("memory changed by rejected writes: %+v", got)
	}
	var list api.ProjectsResult
	h.must(api.MethodProjectsList, nil, &list)
	if len(list.Projects) != 1 || list.Projects[0].MemoryRev != 1 {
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
	var p api.ProjectDetail
	h.must(api.MethodProjectsCreate, api.CreateProjectParams{Name: "x"}, &p)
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
		if err := h.call(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, Workdir: &dir}, nil); code(err) != api.CodeInvalid {
			t.Errorf("update to %s: %v", dir, err)
		}
		if err := h.call(api.MethodProjectsCreate, api.CreateProjectParams{Name: "y", Workdir: dir}, nil); code(err) != api.CodeInvalid {
			t.Errorf("create in %s: %v", dir, err)
		}
		if err := h.call(api.MethodProjectsAdd, api.AddProjectParams{Root: dir}, nil); code(err) != api.CodeInvalid {
			t.Errorf("add %s: %v", dir, err)
		}
	}
	for _, tc := range []struct {
		method string
		params any
		want   string
	}{
		{api.MethodProjectsCreate, api.CreateProjectParams{Name: "  "}, api.CodeInvalid},
		{api.MethodProjectsGet, api.ProjectParams{ProjectID: "prj_x"}, api.CodeNotFound},
		{api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: "prj_x"}, api.CodeNotFound},
		{api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: "prj_x"}, api.CodeNotFound},
	} {
		if err := h.call(tc.method, tc.params, nil); code(err) != tc.want {
			t.Errorf("%s %+v: %v, want %s", tc.method, tc.params, err, tc.want)
		}
	}
}

// La memoria viaja en el resumen para otro chat, aunque el proyecto aún no
// tenga ejecuciones.
func TestSummaryCarriesMemory(t *testing.T) {
	h := newHarness(t, 0)
	var p api.ProjectDetail
	h.must(api.MethodProjectsCreate, api.CreateProjectParams{Name: "app"}, &p)
	h.must(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "Usa pnpm.", BaseRev: 0}, &p)
	var sum api.SummaryResult
	h.must(api.MethodProjectsSummary, api.ProjectParams{ProjectID: p.ID}, &sum)
	if !strings.Contains(sum.Text, "Project memory:\nUsa pnpm.\n") {
		t.Fatalf("summary = %q", sum.Text)
	}
	var c api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{ProjectID: p.ID, Title: "t", Provider: "script:final"}, &c)
	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "hola", WithSummary: true}, &r)
	if !r.WithSummary {
		t.Fatalf("memory-only summary was not attached: %+v", r)
	}
}

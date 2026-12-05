package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/projfile"
)

// exportBytes exporta un proyecto por la API y junta los trozos.
func (h *harness) exportBytes(projectID string) (api.ExportResult, []byte) {
	h.t.Helper()
	var ex api.ExportResult
	h.must(api.MethodProjectsExport, api.ProjectParams{ProjectID: projectID}, &ex)
	var data []byte
	for i := 0; i < ex.Chunks; i++ {
		var c api.ChunkResult
		h.must(api.MethodProjectsExportChunk, api.ChunkParams{TransferID: ex.TransferID, Index: i}, &c)
		b, err := base64.StdEncoding.DecodeString(c.Data)
		if err != nil {
			h.t.Fatal(err)
		}
		data = append(data, b...)
	}
	if len(data) != ex.Size {
		h.t.Fatalf("export: got %d bytes, want %d", len(data), ex.Size)
	}
	return ex, data
}

// upload sube data en parts trozos; devuelve el resultado del último o el
// error.
func (h *harness) upload(data []byte, parts int) (api.UploadResult, error) {
	h.t.Helper()
	var res api.UploadResult
	id := ""
	step := (len(data) + parts - 1) / parts
	for i := 0; i < parts; i++ {
		chunk := data[min(i*step, len(data)):min((i+1)*step, len(data))]
		res = api.UploadResult{}
		if err := h.call(api.MethodProjectsUpload, api.UploadParams{TransferID: id, Data: base64.StdEncoding.EncodeToString(chunk), Done: i == parts-1}, &res); err != nil {
			return res, err
		}
		id = res.TransferID
	}
	return res, nil
}

// TASK-032: exportar un proyecto con memoria y tareas e importarlo con otro
// nombre y otra carpeta conserva la memoria, los chats y el historial, sin
// rutas del equipo en el archivo. Las tareas importadas no se pueden
// deshacer (sus copias se quedaron en el otro equipo).
func TestExportImportProject(t *testing.T) {
	h := newHarness(t, 0)
	// La respuesta final nombra rutas del equipo: la carpeta del proyecto y
	// la personal.
	final := fmt.Sprintf(`[{"type":"final","text":"Listo: %s/notes.txt y %s/Downloads/x.pdf"}]`, h.project, h.home)
	if err := os.WriteFile(filepath.Join(h.base, "scripts", "paths.json"), []byte(final), 0o600); err != nil {
		t.Fatal(err)
	}
	p, c := h.chat("script:patch")
	mode := api.PermissionNoAsk
	h.must(api.MethodProjectsUpdate, api.UpdateProjectParams{ProjectID: p.ID, PermissionMode: &mode}, nil)
	h.must(api.MethodProjectsSetMemory, api.SetMemoryParams{ProjectID: p.ID, Memory: "El proyecto es una tienda.", BaseRev: 0}, nil)
	r1 := h.startRun(c.ID, "crea notes.txt")
	h.waitState(r1.ID, api.RunCompleted)
	var c2 api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{ProjectID: p.ID, Title: "rutas", Provider: "script:paths"}, &c2)
	r2 := h.startRun(c2.ID, "dime dónde")
	h.waitState(r2.ID, api.RunCompleted)
	// Una tarea sin terminar no se exporta.
	_, c3 := h.chat("assisted:chatgpt")
	r3 := h.startRun(c3.ID, "a medias")
	h.waitState(r3.ID, api.RunAwaitingReply)

	ex, data := h.exportBytes(p.ID)
	if ex.Runs != 2 || ex.Chats != 3 || ex.Skipped != 1 || ex.FileName != "proj.agent-helper.zip" {
		t.Fatalf("export = %+v", ex)
	}
	// Leer el último trozo libera el archivo.
	if err := h.call(api.MethodProjectsExportChunk, api.ChunkParams{TransferID: ex.TransferID, Index: 0}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("chunk after the last: %v", err)
	}
	text := zipText(t, data)
	for _, leak := range []string{h.base, strings.TrimPrefix(h.base, "/private"), "/private/tmp", "prj_", "run_", "chat_"} {
		if strings.Contains(text, leak) {
			t.Fatalf("the file contains %q:\n%s", leak, text)
		}
	}
	if !strings.Contains(text, "Listo: <project folder>/notes.txt y ~/Downloads/x.pdf") || !strings.Contains(text, `"format": "agent-helper-project"`) {
		t.Fatalf("the paths were not replaced:\n%s", text)
	}

	// Subida en tres trozos e importación con otro nombre y otra carpeta.
	up, err := h.upload(data, 3)
	if err != nil {
		t.Fatal(err)
	}
	if up.Preview == nil || up.Preview.Name != "proj" || up.Preview.Runs != 2 || up.Preview.Chats != 3 || up.Preview.Memory != "El proyecto es una tienda." || up.Preview.ExportedAt == 0 {
		t.Fatalf("preview = %+v", up.Preview)
	}
	other := filepath.Join(h.base, "otra")
	if err := os.MkdirAll(other, 0o700); err != nil {
		t.Fatal(err)
	}
	var im api.ImportResult
	h.must(api.MethodProjectsImport, api.ImportParams{TransferID: up.TransferID, Name: "  Copia  ", Workdir: other}, &im)
	np := im.Project
	if np.ID == p.ID || np.Name != "Copia" || np.Memory != "El proyecto es una tienda." || np.PermissionMode != api.PermissionAsk ||
		!strings.HasSuffix(np.Workdir, "/otra") || im.Runs != 2 || im.Chats != 3 {
		t.Fatalf("imported = %+v", im)
	}
	if err := h.call(api.MethodProjectsImport, api.ImportParams{TransferID: up.TransferID}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("second import of the same upload: %v", err)
	}

	var orig, copied api.HistoryResult
	h.must(api.MethodProjectsHistory, api.HistoryParams{ProjectID: p.ID}, &orig)
	h.must(api.MethodProjectsHistory, api.HistoryParams{ProjectID: np.ID}, &copied)
	if copied.Total != 2 || orig.Total != 3 {
		t.Fatalf("history totals: original %d, copy %d", orig.Total, copied.Total)
	}
	byGoal := map[string]api.HistoryRun{}
	for _, r := range copied.Runs {
		byGoal[r.Goal] = r
	}
	got := byGoal["crea notes.txt"]
	if got.State != api.RunCompleted || got.FinalText != "Listo." || got.Actions != 2 || got.ChangesApplied != 1 || got.Provider != "script:patch" ||
		got.ProjectID != np.ID || got.ID == r1.ID || !strings.HasSuffix(got.Workdir, "/otra") {
		t.Fatalf("imported run = %+v", got)
	}
	if fin := byGoal["dime dónde"].FinalText; fin != "Listo: <project folder>/notes.txt y ~/Downloads/x.pdf" {
		t.Fatalf("final text = %q", fin)
	}
	var d api.RunDetail
	h.must(api.MethodRunsGet, api.RunParams{RunID: got.ID}, &d)
	if len(d.Actions) != 2 || d.Actions[1].Tool != "apply_patch" || d.Actions[1].Status != "ok" {
		t.Fatalf("imported actions = %+v", d.Actions)
	}
	var pre api.UndoPreview
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: got.ID}, &pre)
	if pre.CanUndo {
		t.Fatalf("an imported task can be undone: %+v", pre)
	}
	var chats api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{ProjectID: np.ID}, &chats)
	if len(chats.Chats) != 3 || chats.Chats[0].ActiveRunID != "" || chats.Chats[2].ActiveRunID != "" {
		t.Fatalf("imported chats = %+v", chats)
	}
	// El proyecto importado sigue trabajando, en "Preguntar".
	r4 := h.startRun(chats.Chats[0].ID, "otra vez")
	act := awaitingAction(t, h.waitState(r4.ID, api.RunAwaitingApproval))
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r4.ID, ActionID: act.ID, Approve: true}, nil)
	h.waitState(r4.ID, api.RunCompleted)
	if _, err := os.Stat(filepath.Join(other, "notes.txt")); err != nil {
		t.Fatalf("the imported project does not work in its folder: %v", err)
	}

	// Sin nombre ni carpeta: el nombre del archivo y la carpeta personal.
	up, err = h.upload(data, 1)
	if err != nil {
		t.Fatal(err)
	}
	im = api.ImportResult{}
	h.must(api.MethodProjectsImport, api.ImportParams{TransferID: up.TransferID}, &im)
	if im.Project.Name != "proj" || !im.Project.WorkdirIsHome {
		t.Fatalf("default import = %+v", im.Project)
	}
}

// TASK-032: un archivo que no es un proyecto, de una versión más nueva o
// dañado da un error claro y no crea nada.
func TestImportRejectsBadFiles(t *testing.T) {
	h := newHarness(t, 0)
	p, _ := h.chat("script:final")
	_, good := h.exportBytes(p.ID)

	withEntries := func(entries map[string]string) []byte {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for name, body := range entries {
			f, _ := zw.Create(name)
			io.WriteString(f, body)
		}
		zw.Close()
		return buf.Bytes()
	}
	manifest := func(v int) string {
		return fmt.Sprintf(`{"format":"agent-helper-project","version":%d,"name":"x"}`, v)
	}
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"texto", []byte("hola"), "no es un proyecto"},
		{"zip ajeno", withEntries(map[string]string{"a.txt": "x"}), "no es un proyecto"},
		{"otro formato", withEntries(map[string]string{"manifest.json": `{"format":"otro","version":1}`}), "no es un proyecto"},
		{"versión nueva", withEntries(map[string]string{"manifest.json": manifest(projfile.Version + 1), "project.json": "{}"}), "versión más nueva"},
		{"sin proyecto", withEntries(map[string]string{"manifest.json": manifest(1)}), "dañado"},
		{"json roto", withEntries(map[string]string{"manifest.json": manifest(1), "project.json": `{"project":`}), "dañado"},
		{"chat desconocido", withEntries(map[string]string{"manifest.json": manifest(1),
			"project.json": `{"project":{"name":"x"},"chats":[],"runs":[{"ref":"r1","chat":"c9","state":"completed","steps":[],"actions":[],"events":[]}]}`}), "dañado"},
		{"acción sin paso", withEntries(map[string]string{"manifest.json": manifest(1),
			"project.json": `{"project":{"name":"x"},"chats":[{"ref":"c1","provider":"script:final"}],"runs":[{"ref":"r1","chat":"c1","state":"completed","steps":[],"actions":[{"step":1,"idx":0,"tool":"read_file","state":"done"}],"events":[]}]}`}), "dañado"},
		{"cortado", good[:len(good)/2], "no es un proyecto"},
	}
	for _, tc := range cases {
		_, err := h.upload(tc.data, 1)
		if code(err) != api.CodeInvalid || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v (want %q)", tc.name, err, tc.want)
		}
	}
	var list api.ProjectsResult
	h.must(api.MethodProjectsList, nil, &list)
	if len(list.Projects) != 1 {
		t.Fatalf("projects = %+v", list.Projects)
	}
	if err := h.call(api.MethodProjectsImport, api.ImportParams{TransferID: "xfer_nope"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("unknown transfer: %v", err)
	}
	// Una subida sin terminar no se importa.
	var res api.UploadResult
	h.must(api.MethodProjectsUpload, api.UploadParams{Data: base64.StdEncoding.EncodeToString(good[:10])}, &res)
	if err := h.call(api.MethodProjectsImport, api.ImportParams{TransferID: res.TransferID}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("incomplete upload: %v", err)
	}
}

func zipText(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(rc)
		rc.Close()
		if !json.Valid(body) {
			t.Fatalf("%s is not JSON", f.Name)
		}
		b.WriteString(f.Name + "\n" + string(body) + "\n")
	}
	return b.String()
}

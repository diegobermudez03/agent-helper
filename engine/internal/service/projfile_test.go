package service

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/projfile"
)

// exportBytes exporta un chat por la API y junta los trozos.
func (h *harness) exportBytes(chatID string) (api.ExportResult, []byte) {
	h.t.Helper()
	var ex api.ExportResult
	h.must(api.MethodChatsExport, api.ChatParams{ChatID: chatID}, &ex)
	var data []byte
	for i := 0; i < ex.Chunks; i++ {
		var c api.ChunkResult
		h.must(api.MethodChatsExportChunk, api.ChunkParams{TransferID: ex.TransferID, Index: i}, &c)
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
		if err := h.call(api.MethodChatsUpload, api.UploadParams{TransferID: id, Data: base64.StdEncoding.EncodeToString(chunk), Done: i == parts-1}, &res); err != nil {
			return res, err
		}
		id = res.TransferID
	}
	return res, nil
}

// TASK-032 y TASK-068: exportar un chat con memoria y tareas e importarlo
// con otro nombre y otra carpeta conserva la memoria y el historial, sin
// rutas del equipo en el archivo. Las tareas importadas no se pueden
// deshacer (sus copias se quedaron en el otro equipo).
func TestExportImportChat(t *testing.T) {
	h := newHarness(t, 0)
	// La respuesta final nombra rutas del equipo: la carpeta del chat y la
	// personal.
	script := fmt.Sprintf(`[
		{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"notes.txt","base_version":"new","content":"hola\n"}}]},
		{"type":"final","text":"Listo: %s/notes.txt y %s/Downloads/x.pdf","memory":"## State\nnotes.txt creado"}
	]`, jsonText(h.project), jsonText(h.home))
	writeFile(t, filepath.Join(h.base, "scripts", "paths.json"), script)
	p, c := h.chat("script:paths")
	mode := api.PermissionNoAsk
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: p.ID, PermissionMode: &mode}, nil)
	h.must(api.MethodChatsSetMemory, api.SetMemoryParams{ChatID: p.ID, Memory: "El chat es una tienda.", BaseRev: 0}, nil)
	r1 := h.startRun(c.ID, "crea notes.txt")
	h.waitState(r1.ID, api.RunCompleted)
	var mem api.ChatDetail
	h.must(api.MethodChatsGet, api.ChatParams{ChatID: p.ID}, &mem)
	// Una tarea sin terminar no se exporta, y otro chat tampoco.
	_, other := h.chat("assisted:chatgpt")
	h.waitState(h.startRun(other.ID, "a medias").ID, api.RunAwaitingReply)

	ex, data := h.exportBytes(p.ID)
	if ex.Runs != 1 || ex.Chats != 1 || ex.Skipped != 0 || ex.FileName != "chat script-paths.agent-helper.zip" {
		t.Fatalf("export = %+v", ex)
	}
	// Leer el último trozo libera el archivo.
	if err := h.call(api.MethodChatsExportChunk, api.ChunkParams{TransferID: ex.TransferID, Index: 0}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("chunk after the last: %v", err)
	}
	text := zipText(t, data)
	for _, leak := range []string{h.base, strings.TrimPrefix(h.base, "/private"), "/private/tmp", "prj_", "run_", "chat_"} {
		if strings.Contains(text, leak) {
			t.Fatalf("the file contains %q:\n%s", leak, text)
		}
	}
	if !strings.Contains(text, "Listo: <chat folder>/notes.txt y ~/Downloads/x.pdf") || !strings.Contains(text, `"format": "agent-helper-project"`) {
		t.Fatalf("the paths were not replaced:\n%s", text)
	}

	// Subida en tres trozos e importación con otro nombre y otra carpeta.
	up, err := h.upload(data, 3)
	if err != nil {
		t.Fatal(err)
	}
	if up.Preview == nil || up.Preview.Name != "chat script:paths" || up.Preview.Runs != 1 || up.Preview.Chats != 1 ||
		up.Preview.Memory != mem.Memory || up.Preview.ExportedAt == 0 {
		t.Fatalf("preview = %+v", up.Preview)
	}
	dir := filepath.Join(h.base, "otra")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	var im api.ImportResult
	h.must(api.MethodChatsImport, api.ImportParams{TransferID: up.TransferID, Name: "  Copia  ", Workdir: dir}, &im)
	if len(im.Chats) != 1 || im.Runs != 1 {
		t.Fatalf("imported = %+v", im)
	}
	nc := im.Chats[0]
	if nc.ID == p.ID || nc.Title != "Copia" || nc.TitleSource != "user" || nc.Memory != mem.Memory || nc.MemoryRev != mem.MemoryRev ||
		nc.PermissionMode != "" || nc.EffectivePermissionMode != api.PermissionAsk || !strings.HasSuffix(nc.Workdir, string(filepath.Separator)+"otra") || nc.Runs != 1 {
		t.Fatalf("imported chat = %+v", nc)
	}
	if err := h.call(api.MethodChatsImport, api.ImportParams{TransferID: up.TransferID}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("second import of the same upload: %v", err)
	}

	var copied api.HistoryResult
	h.must(api.MethodChatsHistory, api.HistoryParams{ChatID: nc.ID}, &copied)
	if copied.Total != 1 {
		t.Fatalf("history total %d", copied.Total)
	}
	got := copied.Runs[0]
	if got.State != api.RunCompleted || got.Actions != 1 || got.ChangesApplied != 1 || got.Provider != "script:paths" ||
		got.ChatID != nc.ID || got.ID == r1.ID || !strings.HasSuffix(got.Workdir, string(filepath.Separator)+"otra") {
		t.Fatalf("imported run = %+v", got)
	}
	if fin := got.FinalText; fin != "Listo: <chat folder>/notes.txt y ~/Downloads/x.pdf" {
		t.Fatalf("final text = %q", fin)
	}
	var pre api.UndoPreview
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: got.ID}, &pre)
	if pre.CanUndo {
		t.Fatalf("an imported task can be undone: %+v", pre)
	}

	// Sin nombre ni carpeta: el nombre del archivo y una carpeta propia
	// nueva en "Agent Helper/", que es la carpeta propia del chat.
	up, err = h.upload(data, 1)
	if err != nil {
		t.Fatal(err)
	}
	im = api.ImportResult{}
	h.must(api.MethodChatsImport, api.ImportParams{TransferID: up.TransferID}, &im)
	home, _ := filepath.EvalSymlinks(h.home)
	own := filepath.Join(home, "Agent Helper", "chat script-paths")
	if len(im.Chats) != 1 || im.Chats[0].Title != "chat script:paths" || im.Chats[0].Workdir != own {
		t.Fatalf("default import = %+v", im.Chats)
	}
	if info, err := os.Stat(own); err != nil || !info.IsDir() {
		t.Fatalf("own folder of the imported chat: %v", err)
	}
	var back api.ChatDetail
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: im.Chats[0].ID, Workdir: &h.project}, nil)
	h.must(api.MethodChatsUpdate, api.UpdateChatParams{ChatID: im.Chats[0].ID, Workdir: ptr("")}, &back)
	if back.Workdir != own {
		t.Fatalf("back to the own folder = %+v", back)
	}
}

// TASK-068: un archivo de proyecto de antes (versión 1) da un chat por cada
// chat del proyecto, cada uno con su copia de la memoria y su carpeta.
func TestImportV1ProjectGivesOneChatPerChat(t *testing.T) {
	h := newHarness(t, 0)
	project := `{"project":{"name":"tienda","memory":"Usa pnpm.","memory_rev":3,"permission_mode":"no_ask","created_at":1},
		"chats":[{"ref":"c1","title":"uno","provider":"script:final","conversation":1,"created_at":1},
		         {"ref":"c2","title":"dos","provider":"assisted:chatgpt","conversation":2,"created_at":2}],
		"runs":[{"ref":"r1","chat":"c2","goal":"hola","limits":"{}","state":"completed","final_text":"Hecho.","intro":"full",
		         "created_at":3,"updated_at":4,"steps":[],"actions":[],"events":[]}]}`
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{
		"manifest.json": `{"format":"agent-helper-project","version":1,"name":"tienda","chats":2,"runs":1}`,
		"project.json":  project,
	} {
		f, _ := zw.Create(name)
		io.WriteString(f, body)
	}
	zw.Close()

	up, err := h.upload(buf.Bytes(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if up.Preview == nil || up.Preview.Name != "tienda" || up.Preview.Chats != 2 || up.Preview.Runs != 1 || up.Preview.Memory != "Usa pnpm." {
		t.Fatalf("preview = %+v", up.Preview)
	}
	if err := h.call(api.MethodChatsImport, api.ImportParams{TransferID: up.TransferID, Name: "x"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("a name for two chats: %v", err)
	}
	var im api.ImportResult
	h.must(api.MethodChatsImport, api.ImportParams{TransferID: up.TransferID}, &im)
	home, _ := filepath.EvalSymlinks(h.home)
	if len(im.Chats) != 2 || im.Runs != 1 {
		t.Fatalf("imported = %+v", im)
	}
	for i, title := range []string{"uno", "dos"} {
		c := im.Chats[i]
		if c.Title != title || c.Memory != "Usa pnpm." || c.MemoryRev != 3 || c.PermissionMode != "" ||
			c.Workdir != filepath.Join(home, "Agent Helper", title) {
			t.Fatalf("chat %d = %+v", i, c)
		}
	}
	if im.Chats[0].Runs != 0 || im.Chats[1].Runs != 1 || im.Chats[1].Conversation != 2 {
		t.Fatalf("runs per chat: %+v", im.Chats)
	}
}

// TASK-032: un archivo que no es un chat exportado, de una versión más nueva
// o dañado da un error claro y no crea nada.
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
		{"texto", []byte("hola"), "import_not_chat"},
		{"zip ajeno", withEntries(map[string]string{"a.txt": "x"}), "import_not_chat"},
		{"otro formato", withEntries(map[string]string{"manifest.json": `{"format":"otro","version":1}`}), "import_not_chat"},
		{"versión nueva", withEntries(map[string]string{"manifest.json": manifest(projfile.Version + 1), "project.json": "{}"}), "import_newer"},
		{"sin contenido", withEntries(map[string]string{"manifest.json": manifest(1)}), "import_damaged"},
		{"json roto", withEntries(map[string]string{"manifest.json": manifest(1), "project.json": `{"project":`}), "import_damaged"},
		{"sin chats", withEntries(map[string]string{"manifest.json": manifest(2), "project.json": `{"chats":[],"runs":[]}`}), "import_damaged"},
		{"chat desconocido", withEntries(map[string]string{"manifest.json": manifest(1),
			"project.json": `{"project":{"name":"x"},"chats":[],"runs":[{"ref":"r1","chat":"c9","state":"completed","steps":[],"actions":[],"events":[]}]}`}), "import_damaged"},
		{"acción sin paso", withEntries(map[string]string{"manifest.json": manifest(2),
			"project.json": `{"chats":[{"ref":"c1","title":"x","provider":"script:final"}],"runs":[{"ref":"r1","chat":"c1","state":"completed","steps":[],"actions":[{"step":1,"idx":0,"tool":"read_file","state":"done"}],"events":[]}]}`}), "import_damaged"},
		{"cortado", good[:len(good)/2], "import_not_chat"},
	}
	for _, tc := range cases {
		_, err := h.upload(tc.data, 1)
		// El panel lo dice en el idioma de la persona por su motivo (ADR-0048).
		var ie *ipc.Error
		if code(err) != api.CodeInvalid || !errors.As(err, &ie) || ie.Reason != tc.want {
			t.Errorf("%s: %v (want reason %q)", tc.name, err, tc.want)
		}
	}
	var list api.ChatsResult
	h.must(api.MethodChatsList, api.ChatsParams{}, &list)
	if len(list.Chats) != 1 {
		t.Fatalf("chats = %+v", list.Chats)
	}
	if err := h.call(api.MethodChatsImport, api.ImportParams{TransferID: "xfer_nope"}, nil); code(err) != api.CodeInvalid {
		t.Fatalf("unknown transfer: %v", err)
	}
	// Una subida sin terminar no se importa.
	var res api.UploadResult
	h.must(api.MethodChatsUpload, api.UploadParams{Data: base64.StdEncoding.EncodeToString(good[:10])}, &res)
	if err := h.call(api.MethodChatsImport, api.ImportParams{TransferID: res.TransferID}, nil); code(err) != api.CodeInvalid {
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

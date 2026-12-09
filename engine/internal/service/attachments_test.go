package service

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// TASK-037: un archivo de fuera de la carpeta adjuntado al mensaje se lee,
// se cambia con aprobación y llega a run_command; su vecino sigue fuera de
// alcance; quitarlo quita el permiso; los secretos y los enlaces se rechazan.
func TestAttachmentsOverAPI(t *testing.T) {
	h := newHarness(t, 0)
	docs := filepath.Join(h.home, "Documentos")
	writeFile(t, filepath.Join(docs, "notas.txt"), "hola\nmundo\n")
	writeFile(t, filepath.Join(docs, "vecino.txt"), "privado\n")
	writeFile(t, filepath.Join(h.home, ".ssh", "id_ed25519"), "llave\n")
	writeFile(t, filepath.Join(docs, "server.pem"), "pem\n")
	if err := os.Symlink(filepath.Join(docs, "vecino.txt"), filepath.Join(docs, "enlace.txt")); err != nil {
		t.Fatal(err)
	}
	version := workspace.Version([]byte("hola\nmundo\n"))
	writeFile(t, filepath.Join(h.base, "scripts", "attach.json"), fmt.Sprintf(`[
		{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"@attached/notas.txt"}},{"tool":"read_file","args":{"path":"@attached/vecino.txt"}},{"tool":"list_dir","args":{"path":"@attached"}}]},
		{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"@attached/notas.txt","base_version":%q,"edits":[{"old_text":"mundo","new_text":"todos"}]}}]},
		{"type":"tool_calls","calls":[{"tool":"run_command","args":{"command":%q}}]},
		{"type":"final","text":"Listo."}
	]`, version, cmdCatAttached))
	writeFile(t, filepath.Join(h.base, "scripts", "reread.json"), `[
		{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"@attached/notas.txt"}}]},
		{"type":"final","text":"Listo."}
	]`)
	p, c := h.chat("script:attach")

	// Comprobación previa: nada queda autorizado.
	var chk api.CheckFilesResult
	h.must(api.MethodChatsCheckFiles, api.CheckFilesParams{ChatID: p.ID, Paths: []string{
		filepath.Join(docs, "notas.txt"), filepath.Join(h.project, "main.go"), filepath.Join(h.home, ".ssh", "id_ed25519"), filepath.Join(docs, "enlace.txt"),
	}}, &chk)
	if len(chk.Files) != 4 || chk.Files[0].Shown != "@attached/notas.txt" || chk.Files[0].Size != 11 || chk.Files[0].Kind != "text file" ||
		!chk.Files[1].InFolder || chk.Files[1].Shown != "main.go" || chk.Files[2].ErrorCode != "private" ||
		chk.Files[3].ErrorCode != "symlink" || chk.Files[3].ErrorParams["name"] != "enlace.txt" || !strings.Contains(chk.Files[3].Error, "shortcut") {
		t.Fatalf("check = %+v", chk.Files)
	}
	var list api.AttachmentsResult
	h.must(api.MethodChatsAttachments, api.ChatParams{ChatID: p.ID}, &list)
	if len(list.Attachments) != 0 {
		t.Fatalf("check_files attached %+v", list.Attachments)
	}

	// Un secreto o un enlace hacen fallar el mensaje sin autorizar nada.
	for _, bad := range []string{filepath.Join(docs, "server.pem"), filepath.Join(docs, "enlace.txt"), filepath.Join(h.home, ".ssh", "id_ed25519")} {
		err := h.call(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "lee", Attachments: []string{filepath.Join(docs, "notas.txt"), bad}}, nil)
		if code(err) != api.CodeInvalid {
			t.Fatalf("%s: %v", bad, err)
		}
	}
	h.must(api.MethodChatsAttachments, api.ChatParams{ChatID: p.ID}, &list)
	if len(list.Attachments) != 0 {
		t.Fatalf("a failed start left %+v", list.Attachments)
	}

	var r api.Run
	h.must(api.MethodRunsStart, api.StartRunParams{ChatID: c.ID, Goal: "resume mis notas",
		Attachments: []string{filepath.Join(docs, "notas.txt"), filepath.Join(h.project, "main.go")}}, &r)
	if r.Goal != "resume mis notas" || !slices.Equal(r.Attachments, []string{"@attached/notas.txt", "main.go"}) {
		t.Fatalf("run goal %q attachments %q", r.Goal, r.Attachments)
	}
	raw, err := h.st.GetRun(t.Context(), r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw.Goal, `- "@attached/notas.txt" (text file, 11 bytes, outside the working folder`) || !strings.Contains(raw.Goal, `"`+command.EnvRef("ATTACHED_1")+`"`) ||
		!strings.Contains(raw.Goal, `- "main.go" (file, 13 bytes)`) || strings.Contains(raw.Goal, h.home) {
		t.Fatalf("goal sent to the AI:\n%s", raw.Goal)
	}

	d := h.waitState(r.ID, api.RunAwaitingApproval)
	if d.Actions[0].Status != "ok" || !strings.Contains(d.Actions[0].Output, "mundo") {
		t.Fatalf("read attachment %+v", d.Actions[0])
	}
	if d.Actions[1].Status == "ok" || !strings.Contains(d.Actions[1].Error, "not an attached file") {
		t.Fatalf("read neighbour %+v", d.Actions[1])
	}
	if d.Actions[2].Status == "ok" {
		t.Fatalf("list attachments %+v", d.Actions[2])
	}
	a := awaitingAction(t, d)
	if a.Tool != "apply_patch" || a.Proposal == nil || a.Proposal.Path != "@attached/notas.txt" {
		t.Fatalf("patch %+v", a)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, "notas.txt")); string(b) != "hola\nmundo\n" {
		t.Fatalf("written before approval: %q", b)
	}
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: a.ID, Approve: true}, nil)
	d = h.waitState(r.ID, api.RunAwaitingApproval)
	if b, _ := os.ReadFile(filepath.Join(docs, "notas.txt")); string(b) != "hola\ntodos\n" {
		t.Fatalf("after approval: %q", b)
	}
	a = awaitingAction(t, d)
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: a.ID, Approve: true}, nil)
	d = h.waitState(r.ID, api.RunCompleted)
	if cmd := d.Actions[len(d.Actions)-1]; cmd.Status != "ok" || !strings.Contains(cmd.Output, "todos") {
		t.Fatalf("command %+v", cmd)
	}
	if b, _ := os.ReadFile(filepath.Join(docs, "vecino.txt")); string(b) != "privado\n" {
		t.Fatal("neighbour changed")
	}

	// La lista del chat y quitar el adjunto.
	h.must(api.MethodChatsAttachments, api.ChatParams{ChatID: p.ID}, &list)
	if len(list.Attachments) != 1 || list.Attachments[0].Shown != "@attached/notas.txt" || list.Attachments[0].Size != 11 {
		t.Fatalf("attachments %+v", list.Attachments)
	}
	h.must(api.MethodChatsDetach, api.DetachParams{ChatID: p.ID, AttachmentID: list.Attachments[0].ID}, &list)
	if len(list.Attachments) != 0 {
		t.Fatalf("after detach %+v", list.Attachments)
	}
	var c2 api.Chat
	h.must(api.MethodChatsCreate, api.CreateChatParams{Workdir: h.project, Title: "otro", Provider: "script:reread"}, &c2)
	r2 := h.startRun(c2.ID, "vuelve a leer")
	d = h.waitState(r2.ID, api.RunCompleted)
	if d.Actions[0].Status == "ok" || !strings.Contains(d.Actions[0].Error, "not an attached file") {
		t.Fatalf("read after detach %+v", d.Actions[0])
	}
}

func TestAttachmentsOf(t *testing.T) {
	goal := "hola\n\n" + attachHeader + "\n- \"@attached/foto (1).jpg\" (image, 3 KB)\n- \"docs/a \\\"b\\\".txt\" (file, 1 bytes)"
	g, list := attachmentsOf(goal)
	if g != "hola" || !slices.Equal(list, []string{"@attached/foto (1).jpg", `docs/a "b".txt`}) {
		t.Fatalf("%q %q", g, list)
	}
	odd := "hola\n\n" + attachHeader + "\nesto lo escribió el usuario"
	if g, list := attachmentsOf(odd); g != odd || list != nil {
		t.Fatalf("%q %q", g, list)
	}
}

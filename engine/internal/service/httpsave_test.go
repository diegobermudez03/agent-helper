package service

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
)

// Una descarga con save_as (TASK-059) es un cambio de archivo: la tarjeta
// dice dónde se guarda, el archivo sale en los de la tarea y se deshace.
func TestHTTPSaveAsUndo(t *testing.T) {
	png := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0, 0xff, 7}, 1000)...)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(png)
	}))
	defer srv.Close()
	h := newHarness(t, 0)
	script := fmt.Sprintf(`[
		{"type":"tool_calls","calls":[{"tool":"http_request","args":{"method":"GET","url":%q,"save_as":"img/logo.png"}}]},
		{"type":"final","text":"Descargado."}
	]`, srv.URL+"/logo.png")
	if err := os.WriteFile(filepath.Join(h.base, "scripts", "save.json"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	_, c := h.chat("script:save")
	r := h.startRun(c.ID, "baja el logo")
	d := h.waitState(r.ID, api.RunAwaitingApproval)
	e := d.Actions[0].Effect
	if e == nil || e.Kind != "http" || e.SaveAs != "img/logo.png" || e.SaveReplaces || e.SaveTask {
		t.Fatalf("http view %+v", d.Actions[0])
	}
	h.must(api.MethodRunsDecide, api.DecideParams{RunID: r.ID, ActionID: d.Actions[0].ID, Approve: true}, nil)
	h.waitState(r.ID, api.RunCompleted)
	saved := filepath.Join(h.project, "img", "logo.png")
	if b, err := os.ReadFile(saved); err != nil || !bytes.Equal(b, png) {
		t.Fatalf("saved %d bytes, %v", len(b), err)
	}

	var files api.RunFilesResult
	h.must(api.MethodRunsFiles, api.RunParams{RunID: r.ID}, &files)
	if len(files.Files) != 1 || files.Files[0].Path != "img/logo.png" || !files.Files[0].Exists {
		t.Fatalf("files = %+v", files)
	}
	var pre api.UndoPreview
	h.must(api.MethodRunsUndoPreview, api.RunParams{RunID: r.ID}, &pre)
	if !pre.CanUndo || pre.Ready != 1 || len(pre.Items) != 1 || pre.Items[0].Path != "img/logo.png" {
		t.Fatalf("preview = %+v", pre)
	}
	var res api.UndoResult
	h.must(api.MethodRunsUndo, api.UndoParams{RunID: r.ID}, &res)
	if !res.Complete {
		t.Fatalf("undo = %+v", res)
	}
	if _, err := os.Stat(filepath.Join(h.project, "img")); !os.IsNotExist(err) {
		t.Fatalf("undo left the download: %v", err)
	}
}

package nmhost

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

type opened struct {
	path   string
	reveal bool
}

// TASK-064: host.open_path abre solo un archivo que la tarea creó o cambió,
// dentro de su carpeta, sin enlaces en el camino; lo demás se rechaza con
// un motivo que el panel traduce.
func TestOpenPathOnlyOpensTheTaskFiles(t *testing.T) {
	dir := engineDir(t)
	base, err := filepath.EvalSymlinks(filepath.Dir(dir))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(base, "proj")
	outside := filepath.Join(base, "fuera")
	for _, d := range []string{filepath.Join(root, "sub"), outside} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(p string) string {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write(filepath.Join(root, "informe.docx"))
	other := write(filepath.Join(root, "otro.txt"))
	secret := write(filepath.Join(outside, "secreto.txt"))
	link := filepath.Join(root, "enlace.txt")
	if err := os.Symlink(secret, link); err != nil {
		t.Fatal(err)
	}
	// Una carpeta enlazada: la ruta pasa por un enlace aunque el archivo no lo sea.
	if err := os.Symlink(outside, filepath.Join(root, "atajo")); err != nil {
		t.Fatal(err)
	}
	viaLink := filepath.Join(root, "atajo", "secreto.txt")
	gone := filepath.Join(root, "borrado.txt")
	dirEntry := filepath.Join(root, "sub")

	files := []api.TaskFile{
		{Path: "informe.docx", Abs: good, Root: root, Op: "command", Exists: true},
		{Path: "borrado.txt", Abs: gone, Root: root, Op: "created"},
		{Path: "otro.txt", Abs: other, Root: root, Op: "deleted"},
		{Path: "enlace.txt", Abs: link, Root: root, Op: "changed"},
		{Path: "atajo/secreto.txt", Abs: viaLink, Root: root, Op: "changed"},
		{Path: "../fuera/secreto.txt", Abs: secret, Root: root, Op: "changed"},
		{Path: "sub", Abs: dirEntry, Root: root, Op: "changed"},
	}
	var asked []string
	startEngine(t, dir, ipc.ProtocolVersion, map[string]ipc.Handler{
		api.MethodRunsFiles: func(_ context.Context, p json.RawMessage) (any, error) {
			var rp api.RunParams
			json.Unmarshal(p, &rp)
			asked = append(asked, rp.RunID)
			if rp.RunID != "run_1" {
				return nil, &ipc.Error{Code: "not_found", Message: "no such run"}
			}
			return api.RunFilesResult{RunID: rp.RunID, Files: files}, nil
		},
	})
	var calls []opened
	c := runHost(t, dir, func(h *Host) {
		h.OpenPath = func(_ context.Context, path string, reveal bool) error {
			calls = append(calls, opened{path, reveal})
			return nil
		}
	})
	if r := c.call(MethodOpenPath, OpenPathParams{RunID: "run_1", Path: good}); code(r) != ipc.CodeHelloRequired {
		t.Fatalf("open before hello: %+v", r)
	}
	c.hello()

	// Lo que sí se abre: el archivo de la tarea, y "Mostrar en la carpeta".
	for _, reveal := range []bool{false, true} {
		r := c.call(MethodOpenPath, OpenPathParams{RunID: "run_1", Path: good, Reveal: reveal})
		if r.Error != nil || string(r.Result) != `{"opened":true}` {
			t.Fatalf("open %v: %+v", reveal, r)
		}
	}
	if len(calls) != 2 || calls[0] != (opened{good, false}) || calls[1] != (opened{good, true}) {
		t.Fatalf("opener calls = %+v", calls)
	}

	for _, tc := range []struct {
		name, run, path, code, reason string
	}{
		{"not in the task", "run_1", filepath.Join(root, "nuevo.txt"), CodeNotAllowed, ReasonOpenNotInTask},
		{"deleted by the task", "run_1", other, CodeNotAllowed, ReasonOpenNotInTask},
		{"outside the root", "run_1", secret, CodeNotAllowed, ReasonOpenNotInTask},
		{"symlink", "run_1", link, CodeNotAllowed, ReasonOpenLink},
		{"through a linked folder", "run_1", viaLink, CodeNotAllowed, ReasonOpenLink},
		{"missing", "run_1", gone, CodeNotAllowed, ReasonOpenMissing},
		{"a folder", "run_1", dirEntry, CodeNotAllowed, ReasonOpenMissing},
		{"relative", "run_1", "informe.docx", CodeNotAllowed, ReasonOpenNotInTask},
		{"lexical escape", "run_1", root + "/sub/../informe.docx/../../fuera/secreto.txt", CodeNotAllowed, ReasonOpenNotInTask},
		{"unknown task", "run_2", good, "not_found", ""},
		{"no path", "run_1", "", ipc.CodeBadRequest, ""},
	} {
		r := c.call(MethodOpenPath, OpenPathParams{RunID: tc.run, Path: tc.path})
		if r.Error == nil || r.Error.Code != tc.code || r.Error.Reason != tc.reason {
			t.Errorf("%s: %+v", tc.name, r.Error)
		}
	}
	if len(calls) != 2 {
		t.Fatalf("a rejected path reached the opener: %+v", calls)
	}
	if len(asked) == 0 || asked[0] != "run_1" {
		t.Fatalf("runs.files calls = %v", asked)
	}
}

// Sin abridor (un sistema que el host no conoce), unsupported.
func TestOpenPathUnsupported(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)
	c.hello()
	if r := c.call(MethodOpenPath, OpenPathParams{RunID: "run_1", Path: "/x"}); code(r) != CodeUnsupported {
		t.Fatalf("open without opener: %+v", r)
	}
}

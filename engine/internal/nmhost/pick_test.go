package nmhost

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// fakePicker responde lo que la prueba le mande por answers; mientras tanto
// el "diálogo" está abierto.
type fakePicker struct {
	opened  chan string // prompt de cada diálogo abierto
	answers chan pickAnswer
	closed  chan error // ctx.Err() cuando el host cierra el diálogo
}

type pickAnswer struct {
	path string
	err  error
}

func newFakePicker() *fakePicker {
	return &fakePicker{opened: make(chan string, 4), answers: make(chan pickAnswer), closed: make(chan error, 4)}
}

func (f *fakePicker) pick(ctx context.Context, prompt string) (string, error) {
	f.opened <- prompt
	select {
	case a := <-f.answers:
		return a.path, a.err
	case <-ctx.Done():
		f.closed <- ctx.Err()
		return "", ctx.Err()
	}
}

func (c *chrome) send(method string, params any) uint64 {
	c.t.Helper()
	c.next++
	b, _ := json.Marshal(map[string]any{"id": c.next, "method": method, "params": params})
	c.sendRaw(b)
	return c.next
}

func pickResult(t *testing.T, r ipc.Response) PickFolderResult {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("pick: %+v", r.Error)
	}
	var p PickFolderResult
	if err := json.Unmarshal(r.Result, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

// Con el diálogo abierto el puerto sigue atendiendo; la ruta llega cuando el
// usuario elige. Un segundo diálogo a la vez responde busy.
func TestPickFolderDoesNotBlockThePort(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	f := newFakePicker()
	c := runHost(t, dir, func(h *Host) { h.PickFolder = f.pick })

	if r := c.call(MethodPickFolder, nil); code(r) != ipc.CodeHelloRequired {
		t.Fatalf("pick before hello: %+v", r)
	}
	c.hello()
	pickID := c.send(MethodPickFolder, PickFolderParams{Prompt: "Elige"})
	if got := <-f.opened; got != "Elige" {
		t.Fatalf("prompt = %q", got)
	}
	if r := c.call("echo", "hola"); r.Error != nil || string(r.Result) != `"hola"` {
		t.Fatalf("echo while the dialog is open: %+v", r)
	}
	if r := c.call(MethodPickFolder, nil); code(r) != CodeBusy {
		t.Fatalf("second dialog: %+v", r)
	}
	f.answers <- pickAnswer{path: "/Users/x/proyecto/"}
	r := c.recv()
	if r.ID != pickID {
		t.Fatalf("response id %d, want %d", r.ID, pickID)
	}
	if p := pickResult(t, r); p.Path != "/Users/x/proyecto" || p.Cancelled {
		t.Fatalf("pick = %+v", p)
	}

	// Cancelar, ruta relativa, error del diálogo y sistema sin diálogo.
	for _, tc := range []struct {
		answer pickAnswer
		code   string
		cancel bool
	}{
		{answer: pickAnswer{err: ErrPickCancelled}, cancel: true},
		{answer: pickAnswer{path: "relativa"}, code: ipc.CodeInternal},
		{answer: pickAnswer{err: errors.New("osascript: boom")}, code: ipc.CodeInternal},
		{answer: pickAnswer{err: ErrPickUnsupported}, code: CodeUnsupported},
	} {
		id := c.send(MethodPickFolder, nil)
		<-f.opened
		f.answers <- tc.answer
		r := c.recv()
		if r.ID != id || code(r) != tc.code {
			t.Fatalf("%+v: response %+v", tc.answer, r)
		}
		if tc.code == "" && pickResult(t, r).Cancelled != tc.cancel {
			t.Fatalf("%+v: %s", tc.answer, r.Result)
		}
	}
	if r := c.call(MethodPickFolder, "x"); code(r) != ipc.CodeBadRequest {
		t.Fatalf("bad params: %+v", r)
	}
}

func TestPickFolderUnsupported(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)
	c.hello()
	if r := c.call(MethodPickFolder, nil); code(r) != CodeUnsupported {
		t.Fatalf("pick without a picker: %+v", r)
	}
}

// Si Chrome cierra el puerto con el diálogo abierto, el diálogo se cierra y el
// host sale; si el usuario no responde a tiempo, también se cierra.
func TestPickFolderClosesWithThePort(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	f := newFakePicker()
	c := runHost(t, dir, func(h *Host) { h.PickFolder = f.pick; h.PickTimeout = 200 * time.Millisecond })
	c.hello()

	id := c.send(MethodPickFolder, nil)
	<-f.opened
	if r := c.recv(); r.ID != id || code(r) != ipc.CodeInternal {
		t.Fatalf("timeout: %+v", r)
	}
	if err := <-f.closed; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("closed by %v", err)
	}

	c.send(MethodPickFolder, nil)
	<-f.opened
	c.in.Close()
	select {
	case err := <-c.ended:
		if err != nil {
			t.Fatalf("Serve = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return with the dialog open")
	}
	if err := <-f.closed; !errors.Is(err, context.Canceled) {
		t.Fatalf("closed by %v", err)
	}
}

// host.pick_files comparte el diálogo con host.pick_folder: devuelve varias
// rutas limpias, una lista vacía es una cancelación y no se abren dos
// diálogos a la vez.
func TestPickFiles(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	f := newFakePicker()
	files := make(chan []string, 1)
	c := runHost(t, dir, func(h *Host) {
		h.PickFolder = f.pick
		h.PickFiles = func(ctx context.Context, prompt string) ([]string, error) {
			f.opened <- prompt
			select {
			case p := <-files:
				if p == nil {
					return nil, ErrPickCancelled
				}
				return p, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	})
	c.hello()
	id := c.send(MethodPickFiles, PickFolderParams{Prompt: "Adjuntar"})
	if got := <-f.opened; got != "Adjuntar" {
		t.Fatalf("prompt = %q", got)
	}
	if r := c.call(MethodPickFolder, nil); code(r) != CodeBusy {
		t.Fatalf("folder dialog while choosing files: %+v", r)
	}
	files <- []string{"/Users/x/Downloads/tesis.pdf", "/Users/x/a/../b.txt"}
	r := c.recv()
	var res PickFilesResult
	if r.ID != id || r.Error != nil || json.Unmarshal(r.Result, &res) != nil {
		t.Fatalf("response %+v", r)
	}
	if len(res.Paths) != 2 || res.Paths[0] != "/Users/x/Downloads/tesis.pdf" || res.Paths[1] != "/Users/x/b.txt" {
		t.Fatalf("paths = %v", res.Paths)
	}
	for _, answer := range [][]string{nil, {"relativa.txt"}} {
		id := c.send(MethodPickFiles, nil)
		<-f.opened
		files <- answer
		r := c.recv()
		res = PickFilesResult{}
		switch {
		case r.ID != id:
			t.Fatalf("%v: id %d", answer, r.ID)
		case answer == nil && (r.Error != nil || json.Unmarshal(r.Result, &res) != nil || !res.Cancelled):
			t.Fatalf("cancel: %+v", r)
		case answer != nil && code(r) != ipc.CodeInternal:
			t.Fatalf("relative: %+v", r)
		}
	}
}

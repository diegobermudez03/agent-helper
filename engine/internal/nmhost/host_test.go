package nmhost

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/internal/tmpdir"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// engine es un motor de prueba: el servidor ipc real con métodos de juguete.
type engine struct {
	dir    string
	cancel context.CancelFunc
	done   chan error
}

func engineDir(t *testing.T) string {
	t.Helper()
	base, err := tmpdir.Make("nmh")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	return filepath.Join(base, "engine")
}

func startEngine(t *testing.T, dir string, protocol int, extra ...map[string]ipc.Handler) *engine {
	t.Helper()
	methods := map[string]ipc.Handler{
		"echo": func(_ context.Context, p json.RawMessage) (any, error) { return p, nil },
		"big": func(context.Context, json.RawMessage) (any, error) {
			return strings.Repeat("x", MaxToChrome), nil
		},
		"fail": func(context.Context, json.RawMessage) (any, error) {
			return nil, &ipc.Error{Code: "not_found", Message: "no such run"}
		},
	}
	for _, m := range extra {
		for k, v := range m {
			methods[k] = v
		}
	}
	srv, err := ipc.Listen(ipc.ServerConfig{
		Dir: dir, Protocol: protocol, Engine: "test",
		Methods: methods,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	e := &engine{dir: dir, cancel: cancel, done: make(chan error, 1)}
	go func() { e.done <- srv.Serve(ctx) }()
	t.Cleanup(e.stop)
	return e
}

func (e *engine) stop() {
	e.cancel()
	select {
	case <-e.done:
	case <-time.After(5 * time.Second):
	}
}

// chrome simula el lado de Chrome: escribe en el stdin del host y lee su stdout.
type chrome struct {
	t     *testing.T
	in    *io.PipeWriter
	out   *io.PipeReader
	ended chan error
	next  uint64
}

func runHost(t *testing.T, dir string, opts ...func(*Host)) *chrome {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	h := &Host{
		Origin:  "chrome-extension://test/",
		Version: "test",
		Logf:    t.Logf,
		Connect: func(ctx context.Context, client string) (*ipc.Client, enginelink.Status, error) {
			// Sin binario de agentd: un motor caído es un error, no un lanzamiento.
			return enginelink.Connect(ctx, enginelink.Config{Dir: dir, Client: client, Agentd: "/nonexistent/agentd"})
		},
	}
	for _, o := range opts {
		o(h)
	}
	c := &chrome{t: t, in: inW, out: outR, ended: make(chan error, 1)}
	go func() {
		err := h.Serve(context.Background(), inR, outW)
		outW.Close()
		c.ended <- err
	}()
	t.Cleanup(func() { inW.Close(); outR.Close() })
	return c
}

// sendRaw escribe un mensaje como Chrome, que puede mandar hasta 64 MiB.
func (c *chrome) sendRaw(b []byte) {
	c.t.Helper()
	if _, err := c.in.Write(append(binary.NativeEndian.AppendUint32(nil, uint32(len(b))), b...)); err != nil {
		c.t.Fatal(err)
	}
}

func (c *chrome) recv() ipc.Response {
	c.t.Helper()
	b, err := ReadMessage(c.out, MaxToChrome)
	if err != nil {
		c.t.Fatalf("recv: %v", err)
	}
	var r ipc.Response
	if err := json.Unmarshal(b, &r); err != nil {
		c.t.Fatalf("recv %q: %v", b, err)
	}
	return r
}

// call envía una petición y devuelve la respuesta, comprobando el id.
func (c *chrome) call(method string, params any) ipc.Response {
	c.t.Helper()
	c.next++
	req := map[string]any{"id": c.next, "method": method}
	if params != nil {
		req["params"] = params
	}
	b, _ := json.Marshal(req)
	c.sendRaw(b)
	r := c.recv()
	if r.ID != c.next {
		c.t.Fatalf("%s: response id %d, want %d", method, r.ID, c.next)
	}
	return r
}

func (c *chrome) hello() HelloResult {
	c.t.Helper()
	r := c.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion, Client: "ext/test"})
	if r.Error != nil {
		c.t.Fatalf("hello: %v", r.Error)
	}
	var h HelloResult
	if err := json.Unmarshal(r.Result, &h); err != nil {
		c.t.Fatal(err)
	}
	return h
}

func code(r ipc.Response) string {
	if r.Error == nil {
		return ""
	}
	return r.Error.Code
}

func TestHelloPingAndForwarding(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)

	if r := c.call("ping", nil); code(r) != ipc.CodeHelloRequired {
		t.Errorf("ping before hello: %+v", r)
	}
	h := c.hello()
	if h.Protocol != ipc.ProtocolVersion || h.Engine != "test" || h.PID != os.Getpid() || h.Host != "test" || h.Launched {
		t.Errorf("hello = %+v", h)
	}
	if r := c.call("ping", nil); r.Error != nil || string(r.Result) != "{}" {
		t.Errorf("ping = %+v", r)
	}
	if r := c.call("echo", map[string]string{"a": "ñ"}); r.Error != nil || string(r.Result) != `{"a":"ñ"}` {
		t.Errorf("echo = %s %v", r.Result, r.Error)
	}
	// Los errores del motor pasan tal cual.
	if r := c.call("fail", nil); code(r) != "not_found" || r.Error.Message != "no such run" {
		t.Errorf("fail = %+v", r.Error)
	}
	if r := c.call("nope", nil); code(r) != ipc.CodeUnknownMethod {
		t.Errorf("unknown = %+v", r.Error)
	}
	if r := c.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion}); code(r) != ipc.CodeBadRequest {
		t.Errorf("second hello = %+v", r.Error)
	}
	// Un mensaje que no es JSON no cierra el puerto.
	c.sendRaw([]byte("not json"))
	if r := c.recv(); code(r) != ipc.CodeBadRequest {
		t.Errorf("bad json = %+v", r)
	}
	if r := c.call("ping", nil); r.Error != nil {
		t.Errorf("ping after bad json = %+v", r.Error)
	}
}

func TestExtensionProtocolMismatch(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)
	r := c.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion + 1, Client: "ext/new"})
	if code(r) != ipc.CodeProtocolMismatch || !strings.Contains(r.Error.Message, "extension speaks protocol") {
		t.Fatalf("hello = %+v", r.Error)
	}
	// Sigue sin saludo: el puerto no queda a medias.
	if r := c.call("ping", nil); code(r) != ipc.CodeHelloRequired {
		t.Errorf("ping = %+v", r.Error)
	}
}

func TestRunningEngineWithOtherProtocol(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion+7)
	c := runHost(t, dir)
	r := c.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion, Client: "ext/test"})
	if code(r) != ipc.CodeProtocolMismatch || !strings.Contains(r.Error.Message, "quit that engine") {
		t.Fatalf("hello = %+v", r.Error)
	}
}

func TestEngineUnavailable(t *testing.T) {
	c := runHost(t, engineDir(t))
	r := c.call("hello", ipc.HelloParams{Protocol: ipc.ProtocolVersion, Client: "ext/test"})
	if code(r) != CodeEngineUnavailable || !strings.Contains(r.Error.Message, "/nonexistent/agentd") {
		t.Fatalf("hello = %+v", r.Error)
	}
}

func TestReconnectsAfterEngineRestart(t *testing.T) {
	dir := engineDir(t)
	e := startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)
	c.hello()
	e.stop()
	if r := c.call("ping", nil); code(r) != CodeEngineUnavailable {
		t.Fatalf("ping with the engine down = %+v", r)
	}
	startEngine(t, dir, ipc.ProtocolVersion)
	if r := c.call("ping", nil); r.Error != nil {
		t.Errorf("ping after restart = %+v", r.Error)
	}
}

func TestLargeMessages(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)
	c.hello()

	// Una petición mayor que el límite del socket se descarta sin romper el flujo.
	c.sendRaw(append([]byte(`{"id":99,"method":"echo","params":"`), make([]byte, ipc.MaxMessageBytes)...))
	if r := c.recv(); code(r) != CodeTooLarge || r.ID != 0 {
		t.Errorf("huge request = %+v", r)
	}
	// Una que cabe por poco llega entera.
	s := strings.Repeat("y", 900<<10)
	if r := c.call("echo", s); r.Error != nil || len(r.Result) != len(s)+2 {
		t.Errorf("large echo: %v, %d bytes", r.Error, len(r.Result))
	}
	// Una respuesta que no cabe en el límite de Chrome se cambia por un error.
	if r := c.call("big", nil); code(r) != CodeTooLarge {
		t.Errorf("big = %+v", r.Error)
	}
	if r := c.call("ping", nil); r.Error != nil {
		t.Errorf("ping after big = %+v", r.Error)
	}
}

func TestChromeClosesPort(t *testing.T) {
	dir := engineDir(t)
	startEngine(t, dir, ipc.ProtocolVersion)
	c := runHost(t, dir)
	c.hello()
	c.in.Close()
	select {
	case err := <-c.ended:
		if err != nil {
			t.Errorf("Serve = %v, want nil on a clean close", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return when chrome closed stdin")
	}
}

func TestChromeDiesMidMessage(t *testing.T) {
	c := runHost(t, engineDir(t))
	c.in.Write([]byte{50, 0, 0, 0, '{'})
	c.in.Close()
	select {
	case err := <-c.ended:
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Errorf("Serve = %v, want ErrUnexpectedEOF", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve did not return")
	}
}

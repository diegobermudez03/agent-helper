package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shortDir crea un directorio bajo /tmp: t.TempDir en macOS da rutas que no
// caben en sun_path.
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "ipc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "engine")
}

func start(t *testing.T, cfg ServerConfig) (*Server, context.CancelFunc) {
	t.Helper()
	if cfg.Protocol == 0 {
		cfg.Protocol = 1
	}
	if cfg.Engine == "" {
		cfg.Engine = "test"
	}
	srv, err := Listen(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Serve: %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Serve did not return after cancel")
		}
	})
	return srv, cancel
}

func ctx5(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestPermissionsAndHello(t *testing.T) {
	dir := shortDir(t)
	srv, _ := start(t, ServerConfig{Dir: dir, Engine: "9.9.9"})

	dinfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := dinfo.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
	sinfo, err := os.Lstat(srv.Path())
	if err != nil {
		t.Fatal(err)
	}
	if sinfo.Mode().Type() != os.ModeSocket {
		t.Errorf("%s is not a socket", srv.Path())
	}
	if got := sinfo.Mode().Perm(); got != 0o600 {
		t.Errorf("socket mode = %o, want 600", got)
	}

	c, err := Dial(ctx5(t), srv.Path(), 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Hello.Engine != "9.9.9" || c.Hello.Protocol != 1 || c.Hello.PID != os.Getpid() {
		t.Errorf("hello = %+v", c.Hello)
	}
	if err := c.Call(ctx5(t), MethodPing, nil, nil); err != nil {
		t.Errorf("ping: %v", err)
	}
	var ie *Error
	if err := c.Call(ctx5(t), "nope", nil, nil); !errors.As(err, &ie) || ie.Code != CodeUnknownMethod {
		t.Errorf("unknown method: %v", err)
	}
}

func TestOpenDirIsRestricted(t *testing.T) {
	dir := shortDir(t)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	start(t, ServerConfig{Dir: dir})
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
}

func TestSecondServerRefused(t *testing.T) {
	dir := shortDir(t)
	first, cancel := start(t, ServerConfig{Dir: dir})

	if _, err := Listen(ServerConfig{Dir: dir, Protocol: 1}); !errors.Is(err, ErrAlreadyRunning) {
		t.Fatalf("second Listen: err = %v, want ErrAlreadyRunning", err)
	}
	// El primero sigue sirviendo y su socket no se tocó.
	c, err := Dial(ctx5(t), first.Path(), 1, "test")
	if err != nil {
		t.Fatalf("first server stopped answering: %v", err)
	}
	c.Close()

	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		srv, err := Listen(ServerConfig{Dir: dir, Protocol: 1})
		if err == nil {
			srv.Close()
			break
		}
		if !errors.Is(err, ErrAlreadyRunning) || time.Now().After(deadline) {
			t.Fatalf("Listen after the first closed: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestStaleSocketIsReplaced(t *testing.T) {
	dir := shortDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Un socket huérfano, como el de un motor que murió sin limpiar.
	path := filepath.Join(dir, SocketName)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	ln.SetUnlinkOnClose(false)
	ln.Close()
	if _, err := os.Lstat(path); err != nil {
		t.Fatalf("stale socket not left behind: %v", err)
	}
	srv, _ := start(t, ServerConfig{Dir: dir})
	c, err := Dial(ctx5(t), srv.Path(), 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestRegularFileInPlaceOfSocket(t *testing.T) {
	dir := shortDir(t)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, SocketName), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(ServerConfig{Dir: dir, Protocol: 1}); err == nil || !strings.Contains(err.Error(), "not a socket") {
		t.Fatalf("err = %v, want 'not a socket'", err)
	}
	// El candado se soltó al fallar.
	if err := os.Remove(filepath.Join(dir, SocketName)); err != nil {
		t.Fatal(err)
	}
	srv, err := Listen(ServerConfig{Dir: dir, Protocol: 1})
	if err != nil {
		t.Fatal(err)
	}
	srv.Close()
}

func TestProtocolMismatch(t *testing.T) {
	srv, _ := start(t, ServerConfig{Dir: shortDir(t), Protocol: 3})
	_, err := Dial(ctx5(t), srv.Path(), 2, "old-client")
	if !IsProtocolMismatch(err) {
		t.Fatalf("err = %v, want protocol_mismatch", err)
	}
	if !strings.Contains(err.Error(), "engine speaks protocol 3, client speaks 2") {
		t.Errorf("message = %v", err)
	}
}

// raw abre una conexión sin saludar y devuelve funciones para escribir una
// línea y leer una respuesta.
func raw(t *testing.T, path string) (send func(string), recv func() (Response, bool)) {
	t.Helper()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	c.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(c)
	send = func(s string) {
		if _, err := c.Write([]byte(s + "\n")); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	recv = func() (Response, bool) {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return Response{}, false
		}
		var resp Response
		if err := json.Unmarshal(line, &resp); err != nil {
			t.Fatalf("bad response %q: %v", line, err)
		}
		return resp, true
	}
	return send, recv
}

func TestHelloRequiredFirst(t *testing.T) {
	srv, _ := start(t, ServerConfig{Dir: shortDir(t)})
	send, recv := raw(t, srv.Path())
	send(`{"id":7,"method":"ping"}`)
	resp, ok := recv()
	if !ok || resp.ID != 7 || resp.Error == nil || resp.Error.Code != CodeHelloRequired {
		t.Fatalf("resp = %+v", resp)
	}
	if _, ok := recv(); ok {
		t.Error("connection still open after hello_required")
	}
}

func TestBadJSONClosesConnection(t *testing.T) {
	srv, _ := start(t, ServerConfig{Dir: shortDir(t)})
	send, recv := raw(t, srv.Path())
	send(`{not json`)
	resp, ok := recv()
	if !ok || resp.Error == nil || resp.Error.Code != CodeBadRequest {
		t.Fatalf("resp = %+v", resp)
	}
	if _, ok := recv(); ok {
		t.Error("connection still open after bad_request")
	}
}

func TestOversizedMessage(t *testing.T) {
	srv, _ := start(t, ServerConfig{Dir: shortDir(t)})
	c, err := net.Dial("unix", srv.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	r := bufio.NewReader(c)
	recv := func() (Response, bool) {
		line, err := r.ReadBytes('\n')
		var resp Response
		return resp, err == nil && json.Unmarshal(line, &resp) == nil
	}
	c.Write([]byte(`{"id":1,"method":"hello","params":{"protocol":1,"client":"x"}}` + "\n"))
	if resp, ok := recv(); !ok || resp.Error != nil {
		t.Fatalf("hello: %+v", resp)
	}
	// El motor corta a mitad de la escritura: el error de escritura es esperado.
	go c.Write([]byte(`{"id":2,"method":"ping","params":"` + strings.Repeat("a", MaxMessageBytes) + "\"}\n"))
	resp, ok := recv()
	if !ok || resp.Error == nil || resp.Error.Code != CodeBadRequest || !strings.Contains(resp.Error.Message, "larger") {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestCustomMethod(t *testing.T) {
	srv, _ := start(t, ServerConfig{Dir: shortDir(t), Methods: map[string]Handler{
		"echo": func(_ context.Context, p json.RawMessage) (any, error) {
			var s string
			if err := json.Unmarshal(p, &s); err != nil {
				return nil, &Error{Code: CodeBadRequest, Message: "want a string"}
			}
			if s == "boom" {
				return nil, errors.New("exploded")
			}
			return s + "!", nil
		},
	}})
	c, err := Dial(ctx5(t), srv.Path(), 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out string
	if err := c.Call(ctx5(t), "echo", "hola", &out); err != nil || out != "hola!" {
		t.Errorf("echo = %q, %v", out, err)
	}
	var ie *Error
	if err := c.Call(ctx5(t), "echo", 5, nil); !errors.As(err, &ie) || ie.Code != CodeBadRequest {
		t.Errorf("typed error: %v", err)
	}
	if err := c.Call(ctx5(t), "echo", "boom", nil); !errors.As(err, &ie) || ie.Code != CodeInternal || ie.Message != "exploded" {
		t.Errorf("internal error: %v", err)
	}
}

func TestCloseDisconnectsClientsAndRemovesSocket(t *testing.T) {
	srv, cancel := start(t, ServerConfig{Dir: shortDir(t)})
	c, err := Dial(ctx5(t), srv.Path(), 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	cancel()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Lstat(srv.Path()); errors.Is(err, os.ErrNotExist) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("socket still present after shutdown")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := c.Call(ctx5(t), MethodPing, nil, nil); err == nil {
		t.Error("call succeeded after shutdown")
	}
}

func TestSocketPathTooLong(t *testing.T) {
	if _, err := SocketPath("/" + strings.Repeat("d", 120)); err == nil {
		t.Error("want error for a path longer than sun_path")
	}
}

func TestCallHonoursContext(t *testing.T) {
	dir := shortDir(t)
	block := make(chan struct{})
	t.Cleanup(func() { close(block) })
	srv, _ := start(t, ServerConfig{Dir: dir, Methods: map[string]Handler{
		"slow": func(ctx context.Context, _ json.RawMessage) (any, error) {
			select {
			case <-block:
			case <-ctx.Done():
			}
			return nil, nil
		},
	}})
	c, err := Dial(ctx5(t), srv.Path(), 1, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := c.Call(ctx, "slow", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want deadline exceeded", err)
	}
}

// OnHello recibe el nombre del cliente de cada saludo aceptado y no los
// rechazados (TASK-076: la prueba gratuita empieza con la extensión).
func TestOnHelloGetsAcceptedClients(t *testing.T) {
	got := make(chan string, 4)
	srv, _ := start(t, ServerConfig{Dir: shortDir(t), Protocol: 3, OnHello: func(c string) { got <- c }})
	if _, err := Dial(ctx5(t), srv.Path(), 2, "old-client"); err == nil {
		t.Fatal("a mismatched hello was accepted")
	}
	select {
	case c := <-got:
		t.Fatalf("OnHello called for a rejected hello: %q", c)
	default:
	}
	c, err := Dial(ctx5(t), srv.Path(), 3, "ext/1 via agentd-host/1 chrome-extension://abc/")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	select {
	case name := <-got:
		if name != "ext/1 via agentd-host/1 chrome-extension://abc/" {
			t.Fatalf("OnHello client = %q", name)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("OnHello was not called")
	}
}

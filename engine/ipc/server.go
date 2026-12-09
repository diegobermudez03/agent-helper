package ipc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"sync"
)

// Handler atiende un método. Un *Error devuelto llega tal cual al cliente;
// cualquier otro error se informa como CodeInternal.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

// ServerConfig configura el servidor.
type ServerConfig struct {
	// Dir es el directorio del motor: socket, candado y registro.
	Dir string
	// Protocol es la versión de protocolo que habla el motor.
	Protocol int
	// Engine es la versión del binario del motor.
	Engine string
	// Methods son los métodos adicionales a hello y ping.
	Methods map[string]Handler
	// OnHello, si no es nil, se llama con el nombre del cliente cada vez que
	// un saludo es aceptado (TASK-076: la prueba gratuita empieza con el
	// primer saludo de la extensión).
	OnHello func(client string)
	// Logf recibe avisos de conexiones rechazadas; puede ser nil.
	Logf func(format string, args ...any)
}

// Server escucha en el socket del directorio del motor.
type Server struct {
	cfg  ServerConfig
	path string
	ln   *net.UnixListener
	lock *os.File

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
	wg     sync.WaitGroup

	closeOnce sync.Once
	closeDone chan struct{}
	closeErr  error
}

// Listen prepara el directorio, toma el candado y abre el socket. Devuelve
// ErrAlreadyRunning si otro motor ya sirve ese directorio.
func Listen(cfg ServerConfig) (*Server, error) {
	if cfg.Dir == "" {
		return nil, errors.New("ipc: empty dir")
	}
	dir, err := filepath.Abs(cfg.Dir)
	if err != nil {
		return nil, err
	}
	path, err := SocketPath(dir)
	if err != nil {
		return nil, err
	}
	if err := prepareDir(dir); err != nil {
		return nil, err
	}
	lock, err := lockFile(filepath.Join(dir, LockName))
	if err != nil {
		return nil, err
	}
	// Con el candado tomado, un socket que exista es de un motor caído.
	if info, err := os.Lstat(path); err == nil {
		if info.Mode().Type() != fs.ModeSocket {
			lock.Close()
			return nil, fmt.Errorf("%s exists and is not a socket", path)
		}
		if err := os.Remove(path); err != nil {
			lock.Close()
			return nil, err
		}
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		lock.Close()
		return nil, err
	}
	ln.SetUnlinkOnClose(true)
	// El directorio ya es 0700; el socket queda además en 0600.
	if err := os.Chmod(path, 0o600); err != nil {
		ln.Close()
		lock.Close()
		return nil, err
	}
	if cfg.Logf == nil {
		cfg.Logf = func(string, ...any) {}
	}
	return &Server{cfg: cfg, path: path, ln: ln, lock: lock, conns: map[net.Conn]struct{}{}, closeDone: make(chan struct{})}, nil
}

// Path es la ruta del socket.
func (s *Server) Path() string { return s.path }

// Serve acepta conexiones hasta que ctx termina o se llama a Close. Al volver,
// el socket está borrado, el candado suelto y las conexiones cerradas.
func (s *Server) Serve(ctx context.Context) error {
	stop := context.AfterFunc(ctx, func() { s.Close() })
	defer stop()
	defer func() {
		s.Close()
		s.wg.Wait()
	}()
	for {
		c, err := s.ln.AcceptUnix()
		if err != nil {
			s.mu.Lock()
			closed := s.closed
			s.mu.Unlock()
			if closed {
				return nil
			}
			return err
		}
		if err := checkPeer(c); err != nil {
			s.cfg.Logf("ipc: rejected connection (%v)", err)
			c.Close()
			continue
		}
		if !s.track(c) {
			c.Close()
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.untrack(c)
			s.serveConn(ctx, c)
		}()
	}
}

// Close deja de aceptar, cierra las conexiones, borra el socket y suelta el
// candado. Es idempotente.
// Close cierra el socket y suelta el candado. Quien lo llama mientras otra
// goroutine ya está cerrando espera a que termine: si no, Serve podría
// volver con el candado todavía tomado y el motor siguiente no arrancaría
// (TASK-043).
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		for c := range s.conns {
			c.Close()
		}
		s.mu.Unlock()
		s.closeErr = s.ln.Close()
		// Se suelta el candado después de borrar el socket, para que un motor
		// nuevo no encuentre el socket viejo con el candado libre y lo borre
		// mientras este todavía lo usa.
		s.lock.Close()
		close(s.closeDone)
	})
	<-s.closeDone
	return s.closeErr
}

func (s *Server) track(c net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.conns[c] = struct{}{}
	return true
}

func (s *Server) untrack(c net.Conn) {
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
	c.Close()
}

func (s *Server) serveConn(ctx context.Context, c net.Conn) {
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 0, 64<<10), MaxMessageBytes)
	enc := json.NewEncoder(c)
	reply := func(r Response) bool { return enc.Encode(r) == nil }

	helloDone := false
	for sc.Scan() {
		var req Request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil || req.Method == "" {
			reply(Response{ID: req.ID, Error: &Error{Code: CodeBadRequest, Message: "each line must be a JSON request with a method"}})
			return
		}
		if !helloDone {
			if req.Method != MethodHello {
				reply(Response{ID: req.ID, Error: &Error{Code: CodeHelloRequired, Message: `the first request must be "hello"`}})
				return
			}
			res, rerr := s.hello(req.Params)
			if rerr != nil {
				reply(Response{ID: req.ID, Error: rerr})
				return
			}
			if !reply(ok(req.ID, res)) {
				return
			}
			helloDone = true
			continue
		}
		if !reply(s.dispatch(ctx, req)) {
			return
		}
	}
	if errors.Is(sc.Err(), bufio.ErrTooLong) {
		reply(Response{Error: &Error{Code: CodeBadRequest, Message: fmt.Sprintf("message larger than %d bytes", MaxMessageBytes)}})
	} else if err := sc.Err(); err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
		s.cfg.Logf("ipc: read: %v", err)
	}
}

func (s *Server) hello(params json.RawMessage) (HelloResult, *Error) {
	var p HelloParams
	if err := json.Unmarshal(params, &p); err != nil {
		return HelloResult{}, &Error{Code: CodeBadRequest, Message: "hello needs {protocol, client}"}
	}
	if p.Protocol != s.cfg.Protocol {
		return HelloResult{}, &Error{Code: CodeProtocolMismatch,
			Message: fmt.Sprintf("engine speaks protocol %d, client speaks %d", s.cfg.Protocol, p.Protocol)}
	}
	if s.cfg.OnHello != nil {
		s.cfg.OnHello(p.Client)
	}
	return HelloResult{Protocol: s.cfg.Protocol, Engine: s.cfg.Engine, PID: os.Getpid()}, nil
}

func (s *Server) dispatch(ctx context.Context, req Request) Response {
	switch req.Method {
	case MethodHello:
		return Response{ID: req.ID, Error: &Error{Code: CodeBadRequest, Message: "hello was already sent"}}
	case MethodPing:
		return ok(req.ID, struct{}{})
	}
	h, found := s.cfg.Methods[req.Method]
	if !found {
		return Response{ID: req.ID, Error: &Error{Code: CodeUnknownMethod, Message: fmt.Sprintf("unknown method %q", req.Method)}}
	}
	res, err := h(ctx, req.Params)
	if err != nil {
		var ie *Error
		if errors.As(err, &ie) {
			return Response{ID: req.ID, Error: ie}
		}
		return Response{ID: req.ID, Error: &Error{Code: CodeInternal, Message: err.Error()}}
	}
	return ok(req.ID, res)
}

func ok(id uint64, v any) Response {
	b, err := json.Marshal(v)
	if err != nil {
		return Response{ID: id, Error: &Error{Code: CodeInternal, Message: err.Error()}}
	}
	return Response{ID: id, Result: b}
}

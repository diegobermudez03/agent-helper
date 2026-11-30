package nmhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/enginelink"
	"github.com/diegobermudez03/agent-helper/engine/ipc"
)

// Códigos de error propios del host (los del motor pasan tal cual).
const (
	// CodeEngineUnavailable: no se pudo lanzar el motor o se cayó la conexión.
	// La siguiente petición vuelve a intentarlo.
	CodeEngineUnavailable = "engine_unavailable"
	// CodeTooLarge: la petición o la respuesta no cabe en los límites.
	CodeTooLarge = "message_too_large"
)

// Connector conecta con el motor, lanzándolo si no corre. En producción es
// enginelink.Connect.
type Connector func(ctx context.Context, client string) (*ipc.Client, enginelink.Status, error)

// Host atiende a una extensión durante la vida de un puerto de Chrome.
type Host struct {
	Connect Connector
	// Origin es el origen que Chrome pasa como primer argumento
	// (chrome-extension://<id>/). Solo se usa para identificar al cliente.
	Origin string
	// Version es la versión del host, devuelta en el saludo.
	Version string
	// CallTimeout limita cada petición reenviada al motor (60 s por defecto).
	CallTimeout time.Duration
	// Logf registra errores; no puede escribir en stdout (es el canal con Chrome).
	Logf func(format string, args ...any)

	greeted bool
	name    string
	client  *ipc.Client
}

// HelloResult es la respuesta del host al saludo de la extensión.
type HelloResult struct {
	ipc.HelloResult
	// Host es la versión del host.
	Host string `json:"host"`
	// Launched dice si el host tuvo que lanzar el motor.
	Launched bool `json:"launched"`
}

// Serve atiende mensajes de in y responde en out hasta que Chrome cierre
// stdin (devuelve nil) o falle la E/S con Chrome.
func (h *Host) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	defer func() {
		if h.client != nil {
			h.client.Close()
		}
	}()
	for {
		msg, err := ReadMessage(in, ipc.MaxMessageBytes)
		var tl *TooLargeError
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case errors.As(err, &tl):
			// El contenido ya se descartó: no hay id con el que responder.
			if err := h.write(out, errResp(0, CodeTooLarge, fmt.Sprintf("request of %d bytes; the limit is %d", tl.Size, tl.Limit))); err != nil {
				return err
			}
			continue
		case err != nil:
			return fmt.Errorf("read from chrome: %w", err)
		}
		if err := h.write(out, h.handle(ctx, msg)); err != nil {
			return err
		}
	}
}

func (h *Host) handle(ctx context.Context, msg []byte) ipc.Response {
	var req ipc.Request
	if err := json.Unmarshal(msg, &req); err != nil || req.Method == "" {
		return errResp(req.ID, ipc.CodeBadRequest, "each message must be a JSON request with a method")
	}
	if req.Method == ipc.MethodHello {
		if h.greeted {
			return errResp(req.ID, ipc.CodeBadRequest, "hello was already sent")
		}
		return h.hello(ctx, req)
	}
	if !h.greeted {
		return errResp(req.ID, ipc.CodeHelloRequired, `the first request must be "hello"`)
	}
	return h.forward(ctx, req)
}

func (h *Host) hello(ctx context.Context, req ipc.Request) ipc.Response {
	var p ipc.HelloParams
	if err := json.Unmarshal(req.Params, &p); err != nil {
		return errResp(req.ID, ipc.CodeBadRequest, "hello needs {protocol, client}")
	}
	if p.Protocol != ipc.ProtocolVersion {
		return errResp(req.ID, ipc.CodeProtocolMismatch, fmt.Sprintf(
			"the extension speaks protocol %d and the installed engine speaks %d: update the one that is behind", p.Protocol, ipc.ProtocolVersion))
	}
	h.name = fmt.Sprintf("%s via agentd-host/%s %s", p.Client, h.Version, h.Origin)
	st, rerr := h.connect(ctx)
	if rerr != nil {
		return ipc.Response{ID: req.ID, Error: rerr}
	}
	h.greeted = true
	return okResp(req.ID, HelloResult{HelloResult: h.client.Hello, Host: h.Version, Launched: st.Launched})
}

// connect abre la conexión con el motor (lanzándolo si hace falta).
func (h *Host) connect(ctx context.Context) (enginelink.Status, *ipc.Error) {
	c, st, err := h.Connect(ctx, h.name)
	if err != nil {
		h.logf("connect to engine: %v", err)
		if ipc.IsProtocolMismatch(err) {
			return st, &ipc.Error{Code: ipc.CodeProtocolMismatch, Message: fmt.Sprintf(
				"a running engine speaks a different protocol than this host (%v): quit that engine so the host can start the installed one", err)}
		}
		return st, &ipc.Error{Code: CodeEngineUnavailable, Message: err.Error()}
	}
	h.client = c
	return st, nil
}

func (h *Host) forward(ctx context.Context, req ipc.Request) ipc.Response {
	if h.client == nil {
		// La conexión anterior se cayó: se reconecta (y se relanza el motor).
		if _, rerr := h.connect(ctx); rerr != nil {
			return ipc.Response{ID: req.ID, Error: rerr}
		}
	}
	timeout := h.CallTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var params any
	if len(req.Params) > 0 {
		params = req.Params
	}
	var result json.RawMessage
	err := h.client.Call(cctx, req.Method, params, &result)
	var ie *ipc.Error
	switch {
	case err == nil:
		return ipc.Response{ID: req.ID, Result: result}
	case errors.As(err, &ie):
		return ipc.Response{ID: req.ID, Error: ie}
	default:
		// Error de E/S: ipc.Client ya cerró la conexión.
		h.logf("%s: %v", req.Method, err)
		h.client.Close()
		h.client = nil
		return errResp(req.ID, CodeEngineUnavailable, fmt.Sprintf("lost the connection to the engine during %s: %v", req.Method, err))
	}
}

// write envía una respuesta a Chrome. Si no cabe en el límite de Chrome, la
// cambia por un error con el mismo id para no romper el puerto.
func (h *Host) write(out io.Writer, r ipc.Response) error {
	b, err := json.Marshal(r)
	if err != nil {
		b, _ = json.Marshal(errResp(r.ID, ipc.CodeInternal, err.Error()))
	}
	if len(b) > MaxToChrome {
		b, _ = json.Marshal(errResp(r.ID, CodeTooLarge, fmt.Sprintf("response of %d bytes; chrome accepts up to %d", len(b), MaxToChrome)))
	}
	if err := WriteMessage(out, b); err != nil {
		return fmt.Errorf("write to chrome: %w", err)
	}
	return nil
}

func (h *Host) logf(format string, args ...any) {
	if h.Logf != nil {
		h.Logf(format, args...)
	}
}

func errResp(id uint64, code, msg string) ipc.Response {
	return ipc.Response{ID: id, Error: &ipc.Error{Code: code, Message: msg}}
}

func okResp(id uint64, v any) ipc.Response {
	b, err := json.Marshal(v)
	if err != nil {
		return errResp(id, ipc.CodeInternal, err.Error())
	}
	return ipc.Response{ID: id, Result: b}
}

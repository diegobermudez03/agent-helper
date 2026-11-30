package nmhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sync"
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
	// CodeUnsupported: este sistema no tiene un diálogo de carpetas que el
	// host sepa abrir.
	CodeUnsupported = "unsupported"
	// CodeBusy: ya hay un diálogo de carpetas abierto.
	CodeBusy = "busy"
)

// MethodPickFolder lo atiende el propio host, sin pasar por el motor: abre el
// diálogo de carpetas del sistema y devuelve la ruta elegida (ADR-0011: una
// extensión no puede obtener la ruta de una carpeta). Mientras el diálogo está
// abierto el host sigue reenviando el resto de peticiones; la respuesta llega
// cuando el usuario elige o cancela.
const MethodPickFolder = "host.pick_folder"

// PickFolderParams son los parámetros de host.pick_folder. Prompt es el
// texto del diálogo.
type PickFolderParams struct {
	Prompt string `json:"prompt,omitempty"`
}

// PickFolderResult responde a host.pick_folder: la ruta absoluta elegida, o
// Cancelled si el usuario cerró el diálogo.
type PickFolderResult struct {
	Path      string `json:"path,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
}

// Errores de un FolderPicker.
var (
	ErrPickCancelled   = errors.New("the folder dialog was cancelled")
	ErrPickUnsupported = errors.New("this system has no folder dialog the host can open")
)

// FolderPicker abre el diálogo de carpetas y devuelve la ruta elegida,
// ErrPickCancelled o ErrPickUnsupported. Debe terminar al cancelarse ctx.
type FolderPicker func(ctx context.Context, prompt string) (string, error)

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
	// PickFolder atiende host.pick_folder (nil: unsupported).
	PickFolder FolderPicker
	// PickTimeout cierra el diálogo si el usuario no responde (10 min por
	// defecto).
	PickTimeout time.Duration

	greeted bool
	name    string
	client  *ipc.Client

	wmu     sync.Mutex // serializa las escrituras a Chrome
	picking bool       // solo lo toca el bucle de Serve y la goroutine del diálogo, bajo wmu
	picks   sync.WaitGroup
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
	ctx, cancel := context.WithCancel(ctx)
	defer func() {
		// Un diálogo abierto se cierra con el puerto.
		cancel()
		h.picks.Wait()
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
		if req, ok := h.pickRequest(msg); ok {
			if err := h.startPick(ctx, out, req); err != nil {
				return err
			}
			continue
		}
		if err := h.write(out, h.handle(ctx, msg)); err != nil {
			return err
		}
	}
}

// pickRequest reconoce host.pick_folder después del saludo.
func (h *Host) pickRequest(msg []byte) (ipc.Request, bool) {
	var req ipc.Request
	if !h.greeted || json.Unmarshal(msg, &req) != nil || req.Method != MethodPickFolder {
		return req, false
	}
	return req, true
}

// startPick abre el diálogo en otra goroutine; la respuesta se escribe cuando
// el usuario responde, intercalada con las del resto de peticiones.
func (h *Host) startPick(ctx context.Context, out io.Writer, req ipc.Request) error {
	var p PickFolderParams
	if len(req.Params) > 0 && string(req.Params) != "null" {
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return h.write(out, errResp(req.ID, ipc.CodeBadRequest, "host.pick_folder takes {prompt}"))
		}
	}
	if h.PickFolder == nil {
		return h.write(out, errResp(req.ID, CodeUnsupported, ErrPickUnsupported.Error()))
	}
	h.wmu.Lock()
	busy := h.picking
	h.picking = true
	h.wmu.Unlock()
	if busy {
		return h.write(out, errResp(req.ID, CodeBusy, "a folder dialog is already open"))
	}
	timeout := h.PickTimeout
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	h.picks.Add(1)
	go func() {
		defer h.picks.Done()
		pctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		resp := h.pick(pctx, req.ID, p.Prompt)
		h.wmu.Lock()
		h.picking = false
		h.wmu.Unlock()
		if ctx.Err() != nil {
			return // Chrome cerró el puerto: no hay a quién responder
		}
		if err := h.write(out, resp); err != nil {
			h.logf("pick folder: %v", err)
		}
	}()
	return nil
}

func (h *Host) pick(ctx context.Context, id uint64, prompt string) ipc.Response {
	path, err := h.PickFolder(ctx, prompt)
	switch {
	case errors.Is(err, ErrPickCancelled):
		return okResp(id, PickFolderResult{Cancelled: true})
	case errors.Is(err, ErrPickUnsupported):
		return errResp(id, CodeUnsupported, err.Error())
	case err != nil && ctx.Err() != nil:
		return errResp(id, ipc.CodeInternal, "the folder dialog was closed: "+ctx.Err().Error())
	case err != nil:
		h.logf("pick folder: %v", err)
		return errResp(id, ipc.CodeInternal, "could not open the folder dialog: "+err.Error())
	}
	if !filepath.IsAbs(path) {
		h.logf("pick folder: not an absolute path: %q", path)
		return errResp(id, ipc.CodeInternal, "the folder dialog did not return an absolute path")
	}
	return okResp(id, PickFolderResult{Path: filepath.Clean(path)})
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
	h.wmu.Lock()
	defer h.wmu.Unlock()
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

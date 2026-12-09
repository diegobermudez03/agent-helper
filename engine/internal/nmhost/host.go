package nmhost

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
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
	// CodeNotAllowed: el método existe pero no se atiende desde Chrome.
	CodeNotAllowed = "not_allowed"
)

// MethodPickFolder lo atiende el propio host, sin pasar por el motor: abre el
// diálogo de carpetas del sistema y devuelve la ruta elegida (ADR-0011: una
// extensión no puede obtener la ruta de una carpeta). Mientras el diálogo está
// abierto el host sigue reenviando el resto de peticiones; la respuesta llega
// cuando el usuario elige o cancela.
const MethodPickFolder = "host.pick_folder"

// MethodPickFiles abre el diálogo de archivos del sistema, con selección
// múltiple, y devuelve las rutas elegidas (adjuntos del panel, ADR-0033). Se
// atiende como host.pick_folder y comparte con él el diálogo: uno a la vez.
const MethodPickFiles = "host.pick_files"

// MethodInfo lo atiende el host: devuelve lo mismo que el saludo (versiones
// del motor, del host y de la instalación) con el estado actual. También
// vuelve a comparar la versión del motor con la instalada (TASK-041).
const MethodInfo = "host.info"

// MethodOpenPath lo atiende el host: abre con su programa un archivo que
// creó o cambió una tarea, o lo muestra en su carpeta (TASK-064). Solo
// abre rutas que el motor lista en runs.files para esa tarea, dentro de su
// carpeta autorizada, sin enlaces simbólicos en el camino y que hoy sean un
// archivo normal. La extensión solo lo pide desde el panel, tras un clic.
const MethodOpenPath = "host.open_path"

// OpenPathParams son los parámetros de host.open_path. Path es la ruta
// absoluta que devolvió runs.files (TaskFile.Abs). Reveal: mostrarlo en su
// carpeta en vez de abrirlo.
type OpenPathParams struct {
	RunID  string `json:"run_id"`
	Path   string `json:"path"`
	Reveal bool   `json:"reveal,omitempty"`
}

// OpenPathResult responde a host.open_path.
type OpenPathResult struct {
	Opened bool `json:"opened"`
}

// Motivos (ipc.Error.Reason) de un host.open_path rechazado; el panel los
// traduce (ADR-0048).
const (
	ReasonOpenNotInTask = "open_not_in_task" // la tarea no tocó esa ruta, o está fuera de su carpeta
	ReasonOpenMissing   = "open_missing"     // ya no hay un archivo ahí
	ReasonOpenLink      = "open_link"        // hay un enlace simbólico en el camino
	ReasonOpenFailed    = "open_failed"      // el sistema no lo pudo abrir
)

// Opener abre path con el programa que el sistema asocia a su tipo, o con
// reveal lo muestra en su carpeta. Debe volver enseguida (no espera a que
// se cierre el programa).
type Opener func(ctx context.Context, path string, reveal bool) error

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

// PickFilesResult responde a host.pick_files: las rutas absolutas elegidas,
// o Cancelled.
type PickFilesResult struct {
	Paths     []string `json:"paths,omitempty"`
	Cancelled bool     `json:"cancelled,omitempty"`
}

// FilesPicker abre el diálogo de archivos (selección múltiple) y devuelve
// las rutas elegidas, ErrPickCancelled o ErrPickUnsupported.
type FilesPicker func(ctx context.Context, prompt string) ([]string, error)

// MaxPickedFiles es el tope de archivos que devuelve host.pick_files.
const MaxPickedFiles = 50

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
	// PickFiles atiende host.pick_files (nil: unsupported).
	PickFiles FilesPicker
	// OpenPath atiende host.open_path (nil: unsupported).
	OpenPath Opener
	// PickTimeout cierra el diálogo si el usuario no responde (10 min por
	// defecto).
	PickTimeout time.Duration
	// Installed devuelve la versión del motor instalado (el binario que el
	// host lanzaría). Si el motor que corre es de otra versión, el host le
	// pide cerrarse para que arranque el instalado (TASK-041, ADR-0030). nil:
	// no se compara.
	Installed func() (string, error)
	// Extension es la versión de la extensión que trae la instalación.
	Extension string
	// CheckEvery es cada cuánto se vuelve a comparar mientras el puerto sigue
	// abierto (1 min por defecto). RestartTimeout es cuánto se espera a que
	// responda el motor nuevo (15 s por defecto).
	CheckEvery     time.Duration
	RestartTimeout time.Duration

	greeted bool
	name    string
	client  *ipc.Client

	// Comparación de versiones (solo el bucle de Serve).
	lastCheck time.Time
	installed string
	pending   bool // el motor se cerrará al terminar sus tareas
	restarted bool // este host reinició el motor
	launched  bool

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
	// Installed es la versión del motor instalado; Extension, la de la
	// extensión que trae la instalación (vacías si no se conocen).
	Installed string `json:"installed,omitempty"`
	Extension string `json:"extension,omitempty"`
	// UpdatePending: el motor que corre es de otra versión y se cerrará al
	// terminar la tarea en marcha. Restarted: este host lo reinició para
	// que arrancara el instalado.
	UpdatePending bool `json:"update_pending,omitempty"`
	Restarted     bool `json:"restarted,omitempty"`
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

// pickRequest reconoce host.pick_folder y host.pick_files después del saludo.
func (h *Host) pickRequest(msg []byte) (ipc.Request, bool) {
	var req ipc.Request
	if !h.greeted || json.Unmarshal(msg, &req) != nil || (req.Method != MethodPickFolder && req.Method != MethodPickFiles) {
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
			return h.write(out, errResp(req.ID, ipc.CodeBadRequest, req.Method+" takes {prompt}"))
		}
	}
	files := req.Method == MethodPickFiles
	if (!files && h.PickFolder == nil) || (files && h.PickFiles == nil) {
		return h.write(out, errResp(req.ID, CodeUnsupported, ErrPickUnsupported.Error()))
	}
	h.wmu.Lock()
	busy := h.picking
	h.picking = true
	h.wmu.Unlock()
	if busy {
		return h.write(out, errResp(req.ID, CodeBusy, "a file or folder dialog is already open"))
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
		var resp ipc.Response
		if files {
			resp = h.pickFiles(pctx, req.ID, p.Prompt)
		} else {
			resp = h.pick(pctx, req.ID, p.Prompt)
		}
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

func (h *Host) pickFiles(ctx context.Context, id uint64, prompt string) ipc.Response {
	paths, err := h.PickFiles(ctx, prompt)
	switch {
	case errors.Is(err, ErrPickCancelled) || (err == nil && len(paths) == 0):
		return okResp(id, PickFilesResult{Cancelled: true})
	case errors.Is(err, ErrPickUnsupported):
		return errResp(id, CodeUnsupported, err.Error())
	case err != nil && ctx.Err() != nil:
		return errResp(id, ipc.CodeInternal, "the file dialog was closed: "+ctx.Err().Error())
	case err != nil:
		h.logf("pick files: %v", err)
		return errResp(id, ipc.CodeInternal, "could not open the file dialog: "+err.Error())
	}
	if len(paths) > MaxPickedFiles {
		paths = paths[:MaxPickedFiles]
	}
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			h.logf("pick files: the dialog returned a relative path")
			return errResp(id, ipc.CodeInternal, "the file dialog did not return absolute paths")
		}
		out = append(out, filepath.Clean(p))
	}
	return okResp(id, PickFilesResult{Paths: out})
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
	switch req.Method {
	case MethodInfo:
		if h.client == nil {
			if _, rerr := h.connect(ctx); rerr != nil {
				return ipc.Response{ID: req.ID, Error: rerr}
			}
		} else {
			h.checkVersion(ctx)
		}
		if h.client == nil {
			return errResp(req.ID, CodeEngineUnavailable, "the engine is restarting; try again")
		}
		return okResp(req.ID, h.info())
	case MethodOpenPath:
		return h.openPath(ctx, req)
	case api.MethodEngineShutdown:
		// Cerrar el motor lo decide el host, no una página.
		return errResp(req.ID, CodeNotAllowed, req.Method+" is not available through the host")
	}
	return h.forward(ctx, req)
}

// openPath atiende host.open_path: pide al motor los archivos de la tarea y
// solo abre uno de ellos (TASK-064).
func (h *Host) openPath(ctx context.Context, req ipc.Request) ipc.Response {
	var p OpenPathParams
	if err := json.Unmarshal(req.Params, &p); err != nil || p.RunID == "" || p.Path == "" {
		return errResp(req.ID, ipc.CodeBadRequest, "host.open_path takes {run_id, path, reveal?}")
	}
	if h.OpenPath == nil {
		return errResp(req.ID, CodeUnsupported, "this system has no way to open files the host knows")
	}
	params, _ := json.Marshal(api.RunParams{RunID: p.RunID})
	resp := h.forward(ctx, ipc.Request{ID: req.ID, Method: api.MethodRunsFiles, Params: params})
	if resp.Error != nil {
		return resp
	}
	var list api.RunFilesResult
	if err := json.Unmarshal(resp.Result, &list); err != nil {
		return errResp(req.ID, ipc.CodeInternal, "runs.files: "+err.Error())
	}
	path, rerr := CheckOpenPath(list.Files, p.Path)
	if rerr != nil {
		return ipc.Response{ID: req.ID, Error: rerr}
	}
	octx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := h.OpenPath(octx, path, p.Reveal); err != nil {
		h.logf("open path: %v", err)
		return ipc.Response{ID: req.ID, Error: &ipc.Error{Code: ipc.CodeInternal, Message: "could not open the file: " + err.Error(), Reason: ReasonOpenFailed}}
	}
	return okResp(req.ID, OpenPathResult{Opened: true})
}

// CheckOpenPath decide si se puede abrir p: debe ser una ruta absoluta de
// files que la tarea no borró, dentro de su carpeta autorizada, sin enlaces
// simbólicos en el camino (la ruta real es la misma) y hoy un archivo
// normal. Devuelve la ruta limpia.
func CheckOpenPath(files []api.TaskFile, p string) (string, *ipc.Error) {
	denied := func(reason, msg string) *ipc.Error {
		return &ipc.Error{Code: CodeNotAllowed, Message: msg, Reason: reason}
	}
	if !filepath.IsAbs(p) {
		return "", denied(ReasonOpenNotInTask, "the path must be absolute")
	}
	p = filepath.Clean(p)
	var f *api.TaskFile
	for i := range files {
		if files[i].Abs == p && files[i].Op != "deleted" {
			f = &files[i]
		}
	}
	if f == nil {
		return "", denied(ReasonOpenNotInTask, "the task did not create or change that file")
	}
	rel, err := filepath.Rel(f.Root, p)
	if f.Root == "" || !filepath.IsAbs(f.Root) || err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", denied(ReasonOpenNotInTask, "the file is outside the task's folder")
	}
	info, err := os.Lstat(p)
	if err != nil {
		return "", denied(ReasonOpenMissing, "the file is no longer there")
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", denied(ReasonOpenLink, "the file is a symbolic link")
	}
	if real, err := filepath.EvalSymlinks(p); err != nil || real != p {
		return "", denied(ReasonOpenLink, "the path goes through a symbolic link")
	}
	if !info.Mode().IsRegular() {
		return "", denied(ReasonOpenMissing, "it is not a regular file")
	}
	return p, nil
}

func (h *Host) info() HelloResult {
	return HelloResult{HelloResult: h.client.Hello, Host: h.Version, Launched: h.launched, Installed: h.installed,
		Extension: h.Extension, UpdatePending: h.pending, Restarted: h.restarted}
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
	_, rerr := h.connect(ctx)
	if rerr != nil {
		return ipc.Response{ID: req.ID, Error: rerr}
	}
	if h.client == nil {
		// El motor se reinició y el nuevo no respondió a tiempo.
		return errResp(req.ID, CodeEngineUnavailable, "the engine is restarting to update; try again")
	}
	h.greeted = true
	return okResp(req.ID, h.info())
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
	h.client, h.launched = c, st.Launched
	if st.Launched {
		h.logf("engine %s (pid %d) launched via %s", c.Hello.Engine, c.Hello.PID, st.Via)
	}
	h.checkVersion(ctx)
	return st, nil
}

// checkVersion compara el motor conectado con el instalado. Si difieren, le
// pide cerrarse (engine.shutdown): sin tareas en marcha se cierra ya y el
// host lanza el instalado; con tareas, se cierra solo al terminar y el host
// lo relanza en la siguiente petición.
func (h *Host) checkVersion(ctx context.Context) {
	if h.Installed == nil || h.client == nil {
		return
	}
	h.lastCheck = time.Now()
	inst, err := h.Installed()
	if err != nil {
		h.logf("installed engine version: %v", err)
		return
	}
	h.installed = inst
	running := h.client.Hello.Engine
	if inst == "" || inst == running {
		h.pending = false
		return
	}
	var res api.EngineShutdownResult
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = h.client.Call(cctx, api.MethodEngineShutdown, api.EngineShutdownParams{Version: inst}, &res)
	cancel()
	var ie *ipc.Error
	switch {
	case errors.As(err, &ie):
		// Un motor anterior a TASK-041 no sabe cerrarse a pedido.
		h.logf("engine %s does not stop for the installed %s: %v", running, inst, err)
		return
	case err != nil:
		// Se cortó la conexión: el motor se está yendo de todos modos.
		res.Stopping = true
	}
	if !res.Stopping {
		if !h.pending {
			h.logf("engine %s will stop for the installed %s when its tasks finish", running, inst)
		}
		h.pending = true
		return
	}
	old := h.client.Hello.PID
	h.client.Close()
	h.client = nil
	h.pending = false
	h.logf("engine %s (pid %d) stopped for the installed %s", running, old, inst)
	timeout := h.RestartTimeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		c, st, err := h.Connect(ctx, h.name)
		if err == nil && c.Hello.PID != old {
			h.client, h.restarted, h.launched = c, true, st.Launched
			h.logf("engine %s (pid %d) started via %s", c.Hello.Engine, c.Hello.PID, st.Via)
			return
		}
		if err == nil {
			c.Close() // todavía respondió el viejo
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			h.logf("the engine did not come back after stopping: %v", err)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (h *Host) forward(ctx context.Context, req ipc.Request) ipc.Response {
	if h.client == nil {
		// La conexión anterior se cayó: se reconecta (y se relanza el motor).
		if _, rerr := h.connect(ctx); rerr != nil {
			return ipc.Response{ID: req.ID, Error: rerr}
		}
	} else if every := h.checkEvery(); time.Since(h.lastCheck) >= every {
		h.checkVersion(ctx)
	}
	if h.client == nil {
		return errResp(req.ID, CodeEngineUnavailable, "the engine is restarting to update; try again")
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

func (h *Host) checkEvery() time.Duration {
	if h.CheckEvery > 0 {
		return h.CheckEvery
	}
	return time.Minute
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

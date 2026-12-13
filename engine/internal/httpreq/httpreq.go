// Package httpreq expone http_request: una petición HTTP con resultado
// acotado (ADR-0021). Es una facilidad; la IA también puede usar curl por la
// terminal.
//
// Seguridad: la petición pasa por propuesta (clase red), así que el usuario
// ve método, URL, cabeceras y cuerpo antes de que salga, salvo en el modo
// "Sin preguntar". El motor no añade nada propio: ni cookies, ni credenciales,
// ni variables de entorno. Las redirecciones solo se siguen dentro del mismo
// sitio (esquema y host); a otro sitio, la IA recibe el 3xx con su Location y
// debe pedir esa URL en otra llamada, que se aprueba de nuevo.
package httpreq

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// Tool es el nombre de la herramienta.
const Tool = "http_request"

// Límites, verificados en el motor. El modelo no puede ampliarlos.
const (
	DefaultTimeout     = 30 * time.Second
	MaxTimeout         = 120 * time.Second
	MaxURLChars        = 8192
	MaxHeaders         = 30
	MaxHeaderChars     = 8192 // por valor
	MaxRequestBody     = 256 << 10
	MaxShownBody       = 80 << 10 // del cuerpo de la respuesta, en el resultado
	MaxCountedBody     = 16 << 20 // se sigue leyendo (sin guardar) para dar el tamaño
	MaxShownHeaders    = 25
	MaxShownHeaderVal  = 300
	MaxRedirects       = 5
	defaultUserAgent   = "agent-helper"
	bodyCutNoticeBytes = 200
)

// Methods son los métodos admitidos.
var Methods = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}

// safeMethods no cambian nada en el servidor: tras un corte se pueden repetir.
var safeMethods = []string{"GET", "HEAD", "OPTIONS"}

// Formas de devolver la respuesta (TASK-059).
const (
	AsText = "text" // una página HTML, como texto legible (por defecto con HTML)
	AsRaw  = "raw"  // el cuerpo tal cual
	AsFile = "file" // el cuerpo a un archivo: save_as, o los archivos de la tarea
)

// Args son los argumentos de http_request.
type Args struct {
	Method         string            `json:"method"`
	URL            string            `json:"url"`
	Headers        map[string]string `json:"headers"`
	Body           *string           `json:"body"`
	TimeoutSeconds int               `json:"timeout_seconds"`
	As             string            `json:"as"`
	SaveAs         string            `json:"save_as"`
}

// Header es una cabecera de la petición, en orden para mostrarla.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Plan es una petición validada, lista para aprobar.
type Plan struct {
	Method         string   `json:"method"`
	URL            string   `json:"url"`
	Headers        []Header `json:"headers,omitempty"`
	Body           string   `json:"body,omitempty"`
	HasBody        bool     `json:"has_body,omitempty"`
	TimeoutSeconds int      `json:"timeout_seconds"`
	As             string   `json:"as,omitempty"`
	// SaveAs es el archivo de la carpeta donde se guarda el cuerpo (con
	// As "file"); sin él, As "file" guarda en los archivos de la tarea.
	SaveAs *workspace.SavePlan `json:"save_as,omitempty"`
}

// Error es un error de la herramienta, en inglés para el modelo.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

func errf(format string, args ...any) error { return &Error{Message: fmt.Sprintf(format, args...)} }

// Config configura un Client.
type Config struct {
	// Transport sustituye al de por defecto (pruebas).
	Transport http.RoundTripper
	// UserAgent por defecto, si la IA no manda uno.
	UserAgent string
	Now       func() time.Time
	// Files guarda los cuerpos binarios como archivos de la tarea
	// (TASK-056). nil = se describen sin guardarlos.
	Files *files.Store
	// Saver guarda el cuerpo en un archivo de la carpeta (save_as, TASK-059).
	// nil = save_as no está disponible.
	Saver Saver
}

// Saver escribe en la carpeta de la tarea como un cambio de archivo, con
// deshacer (lo hace *workspace.Workspace).
type Saver interface {
	PlanSave(ctx context.Context, path string) (*workspace.SavePlan, error)
	SaveData(ctx context.Context, sp *workspace.SavePlan, data []byte) (string, error)
	SaveStatus(ctx context.Context, sp *workspace.SavePlan) (tools.EffectState, error)
}

// Client hace las peticiones.
type Client struct {
	cfg Config
}

// New crea un Client.
func New(cfg Config) *Client {
	if cfg.Transport == nil {
		t := http.DefaultTransport.(*http.Transport).Clone()
		t.ResponseHeaderTimeout = MaxTimeout
		cfg.Transport = t
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = defaultUserAgent
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &Client{cfg: cfg}
}

// Register añade http_request al registro.
func (c *Client) Register(reg *tools.Registry) error {
	return reg.Register(tools.Definition{
		Name:  Tool,
		Brief: "Make an HTTP request (an API, a web page, a local server) and get status, headers and body; a web page comes back as readable text. No cookies or credentials are added, and it is not a web search.",
		Description: "Make an HTTP request (an API call, a web page, a local server) and get the status, headers and body. " +
			"The user sees the method, URL, headers and body before it is sent. Nothing is added for you: no cookies or credentials. " +
			"Redirects to another site are not followed: you get the Location and can request it in a new call. " +
			"A web page comes back as readable text with numbered links (JavaScript is not run). Binary bodies are saved as files and you get their path. " +
			"Not for web searches: search engines block it; use your chat's own web search if you have one.",
		Params: &tools.Schema{Type: "object", Required: []string{"method", "url"}, Properties: map[string]*tools.Schema{
			"method":          {Type: "string", Description: "HTTP method.", Enum: Methods},
			"url":             {Type: "string", Description: "Full http:// or https:// URL, query string included.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxURLChars)},
			"headers":         {Type: "object", Description: "Request headers, name to value. Optional.", MaxItems: tools.Ptr(MaxHeaders), Values: &tools.Schema{Type: "string", MaxLength: tools.Ptr(MaxHeaderChars)}},
			"body":            {Type: "string", Description: "Request body (for example JSON; set Content-Type in headers). Optional.", MaxLength: tools.Ptr(MaxRequestBody)},
			"timeout_seconds": {Type: "integer", Description: "Default 30.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxTimeout / time.Second))},
			"as":              {Type: "string", Description: `"text" (default for web pages): readable text and links. "raw": the body as it comes (HTML included). "file": save the body as a file of the task and get its path.`, Enum: []string{AsText, AsRaw, AsFile}},
			"save_as":         {Type: "string", Description: "Save the body to this file in the folder (any type, binary included) instead of showing it. Optional.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(4096)},
		}},
		Effect: tools.TypedEffect(c.Prepare, c.Do, c.Status),
		Class:  tools.ClassNetwork,
	})
}

// Prepare valida la petición sin enviarla.
func (c *Client) Prepare(ctx context.Context, a Args) (*Plan, error) {
	method := strings.ToUpper(strings.TrimSpace(a.Method))
	if !slices.Contains(Methods, method) {
		return nil, errf("method %q is not supported; use one of %s", a.Method, strings.Join(Methods, ", "))
	}
	u, err := url.Parse(strings.TrimSpace(a.URL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errf("url must be a full http:// or https:// address")
	}
	if u.User != nil {
		return nil, errf("url must not contain a user name or password; send credentials in a header instead")
	}
	u.Fragment = ""
	timeout := DefaultTimeout
	if a.TimeoutSeconds != 0 {
		timeout = time.Duration(a.TimeoutSeconds) * time.Second
	}
	if timeout <= 0 || timeout > MaxTimeout {
		return nil, errf("timeout_seconds must be between 1 and %d", int(MaxTimeout/time.Second))
	}
	if len(a.Headers) > MaxHeaders {
		return nil, errf("at most %d headers", MaxHeaders)
	}
	p := &Plan{Method: method, URL: u.String(), TimeoutSeconds: int(timeout / time.Second)}
	for name, value := range a.Headers {
		if !validHeaderName(name) {
			return nil, errf("header name %q is not valid", name)
		}
		if len(value) > MaxHeaderChars || strings.ContainsAny(value, "\r\n\x00") {
			return nil, errf("header %s: the value must be one line of at most %d characters", name, MaxHeaderChars)
		}
		switch strings.ToLower(name) {
		case "host", "content-length", "transfer-encoding", "connection":
			return nil, errf("header %s is set by the engine; leave it out", name)
		}
		p.Headers = append(p.Headers, Header{Name: http.CanonicalHeaderKey(name), Value: value})
	}
	slices.SortFunc(p.Headers, func(a, b Header) int { return strings.Compare(a.Name, b.Name) })
	if a.Body != nil {
		if method == "GET" || method == "HEAD" {
			return nil, errf("%s requests cannot have a body", method)
		}
		if len(*a.Body) > MaxRequestBody {
			return nil, errf("body is longer than %d bytes", MaxRequestBody)
		}
		p.Body, p.HasBody = *a.Body, true
	}
	p.As = strings.ToLower(strings.TrimSpace(a.As))
	switch p.As {
	case "", AsText, AsRaw, AsFile:
	default:
		return nil, errf(`as must be "text", "raw" or "file"`)
	}
	if save := strings.TrimSpace(a.SaveAs); save != "" {
		switch {
		case p.As != "" && p.As != AsFile:
			return nil, errf(`save_as saves the body to a file; leave "as" out`)
		case method == "HEAD":
			return nil, errf("HEAD responses have no body to save")
		case c.cfg.Saver == nil:
			return nil, errf("save_as is not available in this task; use \"as\": \"file\" or run_command with curl -o")
		}
		sp, err := c.cfg.Saver.PlanSave(ctx, save)
		if err != nil {
			return nil, err
		}
		p.As, p.SaveAs = AsFile, sp
	} else if p.As == AsFile && c.cfg.Files == nil {
		return nil, errf(`files cannot be saved in this task; use save_as or run_command with curl -o`)
	}
	return p, nil
}

func validHeaderName(s string) bool {
	if s == "" || len(s) > 256 {
		return false
	}
	for _, r := range s {
		if r > 126 || r <= 32 || strings.ContainsRune("\"(),/:;<=>?@[\\]{}", r) {
			return false
		}
	}
	return true
}

// Do envía la petición aprobada y devuelve la respuesta como texto acotado:
// una página HTML como texto legible (salvo As "raw"), un cuerpo de texto tal
// cual, uno binario guardado como archivo de la tarea, y con As "file" el
// cuerpo guardado en save_as o en los archivos de la tarea.
func (c *Client) Do(ctx context.Context, p *Plan) (tools.Output, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(p.TimeoutSeconds)*time.Second)
	defer cancel()
	var body io.Reader
	if p.HasBody {
		body = strings.NewReader(p.Body)
	}
	req, err := http.NewRequestWithContext(ctx, p.Method, p.URL, body)
	if err != nil {
		return tools.Output{}, errf("could not build the request: %v", err)
	}
	req.Header.Set("User-Agent", c.cfg.UserAgent)
	for _, h := range p.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	origin := req.URL.Scheme + "://" + req.URL.Host
	client := &http.Client{Transport: c.cfg.Transport, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme+"://"+r.URL.Host != origin || len(via) > MaxRedirects {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	start := c.cfg.Now()
	resp, err := client.Do(req)
	if err != nil {
		return tools.Output{}, c.sendErr(ctx, p, err)
	}
	defer resp.Body.Close()
	r := &response{plan: p, resp: resp}
	switch {
	case p.As == AsFile && resp.StatusCode >= 200 && resp.StatusCode < 300:
		err = c.readToFile(ctx, r)
	case p.As == AsFile:
		r.note = fmt.Sprintf("[not saved: the server answered %s]", resp.Status)
		fallthrough
	default:
		err = c.readShown(ctx, r)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		if ctx.Err() != nil {
			return tools.Output{}, c.sendErr(ctx, p, ctx.Err())
		}
		var we *workspace.Error
		if errors.As(err, &we) {
			return tools.Output{}, err
		}
		return tools.Output{}, errf("the response body could not be read completely: %v", err)
	}
	r.took = c.cfg.Now().Sub(start)
	return r.format(), nil
}

// response es lo leído de una respuesta, para format.
type response struct {
	plan     *Plan
	resp     *http.Response
	took     time.Duration
	shown    []byte // cuerpo mostrado (texto)
	total    int64  // bytes del cuerpo
	complete bool   // total es el tamaño exacto
	saved    string // línea que describe el archivo guardado
	page     *page  // la página como texto legible
	htmlCut  bool   // el HTML pasó de MaxHTMLBytes
	note     string // aviso para la IA
}

// readShown lee el cuerpo para mostrarlo: una página como texto legible, un
// texto tal cual (recortado) y un binario guardado como archivo de la tarea.
func (c *Client) readShown(ctx context.Context, r *response) error {
	resp := r.resp
	ctype := resp.Header.Get("Content-Type")
	sniff, err := io.ReadAll(io.LimitReader(resp.Body, 512))
	if err != nil {
		return err
	}
	if r.plan.As != AsRaw && len(sniff) > 0 && looksHTML(ctype, sniff) {
		rest, err := io.ReadAll(io.LimitReader(resp.Body, MaxHTMLBytes-int64(len(sniff))+1))
		if err != nil {
			return err
		}
		all := append(sniff, rest...)
		r.total, r.complete = int64(len(all)), true
		if r.total > MaxHTMLBytes {
			all, r.htmlCut = all[:MaxHTMLBytes], true
			n, err := io.Copy(io.Discard, io.LimitReader(resp.Body, MaxCountedBody))
			r.total += n
			r.complete = r.total <= MaxCountedBody
			if err != nil {
				return err
			}
		}
		src, cs := decode(ctype, all)
		pg := readable(src, resp.Request.URL)
		pg.Charset = cs
		r.page = &pg
		return nil
	}
	body := io.MultiReader(bytes.NewReader(sniff), resp.Body)
	shown, err := io.ReadAll(io.LimitReader(body, MaxShownBody))
	r.shown, r.complete = shown, true
	if err == nil && len(shown) > 0 && c.cfg.Files != nil && !isText(ctype, shown) {
		// Binario: se lee entero (hasta el tope de archivos) y se guarda.
		var rest []byte
		rest, err = io.ReadAll(io.LimitReader(body, files.MaxBytes-MaxShownBody+1))
		all := append(shown, rest...)
		r.total = int64(len(all))
		if err == nil {
			r.saved = c.saveTask(ctx, resp, all, "binary body")
			if r.total > files.MaxBytes {
				var n int64
				n, err = io.Copy(io.Discard, io.LimitReader(body, MaxCountedBody))
				r.total += n
				r.complete = false
			}
		}
	} else if err == nil {
		var n int64
		r.total = int64(len(shown))
		n, err = io.Copy(io.Discard, io.LimitReader(body, MaxCountedBody-MaxShownBody+1))
		r.total += n
		r.complete = r.total <= MaxCountedBody
	}
	return err
}

// readToFile lee el cuerpo entero y lo guarda en save_as o en los archivos de
// la tarea. Si pasa del tope, no guarda nada.
func (c *Client) readToFile(ctx context.Context, r *response) error {
	limit := int64(files.MaxBytes)
	if r.plan.SaveAs != nil {
		limit = workspace.MaxSaveBytes
	}
	all, err := io.ReadAll(io.LimitReader(r.resp.Body, limit+1))
	if err != nil {
		return err
	}
	r.total, r.complete = int64(len(all)), true
	if r.total > limit {
		n, err := io.Copy(io.Discard, io.LimitReader(r.resp.Body, MaxCountedBody))
		r.total += n
		r.complete = r.total <= MaxCountedBody
		r.note = fmt.Sprintf("[not saved: the body is larger than %d MB. To download it, use run_command with curl -o <file>]", limit>>20)
		return err
	}
	if sp := r.plan.SaveAs; sp != nil {
		if _, err := c.cfg.Saver.SaveData(ctx, sp, all); err != nil {
			return err
		}
		what := "created"
		if sp.Exists {
			what = "replaced"
		}
		mt, _, _ := mime.ParseMediaType(r.resp.Header.Get("Content-Type"))
		r.saved = fmt.Sprintf("[body saved to %s (%s, %d bytes%s)]", sp.Path, what, len(all), typeSuffix(mt))
		return nil
	}
	if r.saved = c.saveTask(ctx, r.resp, all, "body"); r.saved == "" {
		r.note = "[the body could not be saved as a file]"
	}
	return nil
}

func typeSuffix(mt string) string {
	if mt == "" {
		return ""
	}
	return ", " + mt
}

// saveTask guarda un cuerpo como archivo de la tarea y devuelve la línea para
// la IA ("" si no se guardó: format lo describe sin más).
func (c *Client) saveTask(ctx context.Context, resp *http.Response, body []byte, what string) string {
	if c.cfg.Files == nil || len(body) > files.MaxBytes {
		return ""
	}
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		mt = ""
	}
	name := resp.Request.URL.Path
	if _, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition")); err == nil && params["filename"] != "" {
		name = params["filename"]
	}
	f, err := c.cfg.Files.Save(ctx, name, mt, body)
	if err != nil {
		return ""
	}
	return f.Describe(what)
}

func (c *Client) sendErr(ctx context.Context, p *Plan, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errf("%s %s timed out after %d seconds", p.Method, p.URL, p.TimeoutSeconds)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var dns *net.DNSError
	var op *net.OpError
	var uerr *url.Error
	switch {
	case errors.As(err, &dns):
		return errf("could not find the host %s", dns.Name)
	case errors.As(err, &op):
		return errf("could not connect: %v", op.Err)
	case errors.As(err, &uerr):
		return errf("request failed: %v", uerr.Err)
	}
	return errf("request failed: %v", err)
}

// Status dice, tras un corte, si se puede repetir la petición: los métodos
// que no cambian nada sí (si guardan en save_as, solo si el archivo no
// cambió); los demás quedan para el usuario.
func (c *Client) Status(ctx context.Context, p *Plan) (tools.EffectState, error) {
	if !slices.Contains(safeMethods, p.Method) {
		return tools.EffectUnknown, nil
	}
	if p.SaveAs != nil {
		// Repetir solo si el archivo sigue como al proponer.
		if c.cfg.Saver == nil {
			return tools.EffectUnknown, nil
		}
		return c.cfg.Saver.SaveStatus(ctx, p.SaveAs)
	}
	return tools.EffectNotApplied, nil
}

// pageHeaders son las cabeceras que se muestran con una página como texto o
// un cuerpo guardado: el resto (cookies, políticas, caché) solo gasta el
// mensaje. "as": "raw" las muestra todas.
var pageHeaders = []string{"Content-Type", "Content-Language", "Last-Modified", "Location"}

func (r *response) format() tools.Output {
	p, resp := r.plan, r.resp
	var out strings.Builder
	fmt.Fprintf(&out, "HTTP %s (%s %s, %d ms)\n", resp.Status, p.Method, resp.Request.URL, r.took.Milliseconds())
	if final := resp.Request.URL.String(); final != p.URL {
		fmt.Fprintf(&out, "(redirected from %s)\n", p.URL)
	}
	if r.page != nil || p.As == AsFile {
		for _, name := range pageHeaders {
			if v := strings.Join(resp.Header.Values(name), ", "); v != "" {
				fmt.Fprintf(&out, "%s: %s\n", strings.ToLower(name), clipRunes(v, MaxShownHeaderVal))
			}
		}
	} else {
		names := make([]string, 0, len(resp.Header))
		for name := range resp.Header {
			names = append(names, name)
		}
		slices.Sort(names)
		for i, name := range names {
			if i == MaxShownHeaders {
				fmt.Fprintf(&out, "[%d more headers]\n", len(names)-i)
				break
			}
			fmt.Fprintf(&out, "%s: %s\n", strings.ToLower(name), clipRunes(strings.Join(resp.Header.Values(name), ", "), MaxShownHeaderVal))
		}
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc := resp.Header.Get("Location"); loc != "" {
			out.WriteString("[redirect to another site not followed: request the Location URL in a new call if you need it]\n")
		}
	}
	if r.note != "" {
		out.WriteString(r.note + "\n")
	}
	out.WriteByte('\n')
	size := fmt.Sprintf("%d bytes", r.total)
	if !r.complete {
		size = fmt.Sprintf("more than %d bytes", MaxCountedBody)
	}
	ctype := resp.Header.Get("Content-Type")
	truncated := false
	switch {
	case r.saved != "":
		out.WriteString(r.saved + "\n")
	case r.page != nil:
		truncated = r.writePage(&out, size)
	case r.total == 0:
		out.WriteString("[empty body]\n")
	case p.As == AsFile:
		// Sin guardar (ya lo dice la nota).
	case !isText(ctype, r.shown):
		if ctype == "" {
			ctype = "unknown type"
		}
		fmt.Fprintf(&out, `[binary body: %s, %s; not shown. To save it, use "save_as" or "as": "file"]`+"\n", size, ctype)
	default:
		text := strings.ToValidUTF8(string(r.shown), "�")
		if int64(len(r.shown)) < r.total {
			text = clip(text, MaxShownBody-bodyCutNoticeBytes)
			truncated = true
		}
		out.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			out.WriteByte('\n')
		}
		if truncated {
			fmt.Fprintf(&out, `[body truncated: showing the first %d of %s. Ask for less (a Range header or API paging), or save it with "save_as"]`+"\n", len(text), size)
		}
	}
	// La respuesta de un sitio es contenido externo (ADR-0029).
	return tools.Output{Text: out.String(), Truncated: truncated, External: p.URL}
}

// writePage escribe una página como texto legible. Devuelve si algo quedó
// fuera.
func (r *response) writePage(out *strings.Builder, size string) bool {
	pg := r.page
	scope := "the whole page without menus and footers"
	if pg.Main {
		scope = "its main content"
	}
	fmt.Fprintf(out, `[web page (%s of HTML) as readable text: %s, without scripts, styles or tags. "as": "raw" gives the HTML]`+"\n", size, scope)
	if r.htmlCut {
		fmt.Fprintf(out, "[only the first %d MB of HTML were read]\n", MaxHTMLBytes>>20)
	}
	if pg.Flat {
		out.WriteString("[the page is nested too deeply to keep its layout: plain text only, without links]\n")
	}
	if pg.Charset != "" {
		fmt.Fprintf(out, "[the page uses the %q character set, which is not supported: some letters may be wrong]\n", pg.Charset)
	}
	if pg.Title != "" {
		fmt.Fprintf(out, "Title: %s\n", pg.Title)
	}
	if pg.Description != "" {
		fmt.Fprintf(out, "Description: %s\n", pg.Description)
	}
	out.WriteByte('\n')
	if pg.Text != "" {
		out.WriteString(pg.Text + "\n")
	}
	if len(pg.Text) < littleText {
		why := ""
		if pg.Scripts > 0 {
			why = " It probably builds its content with JavaScript, which is not run here."
		}
		fmt.Fprintf(out, "[the page has little or no text.%s Try another source (an API, a feed, another site) or your chat's own web search]\n", why)
	}
	if pg.Cut {
		fmt.Fprintf(out, "[text cut at %d KB]\n", MaxPageText>>10)
	}
	if len(pg.Links) > 0 {
		out.WriteString("\nLinks:\n")
		for i, l := range pg.Links {
			fmt.Fprintf(out, "[%d] %s\n", i+1, l)
		}
	}
	if pg.MoreLinks > 0 {
		fmt.Fprintf(out, "[%d more links not numbered]\n", pg.MoreLinks)
	}
	return r.htmlCut || pg.Cut
}

// isText decide si el cuerpo se puede mostrar como texto.
func isText(ctype string, body []byte) bool {
	if ctype != "" {
		mt, _, err := mime.ParseMediaType(ctype)
		if err == nil {
			switch {
			case strings.HasPrefix(mt, "text/"),
				strings.HasSuffix(mt, "+json"), strings.HasSuffix(mt, "+xml"),
				slices.Contains([]string{"application/json", "application/xml", "application/javascript", "application/x-javascript",
					"application/x-www-form-urlencoded", "application/yaml", "application/x-yaml", "application/x-ndjson", "application/graphql-response+json"}, mt):
				return true
			case mt != "application/octet-stream":
				return false
			}
		}
	}
	sample := body[:min(len(body), 8<<10)]
	if slices.Contains(sample, 0) {
		return false
	}
	// Un corte puede partir el último carácter: se tolera al final.
	for i := 0; i < utf8.UTFMax && len(sample) > 0 && !utf8.Valid(sample); i++ {
		sample = sample[:len(sample)-1]
	}
	return utf8.Valid(sample)
}

// clip recorta s a n bytes sin partir un carácter.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

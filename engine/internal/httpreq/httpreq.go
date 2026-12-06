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

// Args son los argumentos de http_request.
type Args struct {
	Method         string            `json:"method"`
	URL            string            `json:"url"`
	Headers        map[string]string `json:"headers"`
	Body           *string           `json:"body"`
	TimeoutSeconds int               `json:"timeout_seconds"`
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
		Name: Tool,
		Description: "Make an HTTP request (an API call, a web page, a local server) and get the status, headers and body as text. " +
			"The user sees the method, URL, headers and body before it is sent. Nothing is added for you: no cookies or credentials. " +
			"Redirects to another site are not followed: you get the Location and can request it in a new call. Long bodies are cut; binary bodies (images, PDFs, archives) are saved as files and you get their path.",
		Params: &tools.Schema{Type: "object", Required: []string{"method", "url"}, Properties: map[string]*tools.Schema{
			"method":          {Type: "string", Description: "HTTP method.", Enum: Methods},
			"url":             {Type: "string", Description: "Full http:// or https:// URL, query string included.", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(MaxURLChars)},
			"headers":         {Type: "object", Description: "Request headers, name to value. Optional.", MaxItems: tools.Ptr(MaxHeaders), Values: &tools.Schema{Type: "string", MaxLength: tools.Ptr(MaxHeaderChars)}},
			"body":            {Type: "string", Description: "Request body (for example JSON; set Content-Type in headers). Optional.", MaxLength: tools.Ptr(MaxRequestBody)},
			"timeout_seconds": {Type: "integer", Description: "Default 30.", Minimum: tools.Ptr(1.0), Maximum: tools.Ptr(float64(MaxTimeout / time.Second))},
		}},
		Effect: tools.TypedEffect(c.Prepare, c.Do, c.Status),
		Class:  tools.ClassNetwork,
	})
}

// Prepare valida la petición sin enviarla.
func (c *Client) Prepare(_ context.Context, a Args) (*Plan, error) {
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

// Do envía la petición aprobada y devuelve la respuesta como texto acotado.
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
	shown, err := io.ReadAll(io.LimitReader(resp.Body, MaxShownBody))
	var saved string
	var total int64
	complete := true
	if err == nil && len(shown) > 0 && c.cfg.Files != nil && !isText(resp.Header.Get("Content-Type"), shown) {
		// Binario: se lee entero (hasta el tope de archivos) y se guarda.
		var rest []byte
		rest, err = io.ReadAll(io.LimitReader(resp.Body, files.MaxBytes-MaxShownBody+1))
		all := append(shown, rest...)
		total = int64(len(all))
		if err == nil {
			saved = c.save(ctx, resp, all)
			if total > files.MaxBytes {
				var n int64
				n, err = io.Copy(io.Discard, io.LimitReader(resp.Body, MaxCountedBody))
				total += n
				complete = false
			}
		}
	} else if err == nil {
		var n int64
		total = int64(len(shown))
		n, err = io.Copy(io.Discard, io.LimitReader(resp.Body, MaxCountedBody-MaxShownBody+1))
		total += n
		complete = total <= MaxCountedBody
	}
	if err != nil && !errors.Is(err, io.EOF) {
		if ctx.Err() != nil {
			return tools.Output{}, c.sendErr(ctx, p, ctx.Err())
		}
		return tools.Output{}, errf("the response body could not be read completely: %v", err)
	}
	return format(p, resp, shown, total, complete, c.cfg.Now().Sub(start), saved), nil
}

// save guarda un cuerpo binario y devuelve la línea para la IA ("" si no
// se guardó: format lo describe sin más).
func (c *Client) save(ctx context.Context, resp *http.Response, body []byte) string {
	if len(body) > files.MaxBytes {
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
	return f.Describe("binary body")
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
// que no cambian nada sí; los demás quedan para el usuario.
func (c *Client) Status(_ context.Context, p *Plan) (tools.EffectState, error) {
	if slices.Contains(safeMethods, p.Method) {
		return tools.EffectNotApplied, nil
	}
	return tools.EffectUnknown, nil
}

func format(p *Plan, resp *http.Response, body []byte, total int64, complete bool, took time.Duration, saved string) tools.Output {
	var out strings.Builder
	fmt.Fprintf(&out, "HTTP %s (%s %s, %d ms)\n", resp.Status, p.Method, resp.Request.URL, took.Milliseconds())
	if final := resp.Request.URL.String(); final != p.URL {
		fmt.Fprintf(&out, "(redirected from %s)\n", p.URL)
	}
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
		v := strings.Join(resp.Header.Values(name), ", ")
		if len(v) > MaxShownHeaderVal {
			v = clip(v, MaxShownHeaderVal) + "…"
		}
		fmt.Fprintf(&out, "%s: %s\n", strings.ToLower(name), v)
	}
	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		if loc := resp.Header.Get("Location"); loc != "" {
			out.WriteString("[redirect to another site not followed: request the Location URL in a new call if you need it]\n")
		}
	}
	out.WriteByte('\n')
	truncated := false
	ctype := resp.Header.Get("Content-Type")
	size := fmt.Sprintf("%d bytes", total)
	if !complete {
		size = fmt.Sprintf("more than %d bytes", MaxCountedBody)
	}
	switch {
	case total == 0:
		out.WriteString("[empty body]\n")
	case saved != "":
		out.WriteString(saved + "\n")
	case !isText(ctype, body):
		if ctype == "" {
			ctype = "unknown type"
		}
		fmt.Fprintf(&out, "[binary body: %s, %s; not shown. To save it, use run_command with curl -o <file>]\n", size, ctype)
	default:
		text := strings.ToValidUTF8(string(body), "�")
		if int64(len(body)) < total {
			text = clip(text, MaxShownBody-bodyCutNoticeBytes)
			truncated = true
		}
		out.WriteString(text)
		if !strings.HasSuffix(text, "\n") {
			out.WriteByte('\n')
		}
		if truncated {
			fmt.Fprintf(&out, "[body truncated: showing the first %d of %s. Ask for less (a Range header or API paging), or save it with curl via run_command]\n", len(text), size)
		}
	}
	// La respuesta de un sitio es contenido externo (ADR-0029).
	return tools.Output{Text: out.String(), Truncated: truncated, External: p.URL}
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

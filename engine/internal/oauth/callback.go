package oauth

import (
	"context"
	"errors"
	"fmt"
	"github.com/diegobermudez03/agent-helper/engine/internal/i18n"
	"html"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Callback recibe la redirección del inicio de sesión en un puerto local
// (http://127.0.0.1:<puerto>/callback, RFC 8252). Solo atiende una
// redirección válida y luego deja de escuchar.
type Callback struct {
	RedirectURI string
	// Lang es el idioma de la interfaz (ADR-0048) para la página de un
	// enlace no válido; vacío = inglés.
	Lang string
	ln   net.Listener
	srv  *http.Server
	once sync.Once
}

// CallbackPath es la ruta de la redirección.
const CallbackPath = "/callback"

// Listen escucha en 127.0.0.1:port (0 = cualquiera libre).
func Listen(port int) (*Callback, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	p := ln.Addr().(*net.TCPAddr).Port
	return &Callback{RedirectURI: fmt.Sprintf("http://127.0.0.1:%d%s", p, CallbackPath), ln: ln}, nil
}

// Port es el puerto de una redirección local registrada (0 si no lo es).
func Port(redirectURI string) int {
	u, err := url.Parse(redirectURI)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Path != CallbackPath {
		return 0
	}
	p, _ := strconv.Atoi(u.Port())
	return p
}

// Result es lo que la redirección trajo, ya comprobado su state.
type Result struct {
	Code  string
	Error string // error que dio el servidor (access_denied…), con su descripción
}

// Page es lo que se muestra en la pestaña tras la redirección.
type Page struct {
	OK      bool
	Lang    string // idioma de la interfaz (i18n), para el atributo lang
	Title   string
	Message string
}

// Serve atiende la redirección: comprueba state, llama a handle con el
// resultado y muestra la página que devuelva. Una redirección con otro state
// se rechaza y se sigue esperando. Tras una con el state correcto, deja de
// escuchar.
func (c *Callback) Serve(state string, handle func(Result) Page) {
	mux := http.NewServeMux()
	var mu sync.Mutex
	used := false
	mux.HandleFunc("GET "+CallbackPath, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mu.Lock()
		if used || q.Get("state") != state {
			mu.Unlock()
			writePage(w, http.StatusBadRequest, Page{Lang: c.Lang, Title: i18n.T(c.Lang, "oauth_invalid_title", nil), Message: i18n.T(c.Lang, "oauth_invalid_message", nil)})
			return
		}
		used = true
		mu.Unlock()
		res := Result{Code: q.Get("code")}
		if e := q.Get("error"); e != "" || res.Code == "" {
			if e == "" {
				e = "no code"
			}
			res = Result{Error: clip(e, 60)}
			if d := q.Get("error_description"); d != "" {
				res.Error += ": " + clip(d, 200)
			}
		}
		page := handle(res)
		code := http.StatusOK
		if !page.OK {
			code = http.StatusBadRequest
		}
		writePage(w, code, page)
		go c.Close()
	})
	c.srv = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = c.srv.Serve(c.ln) }()
}

// Close deja de escuchar.
func (c *Callback) Close() {
	c.once.Do(func() {
		if c.srv == nil {
			c.ln.Close()
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := c.srv.Shutdown(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			c.srv.Close()
		}
	})
}

func writePage(w http.ResponseWriter, code int, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(code)
	mark := "✕"
	if p.OK {
		mark = "✓"
	}
	fmt.Fprintf(w, `<!doctype html><html lang="%s"><meta charset="utf-8"><title>Agent Helper</title>
<meta name="viewport" content="width=device-width, initial-scale=1">
<style>body{font:16px/1.5 system-ui,sans-serif;max-width:32rem;margin:15vh auto;padding:0 1rem;color:#222}
@media (prefers-color-scheme:dark){body{background:#1d1d1f;color:#eee}}h1{font-size:1.4rem}.m{font-size:2rem}</style>
<body data-ok="%t"><p class="m">%s</p><h1>%s</h1><p>%s</p></body></html>`, i18n.HTML(p.Lang), p.OK, mark, html.EscapeString(p.Title), html.EscapeString(p.Message))
}

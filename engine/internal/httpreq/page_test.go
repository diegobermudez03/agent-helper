package httpreq

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/files"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
	"github.com/diegobermudez03/agent-helper/engine/internal/workspace"
)

// bigPage es una página como las de un sitio de noticias: mucho script,
// estilos y menús alrededor de un artículo corto.
func bigPage() string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html lang="es"><head><meta charset="utf-8"><title>  Informe del clima
	2026 </title><meta name="description" content="Resumen anual del clima en la región.">`)
	b.WriteString("<style>")
	for i := 0; i < 1500; i++ {
		fmt.Fprintf(&b, ".c%d{color:#%06x;margin:%dpx}\n", i, i*997, i%40)
	}
	b.WriteString("</style><script>")
	for i := 0; i < 2500; i++ {
		fmt.Fprintf(&b, "window.track%d = function(){ return %d * Math.random(); };\n", i, i)
	}
	b.WriteString("</script></head><body><nav><ul>")
	for i := 0; i < 300; i++ {
		fmt.Fprintf(&b, `<li><a href="/seccion/%d" class="menu-item c%d">Sección %d</a></li>`, i, i, i)
	}
	b.WriteString(`</ul></nav><main><article>
	<h1>Informe del clima 2026</h1>
	<p>La temperatura media subió <b>0,4 °C</b> respecto al año anterior, según el <a href="/fuentes/ideam">instituto nacional</a>.</p>
	<p>Las lluvias se concentraron en <i>abril</i> y <i>octubre</i>; ver la <a href="https://datos.example.org/lluvia.csv">serie completa</a> y el <a href="/fuentes/ideam#tabla">mismo instituto</a>.</p>
	<div hidden>texto oculto que no se ve</div>
	<div style="display: none">otro texto oculto</div>
	<h2>Cifras</h2>
	<ul><li>Enero: seco</li><li><p>Abril: lluvioso</p></li></ul>
	<table><tr><th>Mes</th><th>mm</th></tr><tr><td>Abril</td><td>210</td></tr></table>
	<pre>línea 1
  línea 2 con sangría</pre>
	<p><a href="javascript:void(0)">no es un enlace</a> <a href="#arriba">arriba</a> <a href="/icono"><img src="i.png"></a><a href="/descarga"><img src="x.png" alt="Descargar informe"></a></p>
	<form><input value="buscar"><button>Enviar</button></form>
	</article></main><footer>`)
	for i := 0; i < 200; i++ {
		fmt.Fprintf(&b, `<p>Pie %d <a href="/legal/%d">legal</a></p>`, i, i)
	}
	b.WriteString("</footer><script>console.log('fin')</script></body></html>")
	return b.String()
}

func TestPageAsText(t *testing.T) {
	src := bigPage()
	if len(src) < 200<<10 {
		t.Fatalf("the test page has only %d bytes", len(src))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Set-Cookie", "session=abc")
		w.Header().Set("Content-Security-Policy", strings.Repeat("x", 200))
		io.WriteString(w, src)
	}))
	defer srv.Close()
	c := New(Config{})
	out, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/informe"}))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Text) >= 10<<10 {
		t.Fatalf("a %d KB page gave %d bytes of text:\n%s", len(src)>>10, len(out.Text), out.Text)
	}
	for _, want := range []string{
		"HTTP 200 OK", "content-type: text/html",
		"as readable text: its main content",
		"Title: Informe del clima 2026\n",
		"Description: Resumen anual del clima en la región.\n",
		"# Informe del clima 2026\n",
		"La temperatura media subió 0,4 °C respecto al año anterior, según el instituto nacional [1].\n",
		"Las lluvias se concentraron en abril y octubre; ver la serie completa [2] y el mismo instituto [1].\n",
		"## Cifras\n",
		"- Enero: seco\n", "- Abril: lluvioso\n",
		"Mes | mm\nAbril | 210\n",
		"línea 1\n  línea 2 con sangría\n",
		"no es un enlace arriba Descargar informe [3]\n",
		"\nLinks:\n[1] " + srv.URL + "/fuentes/ideam\n[2] https://datos.example.org/lluvia.csv\n[3] " + srv.URL + "/descarga\n",
	} {
		if !strings.Contains(out.Text, want) {
			t.Fatalf("text lacks %q:\n%s", want, out.Text)
		}
	}
	for _, bad := range []string{"<", "window.track", "color:#", "Sección 7", "Pie 3", "oculto", "buscar", "Enviar", "set-cookie", "content-security-policy", "[4]"} {
		if strings.Contains(out.Text, bad) {
			t.Fatalf("text has %q:\n%s", bad, out.Text)
		}
	}
	if out.External != srv.URL+"/informe" || out.Truncated {
		t.Fatalf("external=%q truncated=%v", out.External, out.Truncated)
	}

	// "raw" no cambia: el HTML tal cual, recortado como siempre.
	raw, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/informe", As: "raw"}))
	if err != nil {
		t.Fatal(err)
	}
	body := raw.Text[strings.Index(raw.Text, "\n\n")+2:]
	if !strings.HasPrefix(body, src[:MaxShownBody-bodyCutNoticeBytes]) || !raw.Truncated || !strings.Contains(raw.Text, "set-cookie: session=abc") {
		t.Fatalf("raw changed: truncated=%v head=%q", raw.Truncated, raw.Text[:min(len(raw.Text), 600)])
	}
}

func get(t *testing.T, c *Client, srv *httptest.Server, path string) string {
	t.Helper()
	out, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + path}))
	if err != nil {
		t.Fatal(err)
	}
	return out.Text
}

func TestPageVariants(t *testing.T) {
	pages := map[string]struct{ ctype, body string }{
		// Sin <main>: el cuerpo sin menús ni pie, pero con su cabecera.
		"/plain": {"text/html", `<html><head><title>Sin main</title></head><body><header><h1>Blog</h1></header>
			<nav><a href="/a">Inicio</a></nav><div role="navigation">Menú</div><p>Primer párrafo con texto suficiente.</p>
			<aside>Publicidad</aside><footer>Pie</footer></body></html>`},
		// Dibujada con JavaScript: casi sin texto.
		"/spa": {"text/html; charset=utf-8", `<!doctype html><html><head><title>App</title><script src="/app.js"></script></head><body><div id="root"></div></body></html>`},
		// Latin-1 declarado en la cabecera.
		"/latin1": {"text/html; charset=ISO-8859-1", "<p>Espa\xf1a y Canad\xe1 \x93citan\x94</p>"},
		// Windows-1252 declarado solo en <meta>.
		"/meta": {"text/html", "<html><head><meta http-equiv=\"Content-Type\" content=\"text/html; charset=windows-1252\"></head><body><p>caf\xe9 \x80</p></body></html>"},
		// Espacios entre nodos: solo los que había.
		"/spaces": {"text/html", `<p>foo<b>bar</b> baz <i>qux</i>. (<a href="/x">uno</a>)</p><p>a<br>b</p>`},
		// Sin Content-Type: se reconoce por el principio.
		"/sniff": {"", "  <!DOCTYPE html><title>T</title><p>hola</p>"},
		// Un juego de caracteres que no se admite.
		"/sjis": {"text/html; charset=shift_jis", "<p>\x82\xa0 hello</p>"},
		// Selector de idiomas y enlaces con letras no ASCII.
		"/langs": {"text/html", `<main><ul><li><a href="https://de.example.org/x" hreflang="de">Deutsch</a></li></ul>
			<p>Ver <a href="/wiki/Caf%C3%A9">café</a>, <a href="/a%2Fb">barra</a> y <a href="/x%E2%80%AEy">raro</a>.</p></main>`},
		// XML no es una página.
		"/xml": {"application/xml", "<rss><title>feed</title></rss>"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pg := pages[r.URL.Path]
		w.Header()["Content-Type"] = nil
		if pg.ctype != "" {
			w.Header().Set("Content-Type", pg.ctype)
		}
		io.WriteString(w, pg.body)
	}))
	defer srv.Close()
	c := New(Config{})
	checks := []struct {
		path      string
		want, not []string
	}{
		{"/plain", []string{"the whole page without menus and footers", "# Blog\n", "Primer párrafo con texto suficiente.", "the page has little or no text."}, []string{"Inicio", "Menú", "Publicidad", "Pie", "JavaScript"}},
		{"/spa", []string{"Title: App", "the page has little or no text. It probably builds its content with JavaScript"}, nil},
		{"/latin1", []string{"España y Canadá “citan”"}, []string{"\ufffd"}},
		{"/meta", []string{"café €"}, []string{"\ufffd"}},
		{"/spaces", []string{"foobar baz qux. (uno [1])\n\na\nb\n"}, nil},
		{"/sniff", []string{"as readable text", "Title: T", "hola"}, []string{"<p>"}},
		{"/sjis", []string{`the "shift_jis" character set, which is not supported`, "hello"}, nil},
		{"/langs", []string{"Ver café [1], barra [2] y raro [3].", "[1] " + srv.URL + "/wiki/Café\n[2] " + srv.URL + "/a%2Fb\n[3] " + srv.URL + "/x%E2%80%AEy\n"}, []string{"Deutsch", "de.example.org"}},
		{"/xml", []string{"<rss><title>feed</title></rss>"}, []string{"readable text"}},
	}
	for _, tc := range checks {
		text := get(t, c, srv, tc.path)
		for _, w := range tc.want {
			if !strings.Contains(text, w) {
				t.Errorf("%s lacks %q:\n%s", tc.path, w, text)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(text, w) {
				t.Errorf("%s has %q:\n%s", tc.path, w, text)
			}
		}
	}
}

func TestPageLimits(t *testing.T) {
	var b strings.Builder
	b.WriteString("<main>")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&b, `<p>Párrafo %d con un <a href="/p/%d">enlace</a>.</p>`, i, i)
	}
	b.WriteString("</main>")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, b.String())
	}))
	defer srv.Close()
	text := get(t, New(Config{}), srv, "/")
	if !strings.Contains(text, fmt.Sprintf("[%d] %s/p/%d\n", MaxPageLinks, srv.URL, MaxPageLinks-1)) ||
		strings.Contains(text, fmt.Sprintf("[%d]", MaxPageLinks+1)) || !strings.Contains(text, "[250 more links not numbered]") {
		t.Fatalf("links:\n%s", text[max(0, len(text)-2000):])
	}
	if !strings.Contains(text, "Párrafo 399 con un enlace.") {
		t.Fatal("lost the text after the numbered links")
	}
}

// project es una carpeta de proyecto con deshacer, como la del motor.
func project(t *testing.T) (*workspace.Workspace, string, string) {
	t.Helper()
	root, undo := t.TempDir(), t.TempDir()
	ws, err := workspace.New([]workspace.RootSpec{{Name: "project", Path: root}}, workspace.Options{Home: "-", UndoDir: undo})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return ws, root, undo
}

func TestSaveAs(t *testing.T) {
	blob := bytes.Repeat([]byte{0, 1, 2, 0xff, 'x'}, 60_000) // 300 KB binarios
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/data.bin":
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Write(blob)
		case "/page":
			w.Header().Set("Content-Type", "text/html")
			io.WriteString(w, "<p>nueva versión</p>")
		default:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(404)
			io.WriteString(w, "<p>No existe</p>")
		}
	}))
	defer srv.Close()
	ws, root, undo := project(t)
	c := New(Config{Saver: ws, Files: files.New(t.TempDir())})
	actx := tools.WithAction(ctx, tools.ActionRef{RunID: "run_1", ActionID: "act_1"})

	// Un binario a una carpeta que no existe: bytes exactos y registro de
	// deshacer.
	p := prepare(t, c, Args{Method: "GET", URL: srv.URL + "/data.bin", SaveAs: "descargas/data.bin"})
	if p.As != AsFile || p.SaveAs == nil || p.SaveAs.Path != "descargas/data.bin" || p.SaveAs.Exists {
		t.Fatalf("plan %+v", p.SaveAs)
	}
	if st, _ := c.Status(ctx, p); st != tools.EffectNotApplied {
		t.Fatalf("status before = %v", st)
	}
	out, err := c.Do(actx, p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.Text, "[body saved to descargas/data.bin (created, 300000 bytes, application/octet-stream)]") {
		t.Fatalf("output:\n%s", out.Text)
	}
	if b, err := os.ReadFile(filepath.Join(root, "descargas", "data.bin")); err != nil || !bytes.Equal(b, blob) {
		t.Fatalf("saved %d bytes, %v", len(b), err)
	}
	if _, err := os.Stat(filepath.Join(undo, "run_1", "act_1", "record.json")); err != nil {
		t.Fatalf("no undo record: %v", err)
	}
	if st, _ := c.Status(ctx, p); st != tools.EffectUnknown {
		t.Fatalf("status after = %v", st)
	}

	// Reemplazar un archivo: la propuesta lo dice, y si cambió entre la
	// propuesta y la descarga no se toca.
	os.WriteFile(filepath.Join(root, "page.txt"), []byte("vieja"), 0o644)
	p = prepare(t, c, Args{Method: "GET", URL: srv.URL + "/page", SaveAs: "page.txt", As: "file"})
	if !p.SaveAs.Exists || p.SaveAs.Bytes != 5 {
		t.Fatalf("plan %+v", p.SaveAs)
	}
	os.WriteFile(filepath.Join(root, "page.txt"), []byte("editada a mano"), 0o644)
	if _, err := c.Do(tools.WithAction(ctx, tools.ActionRef{RunID: "run_1", ActionID: "act_2"}), p); err == nil || !strings.Contains(err.Error(), "changed after the request was proposed") {
		t.Fatalf("stale save: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "page.txt")); string(b) != "editada a mano" {
		t.Fatalf("overwrote a changed file: %q", b)
	}
	p = prepare(t, c, Args{Method: "GET", URL: srv.URL + "/page", SaveAs: "page.txt"})
	if out, err := c.Do(tools.WithAction(ctx, tools.ActionRef{RunID: "run_1", ActionID: "act_3"}), p); err != nil || !strings.Contains(out.Text, "(replaced, ") {
		t.Fatalf("replace: %v\n%s", err, out.Text)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "page.txt")); string(b) != "<p>nueva versión</p>" {
		t.Fatalf("saved %q (a page is saved as it comes, not as text)", b)
	}

	// Una respuesta de error no se guarda: se muestra.
	p = prepare(t, c, Args{Method: "GET", URL: srv.URL + "/falta", SaveAs: "falta.html"})
	out, err = c.Do(tools.WithAction(ctx, tools.ActionRef{RunID: "run_1", ActionID: "act_4"}), p)
	if err != nil || !strings.Contains(out.Text, "[not saved: the server answered 404 Not Found]") || !strings.Contains(out.Text, "No existe") {
		t.Fatalf("404: %v\n%s", err, out.Text)
	}
	if _, err := os.Stat(filepath.Join(root, "falta.html")); err == nil {
		t.Fatal("saved an error page")
	}

	// "as": "file" sin save_as: a los archivos de la tarea, aunque sea texto.
	out, err = c.Do(actx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/page", As: "file"}))
	m := regexp.MustCompile(`saved as file: (\S+?)\. Use it`).FindStringSubmatch(out.Text)
	if err != nil || m == nil {
		t.Fatalf("as file: %v\n%s", err, out.Text)
	}
	if b, _ := os.ReadFile(m[1]); string(b) != "<p>nueva versión</p>" {
		t.Fatalf("task file has %q", b)
	}
}

func TestSavePrepareRefuses(t *testing.T) {
	ws, root, _ := project(t)
	os.Mkdir(filepath.Join(root, "dir"), 0o755)
	c := New(Config{Saver: ws})
	for _, a := range []Args{
		{Method: "GET", URL: "http://example.com", As: "html"},
		{Method: "GET", URL: "http://example.com", As: "raw", SaveAs: "x.html"},
		{Method: "HEAD", URL: "http://example.com", SaveAs: "x.html"},
		{Method: "GET", URL: "http://example.com", SaveAs: "../fuera.txt"},
		{Method: "GET", URL: "http://example.com", SaveAs: "dir"},
		{Method: "GET", URL: "http://example.com", As: "file"}, // sin archivos de la tarea
	} {
		if _, err := c.Prepare(ctx, a); err == nil {
			t.Errorf("accepted %+v", a)
		}
	}
	if _, err := New(Config{}).Prepare(ctx, Args{Method: "GET", URL: "http://example.com", SaveAs: "x"}); err == nil || !strings.Contains(err.Error(), "save_as is not available") {
		t.Errorf("without a folder: %v", err)
	}
}

func TestPageTooDeep(t *testing.T) {
	// El analizador no arma un árbol tan profundo: queda el texto suelto.
	src := "<title>Hondo</title><script>var x = 1;</script><p>arriba</p>" + strings.Repeat("<div>", 3000) + "profundo" + strings.Repeat("</div>", 3000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		io.WriteString(w, src)
	}))
	defer srv.Close()
	text := get(t, New(Config{}), srv, "/")
	for _, want := range []string{"plain text only", "Hondo\narriba\nprofundo\n"} {
		if !strings.Contains(text, want) {
			t.Fatalf("lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<div>") || strings.Contains(text, "var x") {
		t.Fatalf("raw HTML in the text:\n%s", text)
	}
}

// Un enlace que se muestra sin %XX se puede pedir tal cual.
func TestDisplayedURLRoundTrip(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { got = r.URL.EscapedPath() }))
	defer srv.Close()
	c := New(Config{})
	if _, err := c.Do(ctx, prepare(t, c, Args{Method: "GET", URL: srv.URL + "/wiki/Café"})); err != nil || got != "/wiki/Caf%C3%A9" {
		t.Fatalf("server saw %q, %v", got, err)
	}
}

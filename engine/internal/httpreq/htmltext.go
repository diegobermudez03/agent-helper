package httpreq

import (
	"bytes"
	"fmt"
	"mime"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Texto legible de una página (TASK-059): título, descripción, el texto con
// encabezados y listas en Markdown sencillo, y los enlaces numerados al
// final. Sin etiquetas, scripts, estilos ni formularios. No se ejecuta
// JavaScript: una página que se dibuja en el navegador sale casi vacía, y el
// resultado lo dice.
//
// El análisis es del paquete html de Go (sin bucles sin fin: recorre la
// entrada una vez) y la entrada está acotada por MaxHTMLBytes, así que corre
// en el motor sin proceso aparte.

// Límites de la extracción.
const (
	MaxHTMLBytes     = 5 << 20   // HTML que se analiza
	MaxPageText      = 256 << 10 // texto extraído (el bucle lo recorta para el chat y deja read_more)
	MaxPageLinks     = 150       // enlaces numerados
	maxLinkURL       = 500       // un enlace más largo no se numera
	minMainText      = 200       // texto mínimo para quedarse con <main> o <article>
	littleText       = 200       // por debajo, la página probablemente se dibuja con JavaScript
	maxDescription   = 300
	maxDepth         = 512 // profundidad máxima que se recorre
	maxTableCellText = 1000
)

// page es el resultado de leer una página.
type page struct {
	Title       string
	Description string
	Text        string
	Links       []string
	MoreLinks   int  // enlaces que no se numeraron
	Main        bool // solo el contenido principal (<main> o <article>)
	Cut         bool // el texto pasó de MaxPageText
	Scripts     int
	Charset     string // juego de caracteres no admitido ("" si se leyó bien)
	Flat        bool   // solo el texto suelto (el árbol no se pudo armar)
}

// looksHTML decide si un cuerpo es una página HTML.
func looksHTML(ctype string, body []byte) bool {
	if mt, _, err := mime.ParseMediaType(ctype); err == nil {
		switch mt {
		case "text/html", "application/xhtml+xml":
			return true
		case "application/octet-stream", "text/plain":
		default:
			return false
		}
	} else if ctype != "" {
		return false
	}
	head := bytes.ToLower(bytes.TrimLeft(body[:min(len(body), 512)], " \t\r\n\ufeff"))
	return bytes.HasPrefix(head, []byte("<!doctype html")) || bytes.HasPrefix(head, []byte("<html"))
}

var metaCharset = regexp.MustCompile(`(?i)<meta[^>]+charset\s*=\s*["']?([a-z0-9_\-:.]+)`)

// decode pasa body a UTF-8 según el juego de caracteres de la cabecera o de
// la etiqueta <meta>. Admite UTF-8, ASCII, Latin-1 y Windows-1252; con otro,
// lo devuelve como UTF-8 con reemplazos y su nombre.
func decode(ctype string, body []byte) (string, string) {
	cs := ""
	if _, params, err := mime.ParseMediaType(ctype); err == nil {
		cs = params["charset"]
	}
	if cs == "" {
		if m := metaCharset.FindSubmatch(body[:min(len(body), 4096)]); m != nil {
			cs = string(m[1])
		}
	}
	switch strings.ToLower(strings.TrimSpace(cs)) {
	case "", "utf-8", "utf8", "us-ascii", "ascii":
		return strings.ToValidUTF8(string(bytes.TrimPrefix(body, []byte("\ufeff"))), "\ufffd"), ""
	case "iso-8859-1", "latin1", "latin-1", "iso8859-1", "l1", "windows-1252", "cp1252", "x-cp1252":
		if utf8.Valid(body) {
			return string(body), "" // la cabecera miente: ya es UTF-8
		}
		var b strings.Builder
		b.Grow(len(body) + len(body)/8)
		for _, c := range body {
			if c >= 0x80 && c < 0xa0 {
				b.WriteRune(cp1252[c-0x80])
			} else {
				b.WriteRune(rune(c))
			}
		}
		return b.String(), ""
	default:
		if utf8.Valid(body) {
			return string(body), ""
		}
		return strings.ToValidUTF8(string(body), "\ufffd"), cs
	}
}

// cp1252 son los caracteres de Windows-1252 entre 0x80 y 0x9f.
var cp1252 = [32]rune{
	'€', '\ufffd', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '\ufffd', 'Ž', '\ufffd',
	'\ufffd', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '\ufffd', 'ž', 'Ÿ',
}

// readable extrae el texto legible de una página. base resuelve los enlaces
// relativos.
func readable(src string, base *url.URL) page {
	var pg page
	doc, err := html.Parse(strings.NewReader(src))
	if err != nil {
		// El analizador rechaza un árbol demasiado profundo: queda el
		// texto suelto, sin estructura ni enlaces.
		pg.Text, pg.Cut, pg.Scripts = plainText(src)
		pg.Flat = true
		return pg
	}
	var body, mainEl *html.Node
	var articles []*html.Node
	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if depth > maxDepth {
			return
		}
		if n.Type == html.ElementNode {
			switch n.DataAtom {
			case atom.Title:
				if pg.Title == "" {
					pg.Title = collapse(textOf(n))
				}
			case atom.Meta:
				name := strings.ToLower(attr(n, "name") + attr(n, "property"))
				if pg.Description == "" && (name == "description" || name == "og:description") {
					pg.Description = clipRunes(collapse(attr(n, "content")), maxDescription)
				}
			case atom.Base:
				if href := attr(n, "href"); href != "" && base != nil {
					if u, err := base.Parse(href); err == nil {
						base = u
					}
				}
			case atom.Script:
				pg.Scripts++
			case atom.Body:
				body = n
			case atom.Main:
				if mainEl == nil {
					mainEl = n
				}
			case atom.Article:
				articles = append(articles, n)
			}
			if mainEl == nil && strings.EqualFold(attr(n, "role"), "main") {
				mainEl = n
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, depth+1)
		}
	}
	walk(doc, 0)
	if body == nil {
		body = doc
	}

	render := func(root *html.Node, skipChrome bool) *textWriter {
		w := &textWriter{base: base, links: map[string]int{}}
		w.node(root, skipChrome, 0)
		return w
	}
	var w *textWriter
	candidate := mainEl
	if candidate == nil && len(articles) == 1 {
		candidate = articles[0]
	}
	if candidate != nil {
		w = render(candidate, false)
		if w.textLen() >= minMainText {
			pg.Main = true
		} else {
			w = nil
		}
	}
	if w == nil {
		w = render(body, true)
	}
	pg.Text, pg.Cut = w.result()
	pg.Links, pg.MoreLinks = w.order, w.moreLinks
	return pg
}

// textWriter arma el texto de la página línea a línea.
type textWriter struct {
	base      *url.URL
	out       strings.Builder
	line      strings.Builder // línea en curso
	prefix    string          // "# ", "- "… de la línea en curso
	pre       int             // dentro de <pre>
	links     map[string]int
	order     []string
	moreLinks int
	cut       bool
	li        int  // dentro de un elemento de lista: sin líneas vacías
	blankLast bool // la última línea escrita fue vacía
	space     bool // el texto anterior terminaba en espacio
}

func (w *textWriter) textLen() int { return w.out.Len() + w.line.Len() }

// skipped son los elementos que nunca aportan texto legible.
var skipped = map[atom.Atom]bool{
	atom.Head: true, atom.Script: true, atom.Style: true, atom.Noscript: true, atom.Template: true,
	atom.Svg: true, atom.Math: true, atom.Canvas: true, atom.Iframe: true, atom.Object: true, atom.Embed: true,
	atom.Input: true, atom.Select: true, atom.Textarea: true, atom.Button: true, atom.Option: true,
	atom.Audio: true, atom.Video: true, atom.Map: true, atom.Dialog: true,
}

// chrome son las partes de la página que rodean el contenido (menús, pie,
// barras laterales); se saltan cuando no hay <main> ni <article>.
var chrome = map[atom.Atom]bool{atom.Nav: true, atom.Footer: true, atom.Aside: true}

var chromeRoles = map[string]bool{"navigation": true, "contentinfo": true, "complementary": true, "search": true}

// blocks cortan la línea antes y después.
var blocks = map[atom.Atom]bool{
	atom.P: true, atom.Div: true, atom.Section: true, atom.Article: true, atom.Main: true, atom.Header: true,
	atom.Footer: true, atom.Nav: true, atom.Aside: true, atom.Blockquote: true, atom.Figure: true, atom.Figcaption: true,
	atom.Ul: true, atom.Ol: true, atom.Dl: true, atom.Dt: true, atom.Dd: true, atom.Table: true, atom.Thead: true,
	atom.Tbody: true, atom.Tfoot: true, atom.Caption: true, atom.Form: true, atom.Fieldset: true, atom.Details: true,
	atom.Summary: true, atom.Address: true, atom.Hr: true, atom.Body: true, atom.Html: true, atom.Center: true,
}

// headings da el nivel de cada encabezado.
var headings = map[atom.Atom]int{atom.H1: 1, atom.H2: 2, atom.H3: 3, atom.H4: 4, atom.H5: 5, atom.H6: 6}

func hidden(n *html.Node) bool {
	if _, ok := attrOK(n, "hidden"); ok {
		return true
	}
	if strings.EqualFold(attr(n, "aria-hidden"), "true") {
		return true
	}
	style := strings.ToLower(strings.ReplaceAll(attr(n, "style"), " ", ""))
	return strings.Contains(style, "display:none") || strings.Contains(style, "visibility:hidden")
}

func (w *textWriter) node(n *html.Node, skipChrome bool, depth int) {
	if w.cut || depth > maxDepth {
		return
	}
	switch n.Type {
	case html.TextNode:
		w.text(n.Data)
		return
	case html.ElementNode:
	case html.DocumentNode:
		w.children(n, skipChrome, depth)
		return
	default:
		return
	}
	a := n.DataAtom
	if skipped[a] || hidden(n) {
		return
	}
	if skipChrome && (chrome[a] || chromeRoles[strings.ToLower(attr(n, "role"))]) {
		return
	}
	// Los menús se saltan también dentro del contenido principal (los de
	// idiomas y herramientas de una wiki, el índice de un blog).
	if a == atom.Nav || strings.EqualFold(attr(n, "role"), "navigation") {
		return
	}
	switch {
	case a == atom.Br:
		w.flush()
		return
	case a == atom.Hr:
		w.flush()
		return
	case a == atom.Img:
		// Solo el texto alternativo de una imagen dentro de un enlace (si no,
		// el enlace quedaría sin texto).
		if alt := collapse(attr(n, "alt")); alt != "" && inLink(n) {
			w.text(alt)
		}
		return
	case headings[a] > 0:
		w.block()
		w.prefix = strings.Repeat("#", headings[a]) + " "
		w.children(n, skipChrome, depth)
		w.block()
		w.prefix = ""
		return
	case a == atom.Li:
		w.flush()
		w.prefix = "- "
		w.li++
		w.children(n, skipChrome, depth)
		w.li--
		w.flush()
		w.prefix = ""
		return
	case a == atom.Tr:
		w.flush()
		first := true
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if c.Type != html.ElementNode || (c.DataAtom != atom.Td && c.DataAtom != atom.Th) {
				continue
			}
			if !first {
				w.line.WriteString(" | ")
			}
			first = false
			cell := &textWriter{base: w.base, links: w.links, order: w.order, moreLinks: w.moreLinks}
			cell.children(c, skipChrome, depth+1)
			w.order, w.moreLinks = cell.order, cell.moreLinks
			w.line.WriteString(clipRunes(collapse(cell.out.String()+" "+cell.line.String()), maxTableCellText))
		}
		w.flush()
		return
	case a == atom.Pre:
		w.block()
		w.pre++
		w.children(n, skipChrome, depth)
		if w.line.Len() > 0 {
			w.flushRaw()
		}
		w.pre--
		w.block()
		return
	case a == atom.A:
		if _, ok := attrOK(n, "hreflang"); ok {
			return // la página en otro idioma (un selector de idiomas)
		}
		before, lines := w.line.Len(), w.out.Len()
		w.children(n, skipChrome, depth)
		// Un enlace sin texto (un icono sin alt) no se numera.
		if w.line.Len() > before || (w.out.Len() > lines && w.line.Len() > 0) {
			if ref := w.link(attr(n, "href")); ref != "" {
				w.line.WriteString(ref)
			}
		}
		return
	case blocks[a]:
		w.block()
		w.children(n, skipChrome, depth)
		w.block()
		return
	}
	w.children(n, skipChrome, depth)
}

func (w *textWriter) children(n *html.Node, skipChrome bool, depth int) {
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		w.node(c, skipChrome, depth+1)
	}
}

// text añade texto a la línea en curso, con los espacios juntados (salvo en
// <pre>). Entre dos nodos va un espacio solo si el HTML lo tenía.
func (w *textWriter) text(s string) {
	if w.pre > 0 {
		for i, l := range strings.Split(s, "\n") {
			if i > 0 {
				w.flushRaw()
			}
			w.line.WriteString(strings.TrimRight(l, " \t\r"))
		}
		return
	}
	c := collapse(s)
	if c == "" {
		w.space = w.space || s != ""
		return
	}
	r, _ := utf8.DecodeRuneInString(s)
	if w.line.Len() > 0 && (w.space || isSpace(r)) {
		w.line.WriteByte(' ')
	}
	w.line.WriteString(c)
	r, _ = utf8.DecodeLastRuneInString(s)
	w.space = isSpace(r)
}

// link numera un enlace y devuelve su marca " [n]" ("" si no se numera).
func (w *textWriter) link(href string) string {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") || w.base == nil {
		return ""
	}
	u, err := w.base.Parse(href)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return ""
	}
	u.Fragment = ""
	s := displayURL(u)
	if len(s) > maxLinkURL || s == w.base.String() {
		return ""
	}
	if n, ok := w.links[s]; ok {
		return fmt.Sprintf(" [%d]", n)
	}
	if len(w.order) >= MaxPageLinks {
		w.moreLinks++
		return ""
	}
	w.order = append(w.order, s)
	w.links[s] = len(w.order)
	return fmt.Sprintf(" [%d]", len(w.order))
}

// flush escribe la línea en curso.
func (w *textWriter) flush() {
	l := strings.TrimSpace(w.line.String())
	w.line.Reset()
	w.space = false
	if l != "" {
		w.write(w.prefix + l)
		w.prefix = ""
	}
}

// flushRaw escribe la línea en curso de un <pre>, aunque esté vacía.
func (w *textWriter) flushRaw() {
	l := w.line.String()
	w.line.Reset()
	w.write(l)
}

// block cierra la línea y deja una línea vacía de separación.
func (w *textWriter) block() {
	w.flush()
	if w.li == 0 && w.out.Len() > 0 && !w.blankLast {
		w.out.WriteByte('\n')
		w.blankLast = true
	}
}

func (w *textWriter) write(l string) {
	if w.cut {
		return
	}
	if w.out.Len()+len(l)+1 > MaxPageText {
		w.cut = true
		return
	}
	w.out.WriteString(l)
	w.out.WriteByte('\n')
	w.blankLast = l == ""
}

func (w *textWriter) result() (string, bool) {
	if w.pre > 0 {
		w.flushRaw()
	} else {
		w.flush()
	}
	return strings.TrimSpace(w.out.String()), w.cut
}

// inLink indica si n está dentro de un enlace.
func inLink(n *html.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Type == html.ElementNode && p.DataAtom == atom.A {
			return true
		}
	}
	return false
}

func attr(n *html.Node, name string) string {
	v, _ := attrOK(n, name)
	return v
}

func attrOK(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if a.Namespace == "" && strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

func textOf(n *html.Node) string {
	var b strings.Builder
	var f func(*html.Node)
	f = func(n *html.Node) {
		if n.Type == html.TextNode {
			b.WriteString(n.Data)
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			f(c)
		}
	}
	f(n)
	return b.String()
}

// collapse junta los espacios (incluido el de no separación) en uno y quita
// los de los extremos.
func collapse(s string) string {
	return strings.Join(strings.FieldsFunc(s, isSpace), " ")
}

func isSpace(r rune) bool { return unicode.IsSpace(r) || r == '\u00a0' || r == '\u200b' }

// clipRunes recorta s a n bytes sin partir un carácter y añade "…".
func clipRunes(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return clip(s, n) + "…"
}

// plainText es la lectura de respaldo: el texto de la página con un salto de
// línea en cada bloque, sin scripts ni estilos.
func plainText(src string) (string, bool, int) {
	z := html.NewTokenizer(strings.NewReader(src))
	w := &textWriter{}
	skip, scripts := 0, 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			text, cut := w.result()
			return text, cut, scripts
		case html.TextToken:
			if skip == 0 {
				w.text(string(z.Text()))
			}
		case html.StartTagToken, html.EndTagToken:
			name, _ := z.TagName()
			a := atom.Lookup(name)
			start := z.Token().Type == html.StartTagToken
			switch {
			case a == atom.Script || a == atom.Style || a == atom.Noscript || a == atom.Template || a == atom.Svg:
				if start {
					skip++
					if a == atom.Script {
						scripts++
					}
				} else if skip > 0 {
					skip--
				}
			case blocks[a] || headings[a] > 0 || a == atom.Li || a == atom.Tr || a == atom.Br:
				w.flush()
			}
		}
		if w.cut {
			text, cut := w.result()
			return text, cut, scripts
		}
	}
}

// displayURL escribe u con los caracteres no ASCII tal cual en vez de
// %XX (gasta menos y se lee mejor); http_request vuelve a codificarlos. Si
// hay un carácter ASCII codificado (%2F, %3F, %20…), la dirección queda como
// está: decodificarlo la cambiaría.
func displayURL(u *url.URL) string {
	s := u.String()
	for i := 0; i+2 < len(s); i++ {
		if s[i] == '%' && (s[i+1] < '8' || !isHex(s[i+1]) || !isHex(s[i+2])) {
			return s
		}
	}
	d, err := url.PathUnescape(s)
	if err != nil || !utf8.ValidString(d) || strings.ContainsFunc(d, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return s // caracteres invisibles o de control de dirección: mejor codificados
	}
	return d
}

func isHex(c byte) bool {
	return '0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F'
}

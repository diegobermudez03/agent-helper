package connectors

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
)

// Plan es un conector propuesto, listo para que el usuario lo apruebe: lo
// que muestra la tarjeta del panel y lo que el servicio guarda al aprobarse.
// No lleva ningún valor secreto: lo que el usuario escribe en la tarjeta va
// aparte, al llavero (ADR-0036).
type Plan struct {
	// Name es el nombre que tendrá el conector (único entre los del usuario).
	Name      string `json:"name"`
	Title     string `json:"title,omitempty"`
	Publisher string `json:"publisher,omitempty"`
	Summary   string `json:"summary,omitempty"`
	Sees      string `json:"sees,omitempty"`
	Docs      string `json:"docs,omitempty"`
	// Source: catalog (revisado), registry (registro oficial de MCP), url o
	// command (los dio la IA). SourceID: el nombre en el catálogo o el
	// registro.
	Source   string `json:"source"`
	SourceID string `json:"source_id,omitempty"`
	Reviewed bool   `json:"reviewed"`
	// Kind: remote o local. Transport: http, sse o stdio.
	Kind      string            `json:"kind"`
	Transport string            `json:"transport"`
	URL       string            `json:"url,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Command   string            `json:"command,omitempty"`
	Args      []string          `json:"args,omitempty"`
	Env       map[string]string `json:"env,omitempty"`
	// Package es de dónde sale lo que se ejecuta (p. ej. "npm
	// @scope/server@1.2.0"); PackageURL, su página.
	Package    string `json:"package,omitempty"`
	PackageURL string `json:"package_url,omitempty"`
	// Needs son los valores que el usuario escribe en la tarjeta (claves,
	// cabeceras, variables).
	Needs []Need `json:"needs,omitempty"`
	// Login: se sabe que el servicio pide iniciar sesión (catálogo).
	Login bool `json:"login,omitempty"`
	// Purpose es para qué lo quiere la IA, en una línea.
	Purpose string `json:"purpose,omitempty"`
}

// Need es un valor que pide el conector: una variable de entorno (local) o
// una cabecera (remoto). Secret dice si se muestra como contraseña; todos
// van al llavero del sistema.
type Need struct {
	Name     string `json:"name"`
	Hint     string `json:"hint,omitempty"`
	Secret   bool   `json:"secret,omitempty"`
	Required bool   `json:"required,omitempty"`
	Header   bool   `json:"header,omitempty"`
}

const (
	maxNeeds    = 10
	maxHint     = 300
	maxPurpose  = 300
	maxArgs     = 32
	maxArgBytes = 1 << 10
)

var (
	nameChars  = regexp.MustCompile(`[^A-Za-z0-9 _.-]+`)
	envName    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)
	headerName = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]{1,100}$")
)

// sanitizeName deja un nombre de conector válido (o "").
func sanitizeName(s string) string {
	s = strings.Trim(nameChars.ReplaceAllString(strings.TrimSpace(s), "-"), " _.-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], " _.-")
	}
	return s
}

// oneLine recorta un texto a una línea de n bytes como mucho.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut] + "…"
}

func planFromEntry(e Entry) Plan {
	p := Plan{Name: e.Name, Title: e.Title, Publisher: e.Publisher, Summary: e.Summary, Sees: e.Sees, Docs: e.Docs,
		Source: "catalog", SourceID: e.Name, Reviewed: true, Kind: e.Kind, Login: e.Needs == "login"}
	if e.Kind == "remote" {
		p.Transport, p.URL = e.Transport, e.URL
		if p.Transport == "" {
			p.Transport = mcp.TransportHTTP
		}
		if e.Needs == "token" {
			h := e.TokenHeader
			if h == "" {
				h = "Authorization"
			}
			p.Needs = []Need{{Name: h, Hint: e.TokenHint, Secret: true, Required: true, Header: true}}
		}
		return p
	}
	p.Transport, p.Command, p.Args = mcp.TransportStdio, e.Command, slices.Clone(e.Args)
	p.Package, p.PackageURL = packageOf(e.Command, e.Args)
	return p
}

// publisherOf traduce el espacio de nombres del registro (DNS al revés) a
// algo legible: io.github.ana/x → github.com/ana; com.example/x →
// example.com.
func publisherOf(name string) string {
	ns, _, _ := strings.Cut(name, "/")
	parts := strings.Split(ns, ".")
	if len(parts) >= 3 && parts[0] == "io" && parts[1] == "github" {
		return "github.com/" + strings.Join(parts[2:], ".")
	}
	slices.Reverse(parts)
	return strings.Join(parts, ".")
}

// errUnsupported: el servidor del registro no se puede añadir desde aquí.
var errUnsupported = errors.New("unsupported")

// planFromRegistry convierte un servidor del registro: primero un remoto
// (streamable HTTP o SSE) sin plantillas en la URL; si no, un paquete de npm
// o PyPI que se lanza por stdio con npx o uvx.
func planFromRegistry(s regServer) (Plan, error) {
	p := Plan{Name: registryName(s.Name), Title: s.Title, Publisher: publisherOf(s.Name), Summary: oneLine(s.Description, 400),
		Source: "registry", SourceID: s.Name}
	if p.Title == "" {
		p.Title = s.Name
	}
	switch {
	case s.WebsiteURL != "":
		p.Docs = s.WebsiteURL
	case s.Repository != nil:
		p.Docs = s.Repository.URL
	}
	for _, r := range s.Remotes {
		var transport string
		switch r.Type {
		case "streamable-http":
			transport = mcp.TransportHTTP
		case "sse":
			transport = mcp.TransportSSE
		default:
			continue
		}
		if strings.Contains(r.URL, "{") {
			continue
		}
		u, err := mcp.CheckURL(r.URL)
		if err != nil {
			continue
		}
		p.Kind, p.Transport, p.URL = "remote", transport, u.String()
		for _, h := range r.Headers {
			if !headerName.MatchString(h.Name) {
				continue
			}
			template := strings.Contains(h.Value, "{")
			switch {
			case h.Value != "" && !template:
				if p.Headers == nil {
					p.Headers = map[string]string{}
				}
				p.Headers[h.Name] = h.Value
			case h.IsRequired || h.IsSecret || template:
				hint := h.Description
				if template {
					hint = strings.TrimSpace(hint + " (format: " + h.Value + ")")
				}
				p.Needs = append(p.Needs, Need{Name: h.Name, Hint: oneLine(hint, maxHint), Secret: true, Required: h.IsRequired || template, Header: true})
			}
		}
		return p, nil
	}
	for _, pkg := range s.Packages {
		if pkg.Transport.Type != "" && pkg.Transport.Type != "stdio" {
			continue
		}
		var args []string
		switch pkg.RegistryType {
		case "npm":
			p.Command = "npx"
			id := pkg.Identifier
			if pkg.Version != "" {
				id += "@" + pkg.Version
			}
			args = []string{"-y", id}
			p.Package, p.PackageURL = "npm "+id, "https://www.npmjs.com/package/"+pkg.Identifier
		case "pypi":
			p.Command = "uvx"
			id := pkg.Identifier
			if pkg.Version != "" {
				id += "==" + pkg.Version
			}
			args = []string{id}
			p.Package, p.PackageURL = "PyPI "+id, "https://pypi.org/project/"+pkg.Identifier+"/"
		default:
			continue
		}
		ok := true
		for _, a := range pkg.PackageArguments {
			v := a.Value
			if v == "" {
				v = a.Default
			}
			if v == "" || strings.Contains(v, "{") {
				if a.IsRequired {
					ok = false
					break
				}
				continue
			}
			if a.Type == "named" && a.Name != "" {
				args = append(args, a.Name)
			}
			args = append(args, v)
		}
		if !ok {
			continue
		}
		p.Kind, p.Transport, p.Args = "local", mcp.TransportStdio, args
		for _, v := range pkg.EnvironmentVariables {
			if !envName.MatchString(v.Name) {
				continue
			}
			fixed := v.Value
			if fixed == "" && !v.IsRequired && !v.IsSecret {
				fixed = v.Default
			}
			switch {
			case fixed != "" && !strings.Contains(fixed, "{"):
				if p.Env == nil {
					p.Env = map[string]string{}
				}
				p.Env[v.Name] = fixed
			case v.IsRequired || v.IsSecret:
				p.Needs = append(p.Needs, Need{Name: v.Name, Hint: oneLine(v.Description, maxHint), Secret: v.IsSecret, Required: v.IsRequired})
			}
		}
		return p, nil
	}
	return p, errUnsupported
}

// registryName saca un nombre de conector del nombre del registro
// (io.github.ana/notion-mcp → notion-mcp).
func registryName(name string) string {
	_, last, ok := strings.Cut(name, "/")
	if !ok {
		last = name
	}
	if n := sanitizeName(last); n != "" {
		return n
	}
	return "connector"
}

// nameFromURL: mcp.notion.com/mcp → notion.
func nameFromURL(host string) string {
	labels := strings.Split(strings.ToLower(host), ".")
	for len(labels) > 2 && (labels[0] == "mcp" || labels[0] == "www" || labels[0] == "api") {
		labels = labels[1:]
	}
	if n := sanitizeName(labels[0]); n != "" {
		return n
	}
	return "connector"
}

// packageOf reconoce un lanzador de paquetes (npx, uvx…) y devuelve el
// paquete que ejecuta, con su página.
func packageOf(command string, args []string) (label, link string) {
	base := strings.TrimSuffix(filepath.Base(command), ".exe")
	var first string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			first = a
			break
		}
	}
	if first == "" {
		return "", ""
	}
	switch base {
	case "npx", "bunx", "pnpx":
		id := first
		if i := strings.LastIndex(id, "@"); i > 0 {
			id = id[:i]
		}
		return "npm " + first, "https://www.npmjs.com/package/" + id
	case "uvx", "pipx":
		id, _, _ := strings.Cut(first, "==")
		id, _, _ = strings.Cut(id, "@")
		return "PyPI " + first, "https://pypi.org/project/" + id + "/"
	}
	return "", ""
}

// nameFromCommand saca un nombre del paquete o del programa.
func nameFromCommand(command string, args []string) string {
	label, _ := packageOf(command, args)
	// Sin la extensión del ejecutable: en Windows el nombre del conector no
	// se llama "x.exe" (TASK-043).
	n := strings.TrimSuffix(filepath.Base(command), filepath.Ext(command))
	if n == "" {
		n = filepath.Base(command)
	}
	if label != "" {
		_, n, _ = strings.Cut(label, " ")
		if i := strings.LastIndex(n, "@"); i > 0 {
			n = n[:i]
		}
		n, _, _ = strings.Cut(n, "==")
		if i := strings.LastIndex(n, "/"); i >= 0 {
			n = n[i+1:]
		}
		for _, pre := range []string{"mcp-server-", "server-", "mcp-"} {
			n = strings.TrimPrefix(n, pre)
		}
		for _, suf := range []string{"-mcp-server", "-mcp", "-server"} {
			n = strings.TrimSuffix(n, suf)
		}
	}
	if n = sanitizeName(n); n != "" {
		return n
	}
	return "connector"
}

// checkNeeds valida los valores que el usuario escribirá.
func checkNeeds(p *Plan) error {
	if len(p.Needs) > maxNeeds {
		return fmt.Errorf("at most %d values for the user to type", maxNeeds)
	}
	seen := map[string]bool{}
	for i := range p.Needs {
		n := &p.Needs[i]
		n.Header = p.Kind == "remote"
		if n.Header && !headerName.MatchString(n.Name) {
			return fmt.Errorf("%q is not a valid header name", n.Name)
		}
		if !n.Header && !envName.MatchString(n.Name) {
			return fmt.Errorf("%q is not a valid environment variable name", n.Name)
		}
		key := strings.ToLower(n.Name)
		if seen[key] {
			return fmt.Errorf("%s is asked twice", n.Name)
		}
		seen[key] = true
		n.Hint = oneLine(n.Hint, maxHint)
	}
	return nil
}

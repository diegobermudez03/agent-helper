package connectors

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

func TestBuiltinCatalog(t *testing.T) {
	all := Builtin()
	if len(all) < 5 {
		t.Fatalf("catalog has %d entries", len(all))
	}
	seen := map[string]bool{}
	for _, e := range all {
		if !validName(e.Name) || seen[e.Name] || e.Title == "" || e.Publisher == "" || e.Summary == "" || e.Sees == "" {
			t.Errorf("bad entry %+v", e)
		}
		seen[e.Name] = true
		switch e.Kind {
		case "remote":
			if !strings.HasPrefix(e.URL, "https://") || e.Command != "" {
				t.Errorf("remote %s: %+v", e.Name, e)
			}
		case "local":
			if e.Command == "" || e.URL != "" {
				t.Errorf("local %s: %+v", e.Name, e)
			}
		default:
			t.Errorf("%s: kind %q", e.Name, e.Kind)
		}
	}
	if matchScore(all[0], "páginas NOTION") == 0 || matchScore(all[0], "zzz") != 0 {
		t.Error("search does not fold case and accents")
	}
}

// validName: un nombre de conector válido, ya limpio.
func validName(s string) bool { return s != "" && sanitizeName(s) == s }

func TestPlanFromRegistry(t *testing.T) {
	remote := regServer{Name: "com.example.mcp/tasks", Description: "Tasks.", WebsiteURL: "https://example.com",
		Remotes: []regRemote{
			{Type: "streamable-http", URL: "https://{tenant}.example.com/mcp"},
			{Type: "sse", URL: "https://example.com/sse", Headers: []regInput{
				{Name: "Authorization", Value: "Bearer {api_key}", Description: "Your key"},
				{Name: "X-Client", Value: "agent-helper"},
				{Name: "X-Optional"},
			}},
		}}
	p, err := planFromRegistry(remote)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != "remote" || p.Transport != "sse" || p.URL != "https://example.com/sse" || p.Publisher != "mcp.example.com" || p.Name != "tasks" ||
		p.Headers["X-Client"] != "agent-helper" || len(p.Needs) != 1 || p.Needs[0].Name != "Authorization" || !p.Needs[0].Required ||
		!strings.Contains(p.Needs[0].Hint, "Bearer {api_key}") || p.Docs != "https://example.com" || p.Reviewed {
		t.Fatalf("remote plan %+v", p)
	}
	pypi := regServer{Name: "io.github.ana/sheets", Packages: []regPackage{
		{RegistryType: "npm", Identifier: "needs-arg", PackageArguments: []regArg{{Type: "positional", IsRequired: true}}},
		{RegistryType: "pypi", Identifier: "mcp-sheets", Version: "0.3.1", PackageArguments: []regArg{{Type: "named", Name: "--mode", Default: "read"}, {Type: "positional", Value: "{dir}"}}},
	}}
	p, err = planFromRegistry(pypi)
	if err != nil {
		t.Fatal(err)
	}
	if p.Command != "uvx" || !slices.Equal(p.Args, []string{"mcp-sheets==0.3.1", "--mode", "read"}) || p.Package != "PyPI mcp-sheets==0.3.1" || p.Publisher != "github.com/ana" {
		t.Fatalf("pypi plan %+v", p)
	}
	if _, err := planFromRegistry(regServer{Name: "x/y", Packages: []regPackage{{RegistryType: "oci", Identifier: "x"}}}); err == nil {
		t.Fatal("an OCI-only server was accepted")
	}
}

func TestNames(t *testing.T) {
	for cmd, want := range map[string]string{
		"npx -y @modelcontextprotocol/server-everything": "everything",
		"uvx mcp-server-fetch":                           "fetch",
		"npx -y @notionhq/notion-mcp-server@1.2.0":       "notion",
		"/usr/local/bin/my server":                       "my",
		"/opt/tools/excel-mcp":                           "excel-mcp",
	} {
		f := strings.Fields(cmd)
		if got := nameFromCommand(f[0], f[1:]); got != want {
			t.Errorf("%s → %q, want %q", cmd, got, want)
		}
	}
	for host, want := range map[string]string{"mcp.notion.com": "notion", "api.githubcopilot.com": "githubcopilot", "127.0.0.1": "127", "www.mcp.x.io": "x"} {
		if got := nameFromURL(host); got != want {
			t.Errorf("%s → %q, want %q", host, got, want)
		}
	}
	if got := registryName("io.github.ana/Canva MCP!"); got != "Canva MCP" {
		t.Errorf("registry name %q", got)
	}
}

type fakeInstaller struct{ have []Existing }

func (f *fakeInstaller) Existing(context.Context) ([]Existing, error) { return f.have, nil }
func (f *fakeInstaller) Install(context.Context, *Plan) (tools.Output, error) {
	return tools.Output{Text: "ok"}, nil
}

func TestPrepare(t *testing.T) {
	inst := &fakeInstaller{have: []Existing{{Name: "fetch", Command: "uvx", Args: []string{"mcp-server-fetch"}}, {Name: "ejemplo", URL: "https://other.example/mcp"}}}
	c := New(Config{Registry: RegistryOff, Installer: inst})
	prep := func(a ProposeArgs) (*Plan, error) { return c.prepare(context.Background(), a) }

	if _, err := prep(ProposeArgs{}); err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("no source: %v", err)
	}
	if _, err := prep(ProposeArgs{ID: "notion", URL: "https://x.dev"}); err == nil {
		t.Fatal("two sources accepted")
	}
	if _, err := prep(ProposeArgs{URL: "http://example.com/mcp"}); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http: %v", err)
	}
	if _, err := prep(ProposeArgs{ID: "nope"}); err == nil || !strings.Contains(err.Error(), "mcp_search") {
		t.Fatalf("unknown id: %v", err)
	}
	// Lo que ya tiene el usuario, por comando (aunque venga del catálogo).
	if _, err := prep(ProposeArgs{ID: "fetch"}); err == nil || !strings.Contains(err.Error(), `already has this connector, named "fetch"`) {
		t.Fatalf("duplicate: %v", err)
	}
	// La URL de una entrada revisada usa la entrada; un nombre ocupado
	// recibe sufijo.
	p, err := prep(ProposeArgs{URL: "https://mcp.notion.com/mcp", Purpose: "  leer\n mis  notas "})
	if err != nil || p.Source != "catalog" || !p.Reviewed || p.Name != "notion" || p.Purpose != "leer mis notas" {
		t.Fatalf("catalog URL %+v %v", p, err)
	}
	p, err = prep(ProposeArgs{URL: "https://mcp.ejemplo.dev/mcp"})
	if err != nil || p.Name != "ejemplo-2" || p.Source != "url" || p.Reviewed {
		t.Fatalf("taken name %+v %v", p, err)
	}
	p, err = prep(ProposeArgs{Command: "npx -y @scope/thing-mcp", Secrets: []SecretArg{{Name: "THING_KEY", Hint: "from settings"}}})
	if err != nil || p.Command != "npx" || !slices.Equal(p.Args, []string{"-y", "@scope/thing-mcp"}) || p.Name != "thing" || p.Package != "npm @scope/thing-mcp" ||
		len(p.Needs) != 1 || p.Needs[0].Header || !p.Needs[0].Required {
		t.Fatalf("command %+v %v", p, err)
	}
	if _, err := prep(ProposeArgs{Command: "npx", Secrets: []SecretArg{{Name: "bad name"}}}); err == nil {
		t.Fatal("invalid variable name accepted")
	}
	if q, err := prep(ProposeArgs{URL: "https://a.dev/mcp", Secrets: []SecretArg{{Name: "Authorization"}, {Name: "authorization"}}}); err != nil || len(q.Needs) != 1 || !q.Needs[0].Header {
		t.Fatalf("repeated header %+v %v", q, err)
	}
	// El plan se guarda como JSON y vuelve igual.
	b, _ := json.Marshal(p)
	var back Plan
	if json.Unmarshal(b, &back) != nil || back.Name != p.Name || !slices.Equal(back.Args, p.Args) {
		t.Fatalf("round trip %s", b)
	}
	if st, err := c.status(context.Background(), p); err != nil || st != tools.EffectNotApplied {
		t.Fatalf("status %v %v", st, err)
	}
}

// TASK-057: un servicio muy pedido que aún no se puede conectar aparece en la
// búsqueda como no disponible (la IA no debe prometerlo), mcp_propose lo
// rechaza con el motivo y su lista es válida.
func TestUnavailable(t *testing.T) {
	seen := map[string]bool{}
	for _, e := range Builtin() {
		seen[e.Name] = true
	}
	all := BuiltinUnavailable()
	if len(all) < 5 {
		t.Fatalf("unavailable list has %d entries", len(all))
	}
	for _, u := range all {
		if !validName(u.Name) || seen[u.Name] || u.Title == "" || u.Publisher == "" || u.Reason == "" || u.Note == "" ||
			!strings.HasPrefix(u.Docs, "https://") || u.Keywords == "" {
			t.Errorf("bad unavailable entry %+v", u)
		}
		seen[u.Name] = true
	}
	c := New(Config{Registry: RegistryOff})
	search := func(q string) string {
		out, err := c.search(context.Background(), SearchArgs{Query: q})
		if err != nil {
			t.Fatalf("search %q: %v", q, err)
		}
		return out.Text
	}
	for q, want := range map[string]string{"gmail": "Gmail", "send an email": "Outlook", "correo": "Gmail", "slack": "Slack", "calendario de Google": "Google Calendar"} {
		if got := search(q); !strings.Contains(got, want) || !strings.Contains(got, "NOT AVAILABLE") || !strings.Contains(got, "Do not promise") || strings.Contains(got, "None found") {
			t.Errorf("search %q:\n%s", q, got)
		}
	}
	// Lo disponible sigue saliendo como revisado, y "tareas" muestra ambos.
	if got := search("tareas"); !strings.Contains(got, `id "trello"`) || !strings.Contains(got, `id "todoist"`) || !strings.Contains(got, "Asana by Asana: NOT AVAILABLE") {
		t.Errorf("search tareas:\n%s", got)
	}
	if got := search("canva"); !strings.Contains(got, `id "canva"`) || strings.Contains(got, "NOT AVAILABLE") {
		t.Errorf("search canva:\n%s", got)
	}
	// Palabras cortas no hacen coincidir todo.
	if got := search("de la"); !strings.Contains(got, "None found") {
		t.Errorf("short words matched:\n%s", got)
	}
	if _, err := c.prepare(context.Background(), ProposeArgs{ID: "slack"}); err == nil || !strings.Contains(err.Error(), "not available in this app yet") {
		t.Fatalf("propose unavailable: %v", err)
	}
}

// Cada entrada trae sus textos en los otros tres idiomas de la interfaz
// (ADR-0048); el texto base es el español.
func TestCatalogTranslations(t *testing.T) {
	for _, e := range Builtin() {
		for _, lang := range []string{"en", "pt_BR", "fr"} {
			tr := e.I18n[lang]
			if tr.Summary == "" || tr.Sees == "" || (e.TokenHint != "") != (tr.TokenHint != "") {
				t.Errorf("%s: missing %s texts: %+v", e.Name, lang, tr)
			}
			if got := e.In(lang); got.Summary != tr.Summary || got.Sees != tr.Sees {
				t.Errorf("%s.In(%s) = %q", e.Name, lang, got.Summary)
			}
		}
		if got := e.In("es"); got.Summary != e.Summary {
			t.Errorf("%s.In(es) = %q, want the base text", e.Name, got.Summary)
		}
	}
	for _, u := range BuiltinUnavailable() {
		for _, lang := range []string{"en", "pt_BR", "fr"} {
			if u.I18n[lang].Reason == "" || u.In(lang).Reason != u.I18n[lang].Reason {
				t.Errorf("unavailable %s: missing %s reason", u.Name, lang)
			}
		}
	}
}

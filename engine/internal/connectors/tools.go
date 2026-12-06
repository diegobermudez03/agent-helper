package connectors

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Nombres de las herramientas.
const (
	SearchTool  = "mcp_search"
	ProposeTool = "mcp_propose"
)

// RegistryOff apaga la consulta al registro oficial (pruebas).
const RegistryOff = "off"

// Existing es un conector que el usuario ya tiene.
type Existing struct {
	Name    string
	URL     string
	Command string
	Args    []string
}

// Installer guarda, conecta y prueba un conector aprobado (lo implementa el
// servicio, que tiene la base, el llavero y el inicio de sesión).
type Installer interface {
	// Existing son los conectores configurados.
	Existing(ctx context.Context) ([]Existing, error)
	// Install guarda el conector del plan aprobado, inicia sesión si el
	// servicio lo pide y lo prueba; el resultado lista sus herramientas.
	Install(ctx context.Context, p *Plan) (tools.Output, error)
}

// Config configura Connectors.
type Config struct {
	// Registry es la dirección del registro de MCP; vacío = DefaultRegistry,
	// RegistryOff = sin registro.
	Registry string
	// Client hace las peticiones al registro; nil = mcp.HTTPClient (no sigue
	// redirecciones a otro sitio).
	Client *http.Client
	// Catalog reemplaza el catálogo revisado (pruebas); nil = Builtin().
	Catalog []Entry
	// Unavailable reemplaza la lista de servicios que aún no se pueden
	// conectar (pruebas); nil = BuiltinUnavailable().
	Unavailable []Unavailable
	Installer   Installer
}

// Connectors da mcp_search y mcp_propose. Vive lo que el motor: recuerda los
// servidores del registro que vio la IA para proponerlos por id.
type Connectors struct {
	cfg   Config
	mu    sync.Mutex
	seen  map[string]regServer
	order []string
}

const maxSeen = 200

// New crea Connectors.
func New(cfg Config) *Connectors {
	if cfg.Registry == "" {
		cfg.Registry = DefaultRegistry
	}
	if cfg.Client == nil {
		cfg.Client = mcp.HTTPClient
	}
	if cfg.Catalog == nil {
		cfg.Catalog = Builtin()
	}
	if cfg.Unavailable == nil {
		cfg.Unavailable = BuiltinUnavailable()
	}
	return &Connectors{cfg: cfg, seen: map[string]regServer{}}
}

// Catalog es el catálogo revisado.
func (c *Connectors) Catalog() []Entry { return slices.Clone(c.cfg.Catalog) }

// Unavailable es la lista de servicios que aún no se pueden conectar.
func (c *Connectors) Unavailable() []Unavailable { return slices.Clone(c.cfg.Unavailable) }

// unavailableFor devuelve los servicios no disponibles que buscó la IA, y
// unavailableByName el que nombra un id.
func (c *Connectors) unavailableFor(q string) []Unavailable {
	var out []Unavailable
	for _, u := range c.cfg.Unavailable {
		if missingScore(u, q) > 0 {
			out = append(out, u)
		}
	}
	return out
}

func (c *Connectors) unavailableByName(id string) (Unavailable, bool) {
	for _, u := range c.cfg.Unavailable {
		if strings.EqualFold(u.Name, id) {
			return u, true
		}
	}
	return Unavailable{}, false
}

// SearchArgs son los argumentos de mcp_search.
type SearchArgs struct {
	Query string `json:"query"`
}

// ProposeArgs son los argumentos de mcp_propose.
type ProposeArgs struct {
	ID      string      `json:"id"`
	URL     string      `json:"url"`
	Command string      `json:"command"`
	Args    []string    `json:"args"`
	Secrets []SecretArg `json:"secrets"`
	Purpose string      `json:"purpose"`
}

// SecretArg es un valor que el usuario escribirá en la tarjeta.
type SecretArg struct {
	Name string `json:"name"`
	Hint string `json:"hint"`
}

// La búsqueda sale a internet: solo palabras, para que no sirva para sacar
// datos del equipo (ADR-0029).
var queryPattern = regexp.MustCompile(`^[\p{L}\p{N} ._-]{1,60}$`)

// Register añade mcp_search y mcp_propose al registro. Se registran siempre,
// haya o no conectores, para que las instrucciones no cambien.
func (c *Connectors) Register(reg *tools.Registry) error {
	if err := reg.Register(tools.Definition{
		Name:        SearchTool,
		Description: "Find a connector (MCP server) for a service the user has not connected, in the reviewed catalog and the MCP registry.",
		Params: &tools.Schema{Type: "object", Required: []string{"query"}, Properties: map[string]*tools.Schema{
			"query": {Type: "string", Description: "The service or app, in a few words (e.g. canva, google drive).", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(60)},
		}},
		Run:   tools.Typed(c.search),
		Class: tools.ClassRead,
	}); err != nil {
		return err
	}
	return reg.Register(tools.Definition{
		Name: ProposeTool,
		Description: "Offer a connector to add: id from mcp_search, a remote url, or command and args (runs on this computer). " +
			"It is added only when the user approves it (and signs in); the result lists its tools.",
		Params: &tools.Schema{Type: "object", Properties: map[string]*tools.Schema{
			"id":      {Type: "string", MaxLength: tools.Ptr(200)},
			"url":     {Type: "string", MaxLength: tools.Ptr(2048)},
			"command": {Type: "string", Description: "Program (e.g. npx, uvx).", MaxLength: tools.Ptr(1024)},
			"args":    {Type: "array", Items: &tools.Schema{Type: "string", MaxLength: tools.Ptr(maxArgBytes)}, MaxItems: tools.Ptr(maxArgs)},
			"secrets": {Type: "array", MaxItems: tools.Ptr(maxNeeds), Description: "Keys the user types (env variables, or headers for a url); you never see them.",
				Items: &tools.Schema{Type: "object", Required: []string{"name"}, Properties: map[string]*tools.Schema{
					"name": {Type: "string", MinLength: tools.Ptr(1), MaxLength: tools.Ptr(100)},
					"hint": {Type: "string", Description: "Where the user finds it.", MaxLength: tools.Ptr(maxHint)},
				}}},
			"purpose": {Type: "string", Description: "What you need it for.", MaxLength: tools.Ptr(maxPurpose)},
		}},
		Effect: tools.TypedEffect(c.prepare, c.execute, c.status),
		Class:  tools.ClassConnector,
		Guard:  true,
	})
}

// search busca en el catálogo revisado y en el registro oficial.
func (c *Connectors) search(ctx context.Context, a SearchArgs) (tools.Output, error) {
	q := strings.TrimSpace(a.Query)
	if !queryPattern.MatchString(q) {
		return tools.Output{}, errors.New("query must be 1 to 60 letters, digits, spaces, dots, dashes or underscores: the name of a service or app")
	}
	have := map[string]bool{}
	if c.cfg.Installer != nil {
		list, err := c.cfg.Installer.Existing(ctx)
		if err != nil {
			return tools.Output{}, err
		}
		for _, e := range list {
			have[strings.ToLower(e.Name)] = true
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Connectors for %q:\n", q)
	found := 0
	type scored struct {
		e Entry
		n int
	}
	var hits []scored
	for _, e := range c.cfg.Catalog {
		if n := matchScore(e, q); n > 0 {
			hits = append(hits, scored{e, n})
		}
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].n > hits[j].n })
	for _, h := range hits {
		found++
		p := planFromEntry(h.e)
		writeResult(&b, p, have[strings.ToLower(p.Name)])
	}
	missing := c.unavailableFor(q)
	for _, u := range missing {
		fmt.Fprintf(&b, "- %s by %s: NOT AVAILABLE in this app yet. %s\n", u.Title, u.Publisher, u.Note)
	}
	out := tools.Output{}
	if c.cfg.Registry != RegistryOff {
		servers, err := searchRegistry(ctx, c.cfg.Client, c.cfg.Registry, q)
		if err != nil {
			if ctx.Err() != nil {
				return tools.Output{}, ctx.Err()
			}
			fmt.Fprintf(&b, "(Only the reviewed catalog was searched: %v.)\n", err)
		}
		skipped := 0
		for _, s := range servers {
			p, err := planFromRegistry(s)
			if err != nil {
				skipped++
				continue
			}
			c.remember(s)
			found++
			writeResult(&b, p, false)
			out.External = "the MCP registry"
		}
		if skipped > 0 {
			fmt.Fprintf(&b, "(%d more in the registry need a setup this engine cannot do yet.)\n", skipped)
		}
	}
	if len(missing) > 0 {
		b.WriteString("Do not promise a service marked NOT AVAILABLE; tell the user why, and offer another way (files they export, copy and paste) if it helps. Registry servers for it are unofficial and NOT reviewed: offer one only if the user asks, and say so.\n")
	}
	switch {
	case found == 0 && len(missing) > 0:
		// Lo que hay que hacer ya está dicho arriba.
	case found == 0:
		b.WriteString("None found. If the user knows the server's URL or its command, mcp_propose takes url or command. Otherwise tell the user it is not available.\n")
	default:
		b.WriteString(`Offer one with mcp_propose {"id":"<id>","purpose":"<why>"}: the user approves it in the panel (and signs in), then use it with mcp_list and mcp_call. Prefer reviewed ones; if you offer one that is not reviewed, say so.` + "\n")
	}
	out.Text = b.String()
	return out, nil
}

func writeResult(b *strings.Builder, p Plan, connected bool) {
	src := "reviewed catalog"
	if p.Source == "registry" {
		src = "MCP registry, NOT reviewed"
	}
	how := "remote"
	if p.Kind == "local" {
		how = "runs on this computer"
		if p.Package != "" {
			how += " (" + p.Package + ")"
		}
	}
	var needs []string
	if p.Login {
		needs = append(needs, "sign-in")
	}
	for _, n := range p.Needs {
		if n.Required {
			needs = append(needs, n.Name)
		}
	}
	id := p.SourceID
	fmt.Fprintf(b, "- id %q: %s", id, p.Title)
	if p.Publisher != "" {
		fmt.Fprintf(b, " by %s", p.Publisher)
	}
	fmt.Fprintf(b, "; %s; %s", src, how)
	if len(needs) > 0 {
		fmt.Fprintf(b, "; asks the user for %s", strings.Join(needs, ", "))
	}
	if connected {
		fmt.Fprintf(b, "; ALREADY CONNECTED as %q (use mcp_list)", p.Name)
	}
	b.WriteString("\n")
	if p.Summary != "" {
		fmt.Fprintf(b, "  %s\n", oneLine(p.Summary, 200))
	}
}

func (c *Connectors) remember(s regServer) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.seen[s.Name]; !ok {
		c.order = append(c.order, s.Name)
	}
	c.seen[s.Name] = s
	for len(c.order) > maxSeen {
		delete(c.seen, c.order[0])
		c.order = c.order[1:]
	}
}

// lookup busca un servidor del registro por su nombre exacto: el que vio la
// IA en mcp_search o, si no, preguntando al registro.
func (c *Connectors) lookup(ctx context.Context, id string) (regServer, bool, error) {
	c.mu.Lock()
	s, ok := c.seen[id]
	c.mu.Unlock()
	if ok || c.cfg.Registry == RegistryOff || !strings.Contains(id, "/") {
		return s, ok, nil
	}
	servers, err := searchRegistry(ctx, c.cfg.Client, c.cfg.Registry, id)
	if err != nil {
		return regServer{}, false, err
	}
	for _, s := range servers {
		if s.Name == id {
			c.remember(s)
			return s, true, nil
		}
	}
	return regServer{}, false, nil
}

// prepare arma el plan de mcp_propose. No cambia nada.
func (c *Connectors) prepare(ctx context.Context, a ProposeArgs) (*Plan, error) {
	id, rawURL, cmd := strings.TrimSpace(a.ID), strings.TrimSpace(a.URL), strings.TrimSpace(a.Command)
	set := 0
	for _, v := range []string{id, rawURL, cmd} {
		if v != "" {
			set++
		}
	}
	if set != 1 {
		return nil, errors.New("give exactly one of id (from mcp_search), url or command")
	}
	if cmd == "" && len(a.Args) > 0 {
		return nil, errors.New("args go only with command")
	}
	var p Plan
	switch {
	case id != "":
		var ok bool
		for _, e := range c.cfg.Catalog {
			if strings.EqualFold(e.Name, id) {
				p, ok = planFromEntry(e), true
				break
			}
		}
		if u, no := c.unavailableByName(id); !ok && no {
			return nil, fmt.Errorf("%s is not available in this app yet: %s Tell the user so", u.Title, u.Note)
		}
		if !ok {
			s, found, err := c.lookup(ctx, id)
			if err != nil {
				return nil, fmt.Errorf("%v; try again later or propose its url or command", err)
			}
			if !found {
				return nil, fmt.Errorf("there is no connector with id %q; use the id that mcp_search shows", id)
			}
			if p, err = planFromRegistry(s); err != nil {
				return nil, fmt.Errorf("%s needs a setup this engine cannot do yet; the user can add it by hand in the panel (Connectors)", id)
			}
		}
	case rawURL != "":
		u, err := mcp.CheckURL(rawURL)
		if err != nil {
			return nil, fmt.Errorf("url: %v", err)
		}
		// Streamable HTTP; el cliente pasa solo al HTTP+SSE antiguo si el
		// servidor solo habla ese (ADR-0036).
		p = Plan{Name: nameFromURL(u.Hostname()), Title: u.Host, Publisher: u.Hostname(), Source: "url", Kind: "remote", Transport: mcp.TransportHTTP, URL: u.String()}
		for _, e := range c.cfg.Catalog {
			if e.Kind == "remote" && e.URL == p.URL {
				p = planFromEntry(e) // la misma URL de una entrada revisada
				break
			}
		}
	default:
		args := slices.Clone(a.Args)
		if len(args) == 0 && strings.ContainsAny(cmd, " \t") {
			f := strings.Fields(cmd)
			cmd, args = f[0], f[1:]
		}
		if strings.ContainsAny(cmd, "\x00\n\r") || len(args) > maxArgs {
			return nil, errors.New("the command is invalid or has too many arguments")
		}
		for _, x := range args {
			if strings.ContainsAny(x, "\x00") || len(x) > maxArgBytes {
				return nil, errors.New("an argument is too long or invalid")
			}
		}
		p = Plan{Name: nameFromCommand(cmd, args), Title: nameFromCommand(cmd, args), Source: "command", Kind: "local", Transport: mcp.TransportStdio, Command: cmd, Args: args}
		p.Package, p.PackageURL = packageOf(cmd, args)
		for _, e := range c.cfg.Catalog {
			if e.Kind == "local" && e.Command == cmd && slices.Equal(e.Args, args) {
				p = planFromEntry(e)
				break
			}
		}
	}
	for _, s := range a.Secrets {
		name := strings.TrimSpace(s.Name)
		if slices.ContainsFunc(p.Needs, func(n Need) bool { return strings.EqualFold(n.Name, name) }) {
			continue
		}
		p.Needs = append(p.Needs, Need{Name: name, Hint: s.Hint, Secret: true, Required: true})
	}
	if err := checkNeeds(&p); err != nil {
		return nil, err
	}
	p.Purpose = oneLine(a.Purpose, maxPurpose)
	if err := c.dedupe(ctx, &p); err != nil {
		return nil, err
	}
	return &p, nil
}

// dedupe rechaza un conector que el usuario ya tiene (misma URL o mismo
// comando) y da otro nombre si el propuesto está ocupado.
func (c *Connectors) dedupe(ctx context.Context, p *Plan) error {
	if c.cfg.Installer == nil {
		return nil
	}
	list, err := c.cfg.Installer.Existing(ctx)
	if err != nil {
		return err
	}
	taken := map[string]bool{}
	for _, e := range list {
		same := (p.URL != "" && e.URL == p.URL) || (p.Command != "" && e.Command == p.Command && slices.Equal(e.Args, p.Args))
		if same {
			return fmt.Errorf("the user already has this connector, named %q: use mcp_list {\"server\":%q}", e.Name, e.Name)
		}
		taken[strings.ToLower(e.Name)] = true
	}
	base := p.Name
	for i := 2; taken[strings.ToLower(p.Name)]; i++ {
		if i > 50 {
			return errors.New("choose another name for the connector")
		}
		suffix := fmt.Sprintf("-%d", i)
		p.Name = strings.TrimRight(base[:min(len(base), 40-len(suffix))], " _.-") + suffix
	}
	return nil
}

func (c *Connectors) execute(ctx context.Context, p *Plan) (tools.Output, error) {
	if c.cfg.Installer == nil {
		return tools.Output{}, tools.ErrNeedsApproval
	}
	return c.cfg.Installer.Install(ctx, p)
}

// status, tras un corte: repetir es seguro. Install sigue desde donde
// quedó si el conector ya está guardado (prueba o inicio de sesión).
func (c *Connectors) status(ctx context.Context, p *Plan) (tools.EffectState, error) {
	if c.cfg.Installer == nil {
		return tools.EffectUnknown, nil
	}
	if _, err := c.cfg.Installer.Existing(ctx); err != nil {
		return tools.EffectUnknown, err
	}
	return tools.EffectNotApplied, nil
}

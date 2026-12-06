package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
)

// Servidores MCP (TASK-023, ADR-0022): configuración en la base, secretos en
// el llavero, procesos en el mcp.Manager del servicio.

// Límites de la configuración de un servidor.
const (
	maxMCPServers   = 50
	maxMCPArgs      = 64
	maxMCPArgBytes  = 4 << 10
	maxMCPEnv       = 50
	maxMCPEnvBytes  = 4 << 10
	maxMCPCmdBytes  = 1 << 10
	maxViewMCPArgs  = 8 << 10
	maxViewMCPError = 4 << 10
	mcpTestTimeout  = 50 * time.Second
)

var (
	mcpNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 _.-]{0,39}$`)
	envNamePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)
)

func secretKey(serverID, name string) string { return "mcp/" + serverID + "/" + name }

// mcpCatalog da los servidores habilitados listos para lanzar: el entorno del
// motor sin variables con forma de secreto (lo que imprima el servidor puede
// llegar a la IA), más el entorno del servidor y sus secretos del llavero.
func (s *Service) mcpCatalog(ctx context.Context) ([]mcp.Spec, error) {
	list, err := s.cfg.Store.ListMCPServers(ctx)
	if err != nil {
		return nil, err
	}
	base := command.FilterEnv(os.Environ())
	var out []mcp.Spec
	for _, m := range list {
		if !m.Enabled {
			continue
		}
		out = append(out, s.mcpSpec(m, base))
	}
	return out, nil
}

func (s *Service) mcpSpec(m store.MCPServer, base []string) mcp.Spec {
	if isRemote(m) {
		// Remoto: las cabeceras del servidor y sus cabeceras secretas; el
		// token de la sesión lo pone el transporte.
		h := make(map[string]string, len(m.Headers)+len(m.SecretNames))
		for k, v := range m.Headers {
			h[k] = v
		}
		for _, name := range m.SecretNames {
			v, err := s.keys.Get(secretKey(m.ID, name))
			if err != nil {
				s.cfg.Logf("mcp %q: secret %s: %v", m.Name, name, err)
				continue
			}
			h[name] = v
		}
		return mcp.Spec{ID: m.ID, Name: m.Name, Transport: m.Transport, URL: m.URL, Headers: h, Auth: s.tokenSource(m)}
	}
	env := slices.Clone(base)
	set := func(k, v string) {
		env = slices.DeleteFunc(env, func(kv string) bool { n, _, _ := strings.Cut(kv, "="); return n == k })
		env = append(env, k+"="+v)
	}
	// uvx, el Python y el Node incluidos (ADR-0031, ADR-0035); el entorno
	// propio del servidor puede cambiar estas variables.
	bundled := bundledEnv{s.cfg.PyEnv, s.cfg.NodeEnv}
	pathFirst := bundled.pathDirs()
	for _, kv := range bundled.vars() {
		k, v, _ := strings.Cut(kv, "=")
		set(k, v)
	}
	keys := make([]string, 0, len(m.Env))
	for k := range m.Env {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		set(k, m.Env[k])
	}
	for _, name := range m.SecretNames {
		v, err := s.keys.Get(secretKey(m.ID, name))
		if err != nil {
			s.cfg.Logf("mcp %q: secret %s: %v", m.Name, name, err)
			continue
		}
		set(name, v)
	}
	return mcp.Spec{ID: m.ID, Name: m.Name, Command: m.Command, Args: m.Args, Env: env, Dir: s.cfg.Home, Shell: s.cfg.MCPShell, PathFirst: pathFirst}
}

func (s *Service) mcpOut(m store.MCPServer) api.MCPServer {
	out := api.MCPServer{ID: m.ID, Name: m.Name, Transport: m.Transport, Command: m.Command, Args: m.Args, Env: m.Env, SecretNames: m.SecretNames,
		Enabled: m.Enabled, Tools: -1, CreatedAt: m.CreatedAt.UnixMilli(), UpdatedAt: m.UpdatedAt.UnixMilli()}
	st := s.mcp.Status(m.ID)
	if isRemote(m) {
		out.URL, out.Headers = m.URL, m.Headers
		s.authView(m, st, &out)
	}
	out.Running, out.Tools = st.Running, st.Tools
	out.ServerName, out.ServerVersion = st.Info.Name, st.Info.Version
	out.Error, out.Stderr = clip(st.Error, maxViewMCPError, "…"), tailClip(st.Stderr, maxViewMCPError)
	for _, name := range m.SecretNames {
		if _, err := s.keys.Get(secretKey(m.ID, name)); errors.Is(err, keyring.ErrNotFound) {
			out.MissingSecrets = append(out.MissingSecrets, name)
		}
	}
	return out
}

func tailClip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return "…" + strings.ToValidUTF8(s[len(s)-n:], "")
}

func (s *Service) mcpList(ctx context.Context, _ struct{}) (api.MCPServersResult, error) {
	list, err := s.cfg.Store.ListMCPServers(ctx)
	if err != nil {
		return api.MCPServersResult{}, err
	}
	_, probe := s.keys.Get("probe")
	out := api.MCPServersResult{Servers: make([]api.MCPServer, 0, len(list)), SecretsSupported: !errors.Is(probe, keyring.ErrUnsupported)}
	for _, m := range list {
		out.Servers = append(out.Servers, s.mcpOut(m))
	}
	return out, nil
}

func validMCP(p api.SaveMCPParams) (store.MCPServer, error) {
	m := store.MCPServer{ID: p.ID, Name: strings.TrimSpace(p.Name), Transport: p.Transport, Command: strings.TrimSpace(p.Command), Args: p.Args, Env: p.Env}
	if !mcpNamePattern.MatchString(m.Name) {
		return m, invalid("the name must be 1 to 40 letters, digits, spaces, dots, dashes or underscores, starting with a letter or digit")
	}
	switch m.Transport {
	case "", mcp.TransportStdio:
		m.Transport = mcp.TransportStdio
		if p.URL != "" || len(p.Headers) > 0 {
			return m, invalid("a local server (command) has no URL or headers")
		}
	case mcp.TransportHTTP, mcp.TransportSSE:
		return validRemoteMCP(m, p)
	default:
		return m, invalid("unknown transport %q", m.Transport)
	}
	if m.Command == "" || len(m.Command) > maxMCPCmdBytes || strings.ContainsAny(m.Command, "\x00\n\r") {
		return m, invalid("the command is empty or invalid")
	}
	if len(m.Args) > maxMCPArgs {
		return m, invalid("at most %d arguments", maxMCPArgs)
	}
	for _, a := range m.Args {
		if len(a) > maxMCPArgBytes || strings.ContainsRune(a, 0) {
			return m, invalid("an argument is too long or invalid")
		}
	}
	if len(m.Env)+len(p.Secrets) > maxMCPEnv {
		return m, invalid("at most %d variables", maxMCPEnv)
	}
	for k, v := range m.Env {
		if !envNamePattern.MatchString(k) {
			return m, invalid("invalid variable name %q", k)
		}
		if len(v) > maxMCPEnvBytes || strings.ContainsRune(v, 0) {
			return m, invalid("the value of %s is too long or invalid", k)
		}
		if _, dup := p.Secrets[k]; dup {
			return m, invalid("%s is both a normal and a secret variable", k)
		}
	}
	for k, v := range p.Secrets {
		if !envNamePattern.MatchString(k) {
			return m, invalid("invalid variable name %q", k)
		}
		if v != nil && (len(*v) > maxMCPEnvBytes || !keyring.Valid(*v)) {
			return m, invalid("the secret %s is too long or has line breaks", k)
		}
	}
	return m, nil
}

// Cabeceras de un servidor remoto.
var headerNamePattern = regexp.MustCompile("^[A-Za-z0-9!#$%&'*+.^_`|~-]{1,100}$")

// Cabeceras que el transporte pone él mismo.
var reservedHeaders = []string{"Content-Type", "Content-Length", "Accept", "Host", "Mcp-Session-Id", "Mcp-Protocol-Version", "Connection", "Transfer-Encoding"}

func validRemoteMCP(m store.MCPServer, p api.SaveMCPParams) (store.MCPServer, error) {
	if m.Command != "" || len(m.Args) > 0 || len(m.Env) > 0 {
		return m, invalid("a remote server (URL) has no command, arguments or variables")
	}
	if len(p.URL) > maxMCPCmdBytes*2 {
		return m, invalid("the URL is too long")
	}
	u, err := mcp.CheckURL(p.URL)
	if err != nil {
		return m, invalid("server URL: %v", err)
	}
	m.URL = u.String()
	m.Headers = p.Headers
	if len(m.Headers)+len(p.Secrets) > maxMCPEnv {
		return m, invalid("at most %d headers", maxMCPEnv)
	}
	check := func(k string) error {
		if !headerNamePattern.MatchString(k) {
			return invalid("invalid header name %q", k)
		}
		for _, r := range reservedHeaders {
			if strings.EqualFold(r, k) {
				return invalid("the header %s is set by the engine", k)
			}
		}
		return nil
	}
	for k, v := range m.Headers {
		if err := check(k); err != nil {
			return m, err
		}
		if len(v) > maxMCPEnvBytes || !keyring.Valid(v) {
			return m, invalid("the value of the header %s is too long or invalid", k)
		}
		if _, dup := p.Secrets[k]; dup {
			return m, invalid("%s is both a normal and a secret header", k)
		}
	}
	for k, v := range p.Secrets {
		if err := check(k); err != nil {
			return m, err
		}
		if v != nil && (len(*v) > maxMCPEnvBytes || !keyring.Valid(*v)) {
			return m, invalid("the secret header %s is too long or has line breaks", k)
		}
	}
	return m, nil
}

func (s *Service) mcpSave(ctx context.Context, p api.SaveMCPParams) (api.MCPServer, error) {
	m, err := validMCP(p)
	if err != nil {
		return api.MCPServer{}, err
	}
	m.Enabled = true
	var prev *store.MCPServer
	if p.ID != "" {
		old, err := s.cfg.Store.GetMCPServer(ctx, p.ID)
		if err != nil {
			return api.MCPServer{}, err
		}
		prev, m.Enabled, m.SecretNames = &old, old.Enabled, slices.Clone(old.SecretNames)
		if old.Transport != m.Transport {
			// Los secretos de un proceso local no son cabeceras (ni al revés).
			for _, k := range old.SecretNames {
				_ = s.keys.Delete(secretKey(m.ID, k))
			}
			m.SecretNames = nil
		}
		// Una variable (o cabecera) que pasa a ser normal deja de ser secreta.
		normal := m.Env
		if isRemote(m) {
			normal = m.Headers
		}
		for k := range normal {
			if slices.Contains(m.SecretNames, k) {
				m.SecretNames = slices.DeleteFunc(m.SecretNames, func(n string) bool { return n == k })
				_ = s.keys.Delete(secretKey(m.ID, k))
			}
		}
	} else {
		list, err := s.cfg.Store.ListMCPServers(ctx)
		if err != nil {
			return api.MCPServer{}, err
		}
		if len(list) >= maxMCPServers {
			return api.MCPServer{}, invalid("at most %d MCP servers", maxMCPServers)
		}
	}
	if p.Enabled != nil {
		m.Enabled = *p.Enabled
	}
	// Los nombres de los secretos van con la configuración; los valores, al
	// llavero después de guardarla (para tener el id del servidor).
	for k, v := range p.Secrets {
		if v == nil {
			m.SecretNames = slices.DeleteFunc(m.SecretNames, func(n string) bool { return n == k })
		} else if !slices.Contains(m.SecretNames, k) {
			m.SecretNames = append(m.SecretNames, k)
		}
	}
	slices.Sort(m.SecretNames)
	saved, err := s.cfg.Store.SaveMCPServer(ctx, m)
	if errors.Is(err, store.ErrNameTaken) {
		return api.MCPServer{}, invalid("there is already an MCP server named %q", m.Name)
	}
	if err != nil {
		return api.MCPServer{}, err
	}
	var failed []string
	for k, v := range p.Secrets {
		var kerr error
		if v == nil {
			kerr = s.keys.Delete(secretKey(saved.ID, k))
		} else {
			kerr = s.keys.Set(secretKey(saved.ID, k), *v)
		}
		if kerr != nil {
			s.cfg.Logf("mcp %q: secret %s: %v", saved.Name, k, kerr)
			failed = append(failed, k)
		}
	}
	// La sesión vale solo para la URL con la que se inició.
	if prev != nil && isRemote(*prev) && (prev.URL != saved.URL || !isRemote(saved)) {
		s.forgetAuth(saved.ID)
	}
	// Con otra configuración, el servidor se relanza al usarse; apagado, se
	// cierra ya.
	if prev != nil || !saved.Enabled {
		s.mcp.Stop(saved.ID)
	}
	s.cfg.Logf("mcp server %q saved (enabled=%v)", saved.Name, saved.Enabled)
	if len(failed) > 0 {
		slices.Sort(failed)
		return api.MCPServer{}, fmt.Errorf("the server was saved, but these secrets could not be stored in the system keychain: %s", strings.Join(failed, ", "))
	}
	return s.mcpOut(saved), nil
}

func (s *Service) mcpRemove(ctx context.Context, p api.MCPServerParams) (struct{}, error) {
	m, err := s.cfg.Store.GetMCPServer(ctx, p.ID)
	if err != nil {
		return struct{}{}, err
	}
	if err := s.cfg.Store.DeleteMCPServer(ctx, p.ID); err != nil {
		return struct{}{}, err
	}
	s.mcp.Stop(p.ID)
	for _, name := range m.SecretNames {
		if err := s.keys.Delete(secretKey(m.ID, name)); err != nil {
			s.cfg.Logf("mcp %q: delete secret %s: %v", m.Name, name, err)
		}
	}
	if isRemote(m) {
		s.forgetAuth(m.ID)
	}
	s.cfg.Logf("mcp server %q removed", m.Name)
	return struct{}{}, nil
}

func (s *Service) mcpTest(ctx context.Context, p api.MCPServerParams) (api.MCPTestResult, error) {
	m, err := s.cfg.Store.GetMCPServer(ctx, p.ID)
	if err != nil {
		return api.MCPTestResult{}, err
	}
	// Por debajo del plazo del host de Chrome (60 s por petición).
	ctx, cancel := context.WithTimeout(ctx, mcpTestTimeout)
	defer cancel()
	info, tools, stderr, err := s.mcp.Probe(ctx, s.mcpSpec(m, command.FilterEnv(os.Environ())))
	out := api.MCPTestResult{ServerName: info.Name, ServerVersion: info.Version, Tools: []api.MCPTool{}, Stderr: tailClip(stderr, maxViewMCPError)}
	if err != nil {
		out.Error = clip(err.Error(), maxViewMCPError, "…")
		if errors.Is(err, mcp.ErrAuthRequired) {
			out.AuthRequired = true
			s.markAuthNeeded(m.ID)
		}
		return out, nil
	}
	out.OK = true
	for _, t := range tools {
		out.Tools = append(out.Tools, api.MCPTool{Name: t.Name, Title: t.Title, Description: clip(strings.TrimSpace(t.Description), 300, "…"), ReadOnly: t.ReadOnly()})
	}
	return out, nil
}

// mcpEffect describe para la vista una llamada de mcp_call.
func mcpEffect(proposal string) *api.Effect {
	var p mcp.CallPlan
	if json.Unmarshal([]byte(proposal), &p) != nil {
		return nil
	}
	args := string(p.Arguments)
	var b bytes.Buffer // con sangría, sin perder la precisión de los números
	if json.Indent(&b, p.Arguments, "", "  ") == nil {
		args = b.String()
	}
	return &api.Effect{Kind: "mcp", Server: p.Server, Tool: p.Tool, ToolTitle: p.Title, ToolDescription: p.Description,
		Arguments: clip(args, maxViewMCPArgs, "\n[…]"), ArgumentsTruncated: len(args) > maxViewMCPArgs,
		ReadOnly: p.ReadOnly, Destructive: p.Destructive, TimeoutSeconds: p.TimeoutSeconds}
}

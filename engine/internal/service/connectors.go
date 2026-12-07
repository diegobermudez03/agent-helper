package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/diegobermudez03/agent-helper/engine/api"
	"github.com/diegobermudez03/agent-helper/engine/internal/command"
	"github.com/diegobermudez03/agent-helper/engine/internal/connectors"
	"github.com/diegobermudez03/agent-helper/engine/internal/keyring"
	"github.com/diegobermudez03/agent-helper/engine/internal/mcp"
	"github.com/diegobermudez03/agent-helper/engine/internal/store"
	"github.com/diegobermudez03/agent-helper/engine/internal/tools"
)

// Conectores que propone la IA (TASK-055, ADR-0041). mcp_propose deja una
// acción esperando; el usuario la aprueba en el panel con
// runs.approve_connector (con los valores que pide el conector, que van al
// llavero) y la acción, ya en marcha, guarda el conector, abre el inicio de
// sesión si el servicio lo pide, espera a que termine y lo prueba. La IA
// recibe la lista de herramientas en el mismo ciclo.

// signInPoll es cada cuánto se mira si terminó un inicio de sesión.
const signInPoll = 250 * time.Millisecond

// connectorState guarda lo que no va a la base: los valores que escribió el
// usuario hasta que la acción los usa, y la fase de cada propuesta en
// marcha para la vista.
type connectorState struct {
	mu     sync.Mutex
	values map[string]map[string]string // acción → valores
	live   map[string]connectorLive     // acción → fase
}

type connectorLive struct {
	phase, authURL, authServer string
}

func (c *connectorState) put(actionID string, v map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.values == nil {
		c.values = map[string]map[string]string{}
	}
	c.values[actionID] = v
}

func (c *connectorState) take(actionID string) map[string]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	v := c.values[actionID]
	delete(c.values, actionID)
	return v
}

func (c *connectorState) setLive(actionID string, l connectorLive) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.live == nil {
		c.live = map[string]connectorLive{}
	}
	c.live[actionID] = l
}

func (c *connectorState) clearLive(actionID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.live, actionID)
}

func (c *connectorState) liveOf(actionID string) (connectorLive, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, ok := c.live[actionID]
	return l, ok
}

// installer es el connectors.Installer del servicio.
type installer struct{ s *Service }

func (in installer) Existing(ctx context.Context) ([]connectors.Existing, error) {
	list, err := in.s.cfg.Store.ListMCPServers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]connectors.Existing, 0, len(list))
	for _, m := range list {
		out = append(out, connectors.Existing{Name: m.Name, URL: m.URL, Command: m.Command, Args: m.Args})
	}
	return out, nil
}

// sameConnector: el conector guardado es el del plan (para repetir la
// acción tras un corte sin duplicarlo).
func sameConnector(m store.MCPServer, p *connectors.Plan) bool {
	if p.Kind == "remote" {
		return isRemote(m) && m.URL == p.URL
	}
	return !isRemote(m) && m.Command == p.Command && slices.Equal(m.Args, p.Args)
}

// Install guarda el conector aprobado, inicia sesión si hace falta y lo
// prueba. Se puede repetir: si el conector ya está guardado (el motor se
// cortó a mitad), sigue desde el inicio de sesión.
func (in installer) Install(ctx context.Context, p *connectors.Plan) (tools.Output, error) {
	s := in.s
	ref, _ := tools.ActionFrom(ctx)
	values := s.conns.take(ref.ActionID)
	list, err := s.cfg.Store.ListMCPServers(ctx)
	if err != nil {
		return tools.Output{}, err
	}
	var m *store.MCPServer
	for i := range list {
		if strings.EqualFold(list[i].Name, p.Name) {
			if !sameConnector(list[i], p) {
				return tools.Output{}, fmt.Errorf("the user now has another connector named %q; nothing was added. Propose it again with another name", list[i].Name)
			}
			m = &list[i]
		}
	}
	if m == nil {
		params := api.SaveMCPParams{Name: p.Name, Transport: p.Transport, Command: p.Command, Args: p.Args, Env: p.Env, URL: p.URL, Headers: p.Headers}
		var missing []string
		for _, n := range p.Needs {
			v := values[n.Name]
			switch {
			case v != "":
				if params.Secrets == nil {
					params.Secrets = map[string]*string{}
				}
				params.Secrets[n.Name] = &v
			case n.Required:
				missing = append(missing, n.Name)
			}
		}
		if len(missing) > 0 {
			return tools.Output{}, fmt.Errorf("the values the user typed for %s were lost (the engine restarted); nothing was added. Propose it again", strings.Join(missing, ", "))
		}
		saved, err := s.mcpSave(ctx, params)
		if err != nil {
			return tools.Output{}, fmt.Errorf("the connector could not be added: %v", err)
		}
		got, err := s.cfg.Store.GetMCPServer(ctx, saved.ID)
		if err != nil {
			return tools.Output{}, err
		}
		m = &got
		s.cfg.Logf("mcp %q: added from a proposal the user approved (%s)", m.Name, p.Source)
	}
	return s.connectConnector(ctx, ref.ActionID, *m)
}

// connectConnector prueba el conector y, si el servicio pide iniciar
// sesión, abre el inicio de sesión, espera a que el usuario termine (la
// pestaña la abre el panel con la dirección de la vista) y lo vuelve a
// probar.
func (s *Service) connectConnector(ctx context.Context, actionID string, m store.MCPServer) (tools.Output, error) {
	defer s.conns.clearLive(actionID)
	s.conns.setLive(actionID, connectorLive{phase: "testing"})
	probe := func() (mcp.ServerInfo, []mcp.Tool, string, error) {
		return s.mcp.Probe(ctx, s.mcpSpec(m, command.FilterEnv(os.Environ())))
	}
	info, ts, stderr, err := probe()
	if errors.Is(err, mcp.ErrAuthRequired) && isRemote(m) {
		s.markAuthNeeded(m.ID)
		if _, kerr := s.keys.Get("probe"); errors.Is(kerr, keyring.ErrUnsupported) {
			return tools.Output{}, fmt.Errorf("connector %q was added, but it needs a sign-in and this system has no supported keychain to keep it", m.Name)
		}
		u, uerr := mcp.CheckURL(m.URL)
		if uerr != nil {
			return tools.Output{}, fmt.Errorf("connector %q was added, but its URL is not valid: %v", m.Name, uerr)
		}
		cctx, cancel := context.WithTimeout(ctx, connectTimeout)
		res, cerr := s.startConnect(cctx, m, u)
		cancel()
		if cerr != nil {
			if ctx.Err() != nil {
				return tools.Output{}, ctx.Err()
			}
			s.cfg.Logf("mcp %q: sign-in could not start: %q", m.Name, cerr.Error())
			return tools.Output{}, &tools.ExternalError{Source: "connector " + m.Name,
				Err: fmt.Errorf("connector %q was added, but its sign-in could not start: %v. The user can try Connect in the panel (Connectors)", m.Name, cerr)}
		}
		s.conns.setLive(actionID, connectorLive{phase: "signin", authURL: res.AuthURL, authServer: res.AuthServer})
		if err := s.waitSignIn(ctx, m.ID); err != nil {
			return tools.Output{}, err
		}
		if !s.loadAuth(m.ID).connected(m.URL) {
			s.auth.mu.Lock()
			why := s.auth.errs[m.ID]
			s.auth.mu.Unlock()
			if why == "" {
				why = "the sign-in was closed"
			}
			return tools.Output{}, fmt.Errorf("the user did not finish signing in to %q (%s). It is added but not connected: they can connect it later in the panel (Connectors → Connect). Do not propose it again unless they ask", m.Name, why)
		}
		s.conns.setLive(actionID, connectorLive{phase: "testing"})
		info, ts, stderr, err = probe()
	}
	if err != nil {
		if ctx.Err() != nil {
			return tools.Output{}, ctx.Err()
		}
		msg := fmt.Sprintf("connector %q was added, but it does not work yet: %v", m.Name, err)
		if tail := strings.TrimSpace(tailClip(stderr, 1<<10)); tail != "" {
			msg += "\nIts error output:\n" + tail
		}
		return tools.Output{}, &tools.ExternalError{Source: "connector " + m.Name, Err: errors.New(msg + "\nThe user can check it in the panel (Connectors).")}
	}
	s.cfg.Logf("mcp %q: connected from a proposal (%d tools)", m.Name, len(ts))
	return tools.Output{Text: connectedText(m.Name, info, ts), External: "connector " + m.Name}, nil
}

// waitSignIn espera a que termine el inicio de sesión del servidor (bien o
// mal: lo dice la sesión guardada).
func (s *Service) waitSignIn(ctx context.Context, id string) error {
	t := time.NewTicker(signInPoll)
	defer t.Stop()
	for {
		s.auth.mu.Lock()
		pending := s.auth.flows[id] != nil
		s.auth.mu.Unlock()
		if !pending {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}

func connectedText(name string, info mcp.ServerInfo, ts []mcp.Tool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Connector %q is added and works", name)
	if info.Name != "" {
		fmt.Fprintf(&b, " (server %s", info.Name)
		if info.Version != "" {
			fmt.Fprintf(&b, " %s", info.Version)
		}
		b.WriteString(")")
	}
	fmt.Fprintf(&b, ". %d tools", len(ts))
	if len(ts) > 0 {
		names := make([]string, 0, len(ts))
		for i, t := range ts {
			if i == 80 {
				names = append(names, fmt.Sprintf("… %d more", len(ts)-i))
				break
			}
			names = append(names, t.Name)
		}
		fmt.Fprintf(&b, ": %s", strings.Join(names, ", "))
	}
	fmt.Fprintf(&b, ".\nContinue the task: mcp_list {\"server\":%q} shows their arguments; call one with mcp_call {\"server\":%q,\"tool\":\"<name>\",\"arguments\":{…}}.", name, name)
	return b.String()
}

// connectorAction busca una acción que espera aprobación.
func (s *Service) awaitingAction(ctx context.Context, runID, actionID string) (store.Action, bool, error) {
	waiting, err := s.runner.Awaiting(ctx, runID)
	if err != nil {
		return store.Action{}, false, err
	}
	for _, a := range waiting {
		if a.ID == actionID {
			return a, true, nil
		}
	}
	return store.Action{}, false, nil
}

// approveConnector aprueba una propuesta de conector con los valores que
// escribió el usuario.
func (s *Service) approveConnector(ctx context.Context, p api.ApproveConnectorParams) (api.Run, error) {
	a, ok, err := s.awaitingAction(ctx, p.RunID, p.ActionID)
	if err != nil {
		return api.Run{}, err
	}
	if !ok {
		return api.Run{}, invalid("action %s is not waiting for approval", p.ActionID)
	}
	if a.Tool != connectors.ProposeTool {
		return api.Run{}, invalid("action %s is not a connector proposal", p.ActionID)
	}
	var plan connectors.Plan
	if err := json.Unmarshal([]byte(a.Proposal), &plan); err != nil {
		return api.Run{}, fmt.Errorf("action %s: stored proposal: %w", a.ID, err)
	}
	clean := map[string]string{}
	for k, v := range p.Values {
		i := slices.IndexFunc(plan.Needs, func(n connectors.Need) bool { return n.Name == k })
		if i < 0 {
			return api.Run{}, invalid("the connector does not ask for %q", k)
		}
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if len(v) > maxMCPEnvBytes || !keyring.Valid(v) {
			return api.Run{}, invalid("the value of %s is too long or has line breaks", k)
		}
		clean[k] = v
	}
	for _, n := range plan.Needs {
		if n.Required && clean[n.Name] == "" {
			return api.Run{}, invalid("%s is required", n.Name)
		}
	}
	if len(clean) > 0 {
		if _, err := s.keys.Get("probe"); errors.Is(err, keyring.ErrUnsupported) {
			return api.Run{}, invalid("this system has no supported keychain to keep the connector's keys")
		}
	}
	s.conns.put(a.ID, clean)
	if err := s.runner.Decide(ctx, p.RunID, p.ActionID, true, ""); err != nil {
		s.conns.take(a.ID)
		return api.Run{}, err
	}
	s.cfg.Logf("run %s: the user approved adding connector %q", p.RunID, plan.Name)
	return s.afterDecision(ctx, p.RunID)
}

// rejectConnectorApproval: una propuesta de conector solo se aprueba con
// runs.approve_connector (desde el panel), nunca con runs.decide ni con
// "Aprobar todo" (ADR-0041).
func (s *Service) rejectConnectorApproval(ctx context.Context, runID string, ids ...string) error {
	for _, id := range ids {
		a, ok, err := s.awaitingAction(ctx, runID, id)
		if err != nil {
			return err
		}
		if ok && a.Tool == connectors.ProposeTool {
			return invalid("action %s adds a connector: the user approves it on its own card in the panel", id)
		}
	}
	return nil
}

// connectorEffect describe para la vista una propuesta de conector.
func connectorEffect(proposal string) *api.Effect {
	var p connectors.Plan
	if json.Unmarshal([]byte(proposal), &p) != nil {
		return nil
	}
	c := &api.Connector{Name: p.Name, Title: p.Title, Publisher: p.Publisher, Summary: p.Summary, Sees: p.Sees, Docs: p.Docs,
		Source: p.Source, SourceID: p.SourceID, Reviewed: p.Reviewed, Kind: p.Kind, Transport: p.Transport, URL: p.URL,
		Headers: p.Headers, Command: p.Command, Args: p.Args, Env: p.Env, Package: p.Package, PackageURL: p.PackageURL,
		Login: p.Login, Purpose: p.Purpose}
	for _, n := range p.Needs {
		c.Needs = append(c.Needs, api.ConnectorNeed{Name: n.Name, Hint: n.Hint, Secret: n.Secret, Required: n.Required, Header: n.Header})
	}
	return &api.Effect{Kind: "connector", Connector: c}
}

// connectorLiveView añade a la vista de una propuesta en marcha su fase y,
// si espera el inicio de sesión, la página que abre el panel.
func (s *Service) connectorLiveView(a store.Action, out *api.Action) {
	if a.Tool != connectors.ProposeTool || a.State != store.ActionStarted || out.Effect == nil || out.Effect.Connector == nil {
		return
	}
	l, ok := s.conns.liveOf(a.ID)
	if !ok {
		return
	}
	c := out.Effect.Connector
	c.Phase, c.AuthURL, c.AuthServer = l.phase, l.authURL, l.authServer
}

// uiLanguage es el idioma de la interfaz que comunicó el panel (vacío:
// inglés), para los textos que el motor elige por la persona (ADR-0048).
func (s *Service) uiLanguage(ctx context.Context) string {
	lang, _ := s.cfg.Store.UILanguage(ctx)
	return lang
}

// localizeConnector pone en el idioma de la interfaz los textos de una
// propuesta de conector que sale del catálogo revisado.
func (s *Service) localizeConnector(ctx context.Context, c *api.Connector) {
	if c == nil || c.Source != "catalog" {
		return
	}
	for _, e := range s.connectors.Catalog() {
		if e.Name == c.SourceID {
			e = e.In(s.uiLanguage(ctx))
			c.Summary, c.Sees = e.Summary, e.Sees
			return
		}
	}
}

func (s *Service) mcpCatalogList(ctx context.Context, _ struct{}) (api.MCPCatalogResult, error) {
	out := api.MCPCatalogResult{Entries: []api.CatalogEntry{}, Unavailable: []api.CatalogUnavailable{}}
	lang := s.uiLanguage(ctx)
	for _, u := range s.connectors.Unavailable() {
		u = u.In(lang)
		out.Unavailable = append(out.Unavailable, api.CatalogUnavailable{Name: u.Name, Title: u.Title, Publisher: u.Publisher, Reason: u.Reason, Docs: u.Docs})
	}
	for _, e := range s.connectors.Catalog() {
		e = e.In(lang)
		out.Entries = append(out.Entries, api.CatalogEntry{Name: e.Name, Title: e.Title, Publisher: e.Publisher, Summary: e.Summary,
			Sees: e.Sees, Docs: e.Docs, Kind: e.Kind, Transport: e.Transport, URL: e.URL, Command: e.Command, Args: e.Args,
			Needs: e.Needs, TokenHeader: e.TokenHeader, TokenHint: e.TokenHint})
	}
	return out, nil
}

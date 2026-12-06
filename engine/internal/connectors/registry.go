package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultRegistry es el registro oficial de servidores MCP
// (registry.modelcontextprotocol.io, API v0.1). Lo que trae no está revisado:
// cualquiera publica ahí.
const DefaultRegistry = "https://registry.modelcontextprotocol.io"

const (
	registryTimeout  = 10 * time.Second
	registryMaxBytes = 2 << 20
	registryLimit    = 10
)

// Formato de la API v0.1 del registro (solo lo que se usa).
type regList struct {
	Servers []struct {
		Server regServer                  `json:"server"`
		Meta   map[string]json.RawMessage `json:"_meta"`
	} `json:"servers"`
}

type regServer struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Version     string `json:"version"`
	WebsiteURL  string `json:"websiteUrl"`
	Repository  *struct {
		URL string `json:"url"`
	} `json:"repository"`
	Remotes  []regRemote  `json:"remotes"`
	Packages []regPackage `json:"packages"`
}

type regRemote struct {
	Type    string     `json:"type"`
	URL     string     `json:"url"`
	Headers []regInput `json:"headers"`
}

type regInput struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Value       string `json:"value"`
	Default     string `json:"default"`
	IsSecret    bool   `json:"isSecret"`
	IsRequired  bool   `json:"isRequired"`
}

type regArg struct {
	Type       string `json:"type"` // positional o named
	Name       string `json:"name"`
	Value      string `json:"value"`
	Default    string `json:"default"`
	IsRequired bool   `json:"isRequired"`
}

type regPackage struct {
	RegistryType         string                `json:"registryType"`
	Identifier           string                `json:"identifier"`
	Version              string                `json:"version"`
	Transport            struct{ Type string } `json:"transport"`
	PackageArguments     []regArg              `json:"packageArguments"`
	EnvironmentVariables []regInput            `json:"environmentVariables"`
}

type regStatus struct {
	Status string `json:"status"`
}

// searchRegistry consulta el registro oficial. Devuelve los servidores
// activos, en su última versión.
func searchRegistry(ctx context.Context, client *http.Client, base, query string) ([]regServer, error) {
	ctx, cancel := context.WithTimeout(ctx, registryTimeout)
	defer cancel()
	q := url.Values{"search": {query}, "limit": {fmt.Sprint(registryLimit)}, "version": {"latest"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/v0.1/servers?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, errors.New("the MCP registry could not be reached")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("the MCP registry answered HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, registryMaxBytes))
	if err != nil {
		return nil, errors.New("the MCP registry answer was cut")
	}
	var list regList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, errors.New("the MCP registry answered something that is not a server list")
	}
	var out []regServer
	for _, s := range list.Servers {
		var st regStatus
		if raw := s.Meta["io.modelcontextprotocol.registry/official"]; raw != nil {
			_ = json.Unmarshal(raw, &st)
		}
		if st.Status != "" && st.Status != "active" {
			continue
		}
		if s.Server.Name == "" {
			continue
		}
		out = append(out, s.Server)
	}
	return out, nil
}

package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// MCPServer es un servidor MCP configurado (TASK-023). Los valores de las
// variables secretas no están aquí: SecretNames dice cuáles hay y el motor
// los lee del llavero.
type MCPServer struct {
	ID   string
	Name string
	// Transport: "stdio" (vacío al guardar = stdio), "http" o "sse"
	// (TASK-035). URL y Headers son de los remotos.
	Transport   string
	URL         string
	Headers     map[string]string
	Command     string
	Args        []string
	Env         map[string]string
	SecretNames []string
	Enabled     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ErrNameTaken: ya hay un servidor MCP con ese nombre.
var ErrNameTaken = errors.New("name already in use")

const mcpCols = `id, name, command, args, env, secret_names, enabled, created_at, updated_at, transport, url, headers`

func scanMCP(row interface{ Scan(...any) error }) (MCPServer, error) {
	var s MCPServer
	var args, env, secrets, headers string
	var enabled int
	var created, updated int64
	if err := row.Scan(&s.ID, &s.Name, &s.Command, &args, &env, &secrets, &enabled, &created, &updated, &s.Transport, &s.URL, &headers); err != nil {
		return MCPServer{}, err
	}
	if err := errors.Join(json.Unmarshal([]byte(args), &s.Args), json.Unmarshal([]byte(env), &s.Env),
		json.Unmarshal([]byte(secrets), &s.SecretNames), json.Unmarshal([]byte(headers), &s.Headers)); err != nil {
		return MCPServer{}, fmt.Errorf("store: mcp server %s: %w", s.ID, err)
	}
	if s.Args == nil {
		s.Args = []string{}
	}
	if s.Env == nil {
		s.Env = map[string]string{}
	}
	if s.SecretNames == nil {
		s.SecretNames = []string{}
	}
	if s.Headers == nil {
		s.Headers = map[string]string{}
	}
	s.Enabled = enabled == 1
	s.CreatedAt, s.UpdatedAt = time.UnixMilli(created), time.UnixMilli(updated)
	return s, nil
}

// ListMCPServers devuelve los servidores por nombre.
func (s *Store) ListMCPServers(ctx context.Context) ([]MCPServer, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+mcpCols+` FROM mcp_servers ORDER BY name COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MCPServer
	for rows.Next() {
		m, err := scanMCP(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// GetMCPServer devuelve un servidor.
func (s *Store) GetMCPServer(ctx context.Context, id string) (MCPServer, error) {
	m, err := scanMCP(s.db.QueryRowContext(ctx, `SELECT `+mcpCols+` FROM mcp_servers WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return MCPServer{}, fmt.Errorf("mcp server %s: %w", id, ErrNotFound)
	}
	return m, err
}

// SaveMCPServer crea el servidor (ID vacío) o lo reemplaza. Devuelve lo
// guardado.
func (s *Store) SaveMCPServer(ctx context.Context, m MCPServer) (MCPServer, error) {
	if m.Args == nil {
		m.Args = []string{}
	}
	if m.Env == nil {
		m.Env = map[string]string{}
	}
	if m.SecretNames == nil {
		m.SecretNames = []string{}
	}
	if m.Headers == nil {
		m.Headers = map[string]string{}
	}
	if m.Transport == "" {
		m.Transport = "stdio"
	}
	headers, _ := json.Marshal(m.Headers)
	args, _ := json.Marshal(m.Args)
	env, _ := json.Marshal(m.Env)
	secrets, _ := json.Marshal(m.SecretNames)
	enabled := 0
	if m.Enabled {
		enabled = 1
	}
	now := s.ms()
	var err error
	if m.ID == "" {
		m.ID = NewID("mcp")
		_, err = s.db.ExecContext(ctx, `INSERT INTO mcp_servers (`+mcpCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			m.ID, m.Name, m.Command, string(args), string(env), string(secrets), enabled, now, now, m.Transport, m.URL, string(headers))
	} else {
		var res sql.Result
		res, err = s.db.ExecContext(ctx, `UPDATE mcp_servers SET name = ?, command = ?, args = ?, env = ?, secret_names = ?, enabled = ?, updated_at = ?, transport = ?, url = ?, headers = ? WHERE id = ?`,
			m.Name, m.Command, string(args), string(env), string(secrets), enabled, now, m.Transport, m.URL, string(headers), m.ID)
		if err == nil {
			if n, _ := res.RowsAffected(); n == 0 {
				return MCPServer{}, fmt.Errorf("mcp server %s: %w", m.ID, ErrNotFound)
			}
		}
	}
	if isUniqueViolation(err) {
		return MCPServer{}, fmt.Errorf("mcp server %q: %w", m.Name, ErrNameTaken)
	}
	if err != nil {
		return MCPServer{}, err
	}
	return s.GetMCPServer(ctx, m.ID)
}

// DeleteMCPServer borra un servidor.
func (s *Store) DeleteMCPServer(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM mcp_servers WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("mcp server %s: %w", id, ErrNotFound)
	}
	return nil
}

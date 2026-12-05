-- Servidores MCP remotos (TASK-035, ADR-0036).
--   transport: 'stdio' (proceso local: command, args, env), 'http'
--              (streamable HTTP, con respaldo al HTTP+SSE antiguo) o 'sse'
--              (solo el HTTP+SSE antiguo).
--   url:       la URL de un servidor remoto ('' en stdio).
--   headers:   cabeceras HTTP no secretas de un servidor remoto (objeto
--              JSON). En un servidor remoto, secret_names son los nombres de
--              las cabeceras secretas (sus valores, en el llavero).
-- Los tokens del inicio de sesión (OAuth) están en el llavero, nunca aquí.

ALTER TABLE mcp_servers ADD COLUMN transport TEXT NOT NULL DEFAULT 'stdio' CHECK (transport IN ('stdio', 'http', 'sse'));
ALTER TABLE mcp_servers ADD COLUMN url TEXT NOT NULL DEFAULT '';
ALTER TABLE mcp_servers ADD COLUMN headers TEXT NOT NULL DEFAULT '{}';

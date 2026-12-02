-- Servidores MCP (TASK-023, ADR-0022). Son del motor, no de un proyecto: el
-- usuario los configura una vez en el panel y la IA los usa desde cualquier
-- proyecto.
--   command, args: el programa y sus argumentos (args, arreglo JSON), sin
--                  pasar por una shell que los vuelva a partir.
--   env:           variables de entorno no secretas (objeto JSON).
--   secret_names:  nombres de las variables secretas (arreglo JSON); sus
--                  valores están en el llavero del sistema, nunca aquí.
--   enabled:       0 = configurado pero apagado (la IA no lo ve).

CREATE TABLE mcp_servers (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    command      TEXT NOT NULL,
    args         TEXT NOT NULL DEFAULT '[]',
    env          TEXT NOT NULL DEFAULT '{}',
    secret_names TEXT NOT NULL DEFAULT '[]',
    enabled      INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
);

-- Esquema base (ADR-0053). Una ejecución es la única unidad: nace con el
-- pedido del usuario y su carpeta, y muere con la respuesta final. No hay
-- chats, proyectos, memoria, traspasos ni reglas de confianza.
--
-- Tiempos en milisegundos Unix (UTC).

CREATE TABLE runs (
    id                TEXT PRIMARY KEY,
    -- provider es el sitio desde el que escribe el usuario
    -- ("assisted:<sitio>", "ollama:<modelo>" o "script:<nombre>").
    provider          TEXT NOT NULL,
    goal              TEXT NOT NULL,
    limits            TEXT NOT NULL, -- JSON de run.Limits, fijado al crear
    -- context acompaña al pedido en el primer mensaje (hoy, el mapa de la
    -- carpeta).
    context           TEXT NOT NULL DEFAULT '',
    -- workdir es la raíz de trabajo, absoluta y ya resuelta.
    workdir           TEXT NOT NULL,
    state             TEXT NOT NULL CHECK (state IN (
                          'created', 'running', 'awaiting_approval', 'awaiting_reply',
                          'paused', 'indeterminate', 'completed', 'cancelled', 'failed')),
    reason            TEXT NOT NULL DEFAULT '',
    step_count        INTEGER NOT NULL DEFAULT 0,
    retries           INTEGER NOT NULL DEFAULT 0, -- errores de contrato seguidos
    active_ms         INTEGER NOT NULL DEFAULT 0, -- tiempo en marcha (sin esperas humanas)
    final_text        TEXT NOT NULL DEFAULT '',
    pending_prompt    TEXT NOT NULL DEFAULT '',
    reply             TEXT NOT NULL DEFAULT '',
    max_message_bytes INTEGER NOT NULL DEFAULT 0,
    undone_at         INTEGER,
    undo_result       TEXT NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL,
    updated_at        INTEGER NOT NULL,
    finished_at       INTEGER
) STRICT;

CREATE INDEX runs_by_created ON runs (created_at);

-- La ejecución queda fijada a su pedido, carpeta, proveedor, límites y
-- contexto al crearse.
CREATE TRIGGER runs_pinned BEFORE UPDATE OF provider, goal, limits, context, workdir ON runs
WHEN NEW.provider IS NOT OLD.provider OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits
  OR NEW.context IS NOT OLD.context OR NEW.workdir IS NOT OLD.workdir
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its provider, goal, limits, context and workdir');
END;

-- Transiciones de estado, para el registro.
CREATE TABLE run_events (
    id         INTEGER PRIMARY KEY,
    run_id     TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    at         INTEGER NOT NULL,
    from_state TEXT NOT NULL,
    to_state   TEXT NOT NULL,
    reason     TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX run_events_by_run ON run_events (run_id, id);

-- Un paso es una respuesta del modelo: un turno con llamadas, la respuesta
-- final o una respuesta que no cumplió el contrato (con su corrección).
CREATE TABLE steps (
    run_id     TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    n          INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('turn', 'final', 'contract_error')),
    raw        TEXT NOT NULL,
    feedback   TEXT NOT NULL DEFAULT '',
    code       TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    PRIMARY KEY (run_id, n)
) STRICT;

-- Una acción es una llamada a herramienta de un paso.
CREATE TABLE actions (
    id            TEXT PRIMARY KEY,
    run_id        TEXT NOT NULL,
    step          INTEGER NOT NULL,
    idx           INTEGER NOT NULL,
    tool          TEXT NOT NULL,
    args          TEXT NOT NULL,
    state         TEXT NOT NULL CHECK (state IN (
                      'pending', 'awaiting_approval', 'approved', 'started',
                      'done', 'indeterminate')),
    proposal      TEXT, -- JSON del plan mientras espera aprobación
    result        TEXT, -- JSON de protocol.ToolResult cuando state = 'done'
    auto_approved INTEGER NOT NULL DEFAULT 0 CHECK (auto_approved IN (0, 1)),
    guard         TEXT NOT NULL DEFAULT '',
    approval      TEXT NOT NULL DEFAULT ''
                  CHECK (approval IN ('', 'asked', 'approved', 'rejected')),
    created_at    INTEGER NOT NULL,
    updated_at    INTEGER NOT NULL,
    UNIQUE (run_id, step, idx),
    FOREIGN KEY (run_id, step) REFERENCES steps (run_id, n) ON DELETE CASCADE
) STRICT;

-- Ajustes globales del motor (ADR-0053: carpeta de trabajo, envío
-- automático, modo de permisos y segundos entre mensajes).
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

-- Servidores MCP configurados a mano por el usuario (ADR-0022, ADR-0036).
CREATE TABLE mcp_servers (
    id           TEXT PRIMARY KEY,
    name         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    transport    TEXT NOT NULL DEFAULT 'stdio' CHECK (transport IN ('stdio', 'http', 'sse')),
    url          TEXT NOT NULL DEFAULT '',
    headers      TEXT NOT NULL DEFAULT '{}',
    command      TEXT NOT NULL,
    args         TEXT NOT NULL DEFAULT '[]',
    env          TEXT NOT NULL DEFAULT '{}',
    secret_names TEXT NOT NULL DEFAULT '[]',
    enabled      INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL
) STRICT;

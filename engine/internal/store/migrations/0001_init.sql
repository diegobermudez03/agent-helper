-- Esquema inicial: proyecto, chat, ejecución, transiciones, pasos y acciones.
-- Tiempos en milisegundos Unix (UTC).

CREATE TABLE projects (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL,
    root_path  TEXT NOT NULL UNIQUE,
    created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE chats (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    transport  TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (id, project_id)
) STRICT;

CREATE TABLE runs (
    id          TEXT PRIMARY KEY,
    project_id  TEXT NOT NULL,
    chat_id     TEXT NOT NULL,
    goal        TEXT NOT NULL,
    limits      TEXT NOT NULL, -- JSON de run.Limits, fijado al crear
    state       TEXT NOT NULL CHECK (state IN (
                    'created', 'running', 'awaiting_approval', 'paused',
                    'indeterminate', 'completed', 'cancelled', 'failed')),
    reason      TEXT NOT NULL DEFAULT '',
    step_count  INTEGER NOT NULL DEFAULT 0,
    retries     INTEGER NOT NULL DEFAULT 0, -- errores de contrato seguidos
    active_ms   INTEGER NOT NULL DEFAULT 0, -- tiempo en marcha (sin esperas humanas)
    final_text  TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    finished_at INTEGER,
    FOREIGN KEY (chat_id, project_id) REFERENCES chats (id, project_id) ON DELETE CASCADE
) STRICT;

-- Una ejecución no terminada por conversación.
CREATE UNIQUE INDEX runs_one_active_per_chat ON runs (chat_id)
    WHERE state NOT IN ('completed', 'cancelled', 'failed');

CREATE INDEX runs_by_chat ON runs (chat_id, created_at);

-- La ejecución queda fijada a proyecto, chat, objetivo y límites al crearse.
CREATE TRIGGER runs_pinned BEFORE UPDATE OF project_id, chat_id, goal, limits ON runs
WHEN NEW.project_id IS NOT OLD.project_id OR NEW.chat_id IS NOT OLD.chat_id
  OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its project, chat, goal and limits');
END;

CREATE TABLE run_events (
    id         INTEGER PRIMARY KEY,
    run_id     TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    at         INTEGER NOT NULL,
    from_state TEXT NOT NULL,
    to_state   TEXT NOT NULL,
    reason     TEXT NOT NULL DEFAULT ''
) STRICT;

CREATE INDEX run_events_by_run ON run_events (run_id, id);

-- Un paso es una respuesta del modelo: un turno válido o un error de contrato.
CREATE TABLE steps (
    run_id     TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    n          INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('turn', 'final', 'contract_error')),
    raw        TEXT NOT NULL,
    feedback   TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    PRIMARY KEY (run_id, n)
) STRICT;

CREATE TABLE actions (
    id         TEXT PRIMARY KEY,
    run_id     TEXT NOT NULL,
    step       INTEGER NOT NULL,
    idx        INTEGER NOT NULL,
    tool       TEXT NOT NULL,
    args       TEXT NOT NULL,
    state      TEXT NOT NULL CHECK (state IN (
                   'pending', 'awaiting_approval', 'approved', 'started',
                   'done', 'indeterminate')),
    proposal   TEXT, -- JSON de workspace.Proposal mientras espera aprobación
    result     TEXT, -- JSON de protocol.ToolResult cuando state = 'done'
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    UNIQUE (run_id, step, idx),
    FOREIGN KEY (run_id, step) REFERENCES steps (run_id, n) ON DELETE CASCADE
) STRICT;

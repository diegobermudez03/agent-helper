-- foreign_keys: off
-- Sesión asistida (TASK-013): estado awaiting_reply, texto pendiente para el
-- chat del proveedor y respuesta entregada que aún no se procesó.
-- SQLite no cambia un CHECK con ALTER TABLE: se reconstruye la tabla runs con
-- las claves foráneas apagadas (el motor de migraciones las apaga por la
-- cabecera de este archivo y verifica foreign_key_check antes de confirmar).

CREATE TABLE runs_new (
    id             TEXT PRIMARY KEY,
    project_id     TEXT NOT NULL,
    chat_id        TEXT NOT NULL,
    goal           TEXT NOT NULL,
    limits         TEXT NOT NULL, -- JSON de run.Limits, fijado al crear
    state          TEXT NOT NULL CHECK (state IN (
                       'created', 'running', 'awaiting_approval', 'awaiting_reply',
                       'paused', 'indeterminate', 'completed', 'cancelled', 'failed')),
    reason         TEXT NOT NULL DEFAULT '',
    step_count     INTEGER NOT NULL DEFAULT 0,
    retries        INTEGER NOT NULL DEFAULT 0, -- errores de contrato seguidos
    active_ms      INTEGER NOT NULL DEFAULT 0, -- tiempo en marcha (sin esperas humanas)
    final_text     TEXT NOT NULL DEFAULT '',
    -- Texto que el usuario debe enviar al chat del proveedor (awaiting_reply).
    pending_prompt TEXT NOT NULL DEFAULT '',
    -- Respuesta del chat entregada por runs.reply y aún no procesada. Se
    -- borra en la misma transacción que guarda el paso que la consume.
    reply          TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    updated_at     INTEGER NOT NULL,
    finished_at    INTEGER,
    FOREIGN KEY (chat_id, project_id) REFERENCES chats (id, project_id) ON DELETE CASCADE
) STRICT;

INSERT INTO runs_new (id, project_id, chat_id, goal, limits, state, reason, step_count, retries,
        active_ms, final_text, created_at, updated_at, finished_at)
    SELECT id, project_id, chat_id, goal, limits, state, reason, step_count, retries,
        active_ms, final_text, created_at, updated_at, finished_at FROM runs;

DROP TABLE runs;
ALTER TABLE runs_new RENAME TO runs;

CREATE UNIQUE INDEX runs_one_active_per_chat ON runs (chat_id)
    WHERE state NOT IN ('completed', 'cancelled', 'failed');

CREATE INDEX runs_by_chat ON runs (chat_id, created_at);

CREATE TRIGGER runs_pinned BEFORE UPDATE OF project_id, chat_id, goal, limits ON runs
WHEN NEW.project_id IS NOT OLD.project_id OR NEW.chat_id IS NOT OLD.chat_id
  OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its project, chat, goal and limits');
END;

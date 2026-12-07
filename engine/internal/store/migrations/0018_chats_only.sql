-- foreign_keys: off
-- Solo chats (TASK-068, ADR-0043): el chat es la única unidad. Lo que era del
-- proyecto pasa a cada uno de sus chats; si un proyecto tenía varios, cada
-- chat se queda con una copia.
--
-- chats.workdir: carpeta de trabajo del chat. '' = aún no tiene: el motor
--   crea "<carpeta personal>/Agent Helper/<nombre>" al empezar su primera
--   tarea; '~' = la carpeta personal del usuario (lo que valía '' en un
--   proyecto); si no, la ruta absoluta que eligió el usuario.
-- chats.own_workdir: la carpeta propia que creó el motor para el chat ('' si
--   aún no la creó); "volver a la carpeta del chat" vuelve a ella.
-- chats.memory, memory_rev, memory_updated_at, memory_section_times: la
--   memoria del chat (ADR-0026), como la tenía el proyecto.
-- chats.permission_mode: modo de permisos propio del chat; '' = el global
--   (settings.permission_mode). Un chat migrado de un proyecto en 'ask' (el
--   valor por defecto) queda en '' y sigue al global.
-- chats.title_source: quién puso el nombre: 'user', 'ai' (TASK-069) o
--   'first_message' (las primeras palabras del primer mensaje).
-- settings: ajustes globales del motor (clave, valor).
-- attachments y trust_rules pasan de project_id a chat_id. Una regla "siempre
--   en el proyecto" se copia a cada chat del proyecto; una regla de una tarea
--   va al chat de esa tarea.
-- runs y chats pierden project_id (la clave foránea compuesta obligaba a
--   reconstruir runs de todos modos). La tabla projects queda sin uso y se
--   borra en una migración posterior.

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

CREATE TABLE chats_new (
    id                   TEXT PRIMARY KEY,
    title                TEXT NOT NULL,
    title_source         TEXT NOT NULL DEFAULT 'user'
                         CHECK (title_source IN ('user', 'ai', 'first_message')),
    transport            TEXT NOT NULL,
    workdir              TEXT NOT NULL DEFAULT '',
    own_workdir          TEXT NOT NULL DEFAULT '',
    memory               TEXT NOT NULL DEFAULT '',
    memory_rev           INTEGER NOT NULL DEFAULT 0,
    memory_updated_at    INTEGER,
    memory_section_times TEXT NOT NULL DEFAULT '{}',
    permission_mode      TEXT NOT NULL DEFAULT ''
                         CHECK (permission_mode IN ('', 'ask', 'accept_edits', 'no_ask')),
    conversation         INTEGER NOT NULL DEFAULT 1,
    conversation_bytes   INTEGER NOT NULL DEFAULT 0,
    created_at           INTEGER NOT NULL
) STRICT;

INSERT INTO chats_new (id, title, title_source, transport, workdir, memory, memory_rev, memory_updated_at, memory_section_times,
                       permission_mode, conversation, conversation_bytes, created_at)
    SELECT c.id, c.title, 'user', c.transport,
           CASE WHEN p.workdir = '' THEN '~' ELSE p.workdir END,
           p.memory, p.memory_rev, p.memory_updated_at, p.memory_section_times,
           CASE WHEN p.permission_mode = 'ask' THEN '' ELSE p.permission_mode END,
           c.conversation, c.conversation_bytes, c.created_at
    FROM chats c JOIN projects p ON p.id = c.project_id;

CREATE TABLE attachments_new (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    chat_id    TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    path       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (chat_id, name),
    UNIQUE (chat_id, path)
);

INSERT INTO attachments_new (chat_id, name, path, created_at)
    SELECT c.id, a.name, a.path, a.created_at
    FROM attachments a JOIN chats c ON c.project_id = a.project_id
    ORDER BY c.created_at, c.rowid, a.id;

CREATE TABLE trust_rules_new (
    id         TEXT PRIMARY KEY,
    chat_id    TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    run_id     TEXT REFERENCES runs (id) ON DELETE CASCADE,
    match      TEXT NOT NULL CHECK (match IN ('exact', 'prefix')),
    command    TEXT NOT NULL,
    dir        TEXT NOT NULL,
    shown_dir  TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

INSERT INTO trust_rules_new (id, chat_id, run_id, match, command, dir, shown_dir, created_at)
    SELECT t.id, r.chat_id, t.run_id, t.match, t.command, t.dir, t.shown_dir, t.created_at
    FROM trust_rules t JOIN runs r ON r.id = t.run_id;

INSERT INTO trust_rules_new (id, chat_id, run_id, match, command, dir, shown_dir, created_at)
    SELECT t.id || '_' || substr(c.id, 6), c.id, NULL, t.match, t.command, t.dir, t.shown_dir, t.created_at
    FROM trust_rules t JOIN chats c ON c.project_id = t.project_id
    WHERE t.run_id IS NULL;

CREATE TABLE runs_new (
    id                  TEXT PRIMARY KEY,
    chat_id             TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    goal                TEXT NOT NULL,
    limits              TEXT NOT NULL, -- JSON de run.Limits, fijado al crear
    state               TEXT NOT NULL CHECK (state IN (
                            'created', 'running', 'awaiting_approval', 'awaiting_reply',
                            'paused', 'indeterminate', 'completed', 'cancelled', 'failed')),
    reason              TEXT NOT NULL DEFAULT '',
    step_count          INTEGER NOT NULL DEFAULT 0,
    retries             INTEGER NOT NULL DEFAULT 0, -- errores de contrato seguidos
    active_ms           INTEGER NOT NULL DEFAULT 0, -- tiempo en marcha (sin esperas humanas)
    final_text          TEXT NOT NULL DEFAULT '',
    pending_prompt      TEXT NOT NULL DEFAULT '',
    reply               TEXT NOT NULL DEFAULT '',
    created_at          INTEGER NOT NULL,
    updated_at          INTEGER NOT NULL,
    finished_at         INTEGER,
    context             TEXT NOT NULL DEFAULT '',
    workdir             TEXT NOT NULL DEFAULT '',
    intro               TEXT NOT NULL DEFAULT 'full' CHECK (intro IN ('full', 'short')),
    max_message_bytes   INTEGER NOT NULL DEFAULT 0,
    memory_base_rev     INTEGER NOT NULL DEFAULT 0,
    memory_saved_rev    INTEGER NOT NULL DEFAULT 0,
    memory_proposal     TEXT NOT NULL DEFAULT '',
    conversation_budget INTEGER NOT NULL DEFAULT 0,
    handoff_step        INTEGER NOT NULL DEFAULT -1,
    handoff_reason      TEXT NOT NULL DEFAULT '',
    notes_step          INTEGER NOT NULL DEFAULT -1,
    handoff_notes       TEXT NOT NULL DEFAULT '',
    undone_at           INTEGER,
    undo_result         TEXT NOT NULL DEFAULT '',
    handoff_provider    TEXT NOT NULL DEFAULT '',
    paid_plan           INTEGER NOT NULL DEFAULT 0 CHECK (paid_plan IN (0, 1))
) STRICT;

INSERT INTO runs_new (id, chat_id, goal, limits, state, reason, step_count, retries, active_ms, final_text, pending_prompt, reply,
                      created_at, updated_at, finished_at, context, workdir, intro, max_message_bytes, memory_base_rev,
                      memory_saved_rev, memory_proposal, conversation_budget, handoff_step, handoff_reason, notes_step,
                      handoff_notes, undone_at, undo_result, handoff_provider, paid_plan)
    SELECT id, chat_id, goal, limits, state, reason, step_count, retries, active_ms, final_text, pending_prompt, reply,
           created_at, updated_at, finished_at, context, workdir, intro, max_message_bytes, memory_base_rev,
           memory_saved_rev, memory_proposal, conversation_budget, handoff_step, handoff_reason, notes_step,
           handoff_notes, undone_at, undo_result, handoff_provider, paid_plan
    FROM runs;

DROP TABLE trust_rules;
DROP TABLE attachments;
DROP TABLE runs;
DROP TABLE chats;

ALTER TABLE chats_new RENAME TO chats;
ALTER TABLE runs_new RENAME TO runs;
ALTER TABLE attachments_new RENAME TO attachments;
ALTER TABLE trust_rules_new RENAME TO trust_rules;

CREATE INDEX chats_by_created ON chats (created_at);
CREATE UNIQUE INDEX runs_one_active_per_chat ON runs (chat_id)
    WHERE state NOT IN ('completed', 'cancelled', 'failed');
CREATE INDEX runs_by_chat ON runs (chat_id, created_at);
CREATE INDEX trust_rules_by_chat ON trust_rules (chat_id, created_at);

CREATE TRIGGER runs_pinned BEFORE UPDATE OF chat_id, goal, limits, context, workdir, intro, memory_base_rev ON runs
WHEN NEW.chat_id IS NOT OLD.chat_id
  OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits OR NEW.context IS NOT OLD.context
  OR NEW.workdir IS NOT OLD.workdir OR NEW.intro IS NOT OLD.intro OR NEW.memory_base_rev IS NOT OLD.memory_base_rev
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its chat, goal, limits, context, workdir, intro and memory base');
END;

-- Reglas de confianza para comandos (TASK-053, ADR-0021).
-- trust_rules: el usuario permitió un comando de terminal sin preguntar en
--   una carpeta. match 'exact' = el comando normalizado (un espacio entre
--   palabras); 'prefix' = el programa y su subcomando (internal/trust).
--   run_id NULL = siempre en el proyecto; con run_id, solo hasta que termine
--   esa tarea. dir es la carpeta absoluta del comando; shown_dir, como la ve
--   el usuario. No se exportan con el proyecto.
CREATE TABLE trust_rules (
    id         TEXT PRIMARY KEY,
    project_id TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    run_id     TEXT REFERENCES runs (id) ON DELETE CASCADE,
    match      TEXT NOT NULL CHECK (match IN ('exact', 'prefix')),
    command    TEXT NOT NULL,
    dir        TEXT NOT NULL,
    shown_dir  TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;

CREATE INDEX trust_rules_by_project ON trust_rules (project_id, created_at);

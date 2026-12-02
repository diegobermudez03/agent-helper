-- Modos de permisos (TASK-027, ADR-0021).
-- projects.permission_mode: qué acciones se ejecutan sin preguntar.
--   'ask'          = cambios de archivos y comandos se aprueban (por defecto)
--   'accept_edits' = los cambios de archivos se aplican solos; comandos, red y
--                    MCP se aprueban
--   'no_ask'       = todo se ejecuta sin preguntar
--   La lectura nunca pide aprobación.
-- actions.auto_approved: 1 si el motor aprobó la acción por el modo del
--   proyecto, sin que el usuario la viera.

ALTER TABLE projects ADD COLUMN permission_mode TEXT NOT NULL DEFAULT 'ask'
    CHECK (permission_mode IN ('ask', 'accept_edits', 'no_ask'));
ALTER TABLE actions ADD COLUMN auto_approved INTEGER NOT NULL DEFAULT 0 CHECK (auto_approved IN (0, 1));

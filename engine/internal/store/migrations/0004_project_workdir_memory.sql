-- foreign_keys: off
-- Proyecto separado del directorio (TASK-018, ADR-0016). El proyecto deja de
-- identificarse por su carpeta: root_path pasa a ser workdir, un dato que se
-- puede cambiar ('' = la carpeta personal del usuario), y deja de ser único.
-- El proyecto gana una memoria editable con número de revisión, para que una
-- edición a mano no pise una actualización de la IA (y al revés).
-- Cada ejecución fija el directorio con el que empezó (runs.workdir, ruta
-- absoluta ya resuelta): cambiar el directorio del proyecto no mueve a una
-- ejecución en curso ni a sus propuestas pendientes.

CREATE TABLE projects_new (
    id                TEXT PRIMARY KEY,
    name              TEXT NOT NULL CHECK (name <> ''),
    workdir           TEXT NOT NULL DEFAULT '', -- '' = carpeta personal
    memory            TEXT NOT NULL DEFAULT '',
    memory_rev        INTEGER NOT NULL DEFAULT 0,
    memory_updated_at INTEGER,
    created_at        INTEGER NOT NULL
) STRICT;

INSERT INTO projects_new (id, name, workdir, created_at)
    SELECT id, name, root_path, created_at FROM projects;

DROP TABLE projects;
ALTER TABLE projects_new RENAME TO projects;

ALTER TABLE runs ADD COLUMN workdir TEXT NOT NULL DEFAULT '';
UPDATE runs SET workdir = (SELECT p.workdir FROM projects p WHERE p.id = runs.project_id);

DROP TRIGGER runs_pinned;
CREATE TRIGGER runs_pinned BEFORE UPDATE OF project_id, chat_id, goal, limits, context, workdir ON runs
WHEN NEW.project_id IS NOT OLD.project_id OR NEW.chat_id IS NOT OLD.chat_id
  OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits OR NEW.context IS NOT OLD.context
  OR NEW.workdir IS NOT OLD.workdir
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its project, chat, goal, limits, context and workdir');
END;

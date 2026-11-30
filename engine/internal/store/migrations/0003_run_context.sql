-- Contexto de una ejecución (TASK-016): el resumen del trabajo anterior en el
-- proyecto, que el motor añade al primer mensaje cuando la tarea empieza en
-- otro chat o con otro proveedor. Queda fijado como el objetivo.

ALTER TABLE runs ADD COLUMN context TEXT NOT NULL DEFAULT '';

DROP TRIGGER runs_pinned;
CREATE TRIGGER runs_pinned BEFORE UPDATE OF project_id, chat_id, goal, limits, context ON runs
WHEN NEW.project_id IS NOT OLD.project_id OR NEW.chat_id IS NOT OLD.chat_id
  OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits OR NEW.context IS NOT OLD.context
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its project, chat, goal, limits and context');
END;

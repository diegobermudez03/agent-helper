-- Deshacer los cambios de una tarea (TASK-038, ADR-0028).
-- runs.undone_at: cuándo el usuario deshizo los cambios de archivos de la
--   tarea (NULL = no se deshizo). Una tarea se deshace una sola vez.
-- runs.undo_result: resumen JSON de lo que se revirtió (lo lee la vista y
--   project_history).
ALTER TABLE runs ADD COLUMN undone_at INTEGER;
ALTER TABLE runs ADD COLUMN undo_result TEXT NOT NULL DEFAULT '';

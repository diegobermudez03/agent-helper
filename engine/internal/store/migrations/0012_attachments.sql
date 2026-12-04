-- Archivos adjuntos desde el panel (TASK-037, ADR-0033).
-- attachments: archivos de fuera de la carpeta del proyecto que el usuario
--   adjuntó. Cada fila autoriza solo ese archivo (no su carpeta) para las
--   tareas del proyecto; quitar la fila quita el permiso. name es como lo ve
--   la IA ("@attached/<name>"), único en el proyecto; path, la ruta absoluta
--   real, también única en el proyecto.
CREATE TABLE attachments (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    project_id TEXT NOT NULL REFERENCES projects (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    path       TEXT NOT NULL,
    created_at INTEGER NOT NULL,
    UNIQUE (project_id, name),
    UNIQUE (project_id, path)
);

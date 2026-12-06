-- Memoria por secciones (TASK-058, ADR-0026).
-- projects.memory_section_times: JSON {"<sección>": <ms>} con la última vez
--   que cambió cada sección de la memoria (internal/memsec: Other, Goal,
--   State, Decisions, Next steps). '{}' en las memorias de antes de este
--   esquema: el panel usa memory_updated_at para todas.
ALTER TABLE projects ADD COLUMN memory_section_times TEXT NOT NULL DEFAULT '{}';

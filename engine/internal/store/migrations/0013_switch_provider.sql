-- Seguir una tarea en otro chat web (TASK-040, ADR-0034).
-- runs.handoff_provider: con handoff_reason = 'switch', el proveedor
--   ("assisted:<sitio>") al que pasa el chat con el traspaso. El chat cambia
--   de proveedor cuando ese chat responde al traspaso.
-- handoffs.provider / handoffs.from_provider: en un cambio de proveedor, a
--   cuál pasó el chat y de cuál venía ('' en los traspasos dentro del mismo
--   sitio).

ALTER TABLE runs ADD COLUMN handoff_provider TEXT NOT NULL DEFAULT '';
ALTER TABLE handoffs ADD COLUMN provider TEXT NOT NULL DEFAULT '';
ALTER TABLE handoffs ADD COLUMN from_provider TEXT NOT NULL DEFAULT '';

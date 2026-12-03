-- foreign_keys: off
-- Contexto entre conversaciones escrito por la IA (TASK-034, ADR-0026).
-- steps.kind admite dos tipos nuevos de respuesta:
--   notes: la IA respondió a la petición de notas para la conversación
--     siguiente (traspaso por tamaño).
--   memory_reminder: respuesta final sin "memory" tras cambiar archivos; el
--     motor recordó que la mande y la IA repite la respuesta final.
--   SQLite no cambia un CHECK con ALTER TABLE: se reconstruye la tabla steps
--   con las claves foráneas apagadas (actions la referencia).
-- runs.notes_step: paso (step_count) cuyo texto pendiente pide las notas en
--   la conversación que se cierra (-1 = ninguno).
-- runs.handoff_notes: las notas que escribió la IA para el traspaso.
-- handoffs.notes_bytes: tamaño de las notas que llevó el traspaso (0 = sin
--   notas de la IA).

CREATE TABLE steps_new (
    run_id     TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    n          INTEGER NOT NULL,
    kind       TEXT NOT NULL CHECK (kind IN ('turn', 'final', 'contract_error', 'notes', 'memory_reminder')),
    raw        TEXT NOT NULL,
    feedback   TEXT NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    PRIMARY KEY (run_id, n)
) STRICT;

INSERT INTO steps_new (run_id, n, kind, raw, feedback, created_at)
    SELECT run_id, n, kind, raw, feedback, created_at FROM steps;
DROP TABLE steps;
ALTER TABLE steps_new RENAME TO steps;

ALTER TABLE runs ADD COLUMN notes_step INTEGER NOT NULL DEFAULT -1;
ALTER TABLE runs ADD COLUMN handoff_notes TEXT NOT NULL DEFAULT '';
ALTER TABLE handoffs ADD COLUMN notes_bytes INTEGER NOT NULL DEFAULT 0;

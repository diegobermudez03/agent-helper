-- Métricas por tarea (TASK-048, ADR-0040).
-- runs.paid_plan: el usuario dijo usar un plan de pago del sitio del chat
--   (StartRunParams.PaidPlan; en un cambio de sitio, el del sitio nuevo).
-- steps.code: con kind = 'contract_error', el código del error de formato
--   (protocol.Code). Vacío en los pasos de antes de este esquema.
-- actions.approval: '' (no se pidió aprobación), 'asked' (espera al usuario),
--   'approved' o 'rejected' (lo que decidió). Las que el modo de permisos
--   aprobó solas siguen con auto_approved = 1 y approval = ''.
-- exchanges: un mensaje del motor al chat web, con lo que pasó. outcome
--   'reply' = el chat respondió (reply_bytes); 'too_long' = el sitio lo
--   rechazó por largo (runs.message_too_long). provider y paid son el sitio y
--   el plan al que fue el mensaje. Solo los chats web (sesión asistida) los
--   tienen.

ALTER TABLE runs ADD COLUMN paid_plan INTEGER NOT NULL DEFAULT 0 CHECK (paid_plan IN (0, 1));
ALTER TABLE steps ADD COLUMN code TEXT NOT NULL DEFAULT '';
ALTER TABLE actions ADD COLUMN approval TEXT NOT NULL DEFAULT ''
    CHECK (approval IN ('', 'asked', 'approved', 'rejected'));

-- Las acciones de antes que esperaron al usuario: con propuesta y sin
-- aprobación automática. Si se rechazaron no se sabe (cuentan como pedidas).
UPDATE actions SET approval = 'asked' WHERE proposal IS NOT NULL AND auto_approved = 0;

CREATE TABLE exchanges (
    id          INTEGER PRIMARY KEY,
    run_id      TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    step        INTEGER NOT NULL, -- step_count del texto enviado
    provider    TEXT NOT NULL,
    paid        INTEGER NOT NULL CHECK (paid IN (0, 1)),
    sent_bytes  INTEGER NOT NULL,
    reply_bytes INTEGER NOT NULL,
    outcome     TEXT NOT NULL CHECK (outcome IN ('reply', 'too_long')),
    created_at  INTEGER NOT NULL
) STRICT;

CREATE INDEX exchanges_by_run ON exchanges (run_id, id);

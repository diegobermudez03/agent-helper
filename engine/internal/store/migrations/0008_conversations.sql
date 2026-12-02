-- Varias conversaciones del proveedor por chat lógico (TASK-022, ADR-0023).
-- chats.conversation: número de la conversación del proveedor en la que
--   sigue el chat (1 = la primera). Sube al traspasar a una nueva.
-- chats.conversation_bytes: texto enviado y recibido en esa conversación
--   (mensajes del motor y respuestas del chat), para decidir el traspaso.
-- runs.conversation_budget: tope de conversation_bytes del proveedor del
--   chat, fijado al crear la ejecución (0 = sin tope).
-- runs.handoff_step: paso (step_count) cuyo texto pendiente abre una
--   conversación nueva con un traspaso (-1 = ninguno).
-- runs.handoff_reason: por qué (budget, provider, user).
-- handoffs: cada traspaso que llegó a la conversación nueva (el chat
--   respondió al texto del traspaso).

ALTER TABLE chats ADD COLUMN conversation INTEGER NOT NULL DEFAULT 1;
ALTER TABLE chats ADD COLUMN conversation_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN conversation_budget INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN handoff_step INTEGER NOT NULL DEFAULT -1;
ALTER TABLE runs ADD COLUMN handoff_reason TEXT NOT NULL DEFAULT '';

CREATE TABLE handoffs (
    id           INTEGER PRIMARY KEY,
    chat_id      TEXT NOT NULL REFERENCES chats (id) ON DELETE CASCADE,
    run_id       TEXT NOT NULL REFERENCES runs (id) ON DELETE CASCADE,
    step         INTEGER NOT NULL, -- step_count del texto del traspaso
    conversation INTEGER NOT NULL, -- número de la conversación nueva
    reason       TEXT NOT NULL,
    prev_bytes   INTEGER NOT NULL, -- tamaño de la conversación anterior
    created_at   INTEGER NOT NULL
) STRICT;

CREATE INDEX handoffs_by_run ON handoffs (run_id, id);

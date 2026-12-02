-- Protocolo v2 para chats web (TASK-019, ADR-0018).
-- intro: 'full' si el primer mensaje del ciclo lleva las instrucciones
--   completas (chat nuevo), 'short' si el chat ya las recibió en un ciclo
--   anterior. Queda fijada: el historial que se reenvía depende de ella.
-- max_message_bytes: tope de tamaño de cada mensaje al chat web (0 = sin
--   tope). Puede bajar si el sitio rechaza un mensaje por largo.
-- memory_base_rev: revisión de la memoria del proyecto que vio el ciclo; la
--   memoria que proponga la IA solo se guarda si sigue siendo esa.
-- memory_saved_rev: revisión que guardó el ciclo (0 = no guardó).
-- memory_proposal: memoria propuesta por la IA que no se guardó porque el
--   usuario la editó entretanto.

ALTER TABLE runs ADD COLUMN intro TEXT NOT NULL DEFAULT 'full' CHECK (intro IN ('full', 'short'));
ALTER TABLE runs ADD COLUMN max_message_bytes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN memory_base_rev INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN memory_saved_rev INTEGER NOT NULL DEFAULT 0;
ALTER TABLE runs ADD COLUMN memory_proposal TEXT NOT NULL DEFAULT '';

DROP TRIGGER runs_pinned;
CREATE TRIGGER runs_pinned BEFORE UPDATE OF project_id, chat_id, goal, limits, context, workdir, intro, memory_base_rev ON runs
WHEN NEW.project_id IS NOT OLD.project_id OR NEW.chat_id IS NOT OLD.chat_id
  OR NEW.goal IS NOT OLD.goal OR NEW.limits IS NOT OLD.limits OR NEW.context IS NOT OLD.context
  OR NEW.workdir IS NOT OLD.workdir OR NEW.intro IS NOT OLD.intro OR NEW.memory_base_rev IS NOT OLD.memory_base_rev
BEGIN
    SELECT RAISE(ABORT, 'run is pinned to its project, chat, goal, limits, context, workdir, intro and memory base');
END;

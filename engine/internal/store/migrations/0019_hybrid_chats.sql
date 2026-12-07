-- Chats híbridos (TASK-071, ADR-0044).
-- chats.origin: 'panel' = el chat nació en una conversación vacía del sitio;
--   'site' = nació en una conversación que ya tenía mensajes sin marcas (la
--   persona conversaba a mano y pidió algo desde el panel). Un chat 'site' no
--   sale en "Chats recientes" ni recibe el recordatorio de memoria.
-- runs.outside_messages: mensajes del usuario sin marca en la conversación
--   desde el último mensaje con marca, contados por la extensión al empezar
--   el ciclo (runs.start).
-- runs.resent: 1 si el ciclo siguió en la misma conversación del proveedor
--   pero reenvió las instrucciones completas (intro 'full') porque hubo
--   mensajes de fuera. Para todo lo demás (guarda de contenido externo,
--   contexto de un traspaso) cuenta como un ciclo con intro 'short'.

ALTER TABLE chats ADD COLUMN origin TEXT NOT NULL DEFAULT 'panel' CHECK (origin IN ('panel', 'site'));
ALTER TABLE runs ADD COLUMN outside_messages INTEGER NOT NULL DEFAULT 0 CHECK (outside_messages >= 0);
ALTER TABLE runs ADD COLUMN resent INTEGER NOT NULL DEFAULT 0 CHECK (resent IN (0, 1));

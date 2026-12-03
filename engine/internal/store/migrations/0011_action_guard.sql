-- Contenido externo e instrucciones inyectadas (TASK-039, ADR-0029).
-- actions.guard: JSON con la lista de fuentes externas (documentos, páginas
--   web, conectores MCP) que la IA había leído en la conversación cuando el
--   motor propuso esta acción. No vacío = la acción pide aprobación por esa
--   lectura aunque el modo de permisos no lo exija ('' = sin esa regla).
ALTER TABLE actions ADD COLUMN guard TEXT NOT NULL DEFAULT '';

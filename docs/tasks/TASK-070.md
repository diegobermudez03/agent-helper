# TASK-070: Extensión y panel sin proyectos

- Estado: Hecha (2026-12-06)
- Fase: F3-X
- Depende de: TASK-068 (TASK-069 para ver el nombre de la IA)
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que el usuario abra un chat del sitio y escriba, sin crear ni elegir nada antes (ADR-0043).

## Alcance

- Panel: fuera el selector y el formulario de proyecto. Arriba, el nombre del chat (renombrar con un clic) y "Chats recientes" (nombre, sitio, fecha; abrir lleva a su última conversación real o abre una nueva con el traspaso).
- Ajustes del chat (plegados): carpeta de trabajo con "Dar acceso a una carpeta…", adjuntos, modo de permisos (o "el de siempre"), reglas, memoria, exportar.
- Ajustes globales en Ayuda/Ajustes: modo de permisos por defecto e importar un chat.
- Controlador (`content.js`): una conversación sin marcas empieza un chat nuevo al enviar el primer mensaje; con marcas, adopta el chat (ya existe). Fuera `projectId`, `lastProject`, `adoptable` por proyecto.
- Service worker: métodos `chats.*` en las listas de permitidos (`PANEL_ONLY` donde corresponda).
- E2E: `newProject` desaparece; todos los escenarios empiezan escribiendo en una conversación nueva. Escenario nuevo `E2E_ONLY=chats`: dos conversaciones reales del mismo chat (traspaso) cargan los mismos ciclos; "Chats recientes" reabre un chat; la carpeta por defecto está en `Agent Helper/` de la carpeta personal falsa.
- Kit y guion de validación (`kit/LEEME.txt`, `docs/validacion/`) sin proyectos.
- Extensión 0.33.0.

## Criterios de aceptación

- [x] Batería E2E completa en verde (`caffeinate -i node scripts/extension-e2e.mjs`).
- [x] Capturas del panel (`E2E_SHOTS`) revisadas: ninguna palabra "proyecto" en la interfaz.
- [x] `node scripts/kit-e2e.mjs` en verde.

## Evidencia

- `caffeinate -i node scripts/extension-e2e.mjs`: 1220 ok, ninguna falla (`extension e2e: passed`). `E2E_ONLY=chats` cubre la conversación nueva sin chat, el traspaso a otra conversación con los mismos ciclos, renombrar y reabrir desde "Chats recientes"; la carpeta propia queda en `Agent Helper/` de la carpeta personal falsa (`AGENTD_HOME`).
- `E2E_SHOTS` revisadas (62 capturas): ningún texto de la interfaz dice "proyecto". `grep -ri proyecto extension/agent-helper` solo lo encuentra en comentarios; en el catálogo de conectores aparece en la descripción de Todoist, Linear y Sentry (sus proyectos, no los nuestros).
- `node scripts/kit-e2e.mjs`: 28 ok (`kit e2e: passed`; el `hello` de la prueba pasa al protocolo 4).
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .` en verde; `cd desktop && go test -race .` en verde.

## Notas

- Dos arreglos del motor que salieron de la batería: una tarea con `fresh_conversation` en un chat que ya tenía ciclos empieza la conversación siguiente con tamaño cero (si no, el banco pedía notas y traspaso por tamaño en una conversación casi vacía; `TestFreshConversationResetsSize`), y el informe para soporte quita también la carpeta personal real cuando el motor corre con `--home` (`TestSupportReportPrivacy`).
- Con el aviso de límite en la página se puede empezar una tarea (ADR-0042): la prueba del estado `limit` lo espera así.
- Si el chat tiene una tarea en curso en otra pestaña, escribir en esta empieza un chat nuevo en vez de dar error.

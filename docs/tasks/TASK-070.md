# TASK-070: Extensión y panel sin proyectos

- Estado: Pendiente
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

- [ ] Batería E2E completa en verde (`caffeinate -i node scripts/extension-e2e.mjs`).
- [ ] Capturas del panel (`E2E_SHOTS`) revisadas: ninguna palabra "proyecto" en la interfaz.
- [ ] `node scripts/kit-e2e.mjs` en verde.

## Evidencia

## Notas

# TASK-061: Primer uso guiado

- Estado: Hecha (prueba con personas: TASK-017)
- Fase: F3-X
- Depende de: TASK-070, TASK-062, TASK-072
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que la primera tarea de una persona nueva salga bien sin leer nada, y que ningún proyecto trabaje sobre toda la carpeta personal sin que el usuario lo haya decidido. ADR-0039, decisión 3 (cambia ADR-0017).

## Alcance

> **Cambio 2026-12-07 (ADR-0047, ADR-0048, ADR-0046):** el caso "sin motor conectado" pasa al asistente de instalación (TASK-081). Los textos van en los cuatro idiomas y la carpeta de práctica y la tarea de ejemplo, en el idioma de la interfaz. El primer uso dice en una línea que hay 14 días de prueba y después un pago único desde USD 3,99 (el texto es de TASK-078).

> **Cambio 2026-12-06 (ADR-0043):** ya no hay proyectos. La carpeta deja de pedirse antes de empezar: cada chat trabaja en su carpeta `~/Agent Helper/<nombre>` y el usuario da acceso a otras desde el panel (TASK-068, TASK-070). De esta ficha queda el primer uso guiado (sin el paso 2), el estado vacío y el aviso sin motor; lo de "Crear proyecto" y "Proyectos existentes" no aplica. Depende de TASK-070.

- **Crear proyecto**: pide nombre y carpeta. Tres caminos visibles: "Elegir una carpeta…" (diálogo del sistema), "Usar la carpeta de práctica" y "Usar toda mi carpeta personal" con una línea que dice qué implica (la IA puede leer cualquier archivo de ahí, salvo las zonas protegidas, y lo que lea va al proveedor del chat). Sin carpeta no hay proyecto.
- **Proyectos existentes** en la carpeta personal: siguen funcionando; el panel muestra una vez "Este proyecto trabaja en toda tu carpeta personal" con "Elegir una carpeta".
- **Primer uso** (una vez por instalación, se puede saltar y volver a ver desde Ayuda):
  1. Qué es y qué va a pasar en la pestaña del chat, en dos frases.
  2. Carpeta del primer proyecto.
  3. Qué se envía al proveedor (el aviso de datos, acortado en TASK-063) y aceptar.
  4. Cómo se envían los mensajes: las tres opciones con su efecto y su riesgo en una línea cada una (D10, decidida el 2026-12-08 por Juan Diego: se pregunta siempre, no se deja el automático escondido en Ajustes; "Aprobar y enviar" viene marcada y el automático muestra su riesgo en la misma pantalla).
  5. Una tarea de ejemplo sobre la carpeta de práctica, con un clic.
- **Estado vacío del chat**: tres ejemplos de tareas que se pueden pulsar, distintos según el tipo de carpeta (documentos o código, con el mapa de TASK-052 si existe).
- Sin motor conectado, el panel dice qué falta y cómo arreglarlo, no una pantalla vacía.

## Criterios de aceptación

> Con ADR-0043 no hay proyectos: el primer criterio pasa a ser el chat de práctica y el tipo de carpeta del estado vacío.

- [x] Pruebas del servicio: `chats.practice` crea un chat con nombre propio y su carpeta en `Agent Helper/` ya con los archivos del idioma (otro idioma cae en inglés; otra vez, "Práctica 2"); `chats.folder_kind` distingue carpeta vacía, documentos y código, sin contar `node_modules` ni un `package.json` en una subcarpeta, y la carpeta personal como documentos sin recorrerla.
- [x] E2E (`E2E_ONLY=firstrun`): instalación nueva, los pasos con clics reales (un clic de script no acepta el aviso), y la tarea de ejemplo termina. Los demás escenarios empiezan con el primer uso ya hecho (`firstRunDone()`, como `ackNotices`).
- [x] Capturas del primer uso en claro y oscuro revisadas contra `docs/DESIGN.md` (TASK-062), también en francés.
- [x] `kit/LEEME.txt` y el guion de validación actualizados.

## Evidencia

2026-12-08, extensión 0.39.0, sin cambio de esquema, de `ipc.ProtocolVersion` ni del texto que ve la IA.

- Motor: `chats.practice` (archivos inventados en `engine/internal/practice/files/<idioma>`, dos por idioma: notas de una reunión y gastos de noviembre) y `chats.folder_kind` (dos niveles, 2000 entradas como mucho, salta `DefaultSkipDirs`). `cd engine && go test -race ./internal/service/ -run 'Practice|FolderKind'` en verde; `go test -race ./...`, `go vet ./...`, `GOOS=windows go vet ./...` y `gofmt -l .` en verde.
- Extensión: la guía (`#view-firstrun`, `renderFirstRun` en `panel.js`): bienvenida, aviso de datos del sitio (solo si falta), modo de envío (D10) y la tarea de ejemplo, con "Saltar la guía" en cada paso; "Ver la guía de inicio" en Ajustes → Ayuda. La tarea de ejemplo es la orden `practice` del script de contenido: crea el chat de práctica y empieza la tarea en la conversación de la página si está vacía; si no, abre una conversación nueva y la empieza al llegar (`tab.autostart`). Al actualizar, quien ya aceptó el aviso de datos de un sitio no ve la guía (`onInstalled`). `chats.folder_kind` es solo del panel.
- Estado vacío: "Por ejemplo:" con tres pedidos según la carpeta; pulsar uno lo escribe en el cuadro.
- `E2E_ONLY=firstrun node scripts/extension-e2e.mjs`: 41 comprobaciones en verde (aviso, modo, la tarea hasta `pendientes.md` con dos envíos aprobados y la aprobación del archivo, ejemplos de carpeta vacía, documentos y código, la guía en francés sin recargar, reabrir y saltar, y la tarea de ejemplo desde una conversación con mensajes, que pasa a una conversación nueva con "Práctica 2"). Batería completa (`caffeinate -i node scripts/extension-e2e.mjs`): 1381 comprobaciones, en verde.
- `node scripts/i18n-check.mjs` (826 claves) y `node scripts/css-check.mjs` en verde.
- Capturas revisadas (`E2E_SHOTS`, claro y oscuro): `80-primer-uso`, `81-primer-uso-datos`, `82-primer-uso-envio`, `83-primer-uso-ejemplo`, `84-primer-uso-aprobacion`, `85-primer-uso-hecho`, `86-estado-vacio`, `87-primer-uso-envio-fr`. Corregido tras revisarlas: el riesgo del automático salía dos veces al elegirlo; ahora la línea corta se convierte en el aviso entero.

## Notas

- La nota de antes (la carpeta de práctica necesitaba una vía autorizada en el service worker) ya no aplica: la carpeta la crea el motor como carpeta propia del chat de práctica, sin que la página nombre ninguna ruta.
- La línea de la prueba gratuita y el pago es de TASK-078: va en la bienvenida de la guía (paso `intro` de `renderFirstRun`).
- Falta verlo con personas (TASK-017, tarea 0 del guion) y en ChatGPT real (Juan Diego): que la guía aparezca al recargar la extensión en un perfil nuevo y que la tarea de ejemplo termine.

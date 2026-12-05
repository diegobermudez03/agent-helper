# TASK-053: Aprobar por intención: parche de varios archivos, aprobar el paso y reglas de confianza

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-051
- Modelo sugerido: Opus, esfuerzo alto

## Objetivo

Que el usuario apruebe lo que entiende ("cambiar el nombre en estos ocho archivos", "correr las pruebas aquí") y no cada llamada. Lo pidieron tres de las cuatro pruebas de la beta. ADR-0039 (amplía ADR-0021).

## Alcance

- **Parche de varios archivos**: `apply_patch` acepta `files: [{path, base_version, edits|content}]`. El motor comprueba todas las versiones antes de escribir; si una falla, no escribe ninguna. Una tarjeta con la lista de archivos y sus diffs plegados; un registro de deshacer por archivo (ADR-0028).
- **Aprobar el paso**: cuando un paso deja varias acciones esperando, el panel las muestra juntas con "Aprobar todo" y "Revisar una por una". Se aplican en orden y, si una falla, las siguientes no corren; el resultado dice cuáles se hicieron.
- **Reglas de confianza**: en la tarjeta de un comando, "Permitir este comando en esta carpeta" con dos alcances: hasta terminar la tarea, o siempre en este proyecto. La regla es el comando exacto o su prefijo de programa y subcomando (`go test`, `npm run test`), nunca un comodín libre. Se listan y se quitan en Ajustes → Permisos.
- **Límites que no se saltan**: la guarda de contenido externo (ADR-0029) pide aprobación aunque haya regla; los comandos con `sudo`, redirecciones fuera de la carpeta o tuberías a una shell no admiten regla; "Aprobar todo" no cubre acciones con guarda.
- Todo pasa por `awaitOrApprove` (aprendizaje del 2026-12-02): ninguna vía nueva de aprobación fuera de ahí.

## Criterios de aceptación

- [ ] Pruebas de `internal/workspace`: parche de tres archivos con una versión vieja no cambia ninguno; con todas buenas cambia los tres y deshacer los restaura.
- [ ] Pruebas del runner: regla por tarea y por proyecto; un comando que no coincide pide aprobación; tras leer contenido externo, el comando con regla pide aprobación.
- [ ] E2E (`E2E_ONLY=batch`): un paso con cuatro acciones se aprueba con un clic real; una regla evita la segunda aprobación del mismo comando; un clic de script no aprueba nada.
- [ ] Banco de TASK-048, tarea 5: aprobaciones pedidas pasan de ocho o más a una.

## Evidencia

## Notas

- Revisar con cuidado qué cuenta como "el mismo comando": comparar tras normalizar espacios, no interpretar la shell.

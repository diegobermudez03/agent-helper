# TASK-053: Aprobar por intención: parche de varios archivos, aprobar el paso y reglas de confianza

- Estado: Hecha (la medida del banco con chats reales queda para TASK-066)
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

- [x] Pruebas de `internal/workspace`: parche de tres archivos con una versión vieja no cambia ninguno; con todas buenas cambia los tres y deshacer los restaura.
- [x] Pruebas del runner: regla por tarea y por proyecto; un comando que no coincide pide aprobación; tras leer contenido externo, el comando con regla pide aprobación.
- [x] E2E (`E2E_ONLY=batch`): un paso con cuatro acciones se aprueba con un clic real; una regla evita la segunda aprobación del mismo comando; un clic de script no aprueba nada.
- [ ] Banco de TASK-048, tarea 5: aprobaciones pedidas pasan de ocho o más a una. Pendiente de chats reales (Juan Diego, segunda beta, TASK-066): depende de que la IA use `files`. En el motor, un parche de varios archivos es una aprobación y un paso con tres acciones es una sola pausa (`TestApproveStepOverSocket`).

## Evidencia

Diseño y límites en ADR-0021, "Notas de implementación (TASK-053)". Extensión 0.26.0; migración 0016 (`trust_rules`); sin cambio de `ipc.ProtocolVersion`. API nueva: `runs.decide_all`, `permissions.rules`, `permissions.remove_rule`, `runs.decide {trust}`, `Proposal.files`, `Command.rule|rule_match|rule_scope|trust_exact|trust_prefix|trust_why`, `MetricsCounts.approval_stops`.

- Motor (2026-12-06): `cd engine && go test -race ./... && go vet ./... && gofmt -l .` en verde.
  - `internal/workspace` (`-run PatchSet`): tres archivos con una versión vieja no cambian ninguno; con todas buenas cambian los tres y deshacer los restaura uno por uno; reanudar un parche escrito a medias escribe solo lo que falta; un fallo de escritura a mitad restaura lo escrito; validación de `files` (ruta y `files` a la vez, repetidos, más de 20, uno solo).
  - `internal/trust`: qué comandos admiten regla y cuándo coinciden (exacta tras normalizar espacios; prefijo solo en comandos simples; `sudo`, tuberías a una shell y redirecciones fuera de la carpeta no admiten regla).
  - `internal/run` (`-run 'Step|Trust'`): las acciones de un paso esperan juntas y nada corre hasta decidirlas; si una falla, las siguientes aprobadas juntas no corren; el adelanto se corta en una lectura o en una acción que no se puede preparar; tras leer contenido externo, una acción aprobada por adelantado vuelve a pedir aprobación; regla por tarea y por proyecto, un comando distinto pide aprobación y con guarda el comando con regla también; crear una regla aprueba los comandos que esperan y coinciden.
  - `internal/service` (`-run ApproveStep`): por el socket, parche de dos archivos y dos comandos esperan juntos, una regla de prefijo imposible se rechaza, `runs.decide_all` aprueba el resto, métricas con 3 aprobaciones en 1 pausa, la regla se lista, no cubre `ls -1 -a` y se quita; deshacer revierte los dos archivos.
  - `internal/store`: migración desde el esquema 15 con datos.
- Primer mensaje: 9848 bytes (+257, +2,7 %: firma de `apply_patch` con `files` y una línea de su descripción). Como todo cambio del texto de las herramientas (ADR-0018), llega a un chat abierto solo con una conversación nueva.
- Chrome real: `E2E_ONLY=batch node scripts/extension-e2e.mjs` en verde (2026-12-06): una tarjeta "El agente quiere hacer 4 cosas" (parche de dos archivos, comando, borrado, comando); un clic de script no aprueba nada; un clic real en "Aprobar todo (4)" corre todo en orden y los cuatro resultados llegan al chat; un comando solo tiene su tarjeta con "Permitir este comando aquí siempre en este proyecto"; su repetición con otros espacios corre sin preguntar y los pasos dicen "ejecutado por tu permiso para «wc -l juntos.txt»"; dos comandos aprobados juntos donde el primero falla: el segundo no corre, la IA recibe "Not run" y el panel dice "no se hizo porque falló una acción anterior del paso"; la regla aparece en Permisos y se quita con un clic real (uno de script no la quita). Capturas revisadas: tarjeta del paso, selector de permiso, lista de reglas.
- Escenarios ajustados a la tarjeta del paso: `commands` (dos comandos del mismo paso), `permissions` ("Revisar una por una" y nada corre hasta decidir el paso), `undo` (dos cambios del primer paso).
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`, 2026-12-06): 1132 comprobaciones en verde; fallaban solo dos de `commands`, porque sus dos comandos del paso 3 iban juntos y el primero sale con código 3 (el segundo ya no corre, como se diseñó). El guion los separa en dos pasos y `E2E_ONLY=commands` y `E2E_ONLY=batch` vuelven a pasar.
- App de escritorio: `go test -race .` y `pnpm exec tsc --noEmit` en verde; bindings regenerados (tipos nuevos de `engine/api`).

## Notas

- Revisar con cuidado qué cuenta como "el mismo comando": comparar tras normalizar espacios, no interpretar la shell.

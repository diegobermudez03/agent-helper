# TASK-069: La IA le pone nombre al chat

- Estado: Hecha
- Fase: F3-X
- Depende de: TASK-068
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que cada chat tenga un nombre reconocible sin que el usuario lo escriba (ADR-0043).

## Alcance

- Protocolo v3: bloque opcional `@title` en la primera respuesta de un chat (fuera o dentro de una respuesta con llamadas). El primer mensaje de un chat nuevo lo pide en una línea. El lector lo acepta también suelto (como `@final`, TASK-058).
- El motor guarda el nombre si el chat aún no lo tiene de la IA ni del usuario (`title_source`); máx. 60 caracteres, una línea, sin marcas.
- Sin `@title`: primeras palabras del primer mensaje del usuario.
- Medir el primer mensaje (`TestFirstMessageSize`) y anotar el costo.

## Criterios de aceptación

- [x] Pruebas del lector y del runner: `@title` en bloque y suelto; ignorado tras el primer nombre o si el usuario renombró.
- [x] `E2E_ONLY=v3`: el guion trae `@title` y el panel muestra el nombre.

## Evidencia

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo en verde (pruebas nuevas: `TestTitle` en `internal/protocol/bare_test.go`; `TestAITitle` y `TestAITitleWithCallsOnlyOnce` en `internal/run/title_test.go`: nombre en bloque y suelto, con llamadas y con la final, ignorado si el usuario renombró, si ya lo puso la IA o si el chat es `site`, y la petición solo aparece cuando corresponde).
- `E2E_ONLY=v3 node scripts/extension-e2e.mjs`: `extension e2e: passed` en ChatGPT, Gemini y DeepSeek (el guion `v3.json` trae `@title`; `chats.get` devuelve `title_source: ai` y el panel muestra "Notas de v3").

## Implementación

- `protocol.ParseText` llena `ModelTurn.Title` (limpio con `protocol.CleanTitle`: primera línea, sin Markdown ni comillas, 60 caracteres) desde un bloque `@title` o la línea suelta; `bareSections` la trata como corte de sección. Un bloque de código con `@title` como primera línea cuenta como bloque `@title` (igual que con `@final`).
- `Store.SetAITitle` cambia el nombre solo si `title_source = first_message` (atómico: no pisa al usuario ni a la IA). El runner lo llama en cada respuesta válida (`driver.nameChat`), también con llamadas; no lo hace en chats `site`.
- El primer mensaje pide `@title` (`driver.asksTitle`) solo mientras el chat web lleva el nombre de las primeras palabras y no es `site`: +224 bytes en el primer mensaje de un chat nuevo del panel (12150 → ~12374; `TestFirstMessageSize` no los cuenta porque su chat ya tiene nombre).
- Sin cambio de `ipc.ProtocolVersion`, de esquema ni de extensión (el panel ya muestra `chats.get().title`).

## Notas

- Desde TASK-071 (ADR-0044), un chat de origen `site` (`chats.origin`, `store.OriginSite`: nació en una conversación con mensajes escritos a mano) no pide `@title`: el primer mensaje de su primera tarea no lleva la petición y el motor ignora un `@title` que llegue. Su nombre es el del primer pedido, solo para el registro. Pruébalo en el runner con `h.st.SetChatOrigin(ctx, h.chat.ID, store.OriginSite)`.
- Desde TASK-070, el panel crea el chat antes del primer mensaje cuando el usuario le da una carpeta o un modo (`chats.create` sin nombre): se llama "Chat nuevo" con `title_source = first_message` y el primer mensaje le pone nombre (`startRun`). La IA puede cambiar ese nombre igual que el de un chat creado por `runs.start`.

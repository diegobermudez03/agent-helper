# TASK-071: Chats híbridos: usar el panel a mitad de una conversación normal

- Estado: Hecha (prueba real en ChatGPT: Juan Diego)
- Fase: F3-X
- Depende de: TASK-070 (y TASK-069 para no pedir nombre en los chats `site`)
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que una persona converse normalmente en ChatGPT o Gemini, pida algo desde el panel cuando quiera que ese chat actúe en su equipo, y siga conversando a mano después, sin errores de formato ni chats lógicos que no pidió (ADR-0044).

## Alcance

- Motor:
  - Texto de las instrucciones: el protocolo vale solo para mensajes con marca; lo anterior sin marca es contexto. Medir el primer mensaje (`TestFirstMessageSize`, `docs/validacion/banco-protocolo.md`).
  - `runs.start {outside_messages}`: con más de cero en una conversación que ya recibió las instrucciones, reenviarlas completas. Registrar el reenvío en las métricas (ADR-0040).
  - `runs.cancel {reason: "user_took_over"}` guardado en la tarea y visible en `runs.get`.
  - `chats.origin` (`panel` | `site`, migración); `chats.list` sin los `site` salvo `include_site`; sin recordatorio de memoria en los `site`; sin `@title` en los `site` (coordinar con TASK-069).
- Extensión:
  - Al empezar: conversación con mensajes y sin marcas → chat `site`; contar los mensajes del usuario sin marca desde la última marca (`outside_messages`).
  - Durante `awaiting_reply`: un mensaje nuevo del usuario que no es el del paso → cancelar con `user_took_over` y mostrarlo en el panel.
  - Con la tarea terminada, las respuestas en prosa a mensajes a mano no se leen ni cambian el panel.
  - Estado vacío del panel en una conversación con mensajes: una línea que dice que el chat ya tiene el contexto de la conversación.
- Sitio de pruebas: guion que responde en prosa a los mensajes escritos a mano y con el protocolo a los de la extensión.
- E2E `E2E_ONLY=hybrid`: dos mensajes a mano y sus respuestas en prosa; pedido desde el panel (primer mensaje con la regla de la marca, tarea terminada, chat `site` fuera de "Chats recientes"); otro mensaje a mano con respuesta en prosa (el panel sigue sin errores); otro pedido desde el panel (instrucciones completas otra vez); un mensaje a mano durante una tarea (la tarea se cancela con `user_took_over` y el panel lo dice).
- Actualizar STATUS, ROADMAP y CLAUDE.md (verificación y aprendizaje).

## Criterios de aceptación

- [x] `cd engine && go test -race ./... && go vet ./... && gofmt -l .`.
- [x] Pruebas del runner: reenvío con `outside_messages > 0`; recordatorio corto con 0; sin recordatorio de memoria en un chat `site`. (El reenvío lo decide el servicio, así que su prueba está en `internal/service/hybrid_test.go`; el runner prueba el recordatorio de memoria, la regla en las instrucciones, la cancelación con motivo y que la guarda de contenido externo siga tras un reenvío.)
- [x] `E2E_ONLY=hybrid` y la batería completa en verde.
- [x] Capturas del panel en una conversación híbrida revisadas.

## Evidencia

2026-12-07:

- Motor: `cd engine && go test -race ./... && go vet ./... && gofmt -l .` → todo `ok`, sin salida de vet ni gofmt. Nuevas: `internal/run/hybrid_test.go` (`TestNoMemoryReminderInSiteChat`, `TestWebPromptHybridRule`, `TestCancelUserTookOver`, `TestGuardFollowsResentIntro`), `internal/service/hybrid_test.go` (`TestHybridChatResendsInstructions`: chat `site` fuera de `chats.list`, recordatorio corto con 0, instrucciones completas con 1, `resends` en las métricas; `TestCreatedChatBecomesSite`; `TestCancelUserTookOverOverSocket`), `internal/store` `TestMigrationFromV18AddsOrigin`.
- Primer mensaje: 12150 bytes (+313 sobre TASK-068), `TestFirstMessageSize` actualizado y `docs/validacion/banco-protocolo.md`.
- Escritorio: bindings regenerados, `pnpm exec tsc --noEmit` y `go test -race .` en verde.
- `E2E_ONLY=hybrid node scripts/extension-e2e.mjs` → 46 `ok`, `passed` (dos corridas seguidas). Batería completa (`caffeinate -i node scripts/extension-e2e.mjs`) → 1264 `ok`, `extension e2e: passed`. Después, `launchctl list | grep agenthelper` y `pgrep -f 'sleep 300'` vacíos.
- Capturas revisadas: `13-hibrido-contexto` (estado vacío con la línea del contexto) y `14-hibrido-tomo-el-control` (tres ciclos, el último detenido con el texto de ADR-0044).

## Notas

- Detalles de la implementación en ADR-0044, "Notas de implementación (TASK-071)". Durante la tarea apareció un problema de diseño: marcar el reenvío solo con `intro = full` habría reiniciado la guarda de contenido externo (ADR-0029) en medio de la misma conversación. Se resolvió con `runs.resent` y `store.Run.SameConversation()`.
- `trust_rules` se ordenaba por `created_at, id` (id aleatorio): con dos reglas del mismo milisegundo el orden cambiaba y `TestMigrationFromV15AddsTrustRules` fallaba a veces. Ahora `created_at, rowid`.
- TASK-069 debe saltarse `@title` en los chats `site` (anotado en su ficha).

- Prueba real para Juan Diego al terminar: en una conversación ya empezada de ChatGPT gratis, pedir desde el panel que cree un archivo, seguir hablando a mano y comprobar que la IA responde normal, y volver a pedir algo desde el panel.

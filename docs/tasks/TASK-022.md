# TASK-022: Varias sesiones por chat lógico

- Estado: Hecha
- Fase: F2
- Depende de: TASK-021
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Cuando la conversación del proveedor crece (contexto o largo), la extensión abre una conversación nueva y le pasa un traspaso; para el usuario sigue siendo el mismo chat en el panel (ADR-0016).

## Alcance

- Criterio para cambiar de sesión (tamaño acumulado por sitio, aviso del proveedor, cambio a modelo "mini").
- Traspaso generado por el motor: objetivo, estado del ciclo, memoria del proyecto, archivos tocados.
- Un chat lógico con varias conversaciones del proveedor en el motor; el panel las muestra como una.

## Criterios de aceptación

- [x] En el sitio de pruebas, un ciclo largo continúa en una conversación nueva sin intervención del usuario (en modos b/c) y termina bien.

## Evidencia

Diseño y decisiones en [ADR-0023](../adr/0023-varias-conversaciones-por-chat.md).

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .` → todo `ok`, sin avisos ni archivos sin formato.
  - `internal/store`: `TestMigrationFromV7AddsConversations` (base del esquema 7 con datos → 8; el chat empieza en la conversación 1; `SetReply` suma cada intercambio, un traspaso respondido pasa el chat a la conversación 2 con el tamaño reiniciado y queda registrado; una respuesta rechazada no suma; ejecución nueva con traspaso desde el primer mensaje).
  - `internal/run`: `TestHandoffWhenConversationGrows` (tope de 3000 bytes: el paso 2 va a una conversación nueva con instrucciones completas, mensaje del usuario, memoria, lo hecho y los resultados; el paso 3 sigue normal en ella aunque ya pase del tope, el 4 vuelve a cambiar y cita el archivo cambiado; 4 mensajes en total, el ciclo termina; dos traspasos registrados) y `TestNewConversationRequested` (pedido por la extensión: paso equivocado, motivo desconocido y pedirlo dos veces → error; el traspaso rehecho por largo sigue siendo traspaso y más corto; al responder, conversación 2).
  - `internal/service`: `TestConversationHandoffOverSocket` (por el socket real con `ConversationOverride` = 9000: el primer ciclo no cambia; el segundo empieza en una conversación nueva con `new_conversation`, instrucciones, memoria y tareas anteriores; `runs.get` devuelve el traspaso; el tercero vuelve al recordatorio corto; `runs.new_conversation` valida motivo y paso, rehace el texto y el chat queda en la conversación 3).
- App: `cd desktop && go test -race .` → `ok`; bindings regenerados (`api.Chat` y `api.Run` tienen campos nuevos), mock de la vista previa actualizado y `pnpm exec tsc --noEmit` sin errores.
- Chrome real headless: `E2E_ONLY=handoff node scripts/extension-e2e.mjs` → `extension e2e: passed` (33 comprobaciones). En el sitio de pruebas con `?convmax=2` (dos mensajes por conversación) y `?shared_count=1`:
  - (c) Automático: un ciclo de cinco respuestas termina sin ningún clic tras enviarlo desde el panel. El sitio avisa dos veces que la conversación se llenó; la extensión pide la conversación nueva, navega a otra (`conv=n…`), escribe el traspaso y lo envía sola. Siete envíos de la extensión (cinco respuestas y dos rechazos), los dos traspasos con instrucciones, mensaje del usuario y marca `step=3`/`step=5`; el motor registra `[[2,2,provider],[4,3,provider]]`; el panel muestra un solo ciclo con dos líneas "Siguió en una conversación nueva del chat".
  - (b) Aprobar y enviar: en el ciclo siguiente (mismo chat, adoptado por las marcas de la conversación nueva), el usuario pulsa "Seguir en una conversación nueva" antes de aprobar el paso 2 (un clic de script no lo hace); la extensión abre otra conversación y pide aprobar el traspaso ("Mensaje del paso 2 para una conversación nueva del chat"), nada se envía sin aprobar; al aprobar, el ciclo termina. Mismo chat del motor, motivo `user`, chat en su cuarta conversación.
- Prueba completa de la extensión: `node scripts/extension-e2e.mjs` → `extension e2e: passed` (454 comprobaciones, ningún `FAIL`), sin motores de prueba huérfanos. Captura del panel tras el ciclo largo revisada a ojo (un solo ciclo, procesamiento plegado, respuesta final).

## Notas

- Topes de conversación por sitio (ChatGPT y Gemini 64 000 bytes, DeepSeek 160 000) y el texto del aviso de conversación llena de ChatGPT son provisionales: se miden en TASK-025.
- El cambio a un modelo "mini" no se detecta solo (ver ADR-0023): el usuario tiene el botón "Seguir en una conversación nueva".
- Prueba manual sugerida en ChatGPT real (tras cerrar el motor viejo, `scripts/register-host.sh` y recargar la extensión): en una tarea de varios pasos, pulsar "Seguir en una conversación nueva" cuando el panel pida aprobar un paso. ChatGPT debe abrir un chat nuevo, recibir el traspaso y terminar la tarea; el panel sigue mostrando un solo chat.

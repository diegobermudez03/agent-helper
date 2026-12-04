# TASK-040: Seguir en otro proveedor al llegar al límite y contador de mensajes

- Estado: Hecha (2026-12-03; probada por Juan Diego en Chrome real)
- Fase: F3
- Depende de: TASK-034
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

El cupo del plan gratuito es el cuello de botella real (ChatGPT gratis: ~10 mensajes cada 5 h con el modelo principal; la tarea de la tesis en TASK-029 usó 10). El mismo proyecto ya funciona en varios chats: aprovecharlo cuando un sitio se queda sin cupo.

## Alcance

- Panel: mensajes gastados por tarea y por sitio en la ventana actual (estimado; los sitios no publican cifras).
- Cuando la extensión detecta el aviso de límite (ya lo reconoce: estado `limit`), el panel ofrece "Seguir esta tarea en Gemini/ChatGPT/DeepSeek": abre el otro sitio en una pestaña nueva y continúa la misma tarea con el traspaso de TASK-034. Los envíos siguen el modo de envío del sitio destino.
- Al empezar una tarea, aviso si el sitio está cerca de su límite estimado.

## Criterios de aceptación

- [x] E2E: en el sitio de pruebas, un sitio muestra el límite a mitad de tarea; el usuario pulsa "Seguir en…", la tarea continúa en la otra variante y termina, en el mismo chat lógico del proyecto.
- [x] ADR (amplía ADR-0023): ADR-0034.

## Evidencia

- Motor: `runs.new_conversation {reason: "switch", provider, paid_plan}`, `runs.start {provider}`, esquema 13 (`runs.handoff_provider`, `handoffs.provider/from_provider`). El chat cambia de proveedor cuando el sitio nuevo responde.
  - `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo `ok`, sin avisos. Nuevas: `TestSwitchProviderOverSocket` (topes del sitio nuevo, rechazos, traspaso con instrucciones y resultados, cambio de proveedor al responder, vuelta al sitio de antes con un ciclo nuevo, volver antes de la respuesta) y `TestMigrationFromV12AddsProviderSwitch`.
- Extensión 0.17.0: "Seguir en Gemini/ChatGPT/DeepSeek" en las fases `limit`, `chat_error`, `insert_failed`, `handoff_failed`, `switch_elsewhere` y `site_notice`; `tab:open` en el service worker; contador `usage` por sitio y aviso de cupo bajo el cuadro; mensajes por tarea en el resumen de pasos (`data-messages`).
- `E2E_ONLY=switch node scripts/extension-e2e.mjs`: passed (ChatGPT, variante C, llega al límite tras la primera respuesta; un clic de script no cambia; el clic real abre una pestaña de Gemini, que pide aprobar el traspaso y termina la tarea; un mensaje en C y dos en G; un traspaso `switch` de chatgpt a gemini; un solo chat, ahora en Gemini; contador y aviso de límite en los dos paneles; la pestaña de ChatGPT muestra el final).
- Batería completa `caffeinate -i node scripts/extension-e2e.mjs`: passed, 767 comprobaciones `ok`, sin fallos (~12 min).
- App de escritorio: bindings regenerados, `go test -race .` y `pnpm exec tsc --noEmit` en verde.

## Notas

- 2026-12-03: Juan Diego probó el cambio de chat en Chrome real y funcionó.
- Siguen sin confirmar en los sitios reales: que Chrome abra el panel lateral de la pestaña nueva (sin gesto puede no abrirse; el indicador de la página lo pide) y los avisos de límite de Gemini y DeepSeek (por palabras, ADR-0024). Lo prueba Juan Diego.
- Cupo estimado solo para ChatGPT gratis (10 cada 5 h): se ajusta con TASK-025.

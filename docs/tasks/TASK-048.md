# TASK-048: Métricas por tarea y banco de pruebas del protocolo

- Estado: Hecha (línea base con chats reales: Juan Diego)
- Fase: F3-P
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Saber con números qué pasa en cada tarea, por sitio y plan, y tener un conjunto fijo de tareas para comparar antes y después de cada cambio del protocolo. La beta del 2026-12-05 solo dejó lo que cada IA contó de sí misma. Sustituye a TASK-025.

## Alcance

- Métricas por tarea, calculadas de lo que el motor ya guarda (pasos, acciones, traspasos) más lo que falte: sitio, plan de pago sí o no, mensajes enviados al chat, bytes enviados y recibidos, errores de formato por código, recordatorios de memoria, traspasos por motivo, peticiones de notas, aprobaciones pedidas y rechazadas, duración activa, resultado.
- `agentd stats --db <base> [--project <id>] [--json]`: una fila por tarea y totales por sitio y plan.
- Panel → Ajustes o Ayuda → "Copiar métricas": el mismo resumen, sin rutas ni texto de las tareas (mismas reglas que el informe de soporte, ADR-0030).
- Tamaño real del primer mensaje (instrucciones, descripción del equipo y herramientas) medido en una prueba que falla si crece más de un 10 % sin actualizar el número.
- Banco de pruebas en `docs/validacion/banco-protocolo.md` con su carpeta en `kit/practica/banco/` (generada, sin datos reales): ocho tareas con resultado comprobable.
  1. Resumir un PDF en un `.md`.
  2. Cambiar celdas de un Excel con un script.
  3. Crear una presentación de cinco diapositivas.
  4. Corregir un fallo en un proyecto pequeño y pasar su prueba.
  5. Renombrar un símbolo en ocho archivos.
  6. Levantar un servidor local y probarlo por HTTP.
  7. Usar un conector (el servidor MCP de prueba).
  8. Tarea larga que obliga a cambiar de conversación (lecturas grandes) y termina con un dato que solo aparece al principio.
- Guion para Juan Diego: correr el banco en ChatGPT gratis, ChatGPT de pago, Gemini gratis y Gemini de pago, y pegar las métricas en `docs/validacion/resultados/`.

## Criterios de aceptación

- [x] `agentd stats` sobre una base de prueba con tareas de dos sitios da los totales esperados (prueba en `internal/service` o `cmd/agentd`).
- [x] Las métricas copiadas desde el panel no llevan rutas, pedidos ni texto de respuestas (`E2E_ONLY=support` ampliado).
- [x] El banco corre completo con el sitio de pruebas y un guion por tarea (`E2E_ONLY=bench`), y deja una línea de métricas por tarea.
- [ ] Línea base: resultados del banco con el protocolo v2 en al menos ChatGPT gratis y Gemini gratis (Juan Diego).

## Evidencia

Diseño en ADR-0040. Esquema 15 (`exchanges`, `steps.code`, `actions.approval`, `runs.paid_plan`), `engine/internal/metrics`, `metrics.get`, `agentd stats`, Panel → Ayuda → Copiar métricas (extensión 0.22.0), `scripts/bench.mjs`, `kit/practica/banco`, `testsite/scripts/bench-<n>.json`, guía en `docs/validacion/banco-protocolo.md`.

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: en verde. Nuevas: `TestMetricsTwoSites` (ChatGPT gratis y Gemini de pago, con prosa, rechazo por largo, parche rechazado y un cambio de sitio: totales por sitio y plan, bytes enviados iguales a los textos pendientes, sin pedido ni rutas en el texto), `TestMetricsSurviveExportImport`, `TestStats` (`cmd/agentd`, tablas y `--json`), `TestMigrationFromV14AddsMetrics` y `TestFirstMessageSize`.
- Primer mensaje del protocolo v2 con la descripción de un Mac con el kit: **8110 bytes** (instrucciones 2354, equipo 678, herramientas 5078).
- `node scripts/bench.mjs --self-test`: el verificador rechaza la carpeta sin tocar, acepta resultados buenos de las ocho tareas, rechaza subir todos los precios, renombrar también `calcularTotalConIva` y una respuesta sin la clave, y `kit/practica/banco` está al día.
- `E2E_ONLY=support node scripts/extension-e2e.mjs`: en verde, con "Copiar métricas" (la tarea del proyecto, sin el pedido, el nombre del proyecto ni rutas).
- `E2E_ONLY=bench node scripts/extension-e2e.mjs` (2 min 21 s): las ocho tareas terminan en ChatGPT gratis simulado, envío automático y Sin preguntar; la tarea 8 cambia dos veces de conversación por tamaño (con notas); el verificador da por buenas la 1, 2, 4, 5, 7 y 8 (la 3 y la 6 necesitan el Python y el Node reales); las métricas copiadas tienen una fila por tarea y ninguna ruta ni pedido. Totales del sitio simulado: `| chatgpt | gratis | 8 | 8 | 31 | 3.9 | 0 | 243.6 | 6.8 | 0 | 0 | 2 | 2 (budget 2) | 22 | 0/0 | 2s |`.
- Batería completa `caffeinate -i node scripts/extension-e2e.mjs`: en verde (1000 comprobaciones `ok`, ninguna falla, salida 0); al terminar, `launchctl list | grep agenthelper` muestra solo el motor de Juan Diego.
- `cd desktop && go test -race .`: en verde; de paso, la prueba ya descarga su motor de launchd al terminar (dejaba un trabajo registrado).

## Notas

- Si la línea base muestra que ChatGPT gratis no pasa de la tarea 4 por cupo y no por formato, eso cambia la prioridad de TASK-050 frente a TASK-049: anotar aquí lo que se vea.

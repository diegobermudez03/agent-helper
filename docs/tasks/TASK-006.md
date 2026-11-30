# TASK-006: Adaptador de Ollama

- Estado: Hecha
- Fase: F0
- Depende de: TASK-005, Ollama instalado por Juan Diego (ADR-0004)
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Conectar el bucle con un modelo real usando function calling nativo y traducirlo al contrato común. Primer adaptador: Ollama local (ADR-0004). Elegir el modelo con mejor function calling que corra bien en esta Mac, verificando el catálogo vigente de Ollama.

## Criterios de aceptación

- [x] La tarea de demostración de desarrollo (leer archivo, proponer parche, aprobar) funciona de punta a punta desde el CLI.
- [x] Respuestas mal formadas del modelo disparan una corrección acotada y luego pausa.
- [x] El adaptador queda detrás de una interfaz común para sumar una API oficial después sin tocar el bucle.

## Evidencia

- Modelo elegido: `qwen3.8:27b` (18 GB, 256K de contexto, soporta herramientas; cabe en los 48 GB de la M4 Pro). Catálogo consultado el 2026-11-29 en ollama.com/search?c=tools. GLM-5.3-Flash (321B) queda fuera por tamaño.
- Punta a punta con el modelo real: `cd engine && go run ./cmd/agentd run --db <db> --project <dir con calc.py> --model ollama:qwen3.8:27b --approve yes "Read calc.py and fix the bug in add so it returns the sum. Propose the change with apply_patch."` → `read_file`, `apply_patch` propuesto con diff, aprobado, aplicado (`a - b` pasó a `a + b`), estado `completed`, 44 s.
- Servidor inalcanzable (`--ollama-url http://127.0.0.1:1`): la ejecución queda `paused (model_error: …brew services start ollama)`, sale con código 3 y muestra el comando de reanudar con `--model`.
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .` verde. Pruebas nuevas en `internal/model/ollama_test.go` (servidor falso): tool_calls nativos, texto a final, texto con forma de JSON y respuesta vacía llegan al motor para su validación, errores HTTP y de transporte, forma de la petición (`num_ctx`, historial nativo, `tool_name`).
- Respuestas mal formadas: el modelo real no produjo ninguna en la demostración. La corrección acotada y la pausa siguen cubiertas por las pruebas del bucle (TASK-005); el adaptador deja pasar al motor el texto vacío o con forma de JSON para que lo valide.

## Notas
- Adaptador: `engine/internal/model/ollama.go`. Usa `/api/chat` sin streaming, `num_ctx` 32768 (el 4096 por defecto de Ollama recortaría el historial en silencio) y temperatura 0.2. Los turnos guardados como JSON del contrato se reenvían al modelo como `tool_calls` nativos.
- Se añadió `Request.NativeSystem` y `run.NativeSystemPrompt()`: el prompt del JSON del contrato confundiría a un modelo con function calling nativo. El bucle rellena ambos; cada adaptador elige.
- CLI: `--model ollama:<nombre>` y `--ollama-url`; exactamente uno de `--script` o `--model`.

- El adaptador implementa `model.Model` (`engine/internal/model/model.go`): recibe `Request{System, Messages, Tools}` y devuelve `Response.Turn` (function calling nativo) o `Response.Text`. Los mensajes `RoleTool` traen `Results` tipados.
- La corrección acotada y la pausa ya las hace el bucle (TASK-005, `max_contract_retries`); el adaptador solo traduce. Un error de transporte devuelto por `Next` pausa la ejecución (`model_error`) y es reanudable.
- El CLI hoy exige `--script`; añadir un flag `--model ollama:<nombre>` que construya el adaptador en `cmd/agentd`.

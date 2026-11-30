# TASK-006: Adaptador de Ollama

- Estado: Pendiente
- Fase: F0
- Depende de: TASK-005, Ollama instalado por Juan Diego (ADR-0004)
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Conectar el bucle con un modelo real usando function calling nativo y traducirlo al contrato común. Primer adaptador: Ollama local (ADR-0004). Elegir el modelo con mejor function calling que corra bien en esta Mac, verificando el catálogo vigente de Ollama.

## Criterios de aceptación

- [ ] La tarea de demostración de desarrollo (leer archivo, proponer parche, aprobar) funciona de punta a punta desde el CLI.
- [ ] Respuestas mal formadas del modelo disparan una corrección acotada y luego pausa.
- [ ] El adaptador queda detrás de una interfaz común para sumar una API oficial después sin tocar el bucle.

## Notas

- El adaptador implementa `model.Model` (`engine/internal/model/model.go`): recibe `Request{System, Messages, Tools}` y devuelve `Response.Turn` (function calling nativo) o `Response.Text`. Los mensajes `RoleTool` traen `Results` tipados.
- La corrección acotada y la pausa ya las hace el bucle (TASK-005, `max_contract_retries`); el adaptador solo traduce. Un error de transporte devuelto por `Next` pausa la ejecución (`model_error`) y es reanudable.
- El CLI hoy exige `--script`; añadir un flag `--model ollama:<nombre>` que construya el adaptador en `cmd/agentd`.

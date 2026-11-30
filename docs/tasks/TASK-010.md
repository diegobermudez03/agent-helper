# TASK-010: Adaptador manual de texto

- Estado: Hecha
- Fase: F1
- Depende de: TASK-005
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Adaptador donde el usuario copia el prompt al chat web que elija y pega la respuesta; el motor la valida contra el contrato. Sirve para validar formatos con chats web sin automatizar el sitio.

## Criterios de aceptación

- [x] Prompt de sistema que enseña el contrato y las herramientas base.
- [x] Respuesta pegada inválida produce un mensaje de corrección para copiar de vuelta.

## Evidencia

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .` verde.
- `internal/model/manual_test.go`: el primer prompt lleva el prompt de sistema (contrato y herramientas) y el objetivo; los siguientes solo traen lo nuevo (resultados o corrección); el error del intercambio llega al bucle.
- `cmd/agentd/main_test.go` `TestManualModelCorrectsPastedReply` (punta a punta por el CLI con `--model manual`): una respuesta pegada sin JSON produce el prompt siguiente con "Your last reply did not follow the protocol: reply contains no JSON object" para copiarlo de vuelta; luego una respuesta con prosa y cerca ```json se acepta, se lee el archivo, se aplica el parche aprobado y la ejecución termina. `TestManualModelWithoutReplyPauses`: sin respuesta pegada la ejecución queda en pausa (`model_error`) y sale con código 3 sugiriendo `agentd resume ... --model manual`.

## Notas

- Adaptador: `engine/internal/model/manual.go`. `Manual` no tiene estado; delega en una interfaz `Exchange` (`Ask(ctx, prompt) → respuesta pegada`). El CLI la implementa con la terminal: imprime el prompt entre marcadores y lee la respuesta hasta una línea `END` (el texto pegado puede traer líneas en blanco).
- La validación, la corrección acotada (`max_contract_retries`) y la pausa son del bucle (TASK-005); el adaptador solo arma el prompt y devuelve el texto. `ParseText` ya tolera prosa y cercas de Markdown alrededor del JSON, útil con chats web.
- Los prompts posteriores al primero asumen el mismo chat web (ya guarda la conversación). Si se reanuda tras un reinicio, hay que seguir en ese chat; no hay "prompt completo" para un chat nuevo todavía.
- Fuera de alcance: exponerlo en la app (proveedor `manual` en `providers.list` y un cuadro para pegar). Haría falta un estado de ejecución "esperando respuesta pegada" en la API; se plantea cuando la investigación de TASK-011 diga si vale la pena.

# TASK-051: Protocolo v3, estado de ejecución explícito y herramientas unificadas

- Estado: Hecha (2026-12-06)
- Fase: F3-P
- Depende de: TASK-050
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Quitar las ambigüedades que hicieron fallar llamadas en la beta: un comando buscó `fixture/fixture` porque la terminal y las herramientas de archivos parten de carpetas distintas, y `status: ok` llegó con código de salida 1 y con tiempo agotado. ADR-0039.

## Alcance

- **Terminal sin estado**: cada `run_command` arranca en la carpeta del proyecto salvo que pase `cwd` (relativa a la carpeta del proyecto, absoluta o `~/…`). Se retira "la carpeta donde termina uno es donde empieza el siguiente". El traspaso deja de anunciar la carpeta de la terminal.
- **Resultado estructurado** de `run_command`: `exit_code`, `timed_out`, `duration_ms`, `cwd` resuelta y `output_id` como campos; `status` describe la llamada (`ok`, `error`, `denied`) y nada más. El panel muestra el código de salida.
- **Recorte**: el aviso de que un resultado se cortó y cómo leer el resto va en un campo propio (`more: {id, offset}`), nunca dentro del texto cortado.
- **Una herramienta para leer más**: `read_more {id, offset|start_line, …}` reemplaza a `read_output` y `read_command_output`.
- **Una herramienta para leer archivos**: `read_files {files:[{path, start_line?, end_line?}]}`; `read_file` queda como alias aceptado un tiempo y sale de las instrucciones.
- **Rechazo con motivo**: en la tarjeta de aprobación, "Rechazar" admite una línea opcional que llega a la IA en el resultado (`denied`, `reason`). API: `runs.decide {reason}`.
- Windows: nada de esto usa rutas ni shell fijas; TASK-043 porta ya este diseño.

## Criterios de aceptación

- [x] `cd engine && go test -race -count=1 -timeout 120s ./internal/command/ ./internal/run/` en verde, sin `sleep` huérfanos.
- [x] Prueba: dos comandos seguidos, el primero con `cd sub`, y el segundo corre en la carpeta del proyecto.
- [x] Prueba: comando con código 1 y comando con tiempo agotado devuelven `status: ok` con `exit_code: 1` y `timed_out: true` respectivamente, y la tarjeta del panel los distingue.
- [x] Prueba: `read_files` con rangos distintos por archivo; `read_more` lee un resultado recortado y una salida de comando.
- [x] E2E: rechazar con motivo y ver que el mensaje siguiente al chat lo lleva (`E2E_ONLY=commands` ampliado).
- [x] Guiones del sitio de pruebas y `chatSim` actualizados.

## Evidencia

Hecho (ADR-0018, sección "Protocolo v3: estado explícito y herramientas unificadas"; extensión 0.25.0; sin migración ni cambio de `ipc.ProtocolVersion`):

- **Terminal sin estado**: `command.Runner.Prepare(args)` resuelve `cwd` contra la carpeta del proyecto; sin `cwd`, cada comando empieza ahí. Fuera el `trap` que guardaba la carpeta final, `Plan.EndDir`, `api.Command.end_dir` y la línea del traspaso "The terminal is in…".
- **Resultado estructurado**: `exit_code` (-1 si lo mató una señal), `timed_out`, `duration_ms`, `cwd` y `output_id` son campos de `protocol.ToolResult` (`tools.Output.Command`, `ToolResult.SetCommand`), antes de `output`. `status` describe la llamada. El texto es solo la salida. El panel ya distinguía código y tiempo agotado en los pasos ("terminó con código 3", "se pasó del tiempo y se detuvo"); `api.Command` suma `duration_ms`. El traspaso resume cada comando con su `exit_code` o "timed out".
- **Recorte en `more`**: `tools.Output.More` / `ToolResult.More` son los argumentos de `read_more`: `{id, offset}` (`fitResults` al recortar para el chat y cada parte de `read_more`), `{id, start_line}` (líneas omitidas de un comando y lectura de su salida) y `{path, start_line}` (archivo leído hasta su tope; además la cabecera de cada archivo dice "more from start_line N"). La última parte devuelve el `more` original.
- **`read_more`** (registrada por el runner) lee resultados guardados por bytes, salidas de comandos por líneas y archivos con `read_files`. **`read_files {files:[{path, start_line?, end_line?}]}`** es la única lectura de archivos.
- **Alias ocultos** (`tools.Definition.Hidden`): `read_file`, `read_output` y `read_command_output` se aceptan pero no salen en instrucciones, tarjeta, `help` ni en la lista de un error. `classOf`/`sideEffects` usan `Registry.Get`.
- **Rechazo con motivo**: `runs.decide {reason}` → `Runner.Decide(…, reason)`; el resultado `denied` lleva `reason` (una línea, hasta 500 caracteres). En el panel, el primer clic en "Rechazar" muestra "Motivo para la IA (opcional)" y el segundo (o Enter) rechaza; el motivo se conserva si el panel redibuja la tarjeta y sale en los pasos ("rechazado (motivo: …)"). Las instrucciones dicen que la IA siga el motivo.
- **Instrucciones**: ejemplo de `read_files` con rangos, `run_command` "cada comando empieza en la carpeta de trabajo (o su cwd); status ok solo dice que corrió", "un resultado cortado trae more: llama a read_more con él". Primer mensaje: 9591 bytes (+10 sobre TASK-050); tarjeta ~542 bytes (13 herramientas).
- **Guiones**: `testsite/scripts/*.json` y `scripts/bench-scripts.mjs` usan `read_files {files}`; `command.json` prueba la carpeta del proyecto, un rechazo con motivo, un código 3 y un tiempo agotado. Las pruebas con `chatSim` usan el formato nuevo.
- **Consola de escritorio**: bindings regenerados y etiquetas de `read_files` y `read_more`.

Comandos y resultados (2026-12-06):

- `cd engine && go test -race -count=1 -timeout 600s ./... && go vet ./... && gofmt -l .`: todo en verde, sin archivos sin formato; `pgrep -f 'sleep 300'` vacío.
- `go test -race -count=1 -timeout 120s ./internal/command/ ./internal/run/`: `TestEveryCommandStartsInTheProjectFolder` y `TestCommandNeedsApprovalAndStartsInProjectFolder` (el `cd sub` del primero no pasa al segundo, que corre en `.`; rechazo con motivo que llega como `reason`), `TestCommandExitCodeAndTimeout` (`status ok` con `exit_code 1`; `status ok` con `timed_out true`), `TestReadMoreCommandOutputAndFile` (líneas omitidas de un comando, seguir un archivo, alias), `TestLargeResultArrivesInParts` (un resultado de 17 KB por partes con `read_more`, sin avisos en el texto), `TestDoneListShowsExitCodeAndReason`.
- `go test -race ./internal/workspace/ -run ReadFiles`: `TestReadFilesRanges` (tres intervalos distintos, `more` del archivo a medias).
- `go test -race ./internal/service/ -run FirstMessageSize`: 9591 bytes.
- `cd desktop && go test -race .` y `cd frontend && pnpm exec tsc --noEmit`: en verde.
- `node scripts/testsite-e2e.mjs`: en verde.
- `E2E_ONLY=commands node scripts/extension-e2e.mjs`: el segundo comando corre en la carpeta del proyecto; Rechazar pide el motivo, el primer clic no rechaza, el mensaje siguiente lleva `"status":"denied"` y `"reason":"mejor en la carpeta docs"`; `ls salida.txt; exit 3` y `sleep 30` con 1 s llegan como `"status":"ok","exit_code":3` y `"status":"ok","timed_out":true`; los pasos muestran ejecutado, rechazado con motivo, código 3 y tiempo agotado.
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`): 1099 comprobaciones en verde. Se ajustaron los escenarios que rechazaban con un clic (`effects`, `injection`: ahora `reject(q)`, dos clics), las comprobaciones que nombraban `read_file` y el destino de `read_files` en los pasos y el historial del panel. Captura `11b-rechazo-con-motivo` revisada.

## Notas

- Cambiar nombres de herramientas cambia las instrucciones (ADR-0018): entra junto con TASK-049 y TASK-050 en la misma versión v3 para que un chat abierto cambie una sola vez.

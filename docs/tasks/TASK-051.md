# TASK-051: Protocolo v3, estado de ejecución explícito y herramientas unificadas

- Estado: Pendiente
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

- [ ] `cd engine && go test -race -count=1 -timeout 120s ./internal/command/ ./internal/run/` en verde, sin `sleep` huérfanos.
- [ ] Prueba: dos comandos seguidos, el primero con `cd sub`, y el segundo corre en la carpeta del proyecto.
- [ ] Prueba: comando con código 1 y comando con tiempo agotado devuelven `status: ok` con `exit_code: 1` y `timed_out: true` respectivamente, y la tarjeta del panel los distingue.
- [ ] Prueba: `read_files` con rangos distintos por archivo; `read_more` lee un resultado recortado y una salida de comando.
- [ ] E2E: rechazar con motivo y ver que el mensaje siguiente al chat lo lleva (`E2E_ONLY=commands` ampliado).
- [ ] Guiones del sitio de pruebas y `chatSim` actualizados.

## Evidencia

## Notas

- Cambiar nombres de herramientas cambia las instrucciones (ADR-0018): entra junto con TASK-049 y TASK-050 en la misma versión v3 para que un chat abierto cambie una sola vez.

# TASK-027: Modos de permisos (Preguntar, Aceptar cambios, Sin preguntar)

- Estado: Hecha
- Fase: F2
- Depende de: 026
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

El usuario elige por proyecto qué acciones se aprueban: Preguntar (por defecto), Aceptar cambios de archivos o Sin preguntar (ADR-0021). Junto con el envío automático (TASK-021) permite trabajar sin intervención.

## Alcance

- Clase por acción en el motor: lectura, cambio de archivos, comando, red, MCP.
- `permission_mode` del proyecto (migración del store), `projects.update` y la decisión en el motor.
- Panel: selector del modo, aviso de riesgo y confirmación para "Sin preguntar"; el aviso queda visible mientras está activo.

## Criterios de aceptación

- [x] Pruebas del motor de la tabla de ADR-0021 (cada clase en cada modo) y de la migración desde una base anterior con datos.
- [x] E2E: en "Sin preguntar" con envío automático, una tarea con cambio de archivo y comando termina sin ningún clic; en "Preguntar", ambos piden aprobación.

## Evidencia

2026-12-02:

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .`: todo en verde; `pgrep -f 'sleep 300'` vacío después.
  - `internal/run/permission_test.go`: `TestNeedsApprovalTable` (lectura, cambio de archivos, comando, red, MCP y clase desconocida en Preguntar, Aceptar cambios, Sin preguntar y modos desconocidos); `TestToolClasses` (clase de cada herramienta del motor); `TestPermissionModes` (parche + comando: en Preguntar ambos esperan; en Aceptar cambios solo el comando; en Sin preguntar termina sin `awaiting_approval`, con plan guardado y `AutoApproved`); `TestPermissionModeChangesMidRun` (lo que espera sigue esperando, lo siguiente usa el modo nuevo); cortes con aprobación automática: comando → indeterminado con su plan, parche → se reconcilia y se aplica. Mutación (forzar siempre aprobación) hace fallar cuatro de ellas.
  - `internal/store/migrate_test.go`: `TestMigrationFromV5AddsPermissionMode` (base del esquema 5 con proyecto, chat, ejecución y una acción esperando: proyecto en `ask` con memoria y carpeta intactas, acción sin marca y aún esperando, `CHECK` rechaza modos desconocidos, proyecto nuevo en `ask`).
  - `internal/service/permission_test.go`: `projects.update {permission_mode}` (inválido → `invalid`), `projects.list` lo muestra, en `no_ask` la tarea termina sola con `auto_approved` en ambas acciones; de vuelta en `ask`, espera.
- `E2E_ONLY=permissions node scripts/extension-e2e.mjs`: en verde. Con envío automático: Preguntar pide aprobar el cambio y luego el comando (nada se escribe ni se envía antes); Aceptar cambios solo pide el comando y los pasos dicen "aplicado sin preguntar"; Sin preguntar pide confirmar el aviso (un clic de script no lo activa y el motor sigue en el modo anterior), deja el aviso visible y la tarea termina sin ningún clic ni fase de aprobación, con dos envíos de la extensión y ambas acciones `auto_approved`. `kill -9` del motor con un comando en marcha: el host lo relanza, el panel muestra "¿Se ejecutó el comando?" con el comando y la carpeta, un clic de script no responde, "No se hizo" llega a la IA y la tarea termina. Capturas revisadas.
- `node scripts/extension-e2e.mjs` completo: 361 comprobaciones en verde, sin fallos (las secciones anteriores siguen pasando).
- Desde `desktop/`: `go test -race .` y `pnpm exec tsc --noEmit` en verde tras regenerar los bindings (mock con `permission_mode`).
- Detalles de implementación en ADR-0021 ("Notas de implementación (TASK-027)"). Extensión 0.5.0.

## Notas

- No confundir con el modo de envío (ADR-0020), que vive en la extensión y es por sitio.
- De TASK-026: el panel aún no resuelve acciones indeterminadas (`runs.resolve`); con `run_command` ya pueden aparecer tras una muerte brusca del motor. Añadir la tarjeta "¿Se ejecutó?" en el panel (hoy remite a la consola de desarrollo).
- El plan de un comando está en `actions.proposal` (`run.CommandPlanOf`); la decisión automática debe dejar el mismo plan guardado antes de ejecutar (write-ahead), igual que la aprobación manual.

# TASK-027: Modos de permisos (Preguntar, Aceptar cambios, Sin preguntar)

- Estado: Pendiente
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

- [ ] Pruebas del motor de la tabla de ADR-0021 (cada clase en cada modo) y de la migración desde una base anterior con datos.
- [ ] E2E: en "Sin preguntar" con envío automático, una tarea con cambio de archivo y comando termina sin ningún clic; en "Preguntar", ambos piden aprobación.

## Evidencia

## Notas

- No confundir con el modo de envío (ADR-0020), que vive en la extensión y es por sitio.

# TASK-008: Spike Wails v3 en macOS e IPC con el motor

- Estado: Pendiente
- Fase: F1
- Depende de: TASK-002
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Validar que Wails v3 compila y empaqueta en esta Mac con React + TypeScript, y que la app lanza `agentd` y le habla por un socket Unix restringido al usuario con protocolo versionado.

## Criterios de aceptación

- [ ] `.app` de desarrollo arranca y muestra la versión del motor obtenida por IPC.
- [ ] Socket con permisos 0600 en un directorio del usuario; un segundo motor no arranca si ya hay uno.
- [ ] Estado de Wails v3 (alpha/beta) y riesgos anotados en un ADR.

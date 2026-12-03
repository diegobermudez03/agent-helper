# TASK-041: Actualizaciones del motor y la extensión, e informe para soporte

- Estado: Hecha (macOS; Windows en TASK-043 y TASK-044)
- Fase: F3 (antes de TASK-017)
- Depende de: —
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

1. Que nunca quede corriendo un motor viejo tras actualizar (le pasó a Juan Diego el 2026-12-02: el motor arrancó 23 s antes de que se copiara el binario nuevo, y el host lo reutilizó porque el protocolo coincidía).
2. Que una persona de la beta pueda mandar un informe útil sin telemetría (ADR-0003).

## Alcance

- El host compara la **versión** del motor que corre con la del binario instalado (no solo el protocolo) y, si es más nueva y no hay una tarea en marcha, lo reinicia; con una tarea en marcha, lo hace al terminar. `register-host.sh` y el instalador cierran el motor al final.
- La extensión muestra su versión y la del motor, y avisa si no son compatibles o si hay una versión nueva del kit (sin servidor propio: comparar con lo instalado en el equipo).
- Panel → Ayuda → "Copiar informe para soporte": versiones, sistema, estado del motor y del entorno, últimos errores del registro y diagnóstico de la página; sin texto de conversaciones, contenido de archivos, rutas personales ni secretos (revisado con una lista de exclusión y pruebas).
- macOS y Windows.

## Criterios de aceptación

- [x] Prueba del host: motor viejo vivo + binario nuevo → se reinicia en el siguiente contacto sin tarea en marcha; con tarea, espera.
- [x] Prueba del informe: no contiene rutas de la carpeta personal, texto de mensajes ni valores de secretos.
- [x] E2E: el informe se copia desde el panel.

## Evidencia

Decisiones en ADR-0030. Extensión 0.14.0.

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo en verde (2026-12-03).
- `go test -race -count=1 -run RestartsOutdated ./cmd/agentd-host/` (binarios reales, ~15 s): motor 1.0.0 vivo, se instala 1.0.1 → el siguiente host lo cierra y lanza 1.0.1 (`restarted`); con una tarea esperando al chat se instala 1.0.2 → el motor sigue (`update_pending`, también tras 6 s), al cancelar la tarea se cierra solo y `host.info` devuelve 1.0.2 con la tarea en la base. `engine.shutdown` desde Chrome → `not_allowed`.
- `go test -race -run 'Shutdown|SupportReport' ./internal/service/` y `./internal/support/`: cierre inmediato, diferido (una sola espera, se cierra al terminar), tarea olvidada que no frena, motor sin `Shutdown`; informe con registros que llevan una ruta de la carpeta personal, el pedido de la tarea, la respuesta de la IA citada, el nombre, la variable y el secreto de un conector → ninguno aparece; quedan `<ruta>`, `<texto>`, `<conector>`, `<secreto>` y el error.
- `E2E_ONLY=support node scripts/extension-e2e.mjs`: 32 comprobaciones en verde. Ayuda muestra "Extensión 0.14.0 · motor 0.1.0-dev+…" sin aviso; el informe se copia al portapapeles (leído de vuelta) y trae versiones, esquema, ejecuciones, diagnóstico de la página y errores de `agentd.log` y `agentd-host.log`, sin el pedido, la carpeta personal, la carpeta del proyecto ni su nombre.
- `node scripts/host-e2e.mjs` y `node scripts/kit-e2e.mjs` en verde: el saludo trae `installed` y `extension`; el kit instala, reinstala (cierra el motor viejo) y desinstala.
- `cd desktop && go test -race .` en verde.
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`, ~10 min): 683 comprobaciones en verde. Un intento aislado de `E2E_ONLY=support` falló antes de empezar ("chrome is not defined" al evaluar en el service worker recién cargado) y pasó al repetirlo: es del arranque de la prueba, no de esta tarea.

## Notas

- Windows: la versión del sistema en el informe (TASK-043) y la prueba del reinicio, `register-host.ps1` y el reemplazo de binarios en uso (TASK-044).
- El aviso "Hay una versión nueva de la extensión" se comprobó solo en la lógica (comparación de versiones) y en el caso sin aviso: la E2E no puede tener una extensión distinta de la que registra. Se verá en real en la próxima actualización después de la 0.14.0 (la 0.13.0 no lo tiene).

# TASK-041: Actualizaciones del motor y la extensión, e informe para soporte

- Estado: Pendiente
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

- [ ] Prueba del host: motor viejo vivo + binario nuevo → se reinicia en el siguiente contacto sin tarea en marcha; con tarea, espera.
- [ ] Prueba del informe: no contiene rutas de la carpeta personal, texto de mensajes ni valores de secretos.
- [ ] E2E: el informe se copia desde el panel.

## Evidencia

## Notas

# TASK-076: Motor: prueba gratuita local y estado de la licencia

- Estado: Pendiente
- Fase: F4-L
- Depende de: — (no necesita Polar; mejor tras TASK-072 para los mensajes)
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0046, puntos 1, 2, 6 y 7: el motor lleva la prueba de 14 días y aplica la restricción al vencer, sin red ni cuentas.

## Alcance

- Migración del store con el inicio de la prueba y el estado de la licencia (en `settings` o tabla propia). Prueba de migración desde el esquema anterior con datos (aprendizaje del 2026-11-29).
- La prueba empieza en el primer `hello` de la extensión que llega por el host (con el origen de la extensión). No la empiezan las pruebas, ni la comprobación del instalador, ni la consola de desarrollo.
- `license.status` en `engine/api`, solo desde el panel (el service worker lo rechaza desde otros contextos).
- `runs.start` responde `license_required` con la prueba vencida y sin licencia. Una tarea empezada antes sigue hasta terminar. Las operaciones del punto 6 de ADR-0046 siguen respondiendo.
- Modos `enforce` y `off`: la versión publicada los fija al compilar (TASK-080); `agentd serve --license enforce|off` y `AGENTD_LICENSE` para pruebas; los motores de prueba y `register-host.sh` quedan en `off`. Reloj inyectable en el servicio para probar el vencimiento.
- El informe para soporte dice el estado de la licencia (nunca la clave).
- Panel, lo mínimo: si `runs.start` devuelve `license_required`, un mensaje claro con su texto en los catálogos (ADR-0048). La interfaz completa es TASK-078.
- Bindings de Wails si cambian los tipos de `engine/api` (aprendizaje).

## Criterios de aceptación

- [ ] Pruebas de `store` y `service`: la prueba empieza en el primer saludo de la extensión y no antes; sobrevive a reiniciar el motor; vence a los 14 días con el reloj falso; después, `runs.start` rechaza, una tarea empezada antes termina y las operaciones permitidas responden.
- [ ] En modo `off` nada se restringe.
- [ ] E2E `E2E_ONLY=license`: con la prueba vencida (reloj falso), el panel lo dice y no se envía nada al chat.
- [ ] `CLAUDE.md`: comando de verificación y aprendizaje.

## Evidencia

## Notas

- Nada de defensas contra cambiar el reloj o borrar la base (ADR-0045, punto 6).
- La carpeta de datos que conservan los instaladores es la del motor: no guardar el estado de la prueba en otro sitio.

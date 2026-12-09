# TASK-076: Motor: prueba gratuita local y estado de la licencia

- Estado: Hecha (2026-12-09)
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

- [x] Pruebas de `store` y `service`: la prueba empieza en el primer saludo de la extensión y no antes; sobrevive a reiniciar el motor; vence a los 14 días con el reloj falso; después, `runs.start` rechaza, una tarea empezada antes termina y las operaciones permitidas responden.
- [x] En modo `off` nada se restringe.
- [x] E2E `E2E_ONLY=license`: con la prueba vencida (reloj falso), el panel lo dice y no se envía nada al chat.
- [x] `CLAUDE.md`: comando de verificación y aprendizaje.

## Evidencia

- Motor: `internal/service/license.go` (estado, reloj inyectable `Config.Now`, `Config.License`), `ipc.ServerConfig.OnHello`, ajustes en `store/settings.go` (sin migración: la prueba y la activación viven en `settings`), `license.status` y `api.CodeLicenseRequired`. `agentd serve --license enforce|off` y `AGENTD_LICENSE`; `service.DefaultLicenseMode` (`off`) es lo que la compilación publicada cambiará en TASK-080.
- `cd engine && go test -race -count=1 ./...` en verde (incluye `internal/service` 44 s, `internal/store`, `ipc`); `go vet ./...` y `GOOS=windows go vet ./...` en verde; `gofmt -l .` vacío.
- Pruebas nuevas (`internal/service/license_test.go`, `ipc.TestOnHelloGetsAcceptedClients`): la prueba empieza con el primer saludo de la extensión y no con otro cliente, no se reinicia con otro saludo, sobrevive a reiniciar el motor, vence a los 14 días exactos con el reloj falso, después `runs.start` responde `license_required` (con y sin chat, sin dejar un chat creado), una tarea empezada antes termina y chats, runs, settings, informe y deshacer siguen respondiendo, el modo `off` no restringe nada, la primera tarea nunca se rechaza, una licencia activa no vence, y el informe dice el estado sin la clave.
- Extensión 0.41.0: `license.status` en el service worker (solo panel), mensaje `err_license_required` en los cuatro catálogos (834 claves, `i18n-check.mjs` sin problemas), línea `License:` en el informe copiado.
- Chrome real: `E2E_ONLY=license node scripts/extension-e2e.mjs` en verde (11 comprobaciones): el primer saludo empezó la prueba, con la prueba vencida el panel dice que terminó, el mensaje queda en el cuadro, no se abre tarea y no se envió nada al chat. Captura `90-licencia-vencida` revisada.
- Falta: la interfaz completa de licencia (TASK-078) y la activación con Polar (TASK-077). La prueba E2E de "una tarea empezada antes sigue" solo está en Go.

## Notas

- Nada de defensas contra cambiar el reloj o borrar la base (ADR-0045, punto 6).
- La carpeta de datos que conservan los instaladores es la del motor: no guardar el estado de la prueba en otro sitio.

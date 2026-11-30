# TASK-012: Motor de fondo y puente de Native Messaging

- Estado: Hecha (2026-11-29)
- Fase: F2
- Depende de: TASK-008
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que la extensión de Chrome hable con el motor: un host de Native Messaging pequeño que traduce los mensajes de Chrome (JSON con prefijo de longitud por stdin/stdout) al socket del motor (ADR-0007), y que lanza `agentd serve` si no corre. El motor queda sin ventana (ADR-0011).

## Alcance

- Binario del host (Go, en `engine/cmd/` o propio) que reutiliza `engine/ipc` y la lógica de lanzamiento de `desktop/internal/enginelink` (moverla a un paquete compartido si conviene).
- Manifiesto de Native Messaging con `allowed_origins` restringido al id de la extensión; script de desarrollo que lo registra en `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/`.
- Versión de protocolo y emparejamiento: solo la extensión registrada puede hablar con el host (el manifiesto lo impone); el motor sigue verificando UID.
- Límite de mensaje de Chrome (1 MB del host a Chrome) respetado.

## Criterios de aceptación

- [x] Una extensión de prueba mínima envía `hello` y `ping` al motor a través del host y recibe respuesta.
- [x] Si el motor no corre, el host lo lanza; si corre con otro protocolo, error claro.
- [x] Pruebas del host con stdin/stdout simulados (prefijo de longitud, mensajes grandes, cierre de Chrome).

## Evidencia

- `cd engine && go test -race -count=1 ./...` en verde, y también `go vet ./...` y `gofmt -l .` (sin salida). Pruebas nuevas:
  - `internal/nmhost`: framing en orden nativo; corte a mitad de cabecera o de cuerpo; un mensaje demasiado grande se descarta y el siguiente se lee; un prefijo mayor de 64 MiB es un flujo corrupto; nunca se escribe más de 1 MB a Chrome.
  - Host contra el servidor `ipc` real: `hello` obligatorio; reenvío de métodos y errores; `protocol_mismatch` de la extensión y de un motor con otra versión ("quit that engine"); `engine_unavailable` sin binario; reconexión tras reiniciar el motor; petición de más de 1 MiB → `message_too_large` id 0 y el puerto sigue; respuesta de más de 1 MB → `message_too_large`; cierre de stdin → salida limpia; corte a mitad de mensaje → error.
  - `cmd/agentd-host`: con los binarios reales juntos, el primer host lanza `agentd` (`launched: true`), reenvía `ping` y `providers.list`, sale al cerrar stdin y el motor sigue vivo. Un segundo host lo reutiliza (mismo pid). El registro con el origen queda en `<dir>/agentd-host.log` (0600).
- `node scripts/host-e2e.mjs` en Chrome 158 headless con perfil, binarios y motor en `/tmp`: la extensión `extension/host-test` (id fijo `pjblliehkdopjgodmphmpkmchkofknmd`) hace `hello` y `ping` por el host y recibe `{protocol:1, engine, pid, host, launched:true}` y `{}`. Un segundo puerto obtiene el mismo pid con `launched:false`. Resultado: `host e2e: passed`, sin procesos `agentd` sueltos.
- App, desde `desktop/`: `go test -race .` y `pnpm exec tsc --noEmit` en verde tras mover `enginelink` y regenerar las bindings.

## Notas

- `enginelink` se movió a `engine/enginelink` (público), compartido por la consola y el host. Diseño completo en ADR-0013.
- Hallazgo: Chrome no puede ejecutar el host dentro de `~/Documents` (TCC). Por eso `register-host.sh` compila en `~/Library/Application Support/agent-helper-dev/bin`. El instalador de F3 debe tenerlo en cuenta.
- Para TASK-015: `chrome.runtime.connectNative('io.github.diegobermudez03.agent_helper')`, primer mensaje `hello {protocol: 1, client}`, luego los métodos de `engine/api` tal cual. Un mensaje por petición; el host responde en orden. Tras `engine_unavailable`, reintentar la petición si es idempotente (el host reconecta solo). El id de la extensión real se autoriza con `scripts/register-host.sh --extension-id <id>`.
- Prueba manual opcional en el Chrome de Juan Diego: `scripts/register-host.sh`, cargar `extension/host-test` desempaquetada y pulsar su icono (insignia OK). Usará el motor y la base por defecto.

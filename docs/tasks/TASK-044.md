# TASK-044: Windows, canal del motor, host de Chrome, diálogos y llavero

- Estado: Pendiente
- Fase: F4-W (equipo Windows; ADR-0049)
- Depende de: TASK-043
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0027: que la extensión hable con el motor en Windows como en macOS.

> **Cambio 2026-12-07 (ADR-0047, ADR-0046):** el registro en HKCU para el público lo hace el instalador de Inno Setup (TASK-046); aquí queda `register-host.ps1` para desarrollo. El llavero de Windows guarda también la clave de la licencia (ADR-0046). `host.open_path` (TASK-064), si ya existe, se porta aquí.

## Alcance

- Canal del motor (`engine/ipc`): named pipe con ACL solo para el usuario, o socket Unix de Windows en una carpeta con ACL propia; instancia única (bloqueo) y comprobación del cliente (hoy `peer_darwin.go`). Decidir en el ADR (ADR-0007 y ADR-0013 lo dejaban para Windows).
- Host de Native Messaging: registro en `HKCU\Software\Google\Chrome\NativeMessagingHosts\<nombre>` con el manifiesto; binario `.exe` fuera de carpetas sincronizadas; stdin/stdout binarios.
- Diálogos de carpetas y archivos (`host.pick_folder` y el de TASK-037): diálogo nativo de Windows (IFileOpenDialog), sin consola visible; `AGENT_HELPER_PICKER` sigue sirviendo en pruebas.
- Llavero (`internal/keyring`): Administrador de credenciales de Windows (CredWrite/CredRead/CredDelete), con la misma regla de nombres y de "solo escribir".
- `scripts/register-host.ps1` (equivalente de `register-host.sh`, con `--profile`, `--engine-dir`, `--bin-dir`, `--extension-id`, `--picker`). Como el de macOS (TASK-041, ADR-0030): versión distinta en cada compilación (`-X …/version.Engine=0.1.0-dev+<commit>.<fecha>` y `version.Extension` del manifiesto), binarios compilados aparte y movidos al final, y cierre del motor de esos binarios al terminar (en Windows no hay SIGTERM: un `agentd stop --dir` o el propio `engine.shutdown` por el canal).
- Reinicio del motor por versión (TASK-041): `TestHostRestartsOutdatedEngine` (`cmd/agentd-host`) en verde en Windows. Ojo: en Windows no se puede reemplazar un `.exe` en uso con `rename` como en macOS; el instalador y la prueba deben copiar a otro nombre y mover cuando el motor viejo ya no lo tenga abierto, o versionar la carpeta de binarios.

## Criterios de aceptación

- [ ] Pruebas de `ipc`, `nmhost`, `agentd-host`, `enginelink` y `keyring` en verde en Windows (el llavero de prueba no toca el real).
- [ ] Prueba del host en Chrome real en Windows (equivalente de `node scripts/host-e2e.mjs`).
- [ ] ADR.

## Evidencia

## Notas

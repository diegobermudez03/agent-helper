# TASK-044: Windows, canal del motor, host de Chrome, diálogos y llavero

- Estado: Pendiente
- Fase: F3-W (equipo Windows)
- Depende de: TASK-043
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0027: que la extensión hable con el motor en Windows como en macOS.

## Alcance

- Canal del motor (`engine/ipc`): named pipe con ACL solo para el usuario, o socket Unix de Windows en una carpeta con ACL propia; instancia única (bloqueo) y comprobación del cliente (hoy `peer_darwin.go`). Decidir en el ADR (ADR-0007 y ADR-0013 lo dejaban para Windows).
- Host de Native Messaging: registro en `HKCU\Software\Google\Chrome\NativeMessagingHosts\<nombre>` con el manifiesto; binario `.exe` fuera de carpetas sincronizadas; stdin/stdout binarios.
- Diálogos de carpetas y archivos (`host.pick_folder` y el de TASK-037): diálogo nativo de Windows (IFileOpenDialog), sin consola visible; `AGENT_HELPER_PICKER` sigue sirviendo en pruebas.
- Llavero (`internal/keyring`): Administrador de credenciales de Windows (CredWrite/CredRead/CredDelete), con la misma regla de nombres y de "solo escribir".
- `scripts/register-host.ps1` (equivalente de `register-host.sh`, con `--profile`, `--engine-dir`, `--bin-dir`, `--extension-id`, `--picker`).

## Criterios de aceptación

- [ ] Pruebas de `ipc`, `nmhost`, `agentd-host`, `enginelink` y `keyring` en verde en Windows (el llavero de prueba no toca el real).
- [ ] Prueba del host en Chrome real en Windows (equivalente de `node scripts/host-e2e.mjs`).
- [ ] ADR.

## Evidencia

## Notas

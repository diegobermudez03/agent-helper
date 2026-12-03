# TASK-046: Windows, kit de prueba e instalador

- Estado: Pendiente
- Fase: F3-W (equipo Windows)
- Depende de: TASK-045
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que una persona con Windows instale la versión de prueba como hoy se hace en macOS (TASK-017 incluye personas con Windows).

## Alcance

- `scripts/build-tester-kit` genera también el kit de Windows (amd64 y arm64): binarios, extensión, `kit/practica`, `instalar.ps1`/`desinstalar.ps1` (o `.cmd` que los lance), LEEME para Windows.
- Instalación por usuario (sin administrador): binarios en `%LOCALAPPDATA%`, registro del host en HKCU, entorno incluido (TASK-031).
- Archivos descargados de internet (Mark of the Web) y SmartScreen sin firma Authenticode: documentar el aviso y quitarlo con `Unblock-File` donde corresponda; la firma es la decisión D7.
- Prueba de instalación limpia sin tocar el equipo real (usuario de prueba o `USERPROFILE`/`LOCALAPPDATA` falsos), equivalente a `kit-e2e.mjs`.
- `uv.exe` y `uvx.exe` en el kit (amd64 y arm64; versión y hashes en `kit/uv-release.txt`, falta la variante de Windows de `scripts/fetch-uv.sh`), licencias en `licencias/`, y el desinstalador borra `<datos>\pyenv`.
- Criterios pendientes de Windows de TASK-031 y TASK-038. De TASK-038 (ADR-0028): `delete_path` manda a la Papelera de reciclaje (`internal/trash/trash_windows.go`, `SHFileOperationW` con `FOF_ALLOWUNDO`, escrito sin probar), deshacer restaura desde la copia del motor, y una carpeta con enlaces simbólicos sin permiso para crearlos se borra sin copia ("no se puede") en vez de fallar. Probar con `AGENTD_TEST_REAL_TRASH=1 go test -run RealTrash ./internal/trash/` y `E2E_ONLY=undo`.

## Criterios de aceptación

- [ ] `kit-e2e` de Windows en verde.
- [ ] Instalación y desinstalación limpias en un Windows real (Juan Diego).

## Evidencia

## Notas

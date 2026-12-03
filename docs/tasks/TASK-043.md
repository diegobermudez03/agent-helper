# TASK-043: Windows, núcleo del motor

- Estado: Pendiente
- Fase: F3-W (se ejecuta en un equipo Windows)
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio (seguridad de rutas y procesos)

## Objetivo

ADR-0027: que el motor compile, pase sus pruebas y sea seguro en Windows. Es la primera tarea de la sesión en Windows. Hoy `GOOS=windows go build ./...` falla (`enginelink` usa `Setsid`) y varias pruebas usan `syscall.Kill`, `/bin/sh` o `/tmp`.

## Alcance

- Compilar y `go vet` en Windows (amd64 y arm64): `enginelink` (proceso del motor separado de Chrome: `CREATE_NEW_PROCESS_GROUP`/`DETACHED_PROCESS`), pruebas portables.
- Árbol de procesos con Job Objects (`internal/command`, `internal/mcp`): cancelar o vencer un comando mata a todos sus hijos; interrupción suave con `CTRL_BREAK_EVENT` antes de matar.
- `run_command` con PowerShell (decidir `pwsh` si existe o `powershell.exe`, perfil o `-NoProfile`, salida en UTF-8) y con el `PATH` del usuario; el texto de la herramienta y la descripción del equipo (TASK-042) dicen qué shell es.
- Rutas y seguridad (`internal/workspace`): mayúsculas/minúsculas sin distinguir en la lista de secretos, nombres cortos 8.3 (`PROGRA~1`), flujos alternativos (`archivo.txt:flujo`), nombres reservados (`CON`, `NUL`, `COM1`), unidades y rutas UNC, uniones (*junctions*) y enlaces simbólicos con `os.Root`; `CheckRoot` (`C:\Users`, `C:\`); secretos de la carpeta personal de Windows (`AppData`, `NTUSER.DAT*`, `.ssh`…). CRLF ya lo trata `apply_patch` (verificar).
- Carpeta de datos: `%LOCALAPPDATA%\AgentHelper` (la decisión final en el ADR).
- Python incluido (TASK-031, ADR-0031): `run_command` con PowerShell antepone `<pyenv>\bin` a `$env:PATH` dentro del guion (`command.Config.PathFirst`; hoy solo existe la versión de sh) y los servidores MCP sin shell ya lo hacen por el entorno; probar los guiones `.cmd` de `pyenv/shim_windows.go` (escritos sin probar: `python3.cmd`, `pip.cmd`, `uv.cmd`, `uvx.cmd`, el aviso sin entorno) y `TestRealUV` adaptada (hoy es `!windows`).
- `doctext.Subprocess` usa `Dir = "/"`: cambiar a una carpeta válida en los dos sistemas.
- Versión de Windows para el informe para soporte (TASK-041): hoy `service.osVersion` solo existe en macOS (`osversion_darwin.go`); añadir `osversion_windows.go` (p. ej. `RtlGetVersion` o el registro) y comprobar que `internal/support` limpia rutas `C:\Users\<nombre>\…` y UNC en registros reales.

## Criterios de aceptación

- [ ] En Windows: `cd engine && go test -race ./... && go vet ./...` en verde (las pruebas que dependen del IPC pueden quedar para TASK-044, marcadas).
- [ ] Pruebas nuevas de escapes propios de Windows (8.3, flujos alternativos, uniones, mayúsculas en secretos).
- [ ] Prueba de que cancelar un `run_command` con hijos (`powershell` que lanza otro proceso) no deja procesos.
- [ ] Marca de descarga (ADR-0029): un archivo con `Zone.Identifier` `ZoneId=3` cuenta como externo en `read_file` y `search_files` (`downloadmark_windows.go`, escrito sin probar); uno sin el flujo, no.
- [ ] CLAUDE.md con una sección "Verificación en Windows" y aprendizajes.
- [ ] ADR de las decisiones de Windows (shell, procesos, rutas).

## Evidencia

## Notas

- Al abrir el repo en Windows: revisar `git config --local` (identidad, llave SSH personal en `core.sshCommand` con la ruta de Windows, `core.hooksPath`), y que `.claude/settings.json` siga con `disableAllHooks`.

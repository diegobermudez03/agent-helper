# TASK-043: Windows, núcleo del motor

- Estado: Hecha (2026-12-09, ADR-0052)
- Fase: F4-W (después de la licencia, ADR-0049; validación final en un equipo Windows)
- Depende de: TASK-073
- Modelo sugerido: Opus, esfuerzo medio (seguridad de rutas y procesos)

> **Cambio 2026-12-07 (ADR-0049):** pasa a F4-W, después de los componentes de licencia. La primera compilación para Windows (`enginelink`) y la integración continua las deja TASK-073: esta ficha parte de su lista de fallos conocidos de Windows y la deja en cero. Parte del trabajo se puede hacer desde macOS con la integración; la validación final, en un Windows real.

## Objetivo

ADR-0027: que el motor compile, pase sus pruebas y sea seguro en Windows. Es la primera tarea de la sesión en Windows. Hoy `GOOS=windows go build ./...` falla (`enginelink` usa `Setsid`) y varias pruebas usan `syscall.Kill`, `/bin/sh` o `/tmp`.

## Alcance

- Compilar y `go vet` en Windows (amd64 y arm64): `enginelink` (proceso del motor separado de Chrome: `CREATE_NEW_PROCESS_GROUP`/`DETACHED_PROCESS`), pruebas portables.
- Árbol de procesos con Job Objects (`internal/command`, `internal/mcp`): cancelar o vencer un comando mata a todos sus hijos; interrupción suave con `CTRL_BREAK_EVENT` antes de matar.
- Procesos en segundo plano (TASK-054, ADR-0021): `process_stop` y el fin de la tarea matan el Job Object entero; `killOrphan` y `procStartTime` de `proc_other.go` (hoy no hacen nada) deben reconocer y matar al arrancar los procesos que dejó un motor muerto (p. ej. guardar el pid y la hora de creación con `GetProcessTimes` y cerrar su Job Object o el árbol). Portar `internal/command/background_test.go` (hoy solo Unix) con su servidor de prueba (`commandtest`).
- `run_command` con PowerShell (decidir `pwsh` si existe o `powershell.exe`, perfil o `-NoProfile`, salida en UTF-8) y con el `PATH` del usuario; el texto de la herramienta y la descripción del equipo (TASK-042) dicen qué shell es.
- Rutas y seguridad (`internal/workspace`): mayúsculas/minúsculas sin distinguir en la lista de secretos, nombres cortos 8.3 (`PROGRA~1`), flujos alternativos (`archivo.txt:flujo`), nombres reservados (`CON`, `NUL`, `COM1`), unidades y rutas UNC, uniones (*junctions*) y enlaces simbólicos con `os.Root`; `CheckRoot` (`C:\Users`, `C:\`); secretos de la carpeta personal de Windows (`AppData`, `NTUSER.DAT*`, `.ssh`…). CRLF ya lo trata `apply_patch` (verificar).
- Carpeta de datos: `%LOCALAPPDATA%\AgentHelper` (la decisión final en el ADR). Es la que conserva el instalador al actualizar (TASK-046) y donde vive el estado de la licencia y de la prueba (ADR-0046).
- Shell por defecto: PowerShell; decidir en el ADR cómo se tratan los comandos de CMD que proponga la IA y cómo se buscan los ejecutables (`PATHEXT`), y decirlo en la descripción del equipo (TASK-042).
- Python incluido (TASK-031, ADR-0031): `run_command` con PowerShell antepone `<pyenv>\bin` a `$env:PATH` dentro del guion (`command.Config.PathFirst`; hoy solo existe la versión de sh) y los servidores MCP sin shell ya lo hacen por el entorno; probar los guiones `.cmd` de `pyenv/shim_windows.go` (escritos sin probar: `python3.cmd`, `pip.cmd`, `uv.cmd`, `uvx.cmd`, el aviso sin entorno) y `TestRealUV` adaptada (hoy es `!windows`).
- `doctext.Subprocess` usa `Dir = "/"`: cambiar a una carpeta válida en los dos sistemas.
- Versión de Windows para el informe para soporte (TASK-041): hoy `service.osVersion` solo existe en macOS (`osversion_darwin.go`); añadir `osversion_windows.go` (p. ej. `RtlGetVersion` o el registro) y comprobar que `internal/support` limpia rutas `C:\Users\<nombre>\…` y UNC en registros reales.

## Criterios de aceptación

- [x] En Windows: `cd engine && go test ./... && go vet ./...` en verde, **todo el paquete, también el IPC**. Sin `-race`: el detector pide un compilador de C que el equipo no tiene (la integración continua tampoco lo usa en Windows).
- [x] Pruebas nuevas de escapes propios de Windows (8.3, flujos alternativos, uniones, mayúsculas en secretos).
- [x] Prueba de que cancelar un `run_command` con hijos (`powershell` que lanza otro proceso) no deja procesos.
- [x] Procesos en segundo plano en Windows: arrancar un servidor con hijos, pararlo con `process_stop`, terminar la tarea con uno vivo y reiniciar el motor con otro vivo no dejan procesos (TASK-054).
- [x] Marca de descarga (ADR-0029): un archivo con `Zone.Identifier` `ZoneId=3` cuenta como externo en `read_file` y `search_files` (`downloadmark_windows.go`, escrito sin probar); uno sin el flujo, no.
- [x] CLAUDE.md con los comandos de verificación de Windows y sus aprendizajes.
- [x] ADR de las decisiones de Windows (shell, procesos, rutas): [ADR-0052](../adr/0052-motor-en-windows.md).

## Evidencia

En Windows 11 (Go 1.26.11, windows/amd64), `cd engine`:

- `go build ./...`, `go vet ./...`, `gofmt -l .` y `go test -count=1 ./...` en verde (todos los paquetes).
- `GOOS=darwin go vet ./...` en verde: macOS no se rompió (lo confirma la integración continua).
- `.github/windows-known-failures.txt` queda vacío (antes, trece paquetes).
- Lo que se decidió está en [ADR-0052](../adr/0052-motor-en-windows.md).

Pruebas que ahora cubren Windows de verdad (antes eran `//go:build unix`):

- `internal/command`: tuberías, redirecciones, código de salida, carpeta por comando, entorno sin secretos, entrada vacía, matar el árbol al vencer el plazo y al cancelar, salida larga y recortes.
- `internal/command` (segundo plano, TASK-054): servidor con hijos, `process_read`, `process_stop`, fin de la tarea y limpieza al arrancar tras un motor muerto.
- `internal/mcp`: servidores por stdio, `PathFirst`, recursos y binarios.
- `internal/doctext`: el proceso hijo del extractor, con plazo vencido y con un hijo que muere.
- `internal/pyenv`: el entorno con un `uv` simulado y los guiones `.cmd` de `bin/`.

## Notas

- Al abrir el repo en Windows: revisar `git config --local` (identidad, llave SSH personal en `core.sshCommand` con la ruta de Windows, `core.hooksPath`), y que `.claude/settings.json` siga con `disableAllHooks`.

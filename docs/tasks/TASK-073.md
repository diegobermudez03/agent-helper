# TASK-073: Integración continua multiplataforma en GitHub Actions

- Estado: Hecha
- Fase: F3-M (multiplataforma temprana, desde macOS)
- Depende de: — (si TASK-072 ya está, incluye su comprobación de idiomas)
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

ADR-0049: ver desde ahora lo que rompe Windows (y macOS) sin dejar de desarrollar en macOS. Hoy no hay integración continua y `GOOS=windows go build ./...` falla en `enginelink` (`Setsid`).

## Alcance

- Que el motor compile para Windows: mover lo que solo existe en Unix (empezando por `Setsid` en `enginelink`) a archivos por sistema. La parte de Windows puede devolver "aún no soportado" hasta TASK-043 y TASK-044. Ningún cambio de comportamiento en macOS.
- `.github/workflows/ci.yml`, en cada push a `main`:
  - macOS (arm64): `cd engine && go test -race ./... && go vet ./... && gofmt -l .`. Las pruebas que necesiten el llavero real, launchd o Chrome se saltan con una variable de entorno de la integración, sin quitarlas de la batería local.
  - Compilación cruzada de `./cmd/agentd` y `./cmd/agentd-host` para darwin/arm64, darwin/amd64, windows/amd64 y windows/arm64, y `GOOS=windows go vet ./...`.
  - Windows (amd64): `go build ./...` y `go test ./...` con una lista de fallos conocidos (paquete o prueba, en `.github/`). Un fallo nuevo rompe el trabajo; una prueba de la lista que pasa avisa para quitarla.
  - Extensión: `node --check` de cada archivo y, si existe, `node scripts/i18n-check.mjs`.
- Go fijado por `go.mod` y `toolchain`; caché de módulos; sin secretos ni artefactos publicados.
- `CLAUDE.md`: cómo ver el resultado y la regla de no dejar `main` en rojo.

## Criterios de aceptación

- [x] Desde macOS: `GOOS=windows GOARCH=amd64 go build ./...` y `GOOS=windows go vet ./...` en verde.
- [x] El flujo corre en GitHub y queda en verde en `main`, con la lista de fallos conocidos de Windows escrita.
- [x] Mutación: una prueba portable rota a propósito en una rama rompe el trabajo de Windows; restaurada.
- [x] Batería local del motor en verde en macOS.

## Evidencia

- `GOOS=windows GOARCH=amd64|arm64 go build ./...` y `GOOS=windows go vet ./...` (con pruebas) en verde desde macOS. `Setsid` pasó a `enginelink/detach_unix.go` y `detach_windows.go`; las pruebas que usaban `syscall.Kill` usan `termProc`/`procAlive` (`procsignal_*_test.go`); los ayudantes de `internal/run` que pedían las pruebas portables se movieron a `harness_mode_test.go`.
- Batería local `go test -race ./...` en macOS en verde.
- Flujo `.github/workflows/ci.yml` en verde en `main`: https://github.com/diegobermudez03/agent-helper/actions/runs/48114049193 (macOS, compilación cruzada, Windows, extensión). macOS corre con `AGENTD_CI=1` y `AGENTD_LAUNCHER=direct` (sin launchd). La primera ejecución destapó una carrera de `TestServerExits` (el servidor muere antes del `initialized`): corregida en la prueba.
- Lista de fallos conocidos de Windows: `.github/windows-known-failures.txt`, por paquete, medida en windows-latest (13 paquetes). `scripts/ci-go-known-failures.mjs` compara y publica anotaciones con los fallos nuevos (los registros de GitHub no se leen sin sesión).
- Mutación: rama `ci-mutacion` con `TestBareFinal` roto a propósito → fallaron Windows y macOS (https://github.com/diegobermudez03/agent-helper/actions/runs/48116735310); rama borrada.

## Notas

- El repositorio es público y los registros de la integración también: ninguna prueba debe imprimir datos del equipo de quien la corre.
- Si `gh` no está autenticado con la cuenta personal de Juan Diego, no se usa ninguna otra cuenta: el resultado se mira en la web de GitHub o lo comparte Juan Diego.
- Las pruebas E2E con Chrome siguen siendo locales; llevarlas a la integración se decide después.

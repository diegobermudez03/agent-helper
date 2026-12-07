# TASK-073: Integración continua multiplataforma en GitHub Actions

- Estado: Pendiente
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

- [ ] Desde macOS: `GOOS=windows GOARCH=amd64 go build ./...` y `GOOS=windows go vet ./...` en verde.
- [ ] El flujo corre en GitHub y queda en verde en `main`, con la lista de fallos conocidos de Windows escrita.
- [ ] Mutación: una prueba portable rota a propósito en una rama rompe el trabajo de Windows; restaurada.
- [ ] Batería local del motor en verde en macOS.

## Evidencia

## Notas

- El repositorio es público y los registros de la integración también: ninguna prueba debe imprimir datos del equipo de quien la corre.
- Si `gh` no está autenticado con la cuenta personal de Juan Diego, no se usa ninguna otra cuenta: el resultado se mira en la web de GitHub o lo comparte Juan Diego.
- Las pruebas E2E con Chrome siguen siendo locales; llevarlas a la integración se decide después.

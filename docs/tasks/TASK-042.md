# TASK-042: Describir el equipo a la IA en el protocolo

- Estado: Hecha
- Fase: F3
- Depende de: —
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

ADR-0027: que la IA sepa qué tiene el equipo antes de elegir un comando, para no gastar mensajes probando a ciegas (en TASK-029 Gemini intentó `pypdf` y luego `pdftotext`).

## Alcance

- El motor detecta una vez por arranque (y al cambiar el entorno incluido): sistema y versión (macOS/Windows), shell de `run_command`, Python incluido (TASK-031) y sus bibliotecas, y utilidades conocidas presentes (lista corta y fija: `git`, `node`, `python3` del usuario, `pdftotext`, `libreoffice`/`soffice`, `textutil`, `sips`, `pandoc`…). Sin rutas personales.
- Va en las instrucciones del primer mensaje de cada conversación (protocolo v2), en pocas líneas. Cambia el prompt: llega a un chat abierto solo con `fresh_conversation` (ADR-0018).
- En macOS, no ejecutar `/usr/bin/python3` para detectarlo (abre el diálogo de herramientas de desarrollo sin ellas): comprobar `xcode-select -p` o equivalente.

## Criterios de aceptación

- [x] Pruebas: la descripción se arma con un entorno simulado (presentes/ausentes) en macOS y Windows; no lleva rutas de la carpeta personal; no lanza diálogos.
- [x] E2E: el primer mensaje al chat incluye la descripción.

## Evidencia

- Paquete nuevo `engine/internal/hostenv`: `Detect(Probe)` con sonda inyectable (sistema, versión, shell, utilidades de una lista fija); `Describe()` arma 2-3 líneas. En macOS, `git` y `python3` de `/usr/bin` cuentan como ausentes si `xcode-select -p` falla (no se ejecutan). La shell se reduce a su nombre; sin rutas.
- Cableado: `run.Config.HostEnv` → `WebSystemPromptEnv` (antes de las herramientas); el servicio detecta una vez por arranque (`service/hostenv.go`).
- `cd engine && go test -race ./...`, `go vet ./...` y `gofmt -l .` en verde. Pruebas: `hostenv` (macOS con y sin herramientas de desarrollo, Windows, sin rutas), `run` (la descripción va antes de las herramientas) y `service` (el primer mensaje de la API la lleva y no lleva la carpeta personal).
- `E2E_ONLY=handoff node scripts/extension-e2e.mjs`: passed; los mensajes a conversaciones nuevas incluyen "The user's computer: ".

## Notas

- El Python incluido y sus bibliotecas (TASK-031) aún no existen: `hostenv` no los lista. TASK-031 debe añadirlos a `Info`/`Describe` (campo nuevo en `Probe`).
- Windows: la detección compila y se prueba con sonda simulada; la prueba real queda en TASK-043/045.
- Cambia el prompt del protocolo v2: llega a un chat abierto solo con `fresh_conversation` (ADR-0018).

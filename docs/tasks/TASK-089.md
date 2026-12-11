# TASK-089: Poda — borrar lo que ADR-0053 retira

- Estado: Pendiente
- Fase: F7
- Depende de: TASK-088
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Quitar del repositorio todo lo que el reenfoque retira, **antes** de tocar motor, protocolo y extensión, para no arrastrar ni migrar código que va a morir. Al terminar, el repositorio compila y pasa sus pruebas en Windows.

## Alcance

Se borra:

**Plataforma (solo Windows queda)**
- `engine/enginelink/launch_darwin*.go` y el trabajo de launchd; `engine/cmd/agentd-host/picker_darwin.go`; `engine/internal/trash/trash_darwin.go`; `engine/internal/keyring/system_darwin*.go`; `engine/internal/service/osversion_darwin.go`; `engine/internal/workspace/downloadmark_darwin*.go`; `engine/ipc/peer_darwin.go`; y los `*_unix*.go` que solo existían para emparejar con ellos.
- `installer/macos/`, `kit/`, `scripts/build-macos-pkg.sh`, `scripts/build-tester-kit.sh`, `scripts/pkg-e2e.mjs`, `scripts/kit-e2e.mjs`, `scripts/register-host.sh`, `scripts/fetch-uv.sh`.
- `.github/workflows/ci.yml`: queda solo el trabajo de Windows; fuera macOS, la compilación cruzada y `windows-known-failures.txt`.

**Producto**
- Licencia y prueba: `engine/internal/service/license.go` y su prueba, `LicenseStatus` y `license.*` en la API, el estado en `settings`, `--license`, `DefaultLicenseMode`, `LicenseHello`/`OnHello`.
- `engine/internal/support/` (informe para soporte) y `support.*` en la API.
- `engine/internal/metrics/`, `engine/internal/store/metrics.go`, la tabla `exchanges`, `agentd stats`, `scripts/bench.mjs`, `scripts/bench-scripts.mjs`, `testsite/scripts/bench-*.json`, `docs/validacion/banco-protocolo.md`.
- `engine/internal/practice/` y `chats.practice`.
- `engine/internal/projfile/`, `engine/internal/store/archive.go`, exportar e importar.
- `extension/agent-helper/install.js`, `scripts/install-check.mjs` (asistente de instalación) y el primer uso guiado del panel.
- `scripts/third-party-notices.mjs` y `THIRD_PARTY_NOTICES.txt`.

**Idiomas**
- `engine/internal/i18n/`, `extension/agent-helper/_locales/` (los cuatro), `extension/agent-helper/i18n.js`, `scripts/i18n-check.mjs`. El texto visible queda en español, escrito donde se usa. El protocolo con la IA sigue en inglés.

**Entornos incluidos**
- `engine/internal/pyenv/`, `engine/internal/nodeenv/`, `engine/internal/shim/`, `engine/internal/quarantine/`, `scripts/pyenv-lock.mjs`, `scripts/fetch-uv.ps1`, `kit/uv-release.txt`. `engine/internal/hostenv/` queda solo con la descripción del equipo real (sistema, shell, herramientas presentes).

**Conectores propuestos por la IA**
- `engine/internal/connectors/`, las herramientas `mcp_search` y `mcp_propose`, `mcp.catalog`, `runs.approve_connector`, `--mcp-registry`. Quedan `mcp_list`, `mcp_call`, `mcp_read` y la configuración manual de servidores.

**Escritorio**
- `desktop/` entero y su módulo en `go.work`.

Se conserva (no tocar en esta ficha): `workspace`, `command`, `httpreq`, `doctext`, `pdf`, `mcp`, `oauth`, `keyring` (Windows), `trash`, `undo`, `nmhost`, `ipc`, `protocol`, `run`, `store`, `service`, `tools`, `winjob`, `tmpdir`, `diff`, `model`, `version`.

## Criterios de aceptación

- [ ] `cd engine && go build ./... && go vet ./... && gofmt -l .` sin salida en Windows.
- [ ] `cd engine && go test ./...` en verde (las pruebas de lo borrado se van con ello; las que quedan no se desactivan para que pasen).
- [ ] `grep -ri "licen\|polar\|launchd\|pyenv\|nodeenv\|i18n\|practice\|projfile\|connectors" engine extension scripts` no devuelve código vivo (sí pueden quedar menciones en `docs/adr/` históricos).
- [ ] `.github/workflows/ci.yml` corre solo Windows y queda en verde.
- [ ] `go.work` ya no incluye `desktop`.
- [ ] `docs/STATUS.md` al día y commit hecho.

## Evidencia

## Notas

- Borrar en commits separados por bloque (plataforma, producto, idiomas, entornos, conectores, escritorio) para que un error sea fácil de ubicar.
- Es normal que al quitar los idiomas haya que escribir el texto en español en el panel; eso se hace aquí aunque el panel se rehaga en TASK-092, para no dejar el repositorio roto.
- Antes de borrar `desktop/`, comprobar que nada de `engine/` lo importa.

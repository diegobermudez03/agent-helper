# TASK-089: Poda — borrar lo que ADR-0053 retira

- Estado: Hecha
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
- `scripts/install-check.mjs`, `scripts/setup-e2e.mjs`, `scripts/build-windows-setup.ps1` e `installer/`. El asistente de instalación del panel (`install.js`) y el primer uso se van con el panel, en TASK-092.
- `scripts/third-party-notices.mjs` y `THIRD_PARTY_NOTICES.txt`.

**Idiomas (solo el motor)**
- `engine/internal/i18n/` y `scripts/i18n-check.mjs`. Los textos del motor que ve una persona (la página de vuelta de OAuth, los `reason` de los errores) quedan en español, escritos donde se usan. El protocolo con la IA sigue en inglés.
- `extension/agent-helper/_locales/` y `i18n.js` **no** se tocan aquí: el panel se reescribe en TASK-092 y se escribe en español desde el principio. Inlinear ahora 2684 claves en un panel que va a desaparecer es trabajo perdido.

**Entornos incluidos**
- `engine/internal/pyenv/`, `engine/internal/nodeenv/`, `engine/internal/quarantine/`, `scripts/pyenv-lock.mjs`, `scripts/fetch-uv.ps1`, `kit/uv-release.txt`. `engine/internal/hostenv/` queda solo con la descripción del equipo real (sistema, shell, herramientas presentes).
- `engine/internal/shim/` **se conserva**: `shim.Command` es lo que deja lanzar un `.cmd` o `.bat` con espacios en la ruta en Windows (aprendizaje del 2026-12-09), no tiene nada que ver con los entornos incluidos.

**Conectores propuestos por la IA**
- `engine/internal/connectors/`, las herramientas `mcp_search` y `mcp_propose`, `mcp.catalog`, `runs.approve_connector`, `--mcp-registry`. Quedan `mcp_list`, `mcp_call`, `mcp_read` y la configuración manual de servidores.

**Escritorio**
- `desktop/` entero y su módulo en `go.work`.

Se conserva (no tocar en esta ficha): `workspace`, `command`, `httpreq`, `doctext`, `pdf`, `mcp`, `oauth`, `keyring` (Windows), `trash`, `undo`, `nmhost`, `ipc`, `protocol`, `run`, `store`, `service`, `tools`, `winjob`, `tmpdir`, `diff`, `model`, `version`.

**Fuera del alcance de esta ficha**: `scripts/extension-e2e.mjs`, `scripts/host-e2e.mjs`, `scripts/e2e-platform.mjs`, `testsite/` y el panel. Siguen con escenarios y guiones de funciones que ya no existen; se rehacen en TASK-092 y TASK-093, y hasta entonces solo tienen que pasar `node --check`.

## Criterios de aceptación

- [x] `cd engine && go build ./... && go vet ./... && gofmt -l .` sin salida en Windows.
- [x] `cd engine && go test ./...` en verde (las pruebas de lo borrado se van con ello; las que quedan no se desactivan para que pasen).
- [x] `grep -ri "licen\|polar\|launchd\|pyenv\|nodeenv\|practice\|projfile\|connectors" engine` no devuelve código vivo (sí pueden quedar menciones en `docs/adr/` históricos).
- [x] `.github/workflows/ci.yml` corre solo Windows y queda en verde.
- [x] `go.work` ya no incluye `desktop`.
- [x] `docs/STATUS.md` al día y commit hecho.

## Evidencia

Windows 11, 2026-12-11:

```
cd engine && go build ./...     sin salida
cd engine && go vet ./...       sin salida
cd engine && gofmt -l .         sin salida
cd engine && go test ./...      23 paquetes ok, exit 0
```

232 archivos tocados, ~20 800 líneas menos. La integración continua (ya solo Windows y extensión) quedó en verde sobre `65a572c`.

Dos pruebas hubo que tocarlas por lo borrado: `TestStats` (la orden `agentd stats` ya no existe) se fue con ella, y `TestRemoteMCPSignIn` ahora espera la página de vuelta en español. `TestConversationHandoffOverSocket` falló una vez por contención de CPU (había tres `go test` a la vez) y pasa en aislamiento: no tocarla.

## Notas

- Borrar en commits separados por bloque (plataforma, producto, idiomas, entornos, conectores, escritorio) para que un error sea fácil de ubicar.
- Antes de borrar `desktop/`, comprobar que nada de `engine/` lo importa.
- `engine.shutdown` (ADR-0030) vivía en `internal/service/support.go`: al borrar el informe para soporte hay que salvar ese manejador (pasa a `internal/service/shutdown.go`).

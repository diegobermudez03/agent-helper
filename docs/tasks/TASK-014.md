# TASK-014: Sitio de pruebas que imita un chat

- Estado: Hecha
- Fase: F2
- Depende de: —
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Un sitio local controlado que imita la interfaz de un chat de IA (cuadro de texto, botón de enviar, respuestas que llegan por partes) para desarrollar y probar la extensión sin tocar ChatGPT. Respuestas guionadas, como el modelo simulado del motor.

## Alcance

- Dos variantes de interfaz válidas (distintos selectores y estructura) y una desconocida, para probar `ui_unrecognized`.
- Estados: sin sesión, sin chat, límite alcanzado, respuesta en curso (streaming), error.
- E2E con Playwright cargando la extensión. (Se hace en TASK-015, cuando exista la extensión; ver Notas.)

## Criterios de aceptación

- [x] El sitio corre en local con un comando y sirve las tres variantes.
- [x] Respuestas guionadas que incluyen llamadas a herramientas en el formato del contrato.

## Evidencia

2026-11-29.

- `node testsite/server.mjs [--port 8787] [--script guion.json]` sirve `/a/`, `/b/` y `/x/` (sin dependencias).
- `node scripts/testsite-e2e.mjs` (Chrome real headless, CDP, clics reales con `Input.dispatchMouseEvent`): 26 comprobaciones `ok`, `testsite e2e: passed`. Cubre por variante A y B: escribir no envía; un clic de script se registra como `synthetic` y el sitio lo ignora; el clic real envía; streaming visible y luego bloque ```json; respuestas 1 a 3 del guion (`read_file`, `apply_patch` con `base_version: "new"`, `final`); estados sin sesión, límite, sin chat y error. Además A y B no comparten selectores y `/x/` no tiene nada reconocible.
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo `ok`. Prueba nueva `internal/run/testsite_script_test.go`: el guion por defecto pasa `protocol.ParseText` contra las herramientas reales.

## Notas

- Variante A imita a ChatGPT (`textarea#prompt-textarea`, `data-testid`, `data-message-author-role`); B usa `contenteditable`, `aria-label` y `article.turn`. Estados con `?state=ready|logged_out|no_chat|limit|streaming|error`; `?chunk=<ms>` fija el ritmo del streaming (mientras responde, `data-streaming="true"` en A y `.is-streaming` en B).
- El sitio responde por orden: la respuesta n al n-ésimo mensaje enviado (el contador vive en `sessionStorage`). `/api/log` lista cada envío con su origen (`click`, `enter`, `synthetic`) y `/api/reset` lo vacía: TASK-015 lo usa para probar que nada se envía sin un gesto. Los clics no confiables (`isTrusted` falso) se registran pero no envían.
- Playwright no está instalado y descargar su Chromium no aporta: el Chrome de marca ignora `--load-extension`. TASK-015 puede reutilizar el patrón de `scripts/host-e2e.mjs` (CDP + `Extensions.loadUnpacked`) contra este sitio; si prefiere Playwright, es una dependencia de desarrollo de la extensión.

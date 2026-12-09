# TASK-059: Web legible: texto de páginas, descargas a archivo y búsqueda

- Estado: Hecha en código (prueba de búsqueda en ChatGPT y Gemini reales y banco con chats reales: Juan Diego)
- Fase: F3-P
- Depende de: TASK-051
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que "investiga esto" no gaste el cupo en HTML. En la beta, `http_request` devolvió páginas crudas y buscar en Bing, DuckDuckGo y Google por HTTP no dio resultados útiles.

## Alcance

- `http_request {as: "text"}` (por defecto cuando la respuesta es HTML): devuelve título, texto legible y enlaces numerados, sin etiquetas, scripts ni estilos. `as: "raw"` conserva lo de hoy.
- `http_request {save_as: "<ruta>"}`: guarda el cuerpo (también binario) en la carpeta del proyecto con aprobación como cambio de archivo, o en la carpeta de archivos de la tarea (TASK-056) si no se da ruta.
- **Búsqueda**. Decidir con una prueba corta en los sitios reales, en este orden:
  1. Pedir a la IA que use la búsqueda propia de su chat cuando la tenga (ChatGPT y Gemini la traen) y luego siga con el protocolo. Cuesta cero infraestructura; hay que comprobar que el modelo vuelve al formato después de buscar.
  2. Si no es fiable, un conector de búsqueda en el catálogo que no pida clave al usuario.
  No raspar buscadores desde el motor.
- La extracción de texto corre con los mismos límites de tamaño y tiempo que las demás; el resultado se marca como externo (ADR-0029).

## Criterios de aceptación

- [x] Pruebas de `internal/httpreq`: una página HTML de 200 KB devuelve su texto en menos de 10 KB con los enlaces; `raw` no cambia; un binario se guarda con sus bytes exactos.
- [ ] Decisión de búsqueda escrita en un ADR con lo que pasó en ChatGPT y Gemini reales (Juan Diego corre la prueba). ADR-0050 escrito con la propuesta y la guía `docs/validacion/busqueda-web.md`; falta el resultado.
- [ ] Banco: una tarea de investigación con una fuente conocida gasta menos bytes que la línea base. Tarea 9 añadida; la lectura de su página pasa de 82 KB a 22 KB (medido en el motor con la página real); falta la medición con chats reales (TASK-066).

## Evidencia

2026-12-09 (Claude):

- `http_request` devuelve una página HTML como texto legible por defecto (`as: "text"`): título, descripción, texto con encabezados, listas, tablas y `<pre>`, enlaces numerados al final (hasta 150; sin los de `hreflang`, `#` ni `javascript:`), y solo las cabeceras de tipo, idioma, fecha y `Location`. Toma `<main>` o un único `<article>` si tienen texto; si no, el cuerpo sin `<nav>`, `<footer>` ni `<aside>`. `as: "raw"` es lo de antes. Analizador: `golang.org/x/net/html` (dependencia nueva, v0.64.0; arrastró `x/sys` a v0.50.0); hasta 5 MB de HTML y 256 KB de texto; si el árbol es demasiado profundo para el analizador, texto suelto con aviso. Latin-1 y Windows-1252 se convierten; otro juego de caracteres se avisa. Una página casi vacía con scripts dice que probablemente se dibuja con JavaScript y sugiere la búsqueda del chat.
- `save_as` guarda el cuerpo (binario incluido, hasta 32 MB) en la carpeta como cambio de archivo: `workspace.PlanSave` fija el destino y la versión al proponer, `SaveData` escribe con la escritura atómica y el registro de deshacer de `apply_patch`; si el archivo cambió entre la propuesta y la descarga, no se toca. Una respuesta que no es 2xx no se guarda. `as: "file"` sin ruta guarda en los archivos de la tarea. Tras un corte, `Status` solo repite si el archivo sigue como al proponer.
- Panel (extensión 0.40.0): la tarjeta de la petición dice "Y guardar la respuesta en:" con la ruta, si reemplaza un archivo, y el botón "Descargar <archivo>"; el paso se cuenta como "Descargó <archivo> de <sitio>". Claves nuevas en los cuatro catálogos. El archivo descargado sale en "Archivos de esta tarea" y se deshace con "Deshacer".
- Búsqueda: la descripción de `http_request` dice que no sirve para buscar en la web y que la IA use la búsqueda de su chat. Decisión propuesta en ADR-0050; la prueba real la corre Juan Diego con `docs/validacion/busqueda-web.md`.
- Costo: el primer mensaje pasa de 12150 a 12317 bytes (+167; `TestFirstMessageSize` y `banco-protocolo.md` actualizados).
- Medido con páginas reales descargadas a la sesión (sin guardarlas en el repo): el artículo de Wikipedia de la tarea 9 (213 643 bytes de HTML) da 22 290 bytes de texto con el artículo entero y 150 enlaces; con `raw` (lo de antes) eran 81 984 bytes de HTML recortado. La RFC 2324 en HTML (25 109 bytes, casi todo `<pre>`) da 20 425.
- Banco: tarea 9 "Investigar en una página" (verificador: Masinter, 1998, BREW, 418), `kit/practica/banco` regenerado, guion `testsite/scripts/bench-9.json` (pide a un puerto local cerrado: la prueba no sale a internet).

Comandos (todos en verde):

- `cd engine && go test -race ./... && go vet ./... && GOOS=windows go vet ./... && gofmt -l .`
- `cd engine && go test -race ./internal/httpreq/ && go test -race ./internal/service/ -run 'HTTPSaveAs|FirstMessageSize|Effect|Undo'`
- `cd desktop && go test -race . && cd frontend && pnpm exec tsc --noEmit` (enlaces de Wails regenerados por los campos nuevos de `api.Effect`)
- `node scripts/i18n-check.mjs`, `node scripts/css-check.mjs`, `node scripts/bench.mjs --self-test`
- `E2E_ONLY=effects node scripts/extension-e2e.mjs`: descarga con `save_as`, tarjeta con destino, nada se guarda antes del clic real, archivo con el HTML tal cual y paso "Descargó pagina.html de 127.0.0.1" (captura `18-descargar`).
- `E2E_ONLY=bench node scripts/extension-e2e.mjs`: las nueve tareas terminan, verificador y métricas con nueve filas.

## Notas

- La extracción no ejecuta JavaScript: una página que se dibuja en el navegador saldrá vacía. Decirlo en el resultado en vez de devolver nada.

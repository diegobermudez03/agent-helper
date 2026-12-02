# TASK-029: Leer PDF, Word y Excel

- Estado: Hecha
- Fase: F3
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio (diseño de la herramienta y de los límites)

## Objetivo

Que la IA pueda leer el contenido de los documentos más comunes de una persona no técnica (PDF, DOCX, XLSX) desde su carpeta, sin que el usuario instale nada. Es el primer paso del hito de F3 (demostración del profesor: PDF → guía → otro chat → exportar). Hoy `read_file` rechaza los binarios ("binary file; read_file only returns text") y el kit avisa que solo trabaja con .txt, .md y .csv.

## Alcance

- Extracción de texto dentro del motor (Go, sin dependencias externas instaladas por el usuario): PDF con texto (no escaneado), DOCX (párrafos, tablas, encabezados) y XLSX (hojas como tablas, valores calculados guardados).
- Cómo llega a la IA: decidir entre ampliar `read_file`/`read_files` (devuelven el texto extraído con una marca del formato) o una herramienta aparte. Cambiar la descripción de herramientas cambia el prompt del protocolo v2 (llega a un chat abierto solo con `fresh_conversation`, ADR-0018).
- Límites: tamaño máximo de archivo, páginas/hojas/celdas, tiempo de extracción y recorte con aviso según `max_message_bytes` (lo que no quepa se lee con `read_output`).
- `search_files` puede buscar dentro de estos documentos o seguir saltándolos: decidirlo y documentarlo.
- Escribir o editar estos formatos queda fuera (tarea aparte). Nada específico de un lenguaje de programación (ADR-0021).

## Criterios de aceptación

- [x] La IA lee un PDF de texto, un DOCX con una tabla y un XLSX de dos hojas de la carpeta del proyecto, con pruebas en `internal/workspace` (fixtures generados en la prueba, sin datos reales).
- [x] Un PDF escaneado (sin texto), un archivo dañado o uno demasiado grande devuelven un error claro para la IA, sin colgar el motor.
- [x] Prueba de punta a punta en el sitio de pruebas: un guion que lee un PDF y escribe un resumen en .md.
- [x] ADR con la decisión de herramienta, bibliotecas (licencias compatibles) y límites; kit/LEEME.txt actualizado.

## Evidencia

2026-12-02 (ADR-0025):

- `cd engine && go test -race -count=1 ./... && go vet ./... && gofmt -l .`: todo en verde.
  - `internal/doctext`: PDF de tres páginas (una sin texto) con tildes, en cuatro variantes de generación (un bloque por línea o uno por página con `Td`, con y sin anchos); DOCX con título (estilo en español "Ttulo1" → `#`), lista, tabla (con `|` escapado), tabulaciones (sin contar las definiciones de `w:pPr`) y cuadro de texto sin duplicar el `mc:Fallback`; XLSX de dos hojas con textos compartidos, fecha ISO, porcentaje, fórmula con y sin valor guardado y celda suelta en B1. Errores: PDF escaneado → `no_text`; PDF truncado, basura, sin cabecera o con xref roto, zip roto, DOCX dado como XLSX → `damaged`; Word y Excel vacíos → `no_text`; más de 32 MiB → `too_large`; líneas largas partidas sin cambiar el texto. Proceso hijo (el binario de prueba hace de `agentd __doctext`): extrae, devuelve errores, mata a un hijo colgado al vencer el plazo, **un PDF con árbol de páginas cíclico deja al lector en un bucle y el hijo se mata en 1 s**, y un hijo que muere sin respuesta da `damaged`.
  - `internal/workspace/readdoc_test.go`: `read_file` de un PDF, un DOCX con tabla y un XLSX de dos hojas (cabecera con formato, páginas u hojas y "read-only"); `read_files` mezclando; intervalos de líneas; un PDF de 630 líneas se lee en dos llamadas con `start_line` y se extrae una sola vez (caché); errores claros para escaneado, dañados, `.xlsx` que es texto, `.doc` antiguo (consejo de guardarlo como .docx) y archivo de 32 MiB + 1 (disperso, no se lee); ningún error muestra la carpeta; extractor colgado → `unreadable` en el plazo; `search_files` salta los documentos y lo dice.
- `E2E_ONLY=documents node scripts/extension-e2e.mjs`: en Chrome real con el motor real (extracción en el proceso hijo), la IA del sitio de pruebas lee `guia.pdf` (dos páginas, con tildes), el resultado de `read_file` llega al chat con `[page 1 of 2]` y el texto, el resumen `resumen.md` se aprueba en el panel con su diff y se escribe; las instrucciones del primer mensaje dicen que `read_file` lee PDF, Word y Excel.
- `node scripts/extension-e2e.mjs` completo: 547 comprobaciones en verde, sin fallos (el prompt más largo no rompe las demás secciones).
- Desde `desktop/`: `go test -race .` en verde (la API no cambió). `CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build ./cmd/agentd` compila (el kit sigue siendo universal sin cgo).
- `kit/LEEME.txt` dice qué documentos lee y cuáles no.

Prueba manual de Juan Diego (2026-12-02, Gemini real, tres PDF de su carpeta de Descargas):

- Primer intento con el motor viejo: el motor se lanzó 23 s antes de que `register-host.sh` copiara el binario nuevo (la base del motor mostraba el error viejo "binary file"). Tras `pkill -TERM -f "agentd serve"`, el motor nuevo leyó el PDF.
- El texto salió ilegible (fuentes Type 3 de un PDF impreso por Firefox) y la IA usó `pdftotext` por terminal. Corregido en la copia del lector (`engine/internal/pdf`, ADR-0025 "Prueba manual"): con los tres PDF el texto sale legible, en 0,1–1,2 s.
- El panel se vaciaba al terminar cada ciclo en Gemini. Corregido en la extensión 0.9.1 (ADR-0024 "Prueba manual de Gemini"); `E2E_ONLY=convurl` lo reproducía y ahora pasa.
- Tras los arreglos: `cd engine && go test -race -count=1 ./...` en verde; `node scripts/extension-e2e.mjs` completo, 563 comprobaciones en verde (una corrida anterior tuvo un fallo intermitente en "largo: la tarea sigue tras el rechazo", que no se repitió).

## Notas

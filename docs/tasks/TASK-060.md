# TASK-060: Leer PowerPoint, fórmulas de Excel y avisar de páginas sin texto

- Estado: Hecha
- Fase: F3-P
- Depende de: —
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Cerrar tres huecos de lectura de documentos que salieron en la beta: PowerPoint solo se puede leer con un script, Excel muestra el valor pero no la fórmula, y una página escaneada de un PDF sale vacía sin explicación. Amplía ADR-0025.

## Alcance

- `.pptx` en `read_files` y `search_files`: texto por diapositiva (título, cuerpo, notas del orador, tablas), marcado como las páginas de un PDF. Extracción en el proceso hijo `agentd __doctext pptx`, como los demás.
- Excel: opción `formulas: true` que muestra, por celda con fórmula, la coordenada, la fórmula y el valor guardado.
- PDF: una página sin texto extraíble dice "página N: sin texto (parece una imagen escaneada)" en vez de quedar en blanco; el resumen cuenta cuántas.
- Documentos de prueba generados con `internal/doctext/doctexttest`, nunca archivos reales.

## Criterios de aceptación

- [x] `cd engine && go test -race ./internal/doctext/... ./internal/workspace/` con los casos nuevos.
- [x] Un `.pptx` dañado o con un árbol cíclico no cuelga el motor (corre en el proceso hijo, con su límite de tiempo).
- [x] E2E (`E2E_ONLY=documents` ampliado): la IA lee una presentación de prueba.

## Evidencia

2026-12-09, macOS:

- `cd engine && go test -race -count=1 ./internal/doctext/... ./internal/workspace/ ./internal/run/ ./internal/service/ ./internal/tools/`: todo en verde. Casos nuevos: `TestPPTX` (orden por `sldIdLst`, título, tabla con `|` escapado, notas, pie y número sin leer, diapositiva vacía, sin texto, no-zip), `TestPPTXSubprocess` (en el proceso hijo: presentación válida, zip cortado por la mitad = `damaged`, XML anidado 5000 niveles = `damaged`, sin colgarse), `TestXLSXFormulas`, `TestPDFBlankPagesNote`, `TestReadPowerPointAndFormulas` (lectura, búsqueda con la línea de `read_files`, caché de la variante con fórmulas, `.ppt` con consejo).
- `GOOS=windows go vet ./...` en `engine/`: sin salida; `gofmt -l .`: vacío.
- Chrome real: `E2E_ONLY=documents node scripts/extension-e2e.mjs` → `extension e2e: passed`; el tramo nuevo ("documentos pptx") lee `deck.pptx` (título, diapositiva y notas) y `cuentas.xlsx` con `formulas: true` (`C1: =SUM(A1:B1) → 5`) desde el chat.
- Primer mensaje 12539 bytes (+222): `firstMessageBytes` y `banco-protocolo.md` actualizados.
- Falta (Juan Diego, opcional): una presentación y un libro reales de su equipo, para ver la calidad del texto.

## Notas

- Decisiones y detalles en ADR-0025, "Actualización 2026-12-09". Sin cambio de extensión (0.40.0) ni de esquema.

- Cambia la descripción de la herramienta de lectura: va con la versión v3 o llega solo con `fresh_conversation`.

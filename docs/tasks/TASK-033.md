# TASK-033: Buscar dentro de PDF, Word y Excel

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-029
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que la IA encuentre una frase dentro de los documentos de una carpeta sin leerlos enteros por partes. En la prueba de TASK-029, para buscar secciones de una tesis, la IA usó `pdftotext | grep` por terminal, que solo existe si el usuario lo instaló. Hoy `search_files` salta los documentos (ADR-0025).

## Por qué en el motor y no con un servidor MCP

Los conectores MCP ya existen (TASK-023, ADR-0022) y el usuario puede añadir un servidor de PDF. Pero casi todos se instalan con `npx` o `uvx` (Node o Python), que una persona no técnica no tiene, y buscar en sus propios documentos es una necesidad básica. El motor ya tiene la extracción, la caché y el proceso hijo: buscar es recorrer esas líneas.

## Alcance

- `search_files` busca también en PDF, DOCX y XLSX con el texto extraído y devuelve `ruta:línea: fragmento` con los mismos números de línea que `read_file` (así la IA sigue con `start_line`).
- Respeta el presupuesto de la búsqueda (10 s, archivos, salida): la extracción cuenta; los documentos que no alcancen se nombran en el resumen como "no revisados" para buscarlos en otra llamada o por ruta. Usa la caché de documentos (ampliarla si hace falta, con tope de memoria).
- Cambia la descripción de `search_files` (prompt del protocolo v2, ADR-0018).

## Criterios de aceptación

- [ ] Pruebas en `internal/workspace`: encuentra una frase en un PDF, un DOCX y un XLSX generados; el número de línea coincide con `read_file`; un documento dañado no rompe la búsqueda; el tope de tiempo se respeta con un extractor lento.
- [ ] E2E en el sitio de pruebas: un guion busca una frase en una carpeta con documentos y lee el resultado.
- [ ] ADR-0025 actualizado.

## Evidencia

## Notas

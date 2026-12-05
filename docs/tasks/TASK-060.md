# TASK-060: Leer PowerPoint, fórmulas de Excel y avisar de páginas sin texto

- Estado: Pendiente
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

- [ ] `cd engine && go test -race ./internal/doctext/... ./internal/workspace/` con los casos nuevos.
- [ ] Un `.pptx` dañado o con un árbol cíclico no cuelga el motor (corre en el proceso hijo, con su límite de tiempo).
- [ ] E2E (`E2E_ONLY=documents` ampliado): la IA lee una presentación de prueba.

## Evidencia

## Notas

- Cambia la descripción de la herramienta de lectura: va con la versión v3 o llega solo con `fresh_conversation`.

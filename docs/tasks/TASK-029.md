# TASK-029: Leer PDF, Word y Excel

- Estado: Pendiente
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

- [ ] La IA lee un PDF de texto, un DOCX con una tabla y un XLSX de dos hojas de la carpeta del proyecto, con pruebas en `internal/workspace` (fixtures generados en la prueba, sin datos reales).
- [ ] Un PDF escaneado (sin texto), un archivo dañado o uno demasiado grande devuelven un error claro para la IA, sin colgar el motor.
- [ ] Prueba de punta a punta en el sitio de pruebas: un guion que lee un PDF y escribe un resumen en .md.
- [ ] ADR con la decisión de herramienta, bibliotecas (licencias compatibles) y límites; kit/LEEME.txt actualizado.

## Evidencia

## Notas

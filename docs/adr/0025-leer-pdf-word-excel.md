# ADR-0025: Leer PDF, Word y Excel con read_file

- Fecha: 2026-12-02
- Estado: Aceptada (TASK-029). Primer paso del hito de F3. Amplía las herramientas de lectura de ADR-0018 (protocolo v2) y matiza ADR-0021, que dejaba los binarios de oficina para un MCP.

## Contexto

Las personas no técnicas trabajan sobre todo con PDF, Word y Excel; el hito de F3 (demostración del profesor) empieza por "leer un PDF y hacer una guía". Hasta ahora `read_file` rechazaba los binarios ("binary file; read_file only returns text") y el kit avisaba que solo trabajaba con .txt, .md y .csv. El usuario no debe instalar nada (ni Python, ni LibreOffice, ni un servidor MCP) y la IA corre en un chat web, así que cada mensaje cuenta.

Un documento llega del correo o de internet: puede estar dañado o ser malicioso. Los lectores de PDF son complejos y la biblioteca elegida avisa de errores con `panic`; un árbol de páginas cíclico la deja en un bucle sin fin (comprobado en la prueba `TestSubprocess`).

## Decisión

- **`read_file` y `read_files` leen los documentos**; no hay herramienta nueva. Si el archivo es un PDF (por extensión o por la firma `%PDF-` al principio), un DOCX (`.docx/.docm/.dotx/.dotm`) o un XLSX (`.xlsx/.xlsm/.xltx/.xltm`), devuelven el texto extraído como líneas numeradas, con el mismo paginado (`start_line`, 400 líneas o 64 KiB por llamada) y la cabecera `guia.pdf (PDF document, 3 pages; text extracted by agent-helper, read-only: apply_patch cannot change it; lines 1-57 of 57)`. Sin versión: `apply_patch` no puede editarlos.
- **Formato del texto**, pensado para que la IA ubique lo que lee:
  - PDF: `[page N of M]` antes de cada página; las líneas se rehacen por la posición de cada carácter (cambio de altura = línea nueva; hueco = espacio). Una página sin texto dice `[no text on this page; it may be an image]`.
  - Word: el cuerpo del documento; títulos con `#` (estilos "heading N" y "Title", con el nombre interno, que está en inglés aunque Word esté en español), listas con `-`, tablas como `| a | b |` con la línea `| --- |`. Encabezados, pies, notas al pie y comentarios no se leen. El contenido repetido de `mc:Fallback` se descarta.
  - Excel: `[sheet N of M: Nombre]` (y `(hidden)` si lo está), luego `row N: a | b | | d` con las filas que tienen algún valor. Las fórmulas muestran el último valor que guardó Excel (no se recalcula; sin valor guardado se muestra `=FÓRMULA`). Fechas en ISO (`2026-03-15`), porcentajes con `%`, números con hasta 15 cifras como Excel.
  - Líneas de más de 1000 bytes se parten (por un espacio) para que `read_file` no las corte.
- **Bibliotecas**: DOCX y XLSX con la biblioteca estándar de Go (`archive/zip`, `encoding/xml`), sin dependencias. PDF con una copia de `github.com/ledongthuc/pdf` (BSD-3-Clause, derivada de `rsc.io/pdf` de los autores de Go; sin dependencias propias) en `engine/internal/pdf`, con su licencia y los cambios propios anotados en su README (ver "Prueba manual"). Todo en Go puro: entra en los binarios universales del kit sin cgo.
- **Extracción aislada en un proceso hijo**: el motor se relanza a sí mismo (`agentd __doctext <tipo>`, subcomando oculto), le pasa los bytes por stdin y lee el resultado en JSON. El hijo no abre archivos (el motor ya leyó el archivo dentro de la raíz con `os.Root`) y trabaja en `/`. Si tarda más de **30 s** se mata, y la IA recibe un error claro; un pánico o una salida sin resultado también es un error claro. En pruebas y si no se encuentra el binario, la extracción corre en el propio proceso con el mismo plazo (`doctext.InProcess`).
- **Límites** (constantes, la IA no los amplía): archivo de hasta **32 MiB**; texto extraído hasta **4 MiB** (el resto se corta con `[document cut: …]` al final); hasta **2000 páginas** de PDF; hasta **200 000 celdas** con valor por libro y **200 columnas** por fila; cada parte XML de un DOCX o XLSX hasta **64 MiB** descomprimida (contra zips bomba). Lo que no quepa en un mensaje del chat se recorta como cualquier salida y se lee con `read_output` (ADR-0018).
- **Caché**: el motor recuerda el texto de los últimos 4 documentos (hasta 16 MiB, por contenido), para que leer un PDF largo por partes no lo extraiga en cada llamada.
- **Errores para la IA** (en inglés, sin rutas del equipo): `no_text` (PDF escaneado: "probably scanned images; OCR is not supported"; Word o Excel vacíos), `unreadable` (dañado, protegido con contraseña, o tardó demasiado), `too_large`. Los formatos antiguos o no soportados (`.doc`, `.xls`, `.ppt/.pptx`, OpenDocument, Pages/Numbers/Keynote) dan `binary` con el consejo de qué pedir al usuario (p. ej. "save it as .docx or PDF").
- **`search_files` busca dentro de los documentos** (TASK-033, 2026-12-05; antes los saltaba). Usa el mismo texto extraído que `read_file`, así que `ruta:línea:` coincide con sus números de línea y la IA sigue con `start_line`. La extracción cuenta contra el presupuesto de 10 s de la búsqueda: cada documento se extrae con el plazo menor entre 30 s y lo que quede; si se agota, la búsqueda se corta y el resumen dice "N PDF/Word/Excel documents not checked" para repetirla con una ruta o `glob` más estrecho. Los documentos sin texto, dañados o de más de 32 MiB no rompen la búsqueda: se cuentan como "skipped N unreadable". El resumen también dice cuántos documentos se buscaron. La caché sube a 16 documentos y 32 MiB de texto para que una segunda búsqueda en la misma carpeta no vuelva a extraer. Cambia la descripción de `search_files` (prompt del protocolo v2, ADR-0018).

## Alternativas

- **Herramienta aparte (`read_document`)**: la IA tendría que saber cuál usar; con `read_file` le basta la herramienta que ya usa, y el formato (líneas numeradas, `start_line`) es el mismo. El coste es que la cabecera debe dejar claro que no se puede editar.
- **Servidor MCP o herramientas del sistema** (`pdftotext`, `textutil`, LibreOffice): exigen instalar algo o dependen del equipo; ADR-0021 los dejaba abiertos, pero leer documentos es tan común que debe venir de serie.
- **Excelize / unidoc**: excelize (BSD-3) sirve, pero arrastra dependencias para algo que la biblioteca estándar resuelve en unas 1000 líneas propias; unidoc es AGPL o de pago.
- **Extraer en una goroutine con plazo**: un bucle del lector dejaría la goroutine girando para siempre dentro del motor. El proceso hijo se puede matar.
- **Subir el archivo al chat del proveedor**: depende de los límites de cada plan gratuito y obligaría a automatizar la subida de archivos en la página del proveedor, otra forma de interactuar con el sitio que habría que decidir aparte (ADR-0016).
- **OCR de PDF escaneados**: pesado (Tesseract o un modelo) y fuera del alcance de F3; el error lo explica y propone pedir una versión con texto.

## Consecuencias

- Cambia la descripción de `read_file`, `read_files` y `search_files`, es decir, el prompt del protocolo v2: llega a un chat abierto solo con `fresh_conversation` (ADR-0018).
- La calidad del texto de un PDF depende de cómo se generó: columnas, tablas dibujadas y fuentes sin tabla Unicode pueden salir desordenadas o con caracteres raros. Se mide con documentos reales en la prueba manual y en TASK-017.
- Escribir o editar PDF, Word y Excel sigue fuera (tarea aparte de F3). La IA puede crear, por ejemplo, un `.md` o `.csv` con el resultado.
- El motor necesita poder ejecutarse a sí mismo (`os.Executable`). En el kit el binario está fuera de `~/Documents` (ver Aprendizajes de CLAUDE.md sobre TCC), así que no cambia nada de la instalación.

## Prueba manual (2026-12-02)

Juan Diego pidió a Gemini leer una tesis en PDF de su carpeta de Descargas. `read_file` funcionó, pero el texto salió con las letras desplazadas (`4)` por `la`) y la IA recurrió a `pdftotext` por terminal, que solo existe porque Juan Diego lo tiene instalado con Homebrew. Causa: el PDF lo imprimió Firefox (Skia) con fuentes Type 3, que traen `/Encoding` propia y tabla `ToUnicode`; la biblioteca solo usaba la `ToUnicode` si la fuente no tenía `/Encoding`. Además leía de nuevo la fuente en cada cambio de fuente y los anchos en cada carácter (descomprimiendo su flujo de objetos cada vez).

Decisión: la biblioteca se copia al repositorio (`engine/internal/pdf`) para corregirla: la `ToUnicode` manda (PDF 32000-1, 9.10.2), y las fuentes, su nombre y sus anchos se leen una vez por página. Con los tres PDF reales de la prueba (14 y 31 páginas, hasta 13 MiB) el texto sale legible y la extracción baja de 4,3 s y 5,8 s a 0,8 s y 0,1 s. La prueba `TestPDF` incluye fuentes con códigos propios y `ToUnicode` (`doctexttest.PDFOptions.CustomCodes`), y falla si se quita el arreglo.

Se descartó usar PDFKit de macOS por `osascript` (lee bien el mismo PDF, sin instalar nada): sería código solo de macOS, con un proceso más y menos control de los límites. Queda como opción si aparecen PDF que la biblioteca no pueda leer.

## Actualización 2026-12-09 (TASK-060): PowerPoint, fórmulas de Excel y páginas sin texto

- **`.pptx` (y `.pptm`, `.potx`, `.ppsx`…)** se lee con `read_files` y se busca con `search_files`, en el mismo proceso hijo (`agentd __doctext pptx`) y con los mismos límites de tiempo y de partes XML. El texto va por diapositiva en el orden de `sldIdLst`: `[slide N of M]`, el título con `# `, el cuerpo, las tablas como `| a | b |` y, tras `[notes]`, las notas del orador. No se leen pies, fechas ni números de diapositiva, ni la imagen de las notas, ni el texto de imágenes o gráficos. Una diapositiva sin texto dice `[no text on this slide]`; una presentación entera sin texto da `no_text`. Hasta 2000 diapositivas. Un XML anidado a más de 512 niveles se rechaza como dañado. `.ppt` antiguo sigue sin leerse ("save it as .pptx or PDF").
- **Fórmulas de Excel**: `read_files {files:[{path, formulas: true}]}` muestra cada celda con fórmula como `C2: =SUM(A2:B2) → 5` (coordenada, fórmula y último valor guardado; sin valor, solo la fórmula). Las fórmulas compartidas dicen de qué celda principal vienen. Sin `formulas` todo sale como antes. Internamente es la variante `doctext.XLSXFormulas` (mismo formato, otra extracción): así la caché de documentos y el proceso hijo no necesitan un parámetro nuevo. `read_more` conserva `formulas` al seguir la lectura.
- **PDF con páginas sin texto**: cada una dice `[page N: no text; it looks like a scanned image]` y la cabecera de la lectura añade `[note: K of M pages have no text (…): 2, 4]` (`Doc.Note`). Un PDF sin ninguna página con texto sigue dando `no_text`.
- Primer mensaje: 12317 → 12539 bytes (+222). Sin cambio de esquema, de `ipc.ProtocolVersion` ni de extensión; las descripciones nuevas llegan a un chat abierto solo con `fresh_conversation`.

# ADR-0050: Web legible, descargas a archivo y búsqueda con la del chat

- Fecha: 2026-12-09
- Estado: Aceptada la parte de páginas y descargas (TASK-059, implementada). La búsqueda es una **propuesta** hasta la prueba real de Juan Diego en ChatGPT y Gemini (`docs/validacion/busqueda-web.md`); su resultado se anota abajo, en "Resultado de la prueba".
- Amplía ADR-0021 (`http_request` es una facilidad de red) y ADR-0029 (contenido externo).

## Contexto

- En la beta, "investiga esto" gastaba el cupo del chat en HTML: `http_request` devolvía la página tal cual, cortada en 80 KB. Medido con un artículo real de Wikipedia (213 KB de HTML): la IA recibía 82 KB de etiquetas, estilos y menús, y los datos del artículo empezaban pasado el byte 48 000. En ChatGPT gratis ese resultado ni siquiera cabe en un mensaje.
- Buscar en Bing, DuckDuckGo o Google por HTTP no dio resultados útiles: los buscadores bloquean a los clientes automáticos o devuelven páginas dibujadas con JavaScript. Rasparlos además va contra sus condiciones.
- ChatGPT y Gemini traen su propia búsqueda web, también en los planes gratuitos. El producto no tiene infraestructura propia (ADR-0045): un servicio de búsqueda nuestro queda descartado.

## Decisión

1. **Una página llega como texto legible** (`http_request {as: "text"}`, por defecto cuando la respuesta es HTML): título, descripción, el texto con encabezados, listas y tablas en Markdown sencillo, y los enlaces numerados al final (`texto [n]` y `[n] https://…`, hasta 150). Sin etiquetas, scripts, estilos, formularios ni menús (`<nav>`, selectores de idioma con `hreflang`; sin `<main>` ni `<article>`, también el pie y las barras laterales). Las cabeceras se reducen a tipo, idioma, fecha y `Location`. El artículo de Wikipedia de arriba pasa de 82 KB recortados a 22 KB con el artículo entero.
2. **`as: "raw"`** conserva lo de antes (el cuerpo tal cual y todas las cabeceras).
3. **Guardar a archivo**: `save_as: "<ruta>"` guarda el cuerpo (binario incluido, hasta 32 MB) en la carpeta del chat como un cambio de archivo: la tarjeta de aprobación dice dónde se guarda y si reemplaza un archivo, la escritura es atómica, guarda antes el registro de deshacer (ADR-0028) y el archivo sale en "Archivos de esta tarea". Si el archivo cambió entre la propuesta y la descarga, no se toca. Una respuesta que no es 2xx no se guarda: se muestra. `as: "file"` sin ruta lo guarda entre los archivos de la tarea (TASK-056).
4. **Límites**: se analizan hasta 5 MB de HTML y se devuelven hasta 256 KB de texto; lo que no quepa en un mensaje lo recorta el bucle con `read_more`, como cualquier resultado. El análisis es el del paquete `golang.org/x/net/html` (recorre la entrada una vez, sin ejecutar nada), en el motor y sin proceso aparte. Si el árbol es demasiado profundo para el analizador, queda el texto suelto. Juegos de caracteres: UTF-8, Latin-1 y Windows-1252; con otro, el resultado avisa que pueden salir letras mal.
5. **Sin JavaScript**: una página que se dibuja en el navegador sale casi vacía y el resultado lo dice ("probably builds its content with JavaScript… try another source or your chat's own web search") en vez de devolver nada.
6. **El resultado es contenido externo** (ADR-0029), como antes.
7. **Búsqueda (propuesta)**: la IA usa la búsqueda propia de su chat cuando la tiene. La descripción de `http_request` lo dice ("Not for web searches: search engines block it; use your chat's own web search if you have one"). El motor no raspa buscadores. Falta comprobar con la prueba real que, después de buscar, el modelo vuelve al protocolo (bloques y llamadas) en vez de seguir en prosa.
8. **Si la búsqueda del chat no es fiable**: un conector de búsqueda del catálogo que no pida clave al usuario (ADR-0041). Hoy no hay uno revisado; se decide con el resultado de la prueba.

## Costo

- El primer mensaje de cada conversación pasa de 12150 a 12317 bytes (+167: `as`, `save_as` y la frase de búsqueda).
- Banco: tarea 9 nueva, "Investigar en una página" (el artículo de Wikipedia de arriba). Con el protocolo de la línea base, la lectura es de 82 KB; con este, 22 KB. La medición con chats reales es de Juan Diego (TASK-066).

## Alternativas descartadas

- **Extraer el contenido con un algoritmo tipo Readability** (puntuación de bloques por densidad de texto): más preciso en algunos sitios de noticias, pero se equivoca de forma silenciosa (pierde tablas, listas o el texto entero). Se prefiere una regla simple y predecible: `<main>`/`<article>` si tienen texto, si no la página sin menús ni pie, y `raw` siempre a mano.
- **Ejecutar JavaScript (un Chrome sin ventana en el motor)**: cientos de MB, otro proceso que controlar y una superficie de ataque grande. Las páginas que lo necesitan se leen mejor con la búsqueda del chat o con su API.
- **Raspar buscadores desde el motor**: bloqueado en la práctica y contra sus condiciones.
- **Un servicio de búsqueda propio o una API de pago**: contradice ADR-0045.
- **Convertir la página a texto en un proceso hijo, como los documentos (ADR-0025)**: el lector de PDF puede quedarse en un bucle; el analizador de HTML de Go no (una sola pasada, entrada acotada). No vale el costo de un proceso por petición.

## Consecuencias

- Un guion o una prueba que espere el HTML de una página en el resultado debe pedir `as: "raw"`.
- `save_as` es la segunda herramienta, después de `apply_patch`, que escribe archivos de la carpeta con su registro de deshacer: usa `workspace.PlanSave` y `SaveData`, que pasan por la misma escritura atómica.
- La guía de la prueba de búsqueda está en `docs/validacion/busqueda-web.md`.

## Resultado de la prueba

Pendiente (Juan Diego).

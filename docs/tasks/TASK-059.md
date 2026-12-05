# TASK-059: Web legible: texto de páginas, descargas a archivo y búsqueda

- Estado: Pendiente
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

- [ ] Pruebas de `internal/httpreq`: una página HTML de 200 KB devuelve su texto en menos de 10 KB con los enlaces; `raw` no cambia; un binario se guarda con sus bytes exactos.
- [ ] Decisión de búsqueda escrita en un ADR con lo que pasó en ChatGPT y Gemini reales (Juan Diego corre la prueba).
- [ ] Banco: una tarea de investigación con una fuente conocida gasta menos bytes que la línea base.

## Evidencia

## Notas

- La extracción no ejecuta JavaScript: una página que se dibuja en el navegador saldrá vacía. Decirlo en el resultado en vez de devolver nada.

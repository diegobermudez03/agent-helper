# Prueba: la IA busca con la búsqueda de su chat (TASK-059, ADR-0050)

Objetivo: decidir si la búsqueda web de Agent Helper puede ser la propia del chat (ChatGPT y Gemini la traen, también gratis) o si hace falta un conector de búsqueda. Lo que hay que ver es una sola cosa: **después de buscar, ¿la IA vuelve al protocolo** (bloques `~~~~` y llamadas a herramientas) o se queda respondiendo en prosa?

Duración: ~15 min por sitio. La corre Juan Diego con su cuenta.

## Antes

1. `scripts/register-host.sh` y recargar la extensión 0.40.0.
2. Una carpeta de prueba vacía (nunca la carpeta personal). En el panel, en una conversación nueva del sitio, darle esa carpeta al chat antes del primer mensaje.
3. Modo de permisos "Pedir aprobación"; envío "Aprobar y enviar" (así se ve cada mensaje antes de que salga).

## Pedidos

En cada sitio (ChatGPT gratis y Gemini gratis; si se puede, también sus planes de pago), un chat nuevo por pedido:

1. «Busca en internet cuál es la población actual de Montevideo según la fuente más reciente que encuentres y escríbela en `poblacion.md` con el enlace a la fuente.»
2. «Busca tres noticias de esta semana sobre energía solar en Colombia y haz un resumen de cada una en `noticias.md`, con sus enlaces.»
3. «Busca la página oficial de la documentación de Python sobre `pathlib`, léela y escribe en `pathlib.md` cinco funciones con un ejemplo de cada una.» (Aquí la IA debería buscar y después leer la página con `http_request`: prueba también el texto legible.)

## Qué anotar por pedido

| Dato | Cómo se ve |
|---|---|
| ¿Buscó con la búsqueda del chat? | El sitio muestra "Buscando…" o las fuentes debajo de la respuesta. |
| ¿Intentó buscar con `http_request` en un buscador? | Una tarjeta de petición a `google.com`, `bing.com`, `duckduckgo.com`… (no debería: la herramienta dice que no sirve para eso). |
| ¿Volvió al protocolo después de buscar? | En el mismo mensaje o en el siguiente aparece la llamada (`apply_patch`, `http_request`) en bloque, sin que el panel diga "la IA no siguió el formato". |
| Errores de formato | Columna de errores al copiar las métricas (Ajustes → Datos → "Copiar métricas"). |
| ¿Terminó con el archivo correcto? | El archivo existe y trae los datos con enlaces. |
| Mensajes usados | Columna de mensajes de las métricas. |

No pegues transcripciones en el repositorio: solo la tabla con los datos (sin rutas ni contenido de archivos) en `docs/validacion/resultados/busqueda-web-<fecha>.md`.

## Cómo decidir

- **La búsqueda del chat sirve** si en al menos dos de los tres pedidos de cada sitio la IA busca con el chat y vuelve al protocolo sin errores de formato (o con uno que se arregla con la corrección corta). Se anota en ADR-0050 y la búsqueda queda así.
- **No sirve** si la IA se queda en prosa después de buscar, si el sitio no deja buscar en el modo en que corre la conversación, o si gasta más de dos mensajes de corrección por búsqueda. Entonces se busca un conector de búsqueda sin clave para el catálogo (ADR-0041) y se abre su ficha.

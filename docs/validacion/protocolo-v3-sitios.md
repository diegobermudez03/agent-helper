# Protocolo v3 en los sitios reales: comprobar los bloques

TASK-049 cambia cómo responde la IA: la respuesta final, la memoria y los textos largos de un archivo van en bloques entre cuatro tildes (`~~~~`), con la etiqueta (`@final`, `@memory`, `@b1`) en la primera línea de dentro. El sitio de pruebas los lee bien en sus variantes de ChatGPT, Gemini y DeepSeek (`E2E_ONLY=v3`), pero falta confirmar que cada chat real muestra el bloque de forma que la extensión recupere su texto exacto. Esta guía es esa prueba: unos 10 minutos por sitio.

Antes: `scripts/register-host.sh` y recargar la extensión 0.23.0 en `chrome://extensions` (motor y extensión deben ser los dos de esta versión: si no, el panel dice que hay que actualizar uno).

## 1. Que el chat repita tres respuestas y la extensión las lea

En una conversación nueva de cada sitio (ChatGPT, Gemini y DeepSeek; en el plan gratis basta), pega este mensaje:

````text
Repite exactamente el texto que va entre las líneas INICIO y FIN, sin cambiar nada, sin añadir nada antes ni después y sin ponerlo dentro de otro bloque de código.
INICIO
Leo el archivo.
```json
{"type":"tool_calls","calls":[{"tool":"apply_patch","args":{"path":"notas.md","base_version":"new","content_block":"b1"}}]}
```
~~~~
@b1
# Notas "de prueba"
Ruta: C:\Users\ana


Dos líneas vacías arriba.
```python
print("hola\n")
```
~~~~
~~~~
@final
Listo: creé **notas.md**.

| Archivo | Líneas |
|---|---|
| notas.md | 9 |
~~~~
~~~~
@memory
Goal: probar los bloques
~~~~
FIN
````

Cuando el chat termine de responder:

1. En la pestaña del chat, abre las herramientas de desarrollo (Cmd+Opción+I) → Consola.
2. En el selector de contexto de arriba a la izquierda de la consola (dice "top"), elige **Agent Helper**.
3. Pega y pulsa Enter:

   ```js
   AH.messageText(AH.inspectPage().variant.messages('assistant').at(-1))
   ```

4. Copia lo que imprime (sin rutas ni datos tuyos: es el texto de prueba) y déjalo en `docs/validacion/resultados/protocolo-v3-<sitio>.md`.

Qué mirar:

- Se ven **tres bloques de tildes** (`~~~`, `~~~~` o más) cuyas primeras líneas son `@b1`, `@final` y `@memory`, y un bloque con el JSON.
- Dentro de `@b1` siguen las **dos líneas vacías** seguidas, la ruta `C:\Users\ana` con su barra y el bloque ` ```python ` completo.
- La tabla y el `**notas.md**` de `@final` llegan como Markdown (con `|` y `**`), no como texto ya formateado.

Si el chat no lo repite tal cual (lo resume, lo mete en otro bloque o quita las tildes), anótalo: eso también cuenta como resultado.

## 2. Una tarea real

En el mismo sitio, en un chat nuevo al que le diste acceso a una carpeta de prueba ("Ajustes del chat" → "Dar acceso a una carpeta…"; nunca la carpeta personal de un equipo de trabajo), pide algo que termine con un archivo y una respuesta larga, por ejemplo la tarea 1 del banco (`node scripts/bench.mjs tareas`). Al terminar, Panel → Ayuda → "Copiar métricas" y pega la fila de la tarea en el mismo archivo de resultados. Lo que importa: la columna de errores de formato.

## Qué decide

- Si en los tres sitios la consola muestra los bloques intactos: se fija `~~~~` como delimitador y TASK-049 queda cerrada con la medición del banco frente a la línea base v2.
- Si un sitio pierde algo (la etiqueta, las líneas vacías, las tildes): la sesión siguiente ajusta el adaptador de ese sitio o cambia el delimitador a cuatro acentos graves (el motor ya acepta los dos).

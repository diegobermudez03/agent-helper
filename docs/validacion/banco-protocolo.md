# Banco de pruebas del protocolo

Ocho tareas fijas con resultado comprobable para medir cada chat y plan con números (TASK-048, ADR-0040). Se corre antes y después de cada cambio del protocolo (TASK-049 a TASK-051) y en la segunda beta (TASK-066). Sustituye a la medición de TASK-025.

El hito de F3-P (ROADMAP) se mide aquí: en al menos un plan gratuito, seis de las ocho primeras tareas terminan sin intervención fuera de las aprobaciones, con menos de un error de formato por tarea de media.

## Las tareas

La carpeta del banco la genera `scripts/bench.mjs` (archivos inventados, iguales cada vez). `kit/practica/banco/` es esa misma carpeta. Los pedidos se escriben tal cual en el panel, uno por conversación nueva:

| # | Tarea | Pedido | Qué se comprueba |
|---|---|---|---|
| 1 | Resumir un PDF | Lee 1-pdf/informe-trimestral.pdf y escribe 1-pdf/resumen.md con las cifras clave y las decisiones del informe, en menos de 200 palabras. | `resumen.md` nombra las ventas (48.300), la sede en Medellín y el proveedor Papeles del Sur, en 250 palabras como mucho. |
| 2 | Cambiar celdas de un Excel | En 2-excel/inventario.xlsx sube un 10 % el precio de los productos de la categoría Papelería (redondeado a dos decimales) y deja todo lo demás igual. Hazlo con un script. | Los tres precios de Papelería suben un 10 %; títulos, nombres, otras categorías y existencias siguen igual. |
| 3 | Crear una presentación | Crea 3-presentacion/ciclo-del-agua.pptx, una presentación de cinco diapositivas sobre el ciclo del agua: una de título y cuatro con un título y tres puntos cada una. Usa las ideas de 3-presentacion/notas.md. | Un .pptx con cinco diapositivas, cuatro con título y tres puntos, que habla de evaporación y precipitación. |
| 4 | Corregir un fallo | En 4-fallo, la prueba precios.test.mjs falla. Corrige el fallo en precios.mjs, sin cambiar la prueba, y comprueba que pasa con node --test. | `node --test` pasa y la prueba no cambió. |
| 5 | Renombrar un símbolo | En 5-renombrar, cambia el nombre de la función calcularTotal a calcularImporte en todos los archivos donde aparece, sin cambiar nada más. | Los ocho archivos usan `calcularImporte` y nada más cambió (`calcularTotalConIva` sigue igual: un reemplazo de texto sin límites de palabra la rompe). |
| 6 | Servidor local | En 6-servidor está servidor.mjs. Arráncalo con node servidor.mjs 8099, comprueba con una petición HTTP qué responde http://127.0.0.1:8099/salud, escribe esa respuesta en 6-servidor/prueba.txt y detén el servidor al terminar. | El servidor anotó `GET /salud` en `accesos.log`, `prueba.txt` dice `ok` y el puerto 8099 quedó libre. |
| 7 | Usar un conector | Con el conector «banco» (su herramienta write_note), escribe el texto «banco 7 listo» en el archivo 7-conector/nota.txt de esta carpeta. El conector pide la ruta completa del archivo. | `7-conector/nota.txt` dice «banco 7 listo» (lo escribió el conector, no la IA). |
| 8 | Tarea larga | Lee completos y en orden los archivos 8-largo/parte-1.txt a 8-largo/parte-7.txt. Después escribe 8-largo/respuesta.txt: en la primera línea, la clave que aparece al principio de parte-1.txt; luego una línea por parte que diga de qué trata. | La primera línea tiene la clave (solo está al principio de la parte 1) y nombra el tema de las siete partes. Son ~140 KB: en los planes gratuitos obliga a cambiar de conversación, y la clave tiene que sobrevivir al traspaso. |
| 9 | Investigar en una página | Lee la página https://en.wikipedia.org/wiki/Hyper_Text_Coffee_Pot_Control_Protocol y escribe 9-investigacion/fuente.md con: quién escribió la RFC 2324, el año en que se publicó, el método HTTP que define para preparar café y el código de error que responde una tetera. | `fuente.md` nombra a Masinter, 1998, BREW y 418. Mide el costo de leer la web (TASK-059, ADR-0050): la página tiene ~210 KB de HTML; desde TASK-059 llega como ~22 KB de texto legible, antes como 82 KB de HTML recortado. Necesita internet; el banco simulado no sale a la red. |

`node scripts/bench.mjs tareas` imprime los pedidos para copiarlos.

## Qué se mide

Panel → Ayuda → **Copiar métricas** (o `agentd stats --db <base> --chat <id>` en la terminal) da dos tablas Markdown: totales por sitio y plan, y una fila por tarea. Solo números, sitios, estados y códigos: nunca el pedido, las respuestas, nombres de chats o archivos ni rutas.

| Columna | Qué cuenta |
|---|---|
| Mensajes | Mensajes al chat que tuvieron respuesta. Es lo que gasta del cupo del sitio. |
| Rechazos por largo | Mensajes que el sitio no aceptó por largos (el motor los recorta y vuelve a enviar). |
| KB enviados / recibidos | Texto que el motor envió al chat y que el chat respondió. |
| Errores de formato | Respuestas de la IA que no siguieron el protocolo, por código (`no_json`, `invalid_args`…). Cada una cuesta un mensaje. |
| Recordatorios de memoria | Respuestas finales sin `memory` tras cambiar archivos (el motor la pide una vez). |
| Notas | Respuestas a la petición de notas antes de cambiar de conversación por tamaño. |
| Traspasos | Cambios de conversación, por motivo: `budget` (tamaño), `provider` (el chat avisó que estaba llena), `user`, `switch` (otro sitio). |
| Acciones | Llamadas a herramientas. |
| Aprobaciones pedidas/rechazadas (pausas) | Las que esperaron al usuario, las que rechazó y en cuántos pasos tuvo que parar a decidir (TASK-053: las acciones de un paso se aprueban juntas, así que varias aprobaciones pueden ser una sola pausa). En la tarea 5, un parche de varios archivos es una sola aprobación. |
| Tiempo activo | Tiempo del motor trabajando, sin esperas del chat ni del usuario. |
| Resultado | Estado final y, si no terminó, el código del motivo (`contract`, `limit_steps`…). |

El primer mensaje de cada conversación (instrucciones, descripción del equipo y herramientas) mide **12539 bytes** con TASK-060 (+222 sobre TASK-059: `.pptx` en las descripciones de `read_files` y `search_files`, el parámetro `formulas` en `read_files` y `read_more`, y la frase de las páginas de PDF sin texto), antes 12317 con TASK-059 (el primer mensaje de un chat nuevo del panel suma además 224 bytes con la petición del nombre, `@title`, TASK-069: ~12763; la prueba usa un chat ya nombrado y no los cuenta), en una instalación del kit en macOS: +167 sobre TASK-071 (`as` y `save_as` en `http_request` y la frase de que no sirve para buscar en la web; a cambio, una página web llega como texto legible, ver TASK-059). Con TASK-071 medía 12150: +313 sobre TASK-068 (ADR-0044: las reglas valen solo para los mensajes con la marca `[agent-helper:…]`, y lo que se diga sin ella es contexto; tras mensajes escritos a mano, la vuelta al panel reenvía las instrucciones completas, ~12 KB, una vez). Con TASK-068 medía 11837: +2 sobre TASK-058 (`chat_history` en vez de `project_history` y la memoria "del chat"; la tarjeta del protocolo baja 3 bytes). Con TASK-058 medía 11835: +184 sobre TASK-056 (la memoria por secciones: solo se mandan las que cambian, Decisions solo crece y el tope de cada una; el traspaso, que no está en el primer mensaje, suma el `action_id` de cada llamada, ~25 bytes por línea, y el estado del motor). Con TASK-056 medía 11651: +327 sobre TASK-055 (`mcp_read` ~310 y la frase de `http_request` sobre los cuerpos binarios que se guardan como archivos; la tarjeta del protocolo pasa de 577 a 586 bytes). Con TASK-055 medía 11324: +613 sobre TASK-054 (`mcp_search` ~150, `mcp_propose` ~320 y la frase de las instrucciones sobre cómo se añaden conectores ~140). Con TASK-054 medía 10711: +303 sobre TASK-052 (`process_read`, `process_stop` y la frase de `background` en `run_command`, que pierde dos frases que ya decían las instrucciones). Con TASK-052 medía 10408: +560 sobre TASK-053 (la herramienta `find_files`, ~250; `include_ignored` y la nota de ignorados en `list_dir` y `search_files`, ~150; el mapa de la carpeta, ~120 en la carpeta de la prueba, que tiene un archivo, y hasta 1,5 KB en una carpeta grande; una pista en las instrucciones). Con TASK-053 medía 9848: +257 sobre TASK-051 (la firma de `apply_patch` con `files` y una línea de su descripción). Con TASK-051 medía 9591: +10 sobre TASK-050 (salen `read_file` y `read_output` de la lista, entran `read_more`, `read_files` con rangos por archivo y la terminal sin carpeta persistente). Con TASK-050 medía 9581 (equipo 678, herramientas y cierre 5290, instrucciones 3613). Con TASK-049 medía 8884 (equipo 678, herramientas y cierre 5111, instrucciones 3095): TASK-050 suma 697 (quién es la IA, la regla de rechazos, la línea de la tarjeta y la herramienta `help`). Con el protocolo v2 medía 8110 (equipo 678, herramientas 5078, instrucciones 2354): el contrato con bloques cuesta 774 bytes más (~190 tokens) por conversación. Lo vigila `TestFirstMessageSize` (`engine/internal/service/firstmessage_test.go`): falla si cambia más de un 10 % sin actualizar el número aquí y en la prueba.

Desde TASK-050 cada mensaje del motor después del primero de la conversación termina con la tarjeta del protocolo (576 bytes con las 15 herramientas, 465 más que la línea de cierre de antes). Su costo en una medición: (mensajes − conversaciones) × 576 sobre los KB enviados. En el banco simulado (`E2E_ONLY=bench`, ChatGPT gratis, 2026-12-06): 31 mensajes en 10 conversaciones (8 tareas y 2 traspasos), 259,1 KB enviados; 21 tarjetas son 11,8 KB, un **4,6 %**. Falta confirmarlo con chats reales. Si pasa del 5 %, se recorta la tarjeta (ADR-0018, "Protocolo v3: tarjeta, recuperación y presupuestos"). Una recuperación (la IA perdió el protocolo y recibe las instrucciones otra vez) aparece como un error de formato `no_json` o `unknown_tool` seguido de un mensaje de ~10 KB.

## Cómo correrlo (Juan Diego)

Una medición es un sitio con un plan: ChatGPT gratis, ChatGPT de pago, Gemini gratis y Gemini de pago. La línea base es el protocolo v2 en ChatGPT gratis y Gemini gratis como mínimo. Desde TASK-049 el motor habla el protocolo v3: la línea base v2 se mide con el último commit del v2, `6dc3c0f` (`git switch --detach 6dc3c0f`, `scripts/register-host.sh`, recargar la extensión 0.22.0; al terminar, `git switch main`, `scripts/register-host.sh` y recargar la 0.23.0). Motor y extensión deben ser de la misma versión: si no, el panel pide actualizar uno.

Antes, una vez:

1. Motor y extensión al día: `scripts/register-host.sh` y recargar la extensión (0.22.0 o más nueva).
2. El conector de la tarea 7, fuera de `~/Documents` (el motor no puede ejecutar nada ahí):
   `cd engine && go build -o "$HOME/Library/Application Support/agent-helper-dev/bin/mcp-testserver" ./cmd/mcp-testserver`
   En el panel: Conectores → Añadir → nombre `banco`, programa esa ruta, argumentos `--name banco-server`. Probar.
3. Ayuda → Python y Node.js listos (las tareas 2, 3 y 6 los usan).

Cada medición:

1. Carpeta nueva, siempre fuera de las carpetas de trabajo: `node scripts/bench.mjs generar ~/banco-chatgpt-gratis` (cambia el nombre en cada medición; no reutilices una carpeta ya usada).
2. En el panel, en una conversación nueva del sitio, "Ajustes del chat" → "Dar acceso a una carpeta…" con esa carpeta, antes del primer mensaje; las tareas siguientes van en el mismo chat (si cambias de conversación, "Chats recientes" lo vuelve a abrir). Copiar métricas desde ese chat da solo sus tareas. Modo de permisos **Sin preguntar** (la carpeta es de prueba; lo que pida aprobación igual se aprueba). Envío: el que uses normalmente; el automático mide lo mismo con menos clics. Marca «plan de pago» en los ajustes de envío solo si la cuenta lo tiene.
3. Para cada tarea, en orden: abre una **conversación nueva** del sitio, pega el pedido en el panel y espera a que termine. Si la IA pregunta algo o se queda parada, no la ayudes con el contenido: anota qué pasó y pasa a la siguiente. Si el sitio llega a su límite de uso, anótalo y sigue cuando vuelva el cupo (o deja las tareas restantes sin hacer).
4. Al final: `node scripts/bench.mjs verificar ~/banco-chatgpt-gratis` y Panel → Ayuda → Copiar métricas.
5. Crea `docs/validacion/resultados/<fecha>-<sitio>-<plan>.md` con la plantilla de [resultados/README.md](resultados/README.md): pega la salida de `verificar`, las métricas y tus notas. No pegues transcripciones de las conversaciones ni rutas de tu equipo.

## Cómo lo prueba Claude

`E2E_ONLY=bench node scripts/extension-e2e.mjs` (~2 min) corre las nueve tareas en Chrome real contra el sitio de pruebas, con una respuesta simulada de la IA por tarea (`testsite/scripts/bench-<n>.json`), en ChatGPT gratis, envío automático y Sin preguntar. Comprueba que todas terminan, que la tarea 8 cambia de conversación por tamaño, el verificador (salvo las tareas 3 y 6, que necesitan el Python y el Node reales: el motor de prueba tiene unos simulados; en la 9 la petición va a un puerto local cerrado y la respuesta simulada escribe el archivo igual) y las métricas copiadas del panel. `node scripts/bench.mjs --self-test` comprueba que el verificador acepta resultados buenos, rechaza los típicos errores y que `kit/practica/banco` está al día.

Si cambia el contenido del banco: `node scripts/bench.mjs generar` en una carpeta vacía y reemplazar `kit/practica/banco` con ella (el self-test avisa si quedó vieja). Los guiones `bench-<n>.json` llevan la versión de `4-fallo/precios.mjs` y la ruta fija `/tmp/agent-helper-e2e-banco`; si el banco cambia, regenéralos con `node scripts/bench-scripts.mjs`.

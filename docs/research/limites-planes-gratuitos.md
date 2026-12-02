# Límites de los planes gratuitos (ChatGPT y Gemini)

Consultado el 2026-12-01 con búsqueda web. **Fuentes secundarias** (blogs y guías que citan los centros de ayuda); OpenAI y Google cambian estos límites sin aviso y no publican todos. Verificar en el uso real con la extensión antes de fijar números en el código.

## Archivos

| | ChatGPT gratis | Gemini gratis |
|---|---|---|
| Subidas | ~3 archivos cada 24 h ([fast.io](https://fast.io/resources/chatgpt-free-upload-limit/), [ai-toolbox](https://www.ai-toolbox.co/chatgpt-management-and-productivity/chatgpt-file-upload-limits-2026)) | Hasta 10 archivos por prompt; sin tope diario publicado ([otio](https://otio.ai/blog/gemini-file-upload-limit-research-workflow), [onefileapp](https://onefileapp.com/blog/ai-file-upload-limits-compared)) |
| Tamaño | 512 MB por archivo; hojas de cálculo ~50 MB; imágenes 20 MB | 100 MB por documento; video 2 GB |
| Tipos | Documentos, hojas, imágenes | Fuentes en conflicto sobre código y hojas de cálculo en el plan gratuito |

**Conclusión:** subir archivos no sirve como canal de cada turno. En ChatGPT gratis se acaba en 3 subidas al día. En Gemini es posible, pero los archivos también ocupan el contexto. El canal principal es el texto pegado; la subida nativa queda para casos puntuales (una imagen, un PDF grande que la IA debe "ver") y siempre con el usuario consciente del consumo.

## Mensajes y contexto

| | ChatGPT gratis | Gemini gratis |
|---|---|---|
| Mensajes | ~10 mensajes cada 5 h con el modelo principal; después pasa a un modelo "mini" o pide esperar ([chatai.guide](https://chatai.guide/limits/chatgpt-free-plan-limits/), [theaijournal](https://theaijournal.co/2026/05/chatgpt-free-limits-2026/)) | Desde mayo de 2026, límite por cómputo (complejidad, modelo y largo del chat), con renovación cada 5 h y tope semanal; sin número publicado ([ai-toolbox](https://www.ai-toolbox.co/gemini-management-and-productivity/gemini-usage-limits-2026)) |
| Contexto | No publicado para el plan gratuito | ~32k tokens ([ai-toolbox](https://www.ai-toolbox.co/gemini-management-and-productivity/gemini-usage-limits-2026)) |
| Largo de un mensaje | No publicado; ninguna fuente da un tope en caracteres | No publicado |

## Consecuencias para el protocolo

- **Cada mensaje es caro.** Una iteración de 100 mensajes no cabe en el modelo principal de ChatGPT gratis (10 cada 5 h) y en Gemini gratis llena 32k tokens rápido. No hay que limitar los mensajes a 8 por iteración, pero sí **reducirlos por diseño**:
  - Varias llamadas a herramientas por mensaje (el contrato ya lo permite) y herramientas "gruesas": leer varios archivos de una vez, buscar y leer en una llamada, aplicar varios cambios en un parche.
  - Resultados compactos: recortar salidas, resumir listados, mandar solo lo nuevo.
  - La actualización de memoria del proyecto va **dentro** del mensaje final, no como mensajes aparte.
- **Varias sesiones por chat lógico** (traspaso a un chat nuevo cuando el actual crece) pasa de opcional a necesario, sobre todo con Gemini.
- **Tamaño de cada mensaje**: medirlo en la práctica por sitio (la extensión puede detectar el error de "mensaje demasiado largo") y fijar un tope conservador por adaptador; partir resultados grandes en vez de pegarlos enteros.
- **Avisar al usuario** cuando ChatGPT cambia al modelo mini: la calidad cae y el agente se equivoca más.

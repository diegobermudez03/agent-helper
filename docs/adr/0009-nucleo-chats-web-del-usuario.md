# ADR-0009: El núcleo del producto son los chats web del usuario

- Fecha: 2026-11-29
- Estado: Aceptada (decisión de Juan Diego)

## Contexto

El brief (`PROJECT.md`, generado a partir de un documento hecho con IA) ponía como núcleo una API oficial o un modelo local, y dejaba los chats web como opción condicionada a "un canal permitido". Juan Diego aclaró que esa no es la visión del producto y que, cuando su palabra y el documento difieran, manda su palabra.

## Decisión

- El producto conecta las **cuentas gratuitas que el usuario ya tiene** en ChatGPT, Gemini, DeepSeek y similares con la app, que hace de intermediaria y le da a esa IA capacidad de actuar: leer y editar archivos del proyecto, correr herramientas, con permisos y aprobación del usuario.
- **Ollama es solo para desarrollo y pruebas**: probar el motor sin depender de un sitio web. No es una función del producto ni se anuncia.
- Las APIs oficiales de pago no son el núcleo. Si algún día se agregan, serán una opción secundaria.
- Conectar la cuenta del usuario es el camino principal, no un extra. La vía concreta (adaptador manual, MCP desde el chat o extensión de Chrome) se decide en D3 (ADR-0010).

## Riesgos

- **Condiciones de uso**: TASK-011 (ADR-0010) encontró que OpenAI y Anthropic prohíben literalmente que un programa opere o lea su chat web, y que Google lo restringe vía robots.txt; DeepSeek sin verificar. La decisión del núcleo (usar la cuenta del usuario) se mantiene; la vía para conectarla (copiar y pegar, MCP desde el chat, o extensión que opera la pestaña) es la decisión D3, con opciones y riesgos en ADR-0010.
- **Fragilidad**: los sitios cambian su interfaz sin aviso. Los adaptadores por variante y el estado `ui_unrecognized` del brief siguen siendo necesarios.
- **Límites de las cuentas gratuitas** (mensajes por hora, modelos más pequeños): el agente debe gastar pocos turnos y enviar contexto compacto.

## Consecuencias

- `PROJECT.md` y `ROADMAP.md` se actualizan con esta visión. ADR-0004 sigue vigente solo como modelo de pruebas.
- El historial vive en la conversación del sitio web: el motor envía en cada turno lo nuevo (resultados de herramientas), no todo el historial. Eso también resuelve la "memoria entre mensajes" del chat.
- El costo de infraestructura sigue siendo casi nulo: la IA la pone la cuenta del usuario.

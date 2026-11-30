# ADR-0009: El núcleo del producto son los chats web del usuario

- Fecha: 2026-11-29
- Estado: Aceptada (decisión de Juan Diego)

## Contexto

El brief (`PROJECT.md`, generado a partir de un documento hecho con IA) ponía como núcleo una API oficial o un modelo local, y dejaba los chats web como opción condicionada a "un canal permitido". Juan Diego aclaró que esa no es la visión del producto y que, cuando su palabra y el documento difieran, manda su palabra.

## Decisión

- El producto conecta las **cuentas gratuitas que el usuario ya tiene** en ChatGPT, Gemini, DeepSeek y similares con la app, que hace de intermediaria y le da a esa IA capacidad de actuar: leer y editar archivos del proyecto, correr herramientas, con permisos y aprobación del usuario.
- **Ollama es solo para desarrollo y pruebas**: probar el motor sin depender de un sitio web. No es una función del producto ni se anuncia.
- Las APIs oficiales de pago no son el núcleo. Si algún día se agregan, serán una opción secundaria.
- El puente de Chrome (F2) y el adaptador manual de texto (TASK-010) pasan a ser el camino principal, no un extra.

## Riesgos

- **Condiciones de uso**: algunos proveedores restringen operar su chat web de forma automatizada (el brief ya citaba la restricción de ChatGPT individual). La decisión del núcleo está tomada; TASK-011 ya no decide *si* se hace, sino *cómo* hacerlo con el menor riesgo por proveedor (operación visible en la pestaña del usuario, acciones iniciadas por él, adaptador manual como respaldo) y qué conviene consultar con un abogado antes de vender.
- **Fragilidad**: los sitios cambian su interfaz sin aviso. Los adaptadores por variante y el estado `ui_unrecognized` del brief siguen siendo necesarios.
- **Límites de las cuentas gratuitas** (mensajes por hora, modelos más pequeños): el agente debe gastar pocos turnos y enviar contexto compacto.

## Consecuencias

- `PROJECT.md` y `ROADMAP.md` se actualizan con esta visión. ADR-0004 sigue vigente solo como modelo de pruebas.
- El historial vive en la conversación del sitio web: el motor envía en cada turno lo nuevo (resultados de herramientas), no todo el historial. Eso también resuelve la "memoria entre mensajes" del chat.
- El costo de infraestructura sigue siendo casi nulo: la IA la pone la cuenta del usuario.

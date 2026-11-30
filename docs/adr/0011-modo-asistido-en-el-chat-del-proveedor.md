# ADR-0011: Modo asistido dentro del chat del proveedor; el escritorio es solo el motor

- Fecha: 2026-11-29
- Estado: Aceptada (decisión D3 de Juan Diego)

## Contexto

ADR-0009 fija el núcleo: la cuenta gratuita del usuario en ChatGPT, Gemini, DeepSeek… con una IA que actúa en su equipo. ADR-0010 y la [investigación de extensiones](../research/extensiones-de-terceros-chats-web.md) mostraron que operar el chat de forma automática choca con los términos de OpenAI y Anthropic, y que MCP SuperAssistant resuelve algo parecido sin enviar mensajes solo: la extensión prepara el texto y la persona pulsa enviar.

## Decisión

1. **El usuario trabaja en el chat del proveedor**, no en un chat nuestro. La extensión de Chrome añade a esa página lo necesario: el prompt inicial con el contrato y las herramientas, tarjetas para aprobar cambios (diff) y el resultado de cada herramienta listo para enviar.
2. **Modo asistido**: la extensión escribe en el cuadro de texto del chat y **el usuario pulsa enviar** cada mensaje. La extensión lee la respuesta visible para detectar las llamadas a herramientas, el motor las ejecuta (con aprobación cuando escriben) y la extensión deja el resultado en el cuadro para el siguiente envío. Proveedores: ChatGPT, Gemini y DeepSeek con cuentas gratuitas. Claude queda fuera por sus términos y su historial de aplicación (ADR-0010).
3. **Envío automático**: posible más adelante como opción por proveedor, apagada por defecto, con el riesgo explicado al usuario. Nunca para Claude. Fuera de la beta.
4. **El escritorio es solo el motor**: `agentd` corre en segundo plano, sin ventana. La extensión le habla por Native Messaging (host pequeño que hace de puente al socket de ADR-0007). Un instalador registra el host y el arranque del motor.
5. **Panel lateral de la extensión** (secundario): proyecto activo, carpetas autorizadas, historial de acciones y aprobaciones. Muestra lo que el chat no debe llenar de mensajes intermedios.
6. **Proyectos persistentes y compartidos entre proveedores** (se conservan): carpetas, permisos, historial de acciones y un resumen del proyecto que se puede pegar al empezar en otro chat (p. ej. pasar de ChatGPT a Gemini con el mismo proyecto).
7. **La app Wails de TASK-009 deja de ser la interfaz del producto.** Se conserva como consola de desarrollo para probar el motor; no se invierte más en ella.

## Cómo encaja con lo construido

- Motor, herramientas, permisos, diffs con versión base, persistencia y recuperación (TASK-002 a TASK-007): se reutilizan igual.
- El adaptador manual (TASK-010) ya separa "entregar el prompt" y "recibir la respuesta" en la interfaz `model.Exchange`. La extensión es otra implementación de `Exchange`: en lugar de imprimir y leer de la terminal, escribe en el chat y espera la respuesta que el usuario hizo enviar.
- La conversación vive en el sitio del proveedor; el motor envía en cada turno solo lo nuevo (ya lo hace el adaptador manual).
- La API de ejecuciones (ADR-0008) necesita un estado "esperando respuesta del chat" y notificar a la extensión cuando hay algo que insertar.

## Pendientes de diseño (se resuelven en las tareas de F2)

- **Aprobaciones**: tarjetas dentro de la página del chat, en el panel lateral, o ambas. Propuesta: la tarjeta va en el chat junto a la respuesta que la pidió y el panel lateral guarda el historial.
- **Elegir carpetas**: una extensión no puede abrir el selector de carpetas del sistema y obtener la ruta. Propuesta: el host nativo o el motor abre el diálogo del sistema al pedirlo la extensión.
- **Instalación y arranque**: instalador `.pkg` (o similar) que copia `agentd` y el host y registra el manifiesto de Native Messaging; el motor se lanza bajo demanda desde el host.

## Alternativas

- **Extensión sola, sin componente local**: no puede tocar archivos, correr pruebas ni servidores MCP locales. Descartada; hasta MCP SuperAssistant necesita un proxy local.
- **Seguir con un chat propio en la app de escritorio**: aleja al usuario de su chat y obliga a copiar y pegar o a automatizar. Descartada como interfaz principal.
- **Vía C, la extensión envía sola**: más fluida, pero va contra el texto de los términos. Queda como opción futura, apagada por defecto.

## Consecuencias

- F2 pasa a ser el centro del producto: host nativo, extensión con modo asistido, panel lateral y sitio de pruebas controlado.
- El instalador de macOS ya no empaqueta una app con ventana, sino el motor y el host. La firma de Apple sigue haciendo falta para distribuir (D6).
- Antes de invertir más allá del primer proveedor, validar el flujo asistido con 3–5 personas no técnicas: si un clic por paso molesta demasiado, se sabe temprano.

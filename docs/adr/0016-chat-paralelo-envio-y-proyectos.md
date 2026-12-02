# ADR-0016: Chat paralelo en el panel lateral, modos de envío y proyectos separados del directorio

- Fecha: 2026-12-01
- Estado: Aceptada (decisiones de Juan Diego). Reemplaza en parte a ADR-0011 (punto 3, envío automático), ADR-0014 (envío y panel) y ADR-0015 (panel dentro de la página, proyecto = carpeta).

## Contexto

Juan Diego describió la experiencia esperada (`IDEA_USO.txt`, fuera del repo): el usuario conversa en un chat paralelo al costado y el chat del proveedor queda como trabajo de fondo; los proyectos tienen memoria propia, distinta del directorio donde trabaja el agente; hay MCP gestionados por el motor; y debe poder trabajar sin aprobar cada mensaje. La [investigación de límites](../research/limites-planes-gratuitos.md) muestra que los mensajes del plan gratuito son el recurso escaso.

## Decisión

### Experiencia

- **El panel lateral nativo de Chrome (`chrome.sidePanel`) es el chat del producto.** El usuario escribe ahí; la extensión lleva el mensaje (con las instrucciones del protocolo) al chat del proveedor. Los mensajes intermedios se muestran como pasos del procesamiento, plegables, y solo la respuesta final se muestra como mensaje. Las aprobaciones de cambios (diff) van en el panel.
- **El chat del proveedor queda visible y es la fuente de la conversación**: el usuario puede mirarlo, y abrir el mismo proyecto en otro proveedor.
- **Marcas del protocolo** en los mensajes enviados y en las respuestas, para que al volver a una conversación compatible el panel la reconozca y la vuelva a mostrar. Un chat existente sin protocolo se puede usar; el chat lógico empieza en el primer mensaje con protocolo.

### Modos de envío

- **(a) Manual**: el usuario pulsa enviar en el chat del proveedor (lo que hay hoy). Respaldo para sitios donde los otros modos no funcionen.
- **(b) Aprobar y enviar, por defecto**: el usuario aprueba cada mensaje intermedio en el panel y la extensión lo envía en el chat del proveedor.
- **(c) Automático, opcional**: la extensión envía sin aprobación de cada mensaje (los cambios a archivos siguen pidiendo aprobación salvo que el usuario la delegue). Disponible para ChatGPT, Gemini y DeepSeek, con un aviso permanente de que puede incumplir los términos del proveedor y arriesgar la cuenta del usuario. Nunca para Claude.
- **Intervalo mínimo entre mensajes**, configurable (5 s por defecto), sumado al tiempo de procesamiento, para que el usuario pueda ver y detener lo que pasa y para racionar los mensajes del plan gratuito. El panel muestra el paso en curso, una cuenta regresiva y un botón de detener.
- **Sin camuflaje.** La extensión no intenta que el envío parezca humano: no hay aleatoriedad pensada para imitar a una persona, no se escribe por partes simulando tecleo y no se usan `chrome.debugger` ni otros medios para producir eventos con `isTrusted` verdadero en la página del proveedor. Si un sitio rechaza el envío hecho por la extensión, ese sitio queda en modo (a). Los botones de nuestro panel siguen exigiendo clics reales del usuario (protección contra scripts de la página).

### Proyecto y directorio

- **Proyecto** (lo gestiona el motor): nombre, contexto, memoria editable, historial de ejecuciones, chats asociados de cualquier proveedor, MCP habilitados.
- **Directorio de trabajo**: dónde opera el agente. Por defecto, la carpeta personal del usuario; el agente navega desde ahí hacia donde está el trabajo real, sin que el usuario tenga que entender rutas. El usuario puede elegir otra carpeta con el diálogo del sistema (ADR-0015). Protecciones que se mantienen: límites de raíz resistentes a enlaces, exclusión de archivos con secretos, aprobación de toda escritura.
- **La memoria la mantiene la IA**: el protocolo pide que la respuesta final de cada ciclo traiga la actualización de la memoria del proyecto, en el mismo mensaje (sin mensajes extra). El motor la guarda y la entrega al empezar en otro chat o proveedor.

### Protocolo y límites

- **Ciclo de iteración**: un mensaje del usuario abre el ciclo; los mensajes intermedios son llamadas a herramientas y resultados; un bloque final marcado lo cierra (respuesta + actualización de memoria).
- **Gastar pocos mensajes por diseño**: varias herramientas por mensaje, herramientas que hacen más por llamada (leer varios archivos, buscar y leer), resultados compactos y un tope de tamaño por sitio, partiendo los resultados grandes. El texto pegado es el canal principal; la subida nativa de archivos solo para casos puntuales.
- **Sin tope bajo de mensajes por ciclo**: el límite por defecto sube y es configurable.
- **Varias sesiones por chat lógico**: cuando la conversación del proveedor crece, la extensión abre una nueva y le pasa un traspaso; para el usuario sigue siendo el mismo chat.
- **MCP**: el motor ejecuta los servidores MCP; se configuran desde el panel; el protocolo le dice a la IA que existen y le da una herramienta para consultarlos y llamarlos, sin listarlos todos de entrada.

## Alternativas

- Mantener el panel dentro de la página (ADR-0015): no ocupa el costado ni funciona como chat paralelo. Se reemplaza.
- Solo modo (a): menor riesgo, pero obliga a ir y venir entre el panel y el chat en cada paso.
- Disfrazar el modo automático para que no se detecte: descartado. Es eludir los controles del proveedor; el costo lo pagaría la cuenta del usuario y sería una carrera sin fin.
- Directorio por defecto en una carpeta propia de la app: más acotado, pero obliga a usuarios no técnicos a entender carpetas. Se prefiere la carpeta personal con las protecciones del motor.

## Consecuencias

- Cambia el modelo de datos del motor (proyecto separado de la raíz) con una migración de los proyectos actuales.
- El protocolo pasa a una versión nueva (marcas, bloque final con memoria, herramientas nuevas): sube `ipc.ProtocolVersion` si cambian mensajes del IPC.
- La validación con personas (TASK-017) se hace al final, sobre esta experiencia.
- Con la carpeta personal como directorio por defecto, la exclusión de secretos y las rutas sensibles (p. ej. `~/.ssh`, `~/Library`) deben revisarse antes de la beta.

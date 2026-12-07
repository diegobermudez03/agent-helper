# TASK-069: La IA le pone nombre al chat

- Estado: Pendiente
- Fase: F3-X
- Depende de: TASK-068
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que cada chat tenga un nombre reconocible sin que el usuario lo escriba (ADR-0043).

## Alcance

- Protocolo v3: bloque opcional `@title` en la primera respuesta de un chat (fuera o dentro de una respuesta con llamadas). El primer mensaje de un chat nuevo lo pide en una línea. El lector lo acepta también suelto (como `@final`, TASK-058).
- El motor guarda el nombre si el chat aún no lo tiene de la IA ni del usuario (`title_source`); máx. 60 caracteres, una línea, sin marcas.
- Sin `@title`: primeras palabras del primer mensaje del usuario.
- Medir el primer mensaje (`TestFirstMessageSize`) y anotar el costo.

## Criterios de aceptación

- [ ] Pruebas del lector y del runner: `@title` en bloque y suelto; ignorado tras el primer nombre o si el usuario renombró.
- [ ] `E2E_ONLY=v3`: el guion trae `@title` y el panel muestra el nombre.

## Evidencia

## Notas

- Desde TASK-071 (ADR-0044), un chat de origen `site` (`chats.origin`, `store.OriginSite`: nació en una conversación con mensajes escritos a mano) no pide `@title`: el primer mensaje de su primera tarea no lleva la petición y el motor ignora un `@title` que llegue. Su nombre es el del primer pedido, solo para el registro. Pruébalo en el runner con `h.st.SetChatOrigin(ctx, h.chat.ID, store.OriginSite)`.
- Desde TASK-070, el panel crea el chat antes del primer mensaje cuando el usuario le da una carpeta o un modo (`chats.create` sin nombre): se llama "Chat nuevo" con `title_source = first_message` y el primer mensaje le pone nombre (`startRun`). La IA puede cambiar ese nombre igual que el de un chat creado por `runs.start`.

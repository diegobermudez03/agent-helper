# TASK-019: Protocolo v2 para chats web

- Estado: Pendiente
- Fase: F2
- Depende de: TASK-018
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Protocolo de ciclo de iteración pensado para los límites de los planes gratuitos (ADR-0016, [límites](../research/limites-planes-gratuitos.md)).

## Alcance

- Marcas: inicio de ciclo en el mensaje enviado y bloque final marcado (respuesta al usuario + actualización de memoria del proyecto), reconocibles al volver a una conversación.
- Herramientas que hacen más por llamada: leer varios archivos, buscar y leer, listar con filtro; resultados compactos.
- Tope de tamaño por sitio y partición de resultados grandes; detección del error "mensaje demasiado largo" por adaptador.
- Límite de pasos por ciclo alto y configurable.
- Prompt inicial corto que menciona que hay MCP disponibles y cómo consultarlos (la herramienta llega en TASK-023).

## Criterios de aceptación

- [ ] Prueba con modelo simulado: un ciclo con varias herramientas por mensaje termina con respuesta y memoria actualizada en un solo mensaje final.
- [ ] Un resultado más grande que el tope se parte y la IA lo recibe completo en pasos.
- [ ] Medición en ChatGPT gratis: mensajes gastados en una tarea de referencia, antes y después.

## Evidencia

## Notas

- Base de TASK-018 (ADR-0017): la memoria se guarda con `store.SetMemory(ctx, projectID, texto, baseRev)`, que devuelve `ErrMemoryChanged` si el usuario la editó entretanto. Decide qué hacer en ese caso (p. ej. reintentar sobre la revisión nueva o dejarla para el usuario). La memoria ya viaja en `projects.summary`; el prompt v2 debería entregarla al empezar cada chat. Este cambio sí sube `ipc.ProtocolVersion`.

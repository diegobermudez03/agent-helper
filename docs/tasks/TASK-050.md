# TASK-050: Protocolo v3, instrucciones presentes en toda la conversación y presupuestos por plan

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-049
- Modelo sugerido: Opus, esfuerzo alto

## Objetivo

Que la IA no pierda el protocolo a mitad de una tarea. En la beta, ChatGPT gratis acabó respondiendo en prosa que no tenía herramientas: las instrucciones van una sola vez por conversación y, cuando el chat olvida el principio o cambia de modelo, ya no hay nada que se las recuerde. ADR-0039 (cambia ADR-0018).

## Alcance

- **Tarjeta del protocolo** en cada mensaje del motor (resultados, correcciones, recordatorios): formato de respuesta y nombres de las herramientas, en menos de 600 bytes. Sustituye a `WebCycleReminder`.
- **Catálogo bajo demanda**: herramienta `help` (sin argumentos: todas las herramientas con su firma; con `tool`: su descripción completa). El primer mensaje de una conversación sigue llevando el catálogo completo.
- **Recuperación**: si la respuesta no trae ningún bloque del protocolo o pide una herramienta inexistente, el mensaje siguiente lleva las instrucciones completas en vez de la corrección genérica, una vez por conversación. Si vuelve a fallar, el panel ofrece seguir en una conversación nueva o en otro chat (ya existe) y dice por qué.
- **Presupuestos por sitio y plan**, con los números de TASK-048:
  - Tope de conversación y tamaño de lectura (`MaxReadLines`, resultados de búsqueda, recorte de salidas) según el contexto estimado del sitio y el plan, no un valor único.
  - Presupuesto de mensajes dicho a la IA al abrir el ciclo cuando el sitio tiene cupo conocido ("quedan unos N mensajes en este chat: agrupa llamadas y cierra antes de agotarlos").
  - El panel avisa antes de empezar si la tarea parece mayor que el cupo que queda, con la opción de empezar en otro chat.
- **Quién es la IA**: las instrucciones dejan de decir "coding agent". Es un asistente que trabaja en el equipo del usuario (documentos, archivos, programas, servicios conectados y también código), responde en el idioma del usuario y escribe la respuesta final para alguien que no vio los pasos.
- **Rechazos**: la regla distingue acción rechazada por el usuario (pedir dirección u otra vía, no repetir) de acción fallida por argumentos (corregir y repetir).

## Criterios de aceptación

- [ ] Prueba del runner: tras N mensajes, cada texto del motor trae la tarjeta; una respuesta en prosa provoca el reenvío completo una vez y no dos.
- [ ] Prueba del servicio: dos sitios con planes distintos reciben topes de lectura y de conversación distintos.
- [ ] E2E (`E2E_ONLY=recover`): el guion responde "no tengo herramientas" a mitad de tarea, recibe las instrucciones y termina.
- [ ] Banco de TASK-048 en ChatGPT gratis: la tarea 8 (larga, con cambio de conversación) termina, o queda documentado con métricas que el límite es el cupo y no el protocolo (Juan Diego).

## Evidencia

## Notas

- La tarjeta gasta contexto en cada mensaje: medir su costo total en el banco y recortarla si pasa del 5 % de los bytes enviados.
- El motor no puede saber qué modelo responde. Si un sitio muestra que pasó a un modelo menor, el adaptador puede leer ese aviso (como hace con el de límite) y el panel decirlo: valorar aquí si entra o va aparte.

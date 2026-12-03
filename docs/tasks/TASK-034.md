# TASK-034: Contexto entre conversaciones escrito por la IA y conversaciones más largas

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-022
- Modelo sugerido: Opus, esfuerzo medio (cambia el protocolo v2)

## Objetivo

Pedido de Juan Diego tras la prueba de TASK-029 (2026-12-02): que el paso a otra conversación no dependa de un resumen corto armado por el motor, y que las conversaciones no se corten tan pronto.

Hoy (ADR-0018, ADR-0023):

- El motor pasa a otra conversación cuando la actual suma 64 KB enviados y recibidos en ChatGPT y Gemini (160 KB en DeepSeek). Los valores siguen el contexto de los planes gratuitos (Gemini gratis ~32k tokens; ChatGPT gratis, aún menos), sin medir (TASK-025).
- El traspaso lo arma el motor: el mensaje del usuario, el contexto del proyecto (su memoria y las **últimas 10 tareas**, con su objetivo y respuesta recortados) y la lista de llamadas del ciclo. La IA no escribe nada para la conversación siguiente.
- La memoria del proyecto la escribe la IA (`"memory"` en la respuesta final), pero solo "si algo cambió": no es obligatoria.

## Alcance (a diseñar en un ADR)

1. **Notas de traspaso escritas por la IA**: cuando la conversación llega a su tope, el motor pide a la IA, en la conversación que se cierra, unas notas para la siguiente (qué se pidió, qué se hizo, qué falta, decisiones y datos clave). Cuesta un mensaje por traspaso; si la IA no responde bien o el sitio ya no acepta mensajes (aviso de conversación llena), se usa el traspaso actual.
2. **Memoria exigida**: el protocolo exige `"memory"` cuando el ciclo cambió algo que vale la pena guardar, con un formato (objetivo, estado, decisiones, próximos pasos) y un tope, y el motor recuerda a la IA si lo omite tras cambios en archivos. Medir el costo en texto.
3. **Historial bajo demanda**: herramienta de solo lectura (p. ej. `project_history`) para que la IA pida tareas anteriores del proyecto (todas, no solo las 10 últimas): objetivo, respuesta final y acciones, con paginado. El contexto inicial sigue corto.
4. **Tamaño de conversación por plan**: ajuste en el panel ("uso el plan de pago de este sitio") que sube el tope de ese sitio, y los valores por defecto revisados con TASK-025.

## Criterios de aceptación

- [ ] Pruebas del runner: el traspaso por tamaño pide las notas en la conversación vieja y las lleva a la nueva; si falla, cae al traspaso actual; la herramienta de historial pagina y no muestra otros proyectos.
- [ ] E2E (`E2E_ONLY=handoff`) con notas de la IA en el traspaso.
- [ ] ADR (actualiza ADR-0018 y ADR-0023) con el costo en mensajes y texto.

## Evidencia

## Notas

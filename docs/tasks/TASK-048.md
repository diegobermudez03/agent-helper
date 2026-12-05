# TASK-048: Métricas por tarea y banco de pruebas del protocolo

- Estado: Pendiente
- Fase: F3-P
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Saber con números qué pasa en cada tarea, por sitio y plan, y tener un conjunto fijo de tareas para comparar antes y después de cada cambio del protocolo. La beta del 2026-12-05 solo dejó lo que cada IA contó de sí misma. Sustituye a TASK-025.

## Alcance

- Métricas por tarea, calculadas de lo que el motor ya guarda (pasos, acciones, traspasos) más lo que falte: sitio, plan de pago sí o no, mensajes enviados al chat, bytes enviados y recibidos, errores de formato por código, recordatorios de memoria, traspasos por motivo, peticiones de notas, aprobaciones pedidas y rechazadas, duración activa, resultado.
- `agentd stats --db <base> [--project <id>] [--json]`: una fila por tarea y totales por sitio y plan.
- Panel → Ajustes o Ayuda → "Copiar métricas": el mismo resumen, sin rutas ni texto de las tareas (mismas reglas que el informe de soporte, ADR-0030).
- Tamaño real del primer mensaje (instrucciones, descripción del equipo y herramientas) medido en una prueba que falla si crece más de un 10 % sin actualizar el número.
- Banco de pruebas en `docs/validacion/banco-protocolo.md` con su carpeta en `kit/practica/banco/` (generada, sin datos reales): ocho tareas con resultado comprobable.
  1. Resumir un PDF en un `.md`.
  2. Cambiar celdas de un Excel con un script.
  3. Crear una presentación de cinco diapositivas.
  4. Corregir un fallo en un proyecto pequeño y pasar su prueba.
  5. Renombrar un símbolo en ocho archivos.
  6. Levantar un servidor local y probarlo por HTTP.
  7. Usar un conector (el servidor MCP de prueba).
  8. Tarea larga que obliga a cambiar de conversación (lecturas grandes) y termina con un dato que solo aparece al principio.
- Guion para Juan Diego: correr el banco en ChatGPT gratis, ChatGPT de pago, Gemini gratis y Gemini de pago, y pegar las métricas en `docs/validacion/resultados/`.

## Criterios de aceptación

- [ ] `agentd stats` sobre una base de prueba con tareas de dos sitios da los totales esperados (prueba en `internal/service` o `cmd/agentd`).
- [ ] Las métricas copiadas desde el panel no llevan rutas, pedidos ni texto de respuestas (`E2E_ONLY=support` ampliado).
- [ ] El banco corre completo con el sitio de pruebas y un guion por tarea (`E2E_ONLY=bench`), y deja una línea de métricas por tarea.
- [ ] Línea base: resultados del banco con el protocolo v2 en al menos ChatGPT gratis y Gemini gratis (Juan Diego).

## Evidencia

## Notas

- Si la línea base muestra que ChatGPT gratis no pasa de la tarea 4 por cupo y no por formato, eso cambia la prioridad de TASK-050 frente a TASK-049: anotar aquí lo que se vea.

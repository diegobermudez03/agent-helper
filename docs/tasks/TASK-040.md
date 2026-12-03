# TASK-040: Seguir en otro proveedor al llegar al límite y contador de mensajes

- Estado: Pendiente
- Fase: F3
- Depende de: TASK-034
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

El cupo del plan gratuito es el cuello de botella real (ChatGPT gratis: ~10 mensajes cada 5 h con el modelo principal; la tarea de la tesis en TASK-029 usó 10). El mismo proyecto ya funciona en varios chats: aprovecharlo cuando un sitio se queda sin cupo.

## Alcance

- Panel: mensajes gastados por tarea y por sitio en la ventana actual (estimado; los sitios no publican cifras).
- Cuando la extensión detecta el aviso de límite (ya lo reconoce: estado `limit`), el panel ofrece "Seguir esta tarea en Gemini/ChatGPT/DeepSeek": abre el otro sitio en una pestaña nueva y continúa la misma tarea con el traspaso de TASK-034 (notas de la IA). Los envíos siguen el modo de envío del sitio destino.
- Al empezar una tarea, aviso si el sitio está cerca de su límite estimado.

## Criterios de aceptación

- [ ] E2E: en el sitio de pruebas, un sitio muestra el límite a mitad de tarea; el usuario pulsa "Seguir en…", la tarea continúa en la otra variante y termina, en el mismo chat lógico del proyecto.
- [ ] ADR (amplía ADR-0023).

## Evidencia

## Notas

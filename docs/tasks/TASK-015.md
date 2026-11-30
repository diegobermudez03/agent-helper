# TASK-015: Extensión: adaptador asistido de ChatGPT

- Estado: Pendiente
- Fase: F2
- Depende de: TASK-012, TASK-013, TASK-014
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Extensión MV3 que, en la pestaña de ChatGPT del usuario, inserta el prompt inicial y los resultados de herramientas en el cuadro de texto (el usuario pulsa enviar), lee la respuesta visible cuando termina, se la entrega al motor y muestra tarjetas de aprobación para los cambios (ADR-0011).

## Alcance

- Adaptador por variante de interfaz con detección de estado (lista, sin sesión, límite, respuesta en curso) y `ui_unrecognized` si no reconoce la página.
- Nunca envía mensajes por su cuenta, nunca extrae tokens ni llama al backend privado del sitio (ver la investigación de extensiones).
- Tarjeta de aprobación con el diff junto a la respuesta que pidió el cambio.
- Primero contra el sitio de TASK-014; luego prueba manual en ChatGPT real con una cuenta gratuita de Juan Diego.

## Criterios de aceptación

- [ ] E2E contra el sitio de pruebas: tarea completa con lectura, parche aprobado y respuesta final; ningún mensaje se envía sin un clic.
- [ ] Interfaz desconocida → `ui_unrecognized`, sin insertar nada.
- [ ] Prueba manual en ChatGPT real documentada por Juan Diego.

## Evidencia

## Notas

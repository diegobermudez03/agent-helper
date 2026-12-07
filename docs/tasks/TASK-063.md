# TASK-063: Texto de la interfaz

- Estado: Pendiente
- Fase: F3-X
- Depende de: TASK-062, TASK-072
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que cada texto del panel se lea de un vistazo y diga qué hacer. Hoy los avisos de riesgo tienen entre 60 y 110 palabras, y "agente", "IA", "chat", "extensión" y "Agent Helper" nombran al mismo actor según la pantalla.

## Alcance

- **Idiomas** (ADR-0048): todo lo de esta ficha se hace en los cuatro catálogos; el vocabulario se fija por idioma.
- **Vocabulario** en `docs/DESIGN.md`, una palabra por cosa: quién actúa en el equipo, quién responde en la pestaña, qué es una tarea, un paso, un mensaje, un proyecto, un conector. Se aplica en panel, indicador de la página, instalador, `LEEME.txt` y mensajes de error del motor que llegan al usuario.
- **Avisos**: una frase con el efecto y la acción, y el detalle detrás de "ver detalle". El contenido legal del aviso de datos y de los modos con riesgo no se recorta: se reordena (primero qué pasa, luego cómo evitarlo).
- **Botones**: dicen lo que hacen ("Enviar al chat", "Crear notes.txt", "Ejecutar el comando"), no "Aprobar" o "Aceptar" a secas.
- **Errores**: qué pasó, por qué si se sabe, y el siguiente paso. Ninguno con códigos internos como texto principal.
- **Modos**: nombre, una línea de efecto y, donde aplique, una línea de riesgo; sin la frase larga tras dos puntos.
- Reglas de estilo: frases cortas, sin signos de exclamación, sin mayúsculas de énfasis, títulos sin punto final, números con su comparación ("3 de unos 10 mensajes").

## Criterios de aceptación

- [ ] Tabla de vocabulario en `DESIGN.md` y ninguna cadena del panel que la contradiga (búsqueda por las palabras descartadas).
- [ ] Ningún aviso visible sin desplegar pasa de 30 palabras, en ninguno de los cuatro idiomas.
- [ ] Juan Diego revisa los textos con riesgo (datos, automático, sin preguntar) antes de cerrar: el sentido no puede cambiar.
- [ ] Batería E2E en verde (las pruebas que buscan textos se actualizan).

## Evidencia

## Notas

- Los textos que ve la IA no entran aquí: son del protocolo (TASK-049 a 051).

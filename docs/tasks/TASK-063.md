# TASK-063: Texto de la interfaz

- Estado: Hecha en código (revisión de los textos con riesgo: Juan Diego)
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

- [x] Tabla de vocabulario en `DESIGN.md` y ninguna cadena del panel que la contradiga (búsqueda por las palabras descartadas).
- [x] Ningún aviso visible sin desplegar pasa de 30 palabras, en ninguno de los cuatro idiomas.
- [ ] Juan Diego revisa los textos con riesgo (datos, automático, sin preguntar) antes de cerrar: el sentido no puede cambiar.
- [x] Batería E2E en verde (las pruebas que buscan textos se actualizan).

## Evidencia

2026-12-08, extensión 0.37.0.

- Vocabulario en `docs/DESIGN.md`, sección 10 (una palabra por cosa en los cuatro idiomas, reglas de avisos, botones, errores, modos y estilo). `node scripts/i18n-check.mjs` comprueba ahora dos reglas nuevas: ningún texto pasa de 30 palabras salvo las claves `_detail` y el detalle legal de cada sitio (`data_<sitio>_use|off`), y ninguno usa una palabra descartada ("agente", "motor", "extensión" fuera de Versiones, primera persona, "el chat" como página del sitio, "herramienta"…). Resultado: `i18n: 708 claves en 4 idiomas, 10 del motor; sin problemas`. Antes había 12 textos de más de 30 palabras en español y 18 en francés.
- Avisos con detalle plegado (`moreDetail` en `panel.js`): aviso de datos (27 palabras visibles: qué recibe la empresa y en qué carpetas no usarlo; detrás, qué incluye, qué hace la empresa y cómo apagarlo), envío automático, Sin preguntar, contenido externo (tarjeta y regla), conectores y ayuda.
- Botones con verbo: "Enviar a ChatGPT", "Crear notes.txt" / "Cambiar notes.txt" / "Cambiar los 2 archivos", "Ejecutar el comando", "Borrar viejo.txt", "Mover …", "Enviar la petición", "Usar el conector", "Leer del conector", "Aprobar las 4 acciones", "Activar el envío automático", "Activar Sin preguntar", "Reanudar el envío", "Usar esta carpeta", "Deshacer los cambios", "Importar el chat".
- Errores sin primera persona ("No se pudo…") y con siguiente paso donde había uno ("Recarga el panel", "reinicia Chrome o vuelve a instalarlo").
- Modos de envío y de permisos en tres líneas: nombre, efecto y, en Automático y Sin preguntar, una línea de riesgo con borde de aviso. El plan de pago ya no empieza con dos puntos.
- `kit/LEEME.txt` con el vocabulario y la estructura de Ajustes. El catálogo del motor (página de vuelta de OAuth) ya lo cumplía.
- Se arregló un fallo previo de `i18n-check.mjs`: un comentario en español dentro del CSS de `content/indicator.js`.
- `node scripts/css-check.mjs`: en verde (clases nuevas `.desc`, `.desc.risk` y `details.more` solo con variables).
- E2E: la batería completa con `E2E_SHOTS` dio 5 fallos, todos por textos que buscaban las pruebas (estado vacío, regla de contenido externo, aviso del automático con el nombre del sitio, recuperación). Corregidos, y corregido también el aviso del automático ("sus términos" era ambiguo: ahora "los términos de uso de {site}"). `E2E_ONLY=hybrid|injection|sites|recover|permissions|modes|batch|effects|commands`: todos en verde. Segunda batería completa (`caffeinate -i node scripts/extension-e2e.mjs`): `extension e2e: passed`, 1302 comprobaciones y 0 fallos.
- Capturas revisadas: aviso de datos, paso con cuatro acciones, guarda de contenido externo, Envío y Datos en francés.
- Revisión de los textos con riesgo: `docs/validacion/textos-riesgo-TASK-063.md` (antes y después). **Pendiente de Juan Diego**: si algún texto cambia de sentido, se corrige en los cuatro idiomas.

## Notas

- Los textos que ve la IA no entran aquí: son del protocolo (TASK-049 a 051).

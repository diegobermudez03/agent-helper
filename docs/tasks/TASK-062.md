# TASK-062: Panel: estructura alrededor de la conversación y sistema visual

- Estado: En curso
- Fase: F3-X
- Depende de: TASK-072
- Modelo sugerido: Opus, esfuerzo alto

## Objetivo

Que el panel se lea como un chat con un asistente y no como un formulario con un registro. Hoy la conversación ocupa cerca de un tercio de la altura; la cabecera del proyecto y un pie con ajustes, avisos y ayuda se quedan el resto. Auditoría del 2026-12-05, sección "Auditoría de la interfaz".

## Alcance

- **`docs/DESIGN.md`** antes de tocar código: para quién es y qué hace en el panel (operar una tarea, no leer un panel de control), escala tipográfica (cuatro tamaños, dos pesos, mínimo 12 px), color (neutros, un acento propio usado solo para la acción principal y el estado activo, colores de estado), radios (controles y tarjetas), espaciado en rejilla de 4 px, estados de cada componente (reposo, foco, activo, desactivado, cargando, error, vacío) y la lista de cosas que no se hacen: degradados, brillos, vidrio, emojis como iconos, insignias decorativas, movimiento en bucle que no indique actividad real, tarjetas dentro de tarjetas, texto en mayúsculas con espaciado.
- **Estructura**:
  - Cabecera de una línea: proyecto y carpeta en un solo control que abre el detalle (cambiar carpeta, memoria, exportar).
  - Vistas: Chat, Historial, Conectores, Ajustes. Ajustes reúne Permisos, Envío, Entorno (Python, Node, versiones), Idioma, Licencia y Ayuda; salen del pie.
  - Pie: solo el cuadro de texto, adjuntar y enviar. El cupo del chat aparece cuando importa (cerca del límite o al empezar).
  - Avisos de estado (modo automático, sin preguntar, datos del sitio) como una línea con "ver detalle", no bloques apilados.
  - La acción que espera al usuario (aprobar, enviar al chat) queda siempre a la vista, pegada sobre el cuadro de texto, y el chat se desplaza por detrás.
- **Una sola cola de "te toca"**: enviar al chat y aprobar una acción se presentan en el mismo lugar y con la misma forma, con texto que dice qué pasa al pulsar.
- **Accesibilidad**: foco visible, orden de tabulación, nombres accesibles en botones de icono, contraste AA en los dos temas, objetivos de al menos 28 px de alto.
- Idiomas (ADR-0048): `DESIGN.md` dice cómo se comportan los textos largos (el francés y el portugués suelen ocupar un 20–30 % más que el inglés): botones y líneas sin cortes ni desbordes; las capturas se revisan también en francés.
- El controlador sigue en el script de contenido; el panel es solo vista (ADR-0019). Los atributos `data-*` que usan las pruebas se conservan o se actualizan con ellas.

## Criterios de aceptación

- [x] `docs/DESIGN.md` escrito y revisado por Juan Diego antes de implementar.
- [ ] Con una tarjeta de aprobación abierta en un panel de 400 × 900, la conversación y la tarjeta ocupan al menos el 65 % de la altura (medido en la prueba E2E).
- [ ] Capturas con `E2E_SHOTS` de todos los estados en claro y oscuro, revisadas una por una contra `DESIGN.md`.
- [ ] Ningún texto por debajo de 12 px; ningún valor de color, radio o tamaño fuera de las variables de `DESIGN.md` (comprobación con un script sobre `panel.css`).
- [ ] Batería E2E completa en verde.

## Evidencia

- 2026-12-08: `docs/DESIGN.md` escrito (borrador). Contrastes de la paleta medidos con la fórmula de WCAG 2.1 en los dos temas: todos los pares de texto ≥ 4,5:1 y los bordes de controles ≥ 3:1 (tabla en la sección 3.2). Tres puntos marcados **[Revisar]**: quitar el nombre del producto de la cabecera, fuente del sistema frente a una incluida, y el acento verde petróleo. Implementación sin empezar hasta la revisión.
- 2026-12-08: Juan Diego aprueba `DESIGN.md` con los tres puntos tal como se proponían.

## Notas

- El guard de la sesión bloquea descargar y ejecutar paquetes de npm, así que el detector de impeccable.style no se corre desde aquí; Juan Diego puede pasarlo a mano sobre `panel.html` si quiere una segunda opinión.
- No se añade un framework ni un paso de compilación a la extensión.

# TASK-062: Panel: estructura alrededor de la conversación y sistema visual

- Estado: Hecha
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
- [x] Con una tarjeta de aprobación abierta en un panel de 400 × 900, la conversación y la tarjeta ocupan al menos el 65 % de la altura (medido en la prueba E2E).
- [x] Capturas con `E2E_SHOTS` de todos los estados en claro y oscuro, revisadas una por una contra `DESIGN.md`.
- [x] Ningún texto por debajo de 12 px; ningún valor de color, radio o tamaño fuera de las variables de `DESIGN.md` (comprobación con un script sobre `panel.css`).
- [x] Batería E2E completa en verde.

## Evidencia

- 2026-12-08: `docs/DESIGN.md` escrito (borrador). Contrastes de la paleta medidos con la fórmula de WCAG 2.1 en los dos temas: todos los pares de texto ≥ 4,5:1 y los bordes de controles ≥ 3:1 (tabla en la sección 3.2). Tres puntos marcados **[Revisar]**: quitar el nombre del producto de la cabecera, fuente del sistema frente a una incluida, y el acento verde petróleo. Implementación sin empezar hasta la revisión.
- 2026-12-08: Juan Diego aprueba `DESIGN.md` con los tres puntos tal como se proponían.
- 2026-12-08: implementado (extensión 0.36.0). Cabecera de una línea con el detalle del chat (nombre, carpeta, memoria, exportar) por encima de la conversación; vistas Chat, Historial, Conectores y Ajustes (Permisos, Envío, Datos, Entorno, Idioma, Licencia, Ayuda); línea de estado con prioridad y "Ver detalle" en lugar de los avisos apilados y la insignia de la página; cola "te toca" sobre el cuadro de texto con el aviso de datos, las aprobaciones, "¿Se ejecutó?", la memoria propuesta y el envío al chat; pie solo con el cuadro, adjuntar y enviar (iconos SVG propios en `sidepanel/icons.js`). `panel.css` reescrito con las variables de `DESIGN.md`; el indicador de la página usa los mismos colores. Textos que nombraban "Ayuda" o "Ajustes del chat" corregidos en los cuatro idiomas.
- `node scripts/css-check.mjs`: "css: panel.css usa solo las variables de DESIGN.md". Comprobado que detecta errores: el `panel.css` anterior da 89 problemas y una mutación con `--text-s: 11px`, `#fff`, `3px` y `700` da los 4.
- `node scripts/i18n-check.mjs`: 697 claves en 4 idiomas, sin problemas (ahora también mira `data-i18n-label`).
- `caffeinate -i env E2E_SHOTS=… E2E_DARK=1 node scripts/extension-e2e.mjs`: "extension e2e: passed", 1302 comprobaciones. La medición nueva: "a: la aprobación está en la cola "te toca" y con la conversación ocupa el 81 % del alto (400 × 900)". Después, un ajuste de CSS (Exportar sin tarjeta dentro del detalle) con `E2E_ONLY=export` en verde (40).
- Capturas: 77 en claro y 77 en oscuro. Revisadas contra `DESIGN.md` las de cada componente y estado (unas 30, en claro y en oscuro, y francés): chat nuevo, detalle del chat, aprobación, paso entero, comando, inyección, "¿Se ejecutó?", aprobar envío, cuenta atrás, automático, rechazo del sitio, Sin preguntar, memoria propuesta y por secciones, deshacer, en marcha, adjuntos, chats recientes, aviso de datos, propuesta de conector remoto y local, catálogo, Ajustes (permisos, envío, idioma, ayuda e informe) y francés (chat, ayuda, envío). Corregido tras la revisión: un "0" suelto bajo la tarjeta, títulos del catálogo sin escala, tarjeta dentro del detalle del chat, y que un botón secundario suelto no se presente como "Te toca".

## Notas

- El guard de la sesión bloquea descargar y ejecutar paquetes de npm, así que el detector de impeccable.style no se corre desde aquí; Juan Diego puede pasarlo a mano sobre `panel.html` si quiere una segunda opinión.
- No se añade un framework ni un paso de compilación a la extensión.

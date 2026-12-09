# TASK-078: Panel: licencia, apoyo y desbloqueo

- Estado: Pendiente
- Fase: F4-L
- Depende de: TASK-077, TASK-062, TASK-072
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0045, punto 7, y ADR-0046: que la persona sepa en qué estado está, qué compra y en qué condiciones, y pueda pagar o activar sin que parezca la contratación de un servicio ni una técnica de presión.

## Alcance

- Sección "Licencia" en Ajustes: estado (prueba con días que quedan, vencida, o activada con fecha y últimos caracteres), precio mínimo, sin suscripción, la licencia no vence, compatibilidad y actualizaciones futuras no garantizadas, cómo recuperar la licencia. Botones "Apoyar y desbloquear" (abre el checkout de Polar en una pestaña nueva) y "Ya tengo una licencia" (campo y Activar).
- Texto "¿Te está sirviendo Agent Helper?" según el ejemplo de ADR-0045, en los cuatro idiomas, dentro de las reglas de `docs/DESIGN.md`: como mucho 30 palabras visibles, el detalle plegado.
- Las condiciones se ven antes de abrir el checkout.
- Recordatorios discretos: una línea en los últimos 3 días de prueba. Nada de ventanas emergentes, cuentas atrás en rojo ni interrupciones a mitad de una tarea.
- Prueba vencida: el cuadro de texto muestra el estado y los dos botones; lo permitido (ADR-0046, punto 6) sigue a la vista.
- Primer uso (TASK-061): una línea "14 días gratis; después, pago único desde USD 3,99" en la bienvenida de la guía (paso `intro` de `renderFirstRun` en `panel.js`).
- `scripts/i18n-check.mjs` rechaza en los catálogos las expresiones prohibidas por ADR-0045 en los cuatro idiomas ("lifetime", "de por vida", "garantizad…", "à vie", "vitalíci…" y similares).

## Criterios de aceptación

- [ ] E2E `E2E_ONLY=license` ampliado con el Polar simulado y clics reales: prueba con días, prueba vencida, clave inválida (error en el idioma del panel) y válida (desbloqueo); "Apoyar y desbloquear" abre una pestaña con la URL configurada.
- [ ] Capturas de cada estado en claro y oscuro y en los cuatro idiomas, revisadas contra `docs/DESIGN.md`.
- [ ] La comprobación de expresiones prohibidas falla con una de ellas añadida a propósito; restaurado.
- [ ] Juan Diego revisa los textos de compra en español e inglés.

## Evidencia

## Notas

- La elección del importe y el pago son de Polar: el panel no muestra un selector de importes.

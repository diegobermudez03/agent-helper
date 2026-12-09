# TASK-061: Primer uso guiado

- Estado: Pendiente
- Fase: F3-X
- Depende de: TASK-070, TASK-062, TASK-072
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que la primera tarea de una persona nueva salga bien sin leer nada, y que ningún proyecto trabaje sobre toda la carpeta personal sin que el usuario lo haya decidido. ADR-0039, decisión 3 (cambia ADR-0017).

## Alcance

> **Cambio 2026-12-07 (ADR-0047, ADR-0048, ADR-0046):** el caso "sin motor conectado" pasa al asistente de instalación (TASK-081). Los textos van en los cuatro idiomas y la carpeta de práctica y la tarea de ejemplo, en el idioma de la interfaz. El primer uso dice en una línea que hay 14 días de prueba y después un pago único desde USD 3,99 (el texto es de TASK-078).

> **Cambio 2026-12-06 (ADR-0043):** ya no hay proyectos. La carpeta deja de pedirse antes de empezar: cada chat trabaja en su carpeta `~/Agent Helper/<nombre>` y el usuario da acceso a otras desde el panel (TASK-068, TASK-070). De esta ficha queda el primer uso guiado (sin el paso 2), el estado vacío y el aviso sin motor; lo de "Crear proyecto" y "Proyectos existentes" no aplica. Depende de TASK-070.

- **Crear proyecto**: pide nombre y carpeta. Tres caminos visibles: "Elegir una carpeta…" (diálogo del sistema), "Usar la carpeta de práctica" y "Usar toda mi carpeta personal" con una línea que dice qué implica (la IA puede leer cualquier archivo de ahí, salvo las zonas protegidas, y lo que lea va al proveedor del chat). Sin carpeta no hay proyecto.
- **Proyectos existentes** en la carpeta personal: siguen funcionando; el panel muestra una vez "Este proyecto trabaja en toda tu carpeta personal" con "Elegir una carpeta".
- **Primer uso** (una vez por instalación, se puede saltar y volver a ver desde Ayuda):
  1. Qué es y qué va a pasar en la pestaña del chat, en dos frases.
  2. Carpeta del primer proyecto.
  3. Qué se envía al proveedor (el aviso de datos, acortado en TASK-063) y aceptar.
  4. Cómo se envían los mensajes: las tres opciones con su efecto y su riesgo en una línea cada una (D10, decidida el 2026-12-08 por Juan Diego: se pregunta siempre, no se deja el automático escondido en Ajustes; "Aprobar y enviar" viene marcada y el automático muestra su riesgo en la misma pantalla).
  5. Una tarea de ejemplo sobre la carpeta de práctica, con un clic.
- **Estado vacío del chat**: tres ejemplos de tareas que se pueden pulsar, distintos según el tipo de carpeta (documentos o código, con el mapa de TASK-052 si existe).
- Sin motor conectado, el panel dice qué falta y cómo arreglarlo, no una pantalla vacía.

## Criterios de aceptación

- [ ] Pruebas del servicio: `projects.create` sin carpeta se rechaza; la carpeta personal exige el reconocimiento explícito.
- [ ] E2E (`E2E_ONLY=firstrun`): instalación nueva, los cinco pasos con clics reales, y la tarea de ejemplo termina. Los demás escenarios empiezan con el primer uso ya hecho (como hoy con `ackNotices`).
- [ ] Capturas del primer uso en claro y oscuro revisadas contra `docs/DESIGN.md` (TASK-062).
- [ ] `kit/LEEME.txt` y el guion de validación actualizados.

## Evidencia

## Notas

- El service worker solo acepta carpetas devueltas por el diálogo del host en la sesión (como con los adjuntos): la carpeta de práctica necesita su propia vía autorizada.

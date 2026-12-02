# TASK-021: Modos de envío (aprobar y enviar, automático)

- Estado: Hecha (2026-12-02)
- Fase: F2
- Depende de: TASK-020
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Implementar los modos (a), (b) y (c) de ADR-0016 por sitio, con intervalo mínimo entre mensajes y el aviso de precaución del modo automático.

## Alcance

- (b) por defecto: aprobar en el panel → la extensión envía en el chat del proveedor.
- (c) opcional por proveedor (ChatGPT, Gemini, DeepSeek; nunca Claude), con aviso permanente.
- Intervalo mínimo configurable (5 s por defecto) sumado al procesamiento; cuenta regresiva y botón de detener en el panel.
- Sin camuflaje (ADR-0016): sin aleatoriedad para parecer humano, sin tecleo simulado, sin `chrome.debugger`. Si el sitio rechaza el envío de la extensión, ese sitio cae a modo (a) con aviso.

## Criterios de aceptación

- [x] E2E en el sitio de pruebas de los tres modos; detener a mitad deja la ejecución reanudable.
- [x] Prueba manual en ChatGPT gratis de (b) y (c), documentada.

## Evidencia

Decisiones en [ADR-0020](../adr/0020-modos-de-envio.md): la extensión envía con `button.click()` en el botón de enviar del sitio (`sendButton()` en cada variante del adaptador), modo e intervalo por sitio en `chrome.storage.local`, el intervalo empieza cuando el mensaje queda escrito (tras el procesamiento), Detener retiene el envío sin tocar la ejecución, y si el sitio no acepta el clic pasa a modo manual con aviso, sin reintentar.

- `node scripts/extension-e2e.mjs` → `extension e2e: passed` (288 comprobaciones, ~6 min, 2026-12-01). Las secciones de TASK-015 a TASK-020 corren ahora en modo manual (a), elegido desde el panel. La sección nueva de modos (también `E2E_ONLY=modes`, ~1 min):
  - (b) por defecto, 5 s; intervalo de 2 s rechazado, 3 s guardado; el primer mensaje lo envía la extensión al pulsar Enviar en el panel; los siguientes muestran el texto en el panel y no se envían sin "Enviar al chat" (un `.click()` de script no aprueba); el cambio a archivos sigue pidiendo aprobación; tres envíos de la extensión y la tarea termina;
  - (c) pide confirmar el aviso (un clic de script no lo activa), el aviso de riesgo queda visible; cuenta regresiva con Detener; detenido, pasa el intervalo sin enviar y la ejecución sigue en `awaiting_reply`; Seguir vuelve a contar y envía; no envía mientras espera la aprobación de un cambio; el envío tras aprobar llega 3,6 s después (intervalo sumado al procesamiento);
  - sitio que no acepta el clic (sin `?accept_synthetic=1`): un solo intento, el texto sigue en el cuadro, el panel avisa y pasa a manual; el usuario envía y la extensión ya no pulsa; "Volver a probar" restablece el modo.
- `E2E_SHOTS=<carpeta>` añade capturas 7 a 10 (aprobar envío, automático, cuenta regresiva, rechazado), revisadas.
- `node scripts/testsite-e2e.mjs` → passed. `node scripts/kit-e2e.mjs` → passed (LEEME explica los modos).
- Corregido de paso: la adopción de una ejecución sin terminar por su marca comparaba `step` con `step_count`; la marca lleva `step_count + 1`.

## Notas

- Prueba manual pendiente (Juan Diego), en ChatGPT gratis con la extensión 0.3.0: (b) aprobar dos o tres pasos de una tarea real y (c) activar el automático y dejar que termine una tarea con un cambio aprobado. Anotar si ChatGPT acepta el clic de la extensión (si no, el panel muestra "ChatGPT no aceptó el envío…" y queda en manual) y si el automático sigue avanzando con la pestaña del chat en segundo plano (en Chrome headless, una pestaña oculta sin actividad deja de ejecutar los temporizadores del script de contenido).
- Prueba manual 1 (Juan Diego, 2026-12-01, extensión 0.3.0, ChatGPT con la interfaz en español): las tareas terminaron, pero la extensión nunca pulsó enviar. El panel mostró "ChatGPT no muestra un botón de enviar que la extensión pueda usar": ninguno de los selectores conocidos (`data-testid=send-button`, `#composer-submit-button`, `aria-label="Send prompt"`) apareció, y el sitio quedó en manual incluso al elegir Automático. Cambios en 0.3.1: si faltan esos selectores, se busca el botón de enviar junto al cuadro (inglés o español, por `data-testid`, id o `aria-label`; nunca voz, adjuntar ni detener; o el `type=submit` del formulario); elegir un modo vuelve a probar el envío; el panel dice "Manual por ahora (elegiste …)"; el diagnóstico de la página trae `composer_buttons` y `send_button`. Probado con `?plain_send=1` en la variante C del sitio de pruebas (botón sin `data-testid` y con etiqueta en español). 
- Prueba manual 2 (Juan Diego, 2026-12-02, extensión 0.3.1): en ChatGPT el envío automático funciona; la extensión encuentra el botón de enviar y lo pulsa. "Aprobar y enviar" usa el mismo clic tras la aprobación. No se confirmó qué regla encontró el botón (selector conocido o búsqueda junto al cuadro) ni cómo se comporta el automático con la pestaña del chat en segundo plano: si falla, el diagnóstico del panel trae `composer_buttons` y `send_button`.
- Fuera de alcance: delegar la aprobación de cambios en modo automático (ADR-0016).

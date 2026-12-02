# TASK-024: Adaptadores de Gemini y DeepSeek

- Estado: Hecha
- Fase: F2
- Depende de: TASK-021
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Adaptadores de la extensión para Gemini y DeepSeek con los tres modos de envío (ADR-0016), variantes en el sitio de pruebas y prueba manual con cuentas gratuitas.

## Criterios de aceptación

- [x] Variantes de Gemini y DeepSeek en el sitio de pruebas y E2E verde.
- [x] Prueba manual en Gemini, documentada por Juan Diego. La de DeepSeek pasa a TASK-030 (al final de todo, decisión de Juan Diego del 2026-12-02).
- [x] Aviso al elegir DeepSeek: datos procesados en China y ley china (ADR-0010).

## Evidencia

2026-12-02 (ADR-0024, extensión 0.9.0):

- `extension/agent-helper/content/adapters.js`: variantes `gemini-web` y `deepseek-web`, `siteFor` por dirección (en `127.0.0.1`, `/g/` es Gemini y `/d/` DeepSeek), conversación nueva en `/app` (Gemini) y `/` (DeepSeek), `messageText` sin el razonamiento (`model-thoughts`, `.ds-think-content`), diagnóstico con los mensajes que reconoce la variante. Manifiesto con `gemini.google.com` y `chat.deepseek.com`.
- `testsite/pages/g.html` y `d.html`: estructura de cada sitio, botón de enviar que pasa a detener mientras responde y un razonamiento con un bloque ```json que no se debe leer.
- Aviso de DeepSeek en el panel (`[name=site-notice]`): bloquea la primera tarea hasta "Entendido, usar DeepSeek" con clic real; se guarda en `sendPrefs.deepseek.noticeAckAt`.
- `E2E_ONLY=sites node scripts/extension-e2e.mjs` → `extension e2e: passed` (dos pasadas seguidas, ~2 min cada una): estados sin sesión y límite, aviso de DeepSeek (un clic de script no lo acepta), tarea completa en "aprobar y enviar" con tres envíos aprobados, proveedor `assisted:gemini` / `assisted:deepseek` en el motor, automático con cinco mensajes en tres conversaciones (dos avisos de conversación llena) y modo y aviso guardados por sitio.
- Sin regresiones: `node scripts/extension-e2e.mjs` → `extension e2e: passed` (524 comprobaciones, ChatGPT incluido); `node scripts/testsite-e2e.mjs` → `testsite e2e: passed` (26); `scripts/build-tester-kit.sh && node scripts/kit-e2e.mjs` → `kit e2e: passed` (21; el kit no lleva los matches de 127.0.0.1).

2026-12-02, prueba manual de Juan Diego en gemini.google.com real: "Gemini funciona" (tarea completa desde el panel con la extensión 0.9.0). DeepSeek: sin probar en el sitio real; queda en TASK-030.

## Notas

- Los selectores de los sitios reales salen de la estructura conocida de cada uno, sin confirmar: el portátil de trabajo bloquea DeepSeek y la sesión no opera los sitios reales. Si algo falla en la prueba manual, el diagnóstico del panel (Ayuda → "Copiar diagnóstico", sin el texto de la conversación) da lo necesario para ajustar el adaptador y la variante del sitio de pruebas.

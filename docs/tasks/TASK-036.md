# TASK-036: Catálogo de conectores en el panel

- Estado: Hecha (la lista inicial espera la revisión de Juan Diego)
- Fase: F3
- Depende de: TASK-035
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que el usuario elija conectores de una lista en vez de pegar configuraciones. Hoy no hay ninguno por defecto ni catálogo (ADR-0022).

## Alcance

- Lista curada en la extensión (sin descargarla de un servidor propio: ADR-0003, sin receptor), con nombre, qué hace, quién lo publica, si es remoto (inicia sesión) o local (requiere Node o Python) y qué datos ve. Primero los remotos oficiales; los locales, marcados.
- "Añadir" llena la configuración (URL o comando) y pide solo lo que falte (iniciar sesión o un token).
- Revisar términos y licencias de cada conector antes de incluirlo; ninguno viene activado por defecto.

## Criterios de aceptación

- [x] E2E: añadir un conector del catálogo (de prueba) desde el panel y usarlo.
- [ ] Lista revisada por Juan Diego antes de publicarla.

## Evidencia

- `E2E_ONLY=catalog node scripts/extension-e2e.mjs`: pasa (la lista trae los curados y el de prueba, remotos antes que locales, cada entrada dice quién publica y qué datos ve; añadir desde el catálogo deja la tarjeta con "falta iniciar sesión", Conectar, la IA lo descubre y la llamada se aprueba; una entrada ya añadida no se ofrece otra vez). `E2E_ONLY=mcpremote` sigue en verde.
- Extensión 0.20.0, ADR-0037. Sin cambios en el motor.

## Notas

- Pendiente de Juan Diego: revisar `extension/agent-helper/sidepanel/catalog.js` (Notion, Linear, Sentry, Context7 y Fetch). Las URL salen de la documentación pública de cada servicio y no se probaron contra el servicio real; antes de publicar hay que confirmar términos y licencia de cada uno.
- Fuera de esta ficha: conectores con token o sin registro dinámico (GitHub), hasta que ADR-0036 los admita.

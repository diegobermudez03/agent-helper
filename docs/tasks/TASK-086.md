# TASK-086: Condiciones antes del lanzamiento: sitios de IA, tienda, Polar y privacidad

- Estado: Pendiente
- Fase: F5
- Depende de: TASK-074, TASK-082, TASK-084
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0045 y ADR-0010: el cambio de modelo comercial no quita los riesgos de depender de ChatGPT, Gemini y DeepSeek. Antes del lanzamiento, revisar cada condición que puede bloquearlo y dejar cada una resuelta, aceptada por Juan Diego o con fecha.

## Alcance

- Releer los términos vigentes de OpenAI, Google y DeepSeek (ADR-0010) y anotar qué cambió desde el 2026-11-29; riesgo por sitio. Si un sitio lo prohíbe de forma que no se pueda aceptar, proponer quitarlo o dejarlo solo en envío manual.
- Comprobar que sigue habiendo una forma manual de trabajar con cada sitio (la persona envía cada mensaje, ADR-0016 y ADR-0020) y que la documentación la explica.
- Políticas de la Chrome Web Store aplicables (datos de usuario, extensiones que actúan en otros sitios, componentes nativos) frente a lo que hace la extensión.
- Polar en producción: cuenta aprobada y pagos a Colombia funcionando (Juan Diego).
- Privacidad y transparencia: la documentación de TASK-082 coincide con el producto de ese momento.
- Distribución de software nativo sin firma (SmartScreen, Smart App Control, Gatekeeper): el texto de la documentación está al día.
- Revisión del portugués y el francés por una persona nativa, si Juan Diego la consigue (ADR-0048).
- Decisión D13 (revisión legal profesional, sí o no).
- La tabla de bloqueantes del lanzamiento de `ROADMAP.md` con su estado final.

No asumir que la aprobación de la tienda autoriza lo que hacen los sitios de IA, ni que usar la cuenta del usuario o pedir aprobaciones garantiza cumplir sus políticas.

## Criterios de aceptación

- [ ] `docs/research/condiciones-lanzamiento.md` con fuentes y fecha de cada consulta.
- [ ] ADR-0010 actualizado con lo que cambió.
- [ ] Cada bloqueante resuelto, aceptado por escrito por Juan Diego o con fecha.

## Evidencia

## Notas

- No es asesoría legal (como ADR-0010).

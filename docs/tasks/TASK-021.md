# TASK-021: Modos de envío (aprobar y enviar, automático)

- Estado: Pendiente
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

- [ ] E2E en el sitio de pruebas de los tres modos; detener a mitad deja la ejecución reanudable.
- [ ] Prueba manual en ChatGPT gratis de (b) y (c), documentada.

## Evidencia

## Notas

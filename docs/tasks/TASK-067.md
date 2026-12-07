# TASK-067: Quitar los cupos de mensajes supuestos y reaccionar al aviso de la página

- Estado: Hecha
- Fase: F3-P
- Depende de: TASK-040, TASK-050
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que el producto nunca restrinja ni avise por un cupo de mensajes que supone de cada sitio (ADR-0042). Cuando la página no deja enviar, abrir una conversación nueva del mismo sitio; si ahí tampoco deja, decírselo al usuario.

## Alcance

- Motor: fuera `Limits.MessagesLeft`, la línea del cupo en los mensajes a la IA (`model.Manual`, recuperación) y su validación. `runs.start {messages_left}` se acepta y se ignora.
- Extensión: fuera `SITE_QUOTA`, el contador `usage`, el aviso antes de empezar ("Empezar aquí igualmente" / "Empezar en…") y la línea de uso bajo el cuadro. El aviso de límite de la página abre una conversación nueva del sitio (`limitReached`); si la nueva también está limitada, fase `limit` con "Seguir en otro chat". Se puede empezar con el aviso visible.
- E2E: `switch` comprueba que antes de avisar se probó una conversación nueva; `recover` comprueba que ningún mensaje lleva un cupo; fuera el escenario del aviso de cupo (`testsite/scripts/quota.json`).

## Criterios de aceptación

- [x] Ningún texto del motor a la IA menciona mensajes restantes ni límites de mensajes (`TestReadBudgetAndMessagesOverSocket`).
- [x] La extensión no tiene cifras de cupo ni cuenta mensajes por sitio (`grep SITE_QUOTA`, escenario `switch`).
- [x] Con el aviso de límite, la tarea pasa a una conversación nueva del mismo sitio y, si sigue el aviso, el panel lo dice y ofrece otro chat (`E2E_ONLY=switch`).
- [x] Extensión 0.32.0.

## Evidencia

- `cd engine && go test -race ./... && go vet ./... && gofmt -l .`: todo ok, sin archivos sin formato.
- `cd desktop && go test -race .` y `pnpm exec tsc --noEmit`: ok; los bindings no cambian.
- `E2E_ONLY=switch node scripts/extension-e2e.mjs`: passed (incluye "antes de avisar, la extensión probó una conversación nueva de ChatGPT, que tampoco deja enviar").
- `E2E_ONLY=recover`, `E2E_ONLY=modes`, `E2E_ONLY=handoff`: passed.

## Notas

- Decisión abierta para Juan Diego: si los topes por sitio y plan de tamaño de mensaje, de conversación y de lectura (`service.SiteBudget`) también deben dejar de suponerse y depender solo de lo que diga la página (mensaje rechazado por largo, conversación llena).

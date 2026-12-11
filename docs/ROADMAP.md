# Roadmap

Reescrito el 2026-12-11 con el reenfoque de ADR-0053.

## Historia (F0 a F5, hasta el 2026-12-09)

El proyecto nació como chat paralelo y llegó a ser un producto casi completo: motor con todas sus herramientas, protocolo v3, panel lateral como chat, chats con memoria y traspasos, conectores MCP (locales y remotos con OAuth), documentos, deshacer, cuatro idiomas, licencia, instaladores de macOS y Windows, e integración continua en los dos sistemas. Las fases F0 a F5 y sus fichas (TASK-001 a TASK-087) están en la historia de git y en `docs/adr/`.

El 2026-12-11 Juan Diego cambia el enfoque (ADR-0053): deja de ser un producto y deja de ser un chat. Pasa a ser una herramienta personal de Windows que **extiende** el chat que él ya usa, enfocada a trabajo en bases de código. Las fichas TASK-001 a TASK-087 quedan **cerradas por historia**: lo que sobrevive lo recoge F7.

## F7. Reenfoque (ADR-0053)

Siete tareas, en orden. Cada una deja el repositorio compilando y con sus pruebas en verde.

| Ficha | Qué hace | Depende de | Modelo |
|---|---|---|---|
| TASK-088 | Decisión y documentos rectores: ADR-0053, `PROJECT.md`, `ROADMAP.md`, `STATUS.md`, `CLAUDE.md`, fichas de F7. | — | Opus, medio |
| TASK-089 | Poda: borrar plataforma macOS, lo comercial, los idiomas, los entornos incluidos, el catálogo de conectores, la app de escritorio y el resto de lo que ADR-0053 retira. | 088 | Opus, medio |
| TASK-090 | Motor sin chats: esquema nuevo, `runs.start` con carpeta y pedido, fuera memoria, traspasos y conversaciones; API recortada. | 089 | Opus, medio |
| TASK-091 | Protocolo v4: final en prosa, prompt enfocado a código, tarjeta nueva, primer mensaje ≤ 7 KB. | 090 | Opus, medio |
| TASK-092 | Extensión: botón en el cuadro de texto, ciclo en la conversación actual, aviso en cada mensaje automático, panel mínimo con los cuatro ajustes. | 091 | Opus, medio |
| TASK-093 | Pruebas de punta a punta del flujo nuevo en Chrome real, con el sitio de pruebas reducido. | 092 | Sonnet |
| TASK-094 | Instalación y uso en el equipo de Juan Diego: compilación, registro del host, guía corta. | 093 | Sonnet |

### Orden y por qué

La poda va primero: todo lo que se borre deja de estorbar en las tareas siguientes y evita migrar código que va a morir. Después el motor (que es quien define la API), después el protocolo (que es texto y se mide), después la extensión (que consume las dos) y al final las pruebas y la instalación.

TASK-089 y TASK-090 se pueden partir en varios commits dentro de la misma sesión; TASK-092 probablemente necesite su propia sesión.

### Hitos verificables

- **H1 (tras TASK-089)**: `cd engine && go test ./... && go vet ./... && gofmt -l .` en verde, sin ningún archivo de macOS, licencia, idiomas ni entornos incluidos en el repositorio.
- **H2 (tras TASK-091)**: `TestFirstMessageSize` mide 7 KB o menos y las pruebas del protocolo cubren el cierre en prosa.
- **H3 (tras TASK-093)**: la batería de punta a punta recorre el flujo completo en Chrome real sobre el sitio de pruebas.
- **H4 (tras TASK-094)**: Juan Diego usa la herramienta en un repositorio real suyo.

## Después (sin ficha todavía)

- Medir el gasto real de mensajes en tareas de código y recortar el protocolo donde sobre.
- Un `AGENTS.md` de ejemplo para repositorios, que es como el usuario da continuidad ahora que no hay memoria.
- Revisar si las herramientas de documentos y HTTP siguen pagando su sitio en el prompt.

## Decisiones abiertas

Ninguna bloqueante. Las que se tomen durante F7 van a ADR.

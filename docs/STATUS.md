# Estado

Actualizado: 2026-12-12

## Hito actual

**Reenfoque del 2026-12-11 (ADR-0053), decisión de Juan Diego.** Agent Helper deja de ser un producto y deja de ser un chat paralelo. Pasa a ser una herramienta personal, solo para Windows y solo para el equipo de Juan Diego, que **extiende** el chat que él ya usa: un botón junto al cuadro de texto decide si el siguiente mensaje va bajo el protocolo; el ciclo de trabajo corre en esa misma conversación y termina cuando la IA responde en prosa. Se optimiza para trabajo en bases de código y para gastar los menos mensajes posibles.

Desaparecen: chats guardados, memoria, traspasos, conversaciones nuevas, cupos, licencia, distribución, cuatro idiomas, macOS, Python y Node incluidos, catálogo de conectores, primer uso, práctica, exportación, métricas y banco, y la app de escritorio. Se conservan el motor y sus herramientas, los modos de permisos, el host de Native Messaging, deshacer, documentos, HTTP y MCP configurado a mano.

Las fichas TASK-001 a TASK-087 quedan cerradas por historia. La fase nueva es **F7**, con siete fichas: TASK-088 a TASK-094.

## Tarea activa

**TASK-094 (Instalación y uso en el equipo de Juan Diego)**: En curso. Script, `docs/USO.md` y `README.md` listos; falta que Juan Diego instale y complete una tarea real.

TASK-088 (decisión y documentos rectores), TASK-089 (poda), TASK-090 (motor sin chats), TASK-091 (protocolo v4), TASK-092 (el botón del cuadro de texto) y TASK-093 (batería de punta a punta) están **Hechas**.

El motor ya no sabe de chats: una ejecución nace con el pedido, el proveedor y la carpeta, y muere con la respuesta final. La base se rehízo con una sola migración (`0001_init.sql`, `user_version = 1`) y `ipc.ProtocolVersion` subió a 5.

El contrato con la IA es el **protocolo v4**: la marca es `[agent-helper:4 …]` (`protocol.ChatVersion`, distinta de `ipc.ProtocolVersion`), cada mensaje del motor empieza con una línea de aviso en español para la persona, las llamadas van en un bloque de código `json` y **cualquier otra respuesta es la final y cierra el ciclo**. Ya no existen `@final`, `@memory`, `@title` ni `@notes`; los bloques de cuatro tildes se conservan solo para los argumentos largos (`content_block`, `old_text_block`, `new_text_block`). El primer mensaje pasó de 10 395 a **7003 bytes**, por debajo del techo de 7 KB del reenfoque.

La extensión ya habla la API nueva y el protocolo v4: en la página hay **un solo control**, el botón junto al cuadro de texto, que decide si el siguiente mensaje va bajo el protocolo y se apaga solo tras cada envío. El panel quedó en dos vistas (Ciclo y Ajustes), todo en español escrito donde se usa; se fueron `_locales`, `i18n.js`, `install.js`, el catálogo de conectores, los iconos y el indicador. Los cuatro ajustes de ADR-0053 viven en el motor; la carpeta de cada conversación, en `chrome.storage.local`.

La batería de punta a punta tiene ya los siete escenarios (`basico`, `permisos`, `comandos`, `codigo`, `interrupcion`, `mcp`, `ajustes`) sobre un sitio de pruebas reducido a siete guiones en protocolo v4. Al escribirla aparecieron y se arreglaron dos fallos de la extensión: el ciclo terminado desaparecía del panel a los 0,6 s y la tarjeta de un comando dibujaba un "0" suelto.

## Bloqueos

Ninguno. Todo el trabajo de F7 es local y no depende de nadie.

Pendiente menor, para cuando toque: `engine/ipc/sys_unix.go` sigue en el repositorio aunque solo valga para Unix. No estorba (no compila en Windows) y no era de esta tarea.

## Evidencia reciente

- TASK-094, Windows 11, 2026-12-12: `host-e2e.mjs` y `extension-e2e.mjs` (basico) en verde con el script de registro recortado. Falta la prueba real de Juan Diego. Detalle en la ficha.
- TASK-093, Windows 11, 2026-12-12: `node scripts/extension-e2e.mjs` en verde (152 comprobaciones, siete escenarios, cada uno suelto con `E2E_ONLY`) en Chrome real headless; 14 capturas revisadas una a una; `node scripts/host-e2e.mjs`, `node scripts/testsite-e2e.mjs` y `node scripts/css-check.mjs` en verde; sin motores de prueba vivos al terminar. Detalle en la ficha.
- TASK-092, Windows 11, 2026-12-12: `node scripts/extension-e2e.mjs` en verde (48 comprobaciones en Chrome real headless contra el sitio de pruebas), `node scripts/css-check.mjs` en verde y `node --check` de todo el JavaScript tocado. Capturas revisadas una a una con `E2E_SHOTS`. Sin motores de prueba huérfanos al terminar. Detalle en la ficha.
- TASK-091, Windows 11, 2026-12-12: `cd engine && go test ./... && go vet ./... && gofmt -l .` con los 22 paquetes en verde y sin salida de `vet` ni `gofmt`. `TestFirstMessageSize`: **7003 bytes** (equipo 143, herramientas 3352, resto 3508), frente a 10 395 antes (−33 %); el techo de 7168 es una comprobación aparte. Tarjeta del protocolo: 489 bytes. Ciclo completo con el modelo simulado (`agentd run --script --approve yes`): dos herramientas en un paso, parche aprobado y aplicado, y una respuesta en prosa sin ninguna etiqueta cierra el ciclo.
- TASK-090, Windows 11, 2026-12-12: `cd engine && go build ./...`, `go vet ./...` y `gofmt -l .` sin salida; `go test ./...` con los 22 paquetes en verde. Base nueva con `user_version = 1` y las tablas `actions, mcp_servers, run_events, runs, settings, steps`; `agentd serve` arranca sobre ella. Un ciclo completo con el modelo simulado (`agentd run --script`) recorre `created → running → awaiting_approval → running → completed` y aplica el parche. El primer mensaje baja de 12 539 a 10 395 bytes (−17 %). Las seis pruebas que habían quedado en Unix al salir macOS corren ahora en Windows.
- TASK-089, Windows 11, 2026-12-11: `cd engine && go build ./...`, `go vet ./...` y `gofmt -l .` sin salida; `go test ./...` con 23 paquetes en verde y salida 0. `node --check` de todo el JS y `node scripts/css-check.mjs` en verde. 227 archivos tocados, ~20 700 líneas menos.
- TASK-089, integración continua: los dos trabajos del flujo nuevo (`motor (Windows amd64)` y `extensión`) en verde sobre `65a572c`.
- TASK-088: documentación. No hay comando de prueba.

## Próxima acción

Abrir una sesión nueva y ejecutar **TASK-094**: instalación y uso en el equipo de Juan Diego (script de registro recortado, `docs/USO.md`, `README.md` corto).

## Cómo se verifica hoy

Mientras dure el reenfoque, el comando de referencia es:

```
cd engine && go test ./... && go vet ./... && gofmt -l .
```

Sin `-race` (el detector pide un compilador de C que el equipo no tiene). Las órdenes de verificación de lo que se borre se quitan de `CLAUDE.md` en la misma tarea que borra el código.

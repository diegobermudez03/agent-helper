# Estado

Actualizado: 2026-12-12

## Hito actual

**Reenfoque del 2026-12-11 (ADR-0053), decisión de Juan Diego.** Agent Helper deja de ser un producto y deja de ser un chat paralelo. Pasa a ser una herramienta personal, solo para Windows y solo para el equipo de Juan Diego, que **extiende** el chat que él ya usa: un botón junto al cuadro de texto decide si el siguiente mensaje va bajo el protocolo; el ciclo de trabajo corre en esa misma conversación y termina cuando la IA responde en prosa. Se optimiza para trabajo en bases de código y para gastar los menos mensajes posibles.

Desaparecen: chats guardados, memoria, traspasos, conversaciones nuevas, cupos, licencia, distribución, cuatro idiomas, macOS, Python y Node incluidos, catálogo de conectores, primer uso, práctica, exportación, métricas y banco, y la app de escritorio. Se conservan el motor y sus herramientas, los modos de permisos, el host de Native Messaging, deshacer, documentos, HTTP y MCP configurado a mano.

Las fichas TASK-001 a TASK-087 quedan cerradas por historia. La fase nueva es **F7**, con siete fichas: TASK-088 a TASK-094.

## Tarea activa

**TASK-091 (Protocolo v4)**: respuesta final en prosa, prompt enfocado a código, tarjeta nueva y primer mensaje de 7 KB o menos. Está Pendiente.

TASK-088 (decisión y documentos rectores), TASK-089 (poda) y TASK-090 (motor sin chats) están **Hechas**.

El motor ya no sabe de chats: una ejecución nace con el pedido, el proveedor y la carpeta, y muere con la respuesta final. La base se rehízo con una sola migración (`0001_init.sql`, `user_version = 1`) y `ipc.ProtocolVersion` subió a 5.

**La extensión y el sitio de pruebas siguen hablando la API vieja y no funcionan contra este motor.** Es lo esperado: se rehacen en TASK-092 y TASK-093. La integración continua no lo nota porque el trabajo `extensión` solo comprueba la sintaxis del JavaScript.

## Bloqueos

Ninguno. Todo el trabajo de F7 es local y no depende de nadie.

Pendiente menor, para cuando toque: `engine/ipc/sys_unix.go` sigue en el repositorio aunque solo valga para Unix. No estorba (no compila en Windows) y no era de esta tarea.

## Evidencia reciente

- TASK-090, Windows 11, 2026-12-12: `cd engine && go build ./...`, `go vet ./...` y `gofmt -l .` sin salida; `go test ./...` con los 22 paquetes en verde. Base nueva con `user_version = 1` y las tablas `actions, mcp_servers, run_events, runs, settings, steps`; `agentd serve` arranca sobre ella. Un ciclo completo con el modelo simulado (`agentd run --script`) recorre `created → running → awaiting_approval → running → completed` y aplica el parche. El primer mensaje baja de 12 539 a 10 395 bytes (−17 %). Las seis pruebas que habían quedado en Unix al salir macOS corren ahora en Windows.
- TASK-089, Windows 11, 2026-12-11: `cd engine && go build ./...`, `go vet ./...` y `gofmt -l .` sin salida; `go test ./...` con 23 paquetes en verde y salida 0. `node --check` de todo el JS y `node scripts/css-check.mjs` en verde. 227 archivos tocados, ~20 700 líneas menos.
- TASK-089, integración continua: los dos trabajos del flujo nuevo (`motor (Windows amd64)` y `extensión`) en verde sobre `65a572c`.
- TASK-088: documentación. No hay comando de prueba.

## Próxima acción

Abrir una sesión nueva y ejecutar **TASK-091**: protocolo v4, con la respuesta final en prosa (sin bloque `@final`), el prompt enfocado a código y el primer mensaje por debajo de 7 KB. Hoy mide 10 395 bytes, así que hay que quitar unos 3,4 KB: ahí están el catálogo de herramientas (6,5 KB) y las instrucciones (3,7 KB).

## Cómo se verifica hoy

Mientras dure la poda, el comando de referencia es:

```
cd engine && go test ./... && go vet ./... && gofmt -l .
```

Sin `-race` (el detector pide un compilador de C que el equipo no tiene). Las órdenes de verificación de lo que se borre se quitan de `CLAUDE.md` en la misma tarea que borra el código.

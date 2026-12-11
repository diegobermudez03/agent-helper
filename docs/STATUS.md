# Estado

Actualizado: 2026-12-11

## Hito actual

**Reenfoque del 2026-12-11 (ADR-0053), decisión de Juan Diego.** Agent Helper deja de ser un producto y deja de ser un chat paralelo. Pasa a ser una herramienta personal, solo para Windows y solo para el equipo de Juan Diego, que **extiende** el chat que él ya usa: un botón junto al cuadro de texto decide si el siguiente mensaje va bajo el protocolo; el ciclo de trabajo corre en esa misma conversación y termina cuando la IA responde en prosa. Se optimiza para trabajo en bases de código y para gastar los menos mensajes posibles.

Desaparecen: chats guardados, memoria, traspasos, conversaciones nuevas, cupos, licencia, distribución, cuatro idiomas, macOS, Python y Node incluidos, catálogo de conectores, primer uso, práctica, exportación, métricas y banco, y la app de escritorio. Se conservan el motor y sus herramientas, los modos de permisos, el host de Native Messaging, deshacer, documentos, HTTP y MCP configurado a mano.

Las fichas TASK-001 a TASK-087 quedan cerradas por historia. La fase nueva es **F7**, con siete fichas: TASK-088 a TASK-094.

## Tarea activa

**TASK-090 (Motor sin chats)**: quitar del motor la unidad "chat" y lo que la sostenía (memoria, traspasos, conversaciones, títulos, adjuntos del chat, reglas de confianza, historial), con esquema nuevo de base de datos. Está Pendiente.

TASK-088 (decisión y documentos rectores) y TASK-089 (poda) están **Hechas**.

## Bloqueos

Ninguno. Todo el trabajo de F7 es local y no depende de nadie.

## Evidencia reciente

- TASK-089, Windows 11, 2026-12-11: `cd engine && go build ./...`, `go vet ./...` y `gofmt -l .` sin salida; `go test ./...` con 23 paquetes en verde y salida 0. `node --check` de todo el JS y `node scripts/css-check.mjs` en verde. 227 archivos tocados, ~20 700 líneas menos.
- TASK-089, integración continua: los dos trabajos del flujo nuevo (`motor (Windows amd64)` y `extensión`) en verde sobre `65a572c`.
- TASK-088: documentación. No hay comando de prueba.

## Próxima acción

Abrir una sesión nueva y ejecutar **TASK-090**: esquema nuevo con una sola migración base, `runs.start` con carpeta y pedido, y fuera de `internal/run` y `internal/service` todo lo de chats, memoria, traspasos y conversaciones.

## Cómo se verifica hoy

Mientras dure la poda, el comando de referencia es:

```
cd engine && go test ./... && go vet ./... && gofmt -l .
```

Sin `-race` (el detector pide un compilador de C que el equipo no tiene). Las órdenes de verificación de lo que se borre se quitan de `CLAUDE.md` en la misma tarea que borra el código.

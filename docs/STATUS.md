# Estado

Actualizado: 2026-12-11

## Hito actual

**Reenfoque del 2026-12-11 (ADR-0053), decisión de Juan Diego.** Agent Helper deja de ser un producto y deja de ser un chat paralelo. Pasa a ser una herramienta personal, solo para Windows y solo para el equipo de Juan Diego, que **extiende** el chat que él ya usa: un botón junto al cuadro de texto decide si el siguiente mensaje va bajo el protocolo; el ciclo de trabajo corre en esa misma conversación y termina cuando la IA responde en prosa. Se optimiza para trabajo en bases de código y para gastar los menos mensajes posibles.

Desaparecen: chats guardados, memoria, traspasos, conversaciones nuevas, cupos, licencia, distribución, cuatro idiomas, macOS, Python y Node incluidos, catálogo de conectores, primer uso, práctica, exportación, métricas y banco, y la app de escritorio. Se conservan el motor y sus herramientas, los modos de permisos, el host de Native Messaging, deshacer, documentos, HTTP y MCP configurado a mano.

Las fichas TASK-001 a TASK-087 quedan cerradas por historia. La fase nueva es **F7**, con siete fichas: TASK-088 a TASK-094.

## Tarea activa

**TASK-089 (Poda)**: borrar del repositorio todo lo que ADR-0053 retira, antes de tocar motor, protocolo y extensión. Está Pendiente.

TASK-088 (decisión y documentos rectores) está **Hecha**: ADR-0053, `PROJECT.md`, `ROADMAP.md`, este archivo, `CLAUDE.md` y las fichas TASK-089 a TASK-094.

## Bloqueos

Ninguno. Todo el trabajo de F7 es local y no depende de nadie.

## Evidencia reciente

- TASK-088: documentación. No hay comando de prueba.
- Lo anterior al reenfoque: el repositorio quedó en verde en Windows el 2026-12-09 (TASK-045), con `cd engine && go test ./... && go vet ./... && gofmt -l .` y la batería de punta a punta completa. Ese es el punto de partida de la poda.

## Próxima acción

Abrir una sesión nueva y ejecutar **TASK-089**, bloque por bloque (plataforma, producto, idiomas, entornos, conectores, escritorio), con un commit por bloque y el repositorio compilando al final de cada uno.

## Cómo se verifica hoy

Mientras dure la poda, el comando de referencia es:

```
cd engine && go test ./... && go vet ./... && gofmt -l .
```

Sin `-race` (el detector pide un compilador de C que el equipo no tiene). Las órdenes de verificación de lo que se borre se quitan de `CLAUDE.md` en la misma tarea que borra el código.

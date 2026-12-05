# ADR-0038: Exportar e importar proyectos

- Fecha: 2026-12-05
- Estado: Aceptada (diseño de Claude dentro del alcance de TASK-032). Amplía ADR-0016 y ADR-0017 (proyecto separado de la carpeta).

## Contexto

Un proyecto (memoria, chats, historial de tareas) vive solo en la base del motor. Para seguir en otro equipo, guardar una copia o compartirlo hacía falta sacarlo a un archivo y volver a abrirlo, desde el panel. El archivo sale del equipo, así que no puede llevar secretos, rutas del equipo ni nada que el usuario no espere. Tiene que funcionar igual en macOS y Windows (ADR-0027).

## Decisión

**Formato** (`engine/internal/projfile`): un `.zip` con dos JSON.

- `manifest.json`: `format: "agent-helper-project"`, `version` (hoy 1), versión del motor que lo escribió, fecha, nombre del proyecto y recuentos (chats, tareas, tareas sin terminar que no se incluyeron). Se lee sin abrir lo demás.
- `project.json`: el proyecto (nombre, memoria con su revisión, modo de permisos, fechas), los chats (título, proveedor, conversación) y las **tareas terminadas** con sus pasos (respuestas de la IA), acciones (argumentos, propuestas, resultados), transiciones y traspasos. Los chats y las tareas se enlazan con referencias del archivo (`c1`, `r1`), no con ids del motor.
- Un motor lee las versiones del formato iguales o menores que la suya; una mayor da "se exportó con una versión más nueva, actualiza". Un zip ajeno da "no es un proyecto exportado"; uno que no cuadra (tarea en un chat que no está, acción sin su paso, estados desconocidos, JSON roto) da "está dañado". Topes: 64 MB el zip y 512 MB `project.json` descomprimido.

**Qué no lleva:**

- La carpeta de trabajo ni los archivos de la carpeta (por defecto solo el proyecto; incluir archivos queda para una versión del formato si hace falta, como `files/` dentro del zip).
- Secretos: los conectores MCP son del motor, no del proyecto (ADR-0022), y sus secretos y tokens se quedan en el llavero.
- Los adjuntos (rutas reales de otros archivos), las copias para deshacer, las salidas completas de `run_command` (`outputs/`) y las tareas sin terminar.
- **Rutas del equipo**: antes de escribir, el motor reemplaza en todos los textos libres (memoria, mensajes, respuestas, argumentos, resultados) la carpeta de cada tarea por `<project folder>`, cada adjunto por `@attached/<nombre>` y la carpeta personal por `~`, tal cual y como quedan escritas dentro de un JSON (en Windows, con barras dobles), y solo donde la ruta termina (`/Users/ana` no toca `/Users/anabel`). Sí lleva el texto de las conversaciones y los resultados tal como fueron: el panel lo avisa antes de exportar.

**Importar** crea siempre un proyecto nuevo, con ids nuevos, el nombre que elija el usuario (por defecto el del archivo; "(importado)" si ya hay uno igual) y la carpeta que elija (por defecto la personal). Las tareas importadas quedan fijadas a esa carpeta. Decisiones de seguridad:

- El modo de permisos queda en **Preguntar** sea cual sea el del archivo: un archivo compartido no puede traer "Sin preguntar".
- Las tareas importadas **no se pueden deshacer**: sus copias se quedaron en el otro equipo (`runs.undo_preview` responde que no hay nada que deshacer).
- Los chats importados son historial: la extensión enlaza una conversación del sitio con un chat por las marcas de sus mensajes, que llevan ids de tareas que el motor nuevo no tiene, así que una tarea nueva abre un chat nuevo del proyecto, con la memoria.
- La memoria y el historial importados son contenido que el usuario no escribió y la IA los leerá. Antes de importar, el panel muestra la memoria y avisa que se importe solo de personas de confianza. Alternativa descartada por ahora: tratar la memoria importada como contenido externo con la guarda de ADR-0029 (pediría aprobación a todo el proyecto para siempre, sin forma de "limpiarla").

**Transporte por el panel, no por el disco del motor.** El canal de Native Messaging no pasa mensajes de más de 1 MB, así que el archivo viaja a trozos de 512 KB en base64:

- `projects.export` arma el zip y lo deja en el motor (15 min, cuatro a la vez como mucho); `projects.export_chunk` lo entrega por partes y el último lo libera. El panel junta los trozos y **Chrome lo descarga** (`<a download>`), como cualquier descarga.
- `projects.upload` recibe el archivo a trozos (el panel lo lee con el selector de archivos del navegador) y, con el último, lo lee y devuelve un resumen o el motivo en español por el que no sirve. `projects.import` crea el proyecto.
- Los cuatro métodos son solo del panel: la página del proveedor no puede exportar un historial ni importar uno.
- Alternativa descartada: diálogos de guardar y abrir del sistema desde el host y que el motor escriba y lea el archivo. Obligaba a validar rutas, a nuevos diálogos en Windows (TASK-044) y, como el motor corre bajo launchd (ADR-0032), macOS pediría permiso a `agentd` para Descargas o Escritorio.

**Panel:** "Importar proyecto…" en el selector de proyectos (archivo, resumen con la memoria que trae, nombre, carpeta, Importar) y "Exportar este proyecto" al final del Historial, con lo que lleva y lo que no.

## Consecuencias

- Extensión 0.21.0. Sin migración de la base (el esquema sigue en 14). La API suma `projects.export`, `projects.export_chunk`, `projects.upload` y `projects.import`.
- Cambiar el formato del archivo exige subir `projfile.Version` y seguir leyendo las versiones anteriores.
- Una herramienta o un campo nuevo que guarde texto libre en tareas o acciones debe pasar por `projfile.Archive.Rewrite`; si guarda rutas en otro sitio, añadirlas a `pathReplacer` del servicio.
- Límite conocido: el reemplazo cubre las rutas que el motor conoce (carpetas de las tareas, adjuntos, carpeta personal). Una ruta de otro disco que la IA o un comando escribieron va tal cual.

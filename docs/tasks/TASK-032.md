# TASK-032: Exportar e importar proyectos

- Estado: Hecha (2026-12-05)
- Fase: F3
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio (formato del archivo y privacidad)

## Objetivo

Cerrar el hito de F3 (PDF → guía → otro chat → **exportar**): que el usuario guarde un proyecto (memoria, historial de tareas, configuración) en un archivo y lo abra en otro equipo o lo comparta, desde el panel.

## Alcance

- Formato de archivo versionado (zip con JSON), sin secretos (los de MCP se quedan en el llavero) ni rutas absolutas del equipo.
- Exportar e importar desde el panel; al importar, el usuario elige la carpeta de trabajo.
- Decidir si se incluyen los archivos de la carpeta o solo el proyecto (por defecto, solo el proyecto).

## Criterios de aceptación

- [x] Pruebas del motor: exportar e importar conserva memoria e historial; un archivo de otra versión o dañado da un error claro.
- [x] E2E: exportar un proyecto desde el panel e importarlo con otro nombre.
- [x] ADR con el formato y lo que se incluye (ADR-0038).

## Evidencia

- `cd engine && go test -race ./internal/projfile/ && go test -race ./internal/service/ -run 'ExportImport|ImportRejects'` → ok.
  - `TestExportImportProject`: proyecto con memoria, dos tareas terminadas (una con un cambio aplicado y otra cuya respuesta nombra la carpeta del proyecto y la personal) y una sin terminar. La exportación cuenta 2 tareas, 3 chats y 1 omitida; el zip no lleva la carpeta temporal, `/private/tmp` ni ids `prj_`/`run_`/`chat_`, y la respuesta queda como `Listo: <project folder>/notes.txt y ~/Downloads/x.pdf`. Subido en tres trozos e importado como "Copia" en otra carpeta: memoria igual, modo Preguntar, historial con los mismos objetivos, acciones y cambios aplicados, ids nuevos, carpeta nueva, la tarea importada no se puede deshacer, y una tarea nueva en el proyecto importado escribe en su carpeta. Sin nombre ni carpeta: el nombre del archivo y la carpeta personal. La misma subida no se importa dos veces.
  - `TestImportRejectsBadFiles`: texto, zip ajeno, otro formato y zip cortado → "no es un proyecto"; versión del formato mayor → "versión más nueva"; sin `project.json`, JSON roto, tarea en un chat desconocido o acción sin su paso → "dañado". Ninguno crea proyectos.
  - `internal/projfile`: ida y vuelta exacta, comprobaciones del contenido, reemplazo de rutas con límites (`/Users/ana` no toca `/Users/anabel`) y rutas de Windows dentro de JSON.
- `cd engine && go test -race ./... && go vet ./... && gofmt -l .` → todo ok. `cd desktop && go test -race .` → ok; bindings sin cambios; `tsc --noEmit` ok.
- `E2E_ONLY=export node scripts/extension-e2e.mjs` → passed (Chrome real headless): tarea terminada en el sitio de pruebas; Historial → "Exportar este proyecto" descarga `Exportable.agent-helper.zip` con la tarea y la memoria, sin rutas del equipo ni ids; Importar proyecto… rechaza un archivo que no es un proyecto, muestra «Exportable»: 1 tarea en 1 chat con la memoria, propone "Exportable (importado)", se renombra a "Copia exportada", se elige otra carpeta con el diálogo (simulado) y el proyecto importado queda elegido con su historial, memoria, modo Preguntar y carpeta; el original sigue igual; un script de contenido no puede pedir `projects.export`.
- Batería E2E completa (`caffeinate -i node scripts/extension-e2e.mjs`) → passed, 915 comprobaciones; `launchctl list | grep agenthelper` solo muestra el motor de Juan Diego.

## Notas

- Diseño en ADR-0038: zip con `manifest.json` y `project.json`, transporte a trozos por el panel (Chrome descarga; el panel lee el archivo), sin migración de la base. Extensión 0.21.0.
- De paso: el Historial dibujaba un "false" suelto bajo la lista cuando no había más tareas que las mostradas (`replaceChildren` con `cond && el`).

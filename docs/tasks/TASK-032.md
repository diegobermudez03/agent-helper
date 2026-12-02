# TASK-032: Exportar e importar proyectos

- Estado: Pendiente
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

- [ ] Pruebas del motor: exportar e importar conserva memoria e historial; un archivo de otra versión o dañado da un error claro.
- [ ] E2E: exportar un proyecto desde el panel e importarlo con otro nombre.
- [ ] ADR con el formato y lo que se incluye.

## Evidencia

## Notas

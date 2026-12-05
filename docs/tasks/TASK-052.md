# TASK-052: Carpetas grandes: ignorados, buscar por nombre y mapa de la carpeta

- Estado: Pendiente
- Fase: F3-P
- Depende de: TASK-051
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que orientarse en una carpeta con miles de archivos cueste uno o dos mensajes. En la beta, `list_dir` topó en 500 entradas y las búsquedas entraron en carpetas de artefactos.

## Alcance

- **Ignorados por defecto** en `list_dir`, `search_files` y `find_files`: además de `.git` y `node_modules`, las carpetas de artefactos y entornos más comunes (`dist`, `build`, `out`, `target`, `.next`, `.nuxt`, `.venv`, `venv`, `__pycache__`, `.cache`, `coverage`, `.gradle`, `Pods`, `DerivedData`), y lo que diga el `.gitignore` de la raíz cuando la carpeta es un repositorio. `include_ignored: true` los vuelve a incluir. El resumen dice cuántas carpetas se saltaron.
- **`find_files {pattern, path?}`**: busca por nombre o glob en todo el árbol, sin el tope de profundidad de `list_dir`; devuelve rutas con tamaño.
- **Mapa de la carpeta** en el primer mensaje de cada conversación (y en el traspaso), en menos de 1,5 KB: árbol de dos niveles con conteos, qué tipo de carpeta parece (repositorio, documentos, mixta) y los archivos de reglas presentes (`AGENTS.md`, `CLAUDE.md`, `README*`, `.cursorrules`), con la indicación de leerlos antes de cambiar nada. Es genérico: no interpreta ningún lenguaje (ADR-0021).
- El mapa se guarda por proyecto y se rehace cuando cambia la carpeta o pasa un día.

## Criterios de aceptación

- [ ] Pruebas de `internal/workspace`: carpeta con `node_modules`, `dist` y `.venv` llenos; las tres herramientas los saltan y lo dicen; `include_ignored` los incluye; `.gitignore` se respeta.
- [ ] `find_files` encuentra un archivo a profundidad 9.
- [ ] Prueba del runner: el primer mensaje trae el mapa y cabe en el tope; una carpeta vacía no añade nada.
- [ ] Carpeta de prueba con 20 000 archivos: el mapa se calcula en menos de 2 s.

## Evidencia

## Notas

- No incluye índice de símbolos ni referencias cruzadas (ADR-0039, decisión 8). Si el banco de TASK-048 muestra que la exploración domina los mensajes de la tarea 4 o la 5, se reabre.

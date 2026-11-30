# TASK-003: Herramientas de lectura con límites de raíz

- Estado: Pendiente
- Fase: F0
- Depende de: TASK-002
- Modelo sugerido: Opus, esfuerzo medio (toca seguridad)

## Objetivo

`list_dir`, `search_files` y `read_file` restringidas a raíces autorizadas con `os.Root`, con salida acotada.

## Criterios de aceptación

- [ ] Acceso solo vía `os.Root`; pruebas de escape con `..`, rutas absolutas, symlinks hacia fuera y symlinks encadenados.
- [ ] `read_file` con intervalos numerados, indicador de truncado y forma de continuar (siguiente `start_line`).
- [ ] `search_files` con límite de resultados y de tamaño por fragmento; ignora binarios.
- [ ] Exclusión de secretos del contexto automático (`.env`, llaves, etc.) con lista configurable.
- [ ] Límites de bytes y archivos por llamada definidos como constantes en el motor.

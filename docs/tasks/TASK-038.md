# TASK-038: Deshacer los cambios de una tarea y borrar a la papelera

- Estado: Pendiente
- Fase: F3 (antes de TASK-017)
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Que una persona no técnica pueda volver atrás. Hoy `delete_path` borra para siempre y `apply_patch`/`move_path` no guardan el estado anterior. Con "Aceptar cambios" o "Sin preguntar", tarde o temprano se aprueba algo no deseado.

## Alcance

- Antes de cada cambio de archivo hecho por las herramientas del motor (`apply_patch`, `delete_path`, `move_path`), el motor guarda lo necesario para revertirlo (copia del archivo o carpeta anterior) en su carpeta de datos, por tarea, con tope de tamaño y limpieza por antigüedad.
- Panel: "Deshacer los cambios de esta tarea" en cada ciclo terminado, con la lista de lo que se va a revertir; si un archivo cambió después (por el usuario o por otra tarea), se avisa y no se pisa sin confirmar.
- Borrar va a la papelera del sistema (macOS: Papelera; Windows: Papelera de reciclaje) cuando se pueda; si no, la copia del motor permite deshacer.
- Límite claro: lo que haga un comando de terminal (`run_command`) no se puede deshacer; la tarjeta de aprobación de comandos ya lo dice, y el panel lo recuerda al deshacer.

## Criterios de aceptación

- [ ] Pruebas del motor: deshacer un parche, un archivo nuevo, un borrado (archivo y carpeta) y un movimiento; conflicto si el archivo cambió después; tope de tamaño; secretos nunca copiados fuera de su sitio.
- [ ] E2E: aprobar un cambio y un borrado, deshacer la tarea desde el panel, los archivos vuelven.
- [ ] Funciona en macOS y en Windows (la parte de Windows puede cerrarse en TASK-046).
- [ ] ADR.

## Evidencia

## Notas

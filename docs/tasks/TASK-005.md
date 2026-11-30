# TASK-005: Bucle de ejecución y persistencia

- Estado: Pendiente
- Fase: F0
- Depende de: TASK-002, TASK-003
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Máquina de estados de una ejecución (creada → en curso → esperando aprobación → terminada / pausada / cancelada / fallida / indeterminada) con transiciones persistidas en SQLite y un adaptador de modelo simulado para pruebas.

## Criterios de aceptación

- [ ] Esquema SQLite inicial (proyecto, chat, ejecución, acción) con migraciones.
- [ ] Una ejecución activa por conversación; la ejecución queda fijada a proyecto y chat al crearse.
- [ ] Límites de pasos, tiempo y tamaño verificados por el motor.
- [ ] Cancelación y reinicio del proceso: al reanudar, se recupera el estado y no se repiten acciones confirmadas.
- [ ] CLI de desarrollo (`agentd run --project <dir> "<tarea>"`) con modelo simulado guionado.

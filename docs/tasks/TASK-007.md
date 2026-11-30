# TASK-007: Ejecutor de pruebas acotado

- Estado: Pendiente
- Fase: F0 (adelantada: el hito F0 corre `go test`)
- Depende de: TASK-005
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Herramienta `run_tests` que ejecuta comandos de una lista permitida (empezando por `go test`) con argumentos estructurados, carpeta autorizada, timeout, salida acotada, cancelación y consulta por ventanas del resto de la salida.

## Criterios de aceptación

- [ ] Sin shell: `exec` con argumentos; comandos fuera de la lista se rechazan.
- [ ] Timeout y cancelación matan el árbol de procesos.
- [ ] Devuelve código de salida y fragmentos acotados; la salida completa queda en el proyecto.

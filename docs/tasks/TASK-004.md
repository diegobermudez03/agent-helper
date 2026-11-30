# TASK-004: apply_patch con versión base y escritura atómica

- Estado: Pendiente
- Fase: F0
- Depende de: TASK-003
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Recibir un parche con contexto y una versión base (hash del contenido), producir el diff para aprobación y escribir de forma atómica solo si el archivo no cambió.

## Criterios de aceptación

- [ ] Parche sobre versión vieja se bloquea con error explícito.
- [ ] Escritura atómica (archivo temporal en la misma carpeta + rename) dentro de la raíz.
- [ ] Diff unificado legible para la UI.
- [ ] Separación propuesta → aprobación → aplicación; sin aprobación no se escribe.
- [ ] Pruebas de contexto que no coincide, archivo nuevo, archivo borrado entre propuesta y aplicación.

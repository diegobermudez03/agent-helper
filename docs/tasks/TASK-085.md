# TASK-085: Validación en equipos limpios: instalar, activar, actualizar y desinstalar

- Estado: Pendiente
- Fase: F4-D
- Depende de: TASK-046, TASK-079, TASK-080, TASK-078, TASK-084
- Modelo sugerido: Opus, esfuerzo medio (Claude prepara el guion y analiza; Juan Diego ejecuta)

## Objetivo

Comprobar el recorrido completo de una persona nueva, con los instaladores reales y la licencia, en equipos que no son el de desarrollo. Cubre los escenarios de licencia de ADR-0046 que solo se ven con instaladores (actualización, reinstalación, recuperación).

## Alcance

Guion en `docs/validacion/` para Windows real (x86-64, sin herramientas de desarrollo) y, si TASK-079 dio viable, macOS limpio:

1. Extensión desde la tienda (o la ficha no listada) → asistente → descarga desde GitHub Releases → verificar la suma → instalar con los avisos del sistema, sin desactivar nada.
2. Primera conexión → empieza la prueba → una tarea completa.
3. Compra en el sandbox de Polar (o en producción si ya está) → activar.
4. Sin red, y con Polar inaccesible: la instalación activada sigue funcionando.
5. Instalar la versión siguiente (un release de prueba): se conservan licencia, prueba, chats, reglas, conectores y ajustes; el host usa el motor nuevo.
6. Prueba vencida (motor de prueba con reloj falso): solo se restringen las tareas nuevas.
7. Desinstalar conservando datos → reinstalar → sigue activada. Desinstalar borrando datos → no queda nada (llavero incluido) → reinstalar → prueba nueva → activar con la misma clave.
8. Recuperar la clave por el mecanismo de Polar.

Resultados en `docs/validacion/resultados/`, sin datos personales.

## Criterios de aceptación

- [ ] Guion completo en Windows; en macOS si aplica.
- [ ] Cada fallo con su corrección o su ficha.
- [ ] Limitaciones conocidas actualizadas en la documentación (TASK-082) y en las notas del release (TASK-080).

## Evidencia

## Notas

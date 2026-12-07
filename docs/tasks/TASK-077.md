# TASK-077: Motor: activación con la API pública de Polar

- Estado: Pendiente
- Fase: F4-L
- Depende de: TASK-074, TASK-076 (TASK-075 para la prueba contra el sandbox)
- Modelo sugerido: Opus, esfuerzo medio (seguridad)

## Objetivo

ADR-0046, puntos 3 a 5: activar una instalación con una clave de Polar, una sola vez, sin secretos del vendedor y sin volver a consultar nunca.

## Alcance

- `license.activate {key}`, solo desde el panel: llamada HTTPS al endpoint confirmado en TASK-074, con tiempo límite, sin seguir redirecciones a otro origen (como `mcp.HTTPClient`), comprobando organización, beneficio y estado de la clave.
- Identificadores públicos (organización, beneficio, checkout, recuperación, URL base de la API) fijados al compilar: producción en la versión publicada, sandbox en la de desarrollo. `license.status` devuelve las URL de checkout y de recuperación.
- Servidor de prueba en el repositorio que imita las respuestas de Polar (`internal/license/polartest` o similar), con `AGENTD_LICENSE_API` para apuntar a él.
- Guardado: clave en el llavero (`license/key`); estado, fecha, últimos caracteres e id público en la base; si no hay llavero, la clave en la base. `projfile` y `support` la excluyen.
- Errores con código (ADR-0048): inválida, de otro producto, revocada, sin red, Polar no responde, respuesta inesperada. Un fallo no toca la prueba.
- Ninguna llamada a Polar fuera de `license.activate`.

## Criterios de aceptación

- [ ] Pruebas con el Polar simulado: válida → `active`; de otro beneficio, revocada e inventada → rechazadas con su código; sin red y con Polar caído → error claro y la prueba sigue; tras activar, reiniciar sin red sigue en `active`.
- [ ] La clave no aparece en el registro, el informe para soporte, un chat exportado ni `license.status` (solo los últimos caracteres).
- [ ] El binario y la extensión no contienen tokens del vendedor (búsqueda de los prefijos de token que confirme TASK-074, también en la integración).
- [ ] Prueba contra el sandbox con las claves de TASK-075 (Juan Diego corre el comando que deja Claude).
- [ ] ADR-0046 actualizado con el endpoint y los campos reales.

## Evidencia

## Notas

- La clave nunca llega a la IA ni al chat.

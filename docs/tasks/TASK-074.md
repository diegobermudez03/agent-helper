# TASK-074: Validar Polar en su documentación y sus políticas

- Estado: Pendiente
- Fase: F4-L (se puede adelantar: no cambia código)
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0045 deja Polar como proveedor preferido pero sin verificar, y ADR-0046 supone cómo se valida una clave. Confirmar o descartar con fuentes y fecha, antes de escribir la activación (TASK-077).

## Alcance

Leer la documentación vigente, los términos, la política de uso aceptable, los precios y la API de Polar, y responder citando:

1. Producto de compra única con "Pay What You Want": mínimo USD 3,99, sugerido USD 3,99, sin máximo (o cuál es el de Polar).
2. Beneficio License Key en ese producto: sin vencimiento, sin límite de activaciones ni de uso; formato de la clave; cómo se entrega (correo, portal del cliente).
3. API pública de validación: endpoint, si exige autenticación, parámetros (clave, organización), qué devuelve (estado, beneficio, producto), límites de uso; si "activar" es obligatorio sin límite de activaciones; cómo rechazar una clave de otro producto de la misma organización.
4. Sandbox: dirección, cómo se crea, en qué se diferencia de producción.
5. Comerciante de registro: impuestos, reembolsos (quién decide, plazos, qué pasa con la clave), contracargos.
6. Vendedor en Colombia: alta, verificación de identidad, cómo se recibe el dinero, comisiones de retiro y de cambio.
7. Comisiones por venta; cuánto le llega a Juan Diego de USD 3,99, 5 y 10.
8. Política de uso: si admite un producto como este (una extensión que opera chats web de terceros con la cuenta del usuario y un motor local que ejecuta comandos con su aprobación), contado tal como es (ADR-0045: no se oculta nada). Si hay revisión previa del producto.
9. Recuperación de la clave por quien compró.
10. Idiomas y monedas del checkout (ADR-0048).
11. Cierre: si se pueden desactivar las compras nuevas manteniendo la validación de las claves ya emitidas.

Resultado:

- `docs/research/polar.md`: hechos con cita textual, enlace y fecha de consulta; lo no encontrado, como pregunta abierta; veredicto: viable, viable con condiciones o no viable.
- Si no es viable o hay dudas graves: las mismas preguntas para al menos Lemon Squeezy y Gumroad (y otra si aparece), con recomendación. La elección va a un ADR nuevo y la decide Juan Diego.
- ADR-0045 y ADR-0046 actualizados (hipótesis que pasan a hecho) y el presupuesto con las comisiones reales.

## Criterios de aceptación

- [ ] `docs/research/polar.md` con las once preguntas respondidas o marcadas como abiertas, con fuentes y fecha.
- [ ] Veredicto escrito y ADR-0046 ajustado si cambia el endpoint o hace falta "activar".
- [ ] Las preguntas que solo puede responder el soporte de Polar, redactadas para que Juan Diego las envíe (sin datos personales).

## Evidencia

## Notas

- No se crea ninguna cuenta: eso es TASK-075, de Juan Diego.
- Las políticas cambian: anotar la fecha de cada consulta.

# TASK-075: Producto de Agent Helper en el sandbox de Polar

- Estado: Pendiente (necesita a Juan Diego)
- Fase: F4-L
- Depende de: TASK-074; cuenta del sandbox de Polar (Juan Diego)
- Modelo sugerido: Sonnet, esfuerzo bajo

## Objetivo

Comprobar en el sandbox que un producto configurado como dice ADR-0045 emite claves que la API pública valida, antes de implementar la activación (TASK-077).

## Alcance

- Claude deja en esta ficha la configuración exacta: nombre ("Agent Helper License"), compra única, "Pay What You Want", mínimo y sugerido USD 3,99, beneficio License Key sin vencimiento ni límites, y una descripción en inglés con las condiciones de ADR-0045 (sin expresiones prohibidas).
- Juan Diego crea la organización y el producto en el sandbox. No pega credenciales en el chat ni en el repositorio.
- Juan Diego hace compras de prueba con la tarjeta de prueba del sandbox: USD 3,99, USD 10 y una por debajo del mínimo (debe rechazarse).
- Claude escribe un script que valida una clave contra el sandbox usando solo la API pública (`scripts/polar-validate.mjs` o similar) y muestra lo que devuelve. Juan Diego lo corre con cada clave, con una inventada y, si se puede, con una de otro producto.
- Se prueban la recuperación de la clave por el comprador y un reembolso (qué devuelve la validación después).
- En el repositorio quedan solo los identificadores públicos del sandbox (organización, beneficio, URL del checkout y del portal), donde lo fije TASK-077.

## Criterios de aceptación

- [ ] Compras con el mínimo y por encima; la de menos se rechaza.
- [ ] Una clave real se valida como concedida y del beneficio de Agent Helper; una inventada y una de otro producto se rechazan.
- [ ] Comportamiento tras el reembolso y forma de recuperar la clave, anotados.
- [ ] Ningún token del vendedor usado por el script ni guardado en el repositorio.

## Evidencia

## Notas

- Crear la cuenta es de Juan Diego (cuentas y servicios externos, `CLAUDE.md`).

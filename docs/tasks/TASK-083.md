# TASK-083: Licencia del código fuente y avisos de terceros (D12)

- Estado: Pendiente (la licencia la decide Juan Diego)
- Fase: F4-D (se puede hacer en cualquier momento)
- Depende de: decisión D12
- Modelo sugerido: Sonnet, esfuerzo bajo

## Objetivo

El repositorio es público y no tiene licencia en la raíz (verificado el 2026-12-07). Un repositorio público no es por eso de código abierto. Elegir la licencia del código como decisión separada (ADR-0045, ADR-0047) y cumplir las licencias de lo que se distribuye.

## Alcance

- Claude prepara las opciones con su efecto sobre: ver el código, compilarlo para uso propio, redistribuirlo o venderlo, una posible última versión sin restricciones (ADR-0045, punto 9) y aceptar contribuciones. Como mínimo:
  - (a) Sin licencia: todos los derechos reservados, código visible.
  - (b) Código disponible que pasa a abierto con el tiempo (p. ej. Functional Source License, que a los dos años pasa a MIT o Apache-2.0).
  - (c) No comercial (p. ej. PolyForm Noncommercial).
  - (d) Abierta (MIT, Apache-2.0 o GPL-3.0).
- Juan Diego decide D12; Claude añade `LICENSE` y lo menciona en el README y la documentación.
- Avisos de terceros: inventario de licencias de lo que se distribuye o se descarga (módulos de Go, `uv`, el lector de PDF copiado en `engine/internal/pdf` con su `LICENSE`, Python, sus bibliotecas y Node que descarga el motor) y un `THIRD_PARTY_NOTICES` que viaja en los instaladores (TASK-046, TASK-079).

## Criterios de aceptación

- [ ] Opciones presentadas y D12 decidida.
- [ ] `LICENSE` en la raíz.
- [ ] Avisos de terceros generados (con un script o una lista revisable) e incluidos en los instaladores.

## Evidencia

## Notas

- La licencia elegida no obliga a añadir protección técnica: ADR-0045 acepta que alguien compile su propia versión.

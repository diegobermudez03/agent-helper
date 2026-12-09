# TASK-083: Licencia del código fuente y avisos de terceros (D12)

- Estado: Hecha (2026-12-09): D12 decidida (sin licencia, repositorio privado al lanzar) y avisos de terceros en los instaladores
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

- [x] Opciones presentadas y D12 decidida: (a) sin licencia, y el repositorio pasa a privado al lanzar (Juan Diego, 2026-12-09).
- [x] `LICENSE` en la raíz: no lleva, por la decisión (sin licencia, todos los derechos reservados).
- [x] Avisos de terceros generados (con un script o una lista revisable) e incluidos en los instaladores. (En el `.pkg` y el kit; el instalador de Windows, TASK-046, debe copiarlo también.)

## Evidencia

2026-12-09 (Claude), avisos de terceros:

- `node scripts/third-party-notices.mjs` genera `THIRD_PARTY_NOTICES.txt` (en inglés, ~130 KB): parte 1 con el texto completo de las licencias de lo que se compila en `agentd` y `agentd-host` para macOS, Windows y Linux (biblioteca estándar de Go y once módulos, entre ellos modernc.org/sqlite con las licencias de SQLite), el lector de PDF copiado y `uv`; parte 2 con nombre, versión y licencia de lo que el motor descarga la primera vez (Python, sus 23 bibliotecas de `requirements.in` y Node.js). La extensión no trae código de terceros. `--check` falla si el archivo no está al día o si una biblioteca nueva de Python no tiene su licencia en `PY_LICENSES`; lo corre la integración continua (trabajo `cross`) y lo exigen `scripts/build-macos-pkg.sh` y `scripts/build-tester-kit.sh` antes de copiarlo. El archivo no lleva rutas del equipo.
- Todas las licencias de terceros son permisivas (BSD, MIT, Apache-2.0, PSF, MIT-CMU): cualquiera de las opciones de D12 es compatible con ellas.
- `node scripts/pkg-e2e.mjs`: passed (el paquete lleva `THIRD_PARTY_NOTICES.txt`). `node scripts/kit-e2e.mjs`: passed (el kit lo lleva). De paso, se arregló el kit: desde TASK-081 no copiaba `install.js` y el service worker no arrancaba; la prueba del kit comprueba ahora `install.js` y `background.js`.

Decisión de Juan Diego (2026-12-09): no le interesa proteger el código; queda sin licencia y el repositorio será privado al lanzar. Efecto que abre D14 (ROADMAP): Releases, Issues y documentación públicas necesitan otro sitio. Registrado en ADR-0047 ("Actualización 2026-12-09"), `PROJECT.md` y ROADMAP (D12, D14, B7).

## Opciones para D12 (presentadas el 2026-12-09)

Todas parten de que Juan Diego es el único autor: puede cambiar de licencia más adelante para las versiones nuevas, pero lo ya publicado con una licencia abierta queda abierto para siempre.

| Opción | Ver el código | Compilarlo para uso propio | Redistribuirlo o venderlo | Versión final libre (ADR-0045, punto 9) | Contribuciones |
|---|---|---|---|---|---|
| (a) Sin licencia (hoy) | Sí, en GitHub | No, legalmente (todos los derechos reservados) | No | Exige publicar después con otra licencia | Inciertas: quien contribuye no recibe ni da permisos claros |
| (b) Functional Source License (FSL-1.1, con Apache-2.0 como licencia futura) | Sí | Sí, también modificarlo | Sí, salvo para un producto que compita con Agent Helper; cada versión pasa sola a Apache-2.0 a los dos años | Automática, versión por versión | Claras: entran con la misma licencia |
| (c) PolyForm Noncommercial 1.0 | Sí | Sí, solo con fines no comerciales (una empresa no puede usar su propia compilación en el trabajo) | No con fines comerciales | Exige cambiar de licencia después | Claras |
| (d1) MIT o Apache-2.0 | Sí | Sí | Sí, cualquiera puede publicar o vender una compilación sin la comprobación de licencia | Ya lo es | Claras |
| (d2) GPL-3.0 | Sí | Sí | Sí, siempre que entregue el código con GPL-3.0; nadie puede cerrarlo, pero cualquiera puede repartir una compilación gratis | Ya lo es | Claras |

Ninguna exige protección técnica (ADR-0045 acepta que alguien compile su versión). **Recomendación de Claude: (b) FSL-1.1 con Apache-2.0 como licencia futura.** Deja compilar y modificar a quien quiera, impide que otro venda lo mismo y cumple sola la promesa de una versión final libre. Su costo: no es "código abierto" según la OSI, y algunas personas lo notarán. Si lo que más pesa es la confianza de quien lee el código, la alternativa es (d1) Apache-2.0, sabiendo que alguien podría repartir gratis una compilación sin la licencia de pago.

## Notas

- La licencia elegida no obliga a añadir protección técnica: ADR-0045 acepta que alguien compile su propia versión.

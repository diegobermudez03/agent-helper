# TASK-080: Releases en GitHub Actions

- Estado: Pendiente
- Fase: F4-D
- Depende de: TASK-073, TASK-046, TASK-079
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

ADR-0047, punto 8: que cada versión del motor salga de GitHub Actions con sus instaladores, sumas y notas, lista para que Juan Diego la publique.

## Alcance

- Flujo al crear una etiqueta `vX.Y.Z`:
  - Compila motor y host por plataforma con `-trimpath`, la versión sellada sin `-dev`, la licencia en `enforce` y los identificadores de producción de Polar (ADR-0046).
  - Descarga `uv` con los hashes fijados (`kit/uv-release.txt`, con la variante de Windows).
  - Construye el `.exe` de Inno Setup en el runner de Windows y el `.pkg` en el de macOS.
  - Genera `checksums.sha256` y deja un **borrador** de release.
- Nombres de artefactos definitivos, a partir de los ilustrativos de ADR-0047.
- Solo plataformas validadas (lista explícita en el flujo: al principio Windows x86-64; macOS arm64 si TASK-079 lo da por viable).
- Notas con: versión, cambios (`CHANGELOG.md`), plataformas soportadas, limitaciones conocidas (SmartScreen, Gatekeeper, permisos de carpetas en macOS), instalación, actualización y cómo verificar las sumas.
- La versión mínima y la recomendada del motor dentro de la extensión (ADR-0047) se suben en el mismo cambio de versión.
- Paquete `.zip` de la extensión para la tienda: con `_locales`, sin `key` de desarrollo ni `matches` de pruebas.
- Comprobación de que los binarios no llevan tokens ni rutas del equipo de compilación.
- La consola de desarrollo (Wails) no se distribuye.

## Criterios de aceptación

- [ ] Una etiqueta de prueba (`v0.0.0-test.N`) produce un borrador con los artefactos y sus sumas; después se borra.
- [ ] Dos compilaciones del mismo commit dan los mismos binarios del motor, o se documenta qué difiere y por qué.
- [ ] Notas con todas las secciones.

## Evidencia

## Notas

- Publicar el release es una decisión de Juan Diego: el flujo nunca publica solo.

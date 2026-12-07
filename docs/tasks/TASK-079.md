# TASK-079: Instalador de macOS (.pkg con firma ad hoc) y prueba de viabilidad

- Estado: Pendiente
- Fase: F4-D (se puede adelantar como prueba de viabilidad)
- Depende de: — (la versión final conserva la licencia: TASK-076)
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0047, puntos 6 y 7: saber si macOS sale en el lanzamiento sin pagar Developer ID ni notarización, y si sale, con qué instalador. Reemplaza, para el público, al kit de prueba (`kit/instalar.sh` con `xattr -dr`).

## Alcance

- `.pkg` con `pkgbuild` y `productbuild`: motor, host, `uv`, firma ad hoc de lo que la necesite, manifiesto del host para el id de la tienda (y el de desarrollo solo en versiones de desarrollo), carpeta de datos. Preferir la instalación solo para el usuario actual, sin contraseña de administrador; si el formato no lo permite, decir por qué.
- Sin `xattr`, sin quitar la cuarentena del paquete y sin pedir comandos a la persona. Comprobar:
  - el `.pkg` descargado con Chrome (con cuarentena) se abre por el camino oficial ("Abrir igualmente" en Privacidad y seguridad);
  - lo instalado no lleva cuarentena;
  - Chrome lanza el host y el motor corre bajo launchd (ADR-0032);
  - el Python y el Node que descarga el motor se preparan y corren;
  - macOS pide los permisos de carpetas a nombre de `agentd`, y qué pasa tras actualizar.
- Decidir si se deja un LaunchAgent permanente o se sigue cargando a pedido (ADR-0032), y si `internal/quarantine` y `pyenv.clearQuarantine` siguen haciendo falta. Si sobran, quitarlos aquí o en una ficha nueva.
- Instalar encima de una instalación: conserva datos, licencia y prueba; el host reinicia el motor (ADR-0030).
- Desinstalación documentada (un `.pkg` no trae desinstalador): script incluido o pasos en la documentación, sin borrar datos salvo que se pida; con datos, también los elementos del llavero.
- Textos del instalador en los cuatro idiomas (ADR-0048).
- Prueba automática equivalente a `kit-e2e.mjs` donde se pueda (instalar, actualizar y desinstalar sin tocar el equipo real).
- **Prueba en limpio (Juan Diego)**: una máquina virtual de macOS (con la virtualización gratuita de Apple Silicon) o un Mac o usuario sin herramientas de desarrollo ni excepciones previas. Claude escribe el guion paso a paso.
- Apple Silicon. Intel solo si se puede compilar, instalar y probar todo.
- Resultado y decisión de lanzamiento de macOS en un ADR nuevo (o en la sección de resultado de ADR-0047).

## Criterios de aceptación

- [ ] Prueba en limpio con el guion: instala, Chrome habla con el motor, una tarea que usa el Python incluido termina; sin desactivar protecciones y sin Terminal.
- [ ] Veredicto: macOS en el lanzamiento o no, con los pasos que vería una persona.
- [ ] Prueba automática del `.pkg` (instalar, actualizar, desinstalar) en verde.
- [ ] Notas de limitaciones conocidas para la documentación (TASK-082).

## Evidencia

## Notas

- Claude no puede ver ventanas ni capturar la pantalla (aprendizaje del 2026-11-29): la parte visual la hace Juan Diego.
- Si el veredicto es negativo, macOS sigue como plataforma de desarrollo y el kit de prueba sigue para uso interno.

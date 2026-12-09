# TASK-046: Windows: instalador por usuario con Inno Setup

- Estado: Hecha en lo automático (2026-12-09); la instalación en un Windows limpio con el aviso de SmartScreen la hace Juan Diego (TASK-085)
- Fase: F4-D (antes F3-W, "kit de prueba e instalador")
- Depende de: TASK-045
- Modelo sugerido: Sonnet, esfuerzo medio

> **Cambio 2026-12-07 (ADR-0047):** ya no es un kit de prueba con scripts, sino el instalador público de Windows, alojado en GitHub Releases, sin firma comercial (D7). Se conservan los criterios de Windows heredados de TASK-031 y TASK-038.

## Objetivo

Que una persona con Windows x86-64 instale, actualice y desinstale el motor con un instalador normal, sin permisos de administrador y sin Terminal.

## Alcance

- Script de Inno Setup en el repositorio (carpeta por decidir), compilado en la integración (TASK-080):
  - `PrivilegesRequired=lowest`: instalación por usuario. Binarios (motor, host, `uv.exe`, `uvx.exe`) en una carpeta del usuario; carpeta de datos `%LOCALAPPDATA%\AgentHelper` (o la que decida TASK-043), que actualizar nunca toca.
  - Registro del host de Native Messaging en `HKCU\Software\Google\Chrome\NativeMessagingHosts\<nombre>` con el manifiesto para el id de la tienda (TASK-084).
  - Antes de reemplazar binarios, cierra el motor de esa instalación (`engine.shutdown` o `agentd stop`, ADR-0030): en Windows no se puede reemplazar un `.exe` en uso (TASK-044).
  - Desinstalador en "Aplicaciones instaladas" del usuario. Pregunta si borrar los datos (por defecto, no); si se borran, también los elementos del Administrador de credenciales (secretos de conectores y licencia).
  - Textos del instalador en inglés, español, portugués de Brasil y francés (ADR-0048).
  - `LICENSE` y avisos de terceros (TASK-083).
- Sin firma: documentar el aviso de SmartScreen y lo que hace Smart App Control, con capturas de Juan Diego, para la documentación (TASK-082). Nunca pedir desactivar protecciones. Comprobar que lo instalado no lleva marca de descarga (Mark of the Web); el instalador no quita marcas de lo que la persona descargó.
- Entorno incluido (TASK-031): `uv.exe` y `uvx.exe` x64 con versión y hashes en `kit/uv-release.txt` (falta la variante de Windows de `scripts/fetch-uv.sh`); desinstalar con datos borra `<datos>\pyenv` y `<datos>\nodeenv`.
- ARM64: se compila en la integración y no se publica hasta probarlo (ADR-0049).
- Criterios pendientes de Windows de TASK-038 (ADR-0028): `delete_path` manda a la Papelera de reciclaje (`internal/trash/trash_windows.go`, escrito sin probar); deshacer restaura desde la copia del motor; una carpeta con enlaces simbólicos sin permiso para crearlos se borra sin copia ("no se puede") en vez de fallar. Probar con `AGENTD_TEST_REAL_TRASH=1 go test -run RealTrash ./internal/trash/` y `E2E_ONLY=undo`.

## Criterios de aceptación

- [x] Instalación silenciosa: binarios, registro en HKCU y manifiesto correctos; desinstalación limpia con y sin datos (`node scripts/setup-e2e.mjs`). Falta conectarlo a la integración continua (TASK-080).
- [x] Instalar encima de una versión anterior conserva la carpeta de datos (base, licencia y prueba): el instalador no la toca y la prueba lo comprueba con el motor en marcha.
- [ ] Instalación y desinstalación en un Windows limpio (Juan Diego), con el aviso de SmartScreen documentado: guion en [docs/validacion/windows-limpio.md](../validacion/windows-limpio.md) (TASK-085).
- [x] Criterios de Windows de TASK-031 (uv.exe y uvx.exe en el instalador, guiones `.cmd` del entorno probados en TASK-043) y de TASK-038 (`AGENTD_TEST_REAL_TRASH=1 go test -run RealTrash ./internal/trash/` en verde: `delete_path` manda a la Papelera de reciclaje). El caso de un enlace simbólico sin permiso para crearlo solo se puede ver en un equipo sin modo de desarrollador: queda para TASK-085.
- [x] Textos del instalador en los cuatro idiomas (`[CustomMessages]` del `.iss`, con los idiomas que trae Inno Setup).

## Evidencia

- `powershell -ExecutionPolicy Bypass -File scripts\build-windows-setup.ps1` deja `dist\agent-helper-windows-amd64.exe` (fuentes en `installer/windows/agent-helper.iss`).
- `node scripts/setup-e2e.mjs` en verde: instala en silencio en una carpeta temporal con una carpeta de datos falsa, comprueba binarios, manifiesto, registro y versión, que el motor y el puente arrancan y que lo instalado no lleva marca de descarga; actualiza con el motor en marcha (el instalador lo cierra antes de reemplazar el `.exe`); desinstala conservando los datos; reinstala y desinstala con `/DELETEDATA=1` borrándolos.
- `AGENTD_TEST_REAL_TRASH=1 go test -count=1 -run RealTrash ./internal/trash/` en verde (y se limpió lo que dejó en la Papelera).
- El motor del instalador se compila con `-trimpath`: el `.exe` no lleva rutas del equipo de compilación (comprobado buscando la carpeta personal dentro del binario).

Decisiones del instalador:

- Inno Setup 6, `PrivilegesRequired=lowest`: se instala en `%LOCALAPPDATA%\Programs\AgentHelper` sin permisos de administrador.
- El manifiesto del host va en la carpeta de la aplicación y el registro de Chrome (`HKCU`) apunta a él; el desinstalador quita la clave.
- Antes de copiar, el instalador cierra el motor y los puentes **de esa carpeta** (los de otra instalación o los de desarrollo no se tocan).
- Si el puente no arranca después de instalar, la instalación se deshace con un mensaje: desde Chrome tampoco funcionaría.
- Al desinstalar se pregunta si borrar los datos, con No por defecto; en silencio no se pregunta y `/DELETEDATA=1` los borra. Los secretos del Administrador de credenciales se borran solo con la carpeta de datos de siempre (con `AGENT_HELPER_DIR` el llavero es el del usuario y no se toca).

## Notas

- Si Inno Setup no sirve para algo concreto, otra herramienta gratuita solo con la razón técnica escrita aquí (ADR-0047).
- El kit de prueba de macOS (`kit/`) no se porta a Windows: este instalador lo cubre.

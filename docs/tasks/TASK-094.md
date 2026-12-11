# TASK-094: Instalación y uso en el equipo de Juan Diego

- Estado: Pendiente
- Fase: F7
- Depende de: TASK-093
- Modelo sugerido: Sonnet, esfuerzo medio

## Objetivo

Que la herramienta se instale y se use en el equipo de Juan Diego con un comando, y que haya una guía corta de cómo se usa.

## Alcance

- `scripts/register-host.ps1` se recorta a lo que queda: compila `agentd.exe` y `agentd-host.exe`, los deja en `%LOCALAPPDATA%\agent-helper\bin`, escribe el manifiesto del host y lo apunta desde `HKCU\Software\Google\Chrome\NativeMessagingHosts`. Fuera `-NoUv` y lo que preparaba entornos incluidos.
- `installer/windows` y `scripts/build-windows-setup.ps1`: se decide en la ficha si se conservan (instalador de Inno Setup) o se borran a favor del script de registro. Recomendación: borrarlos; para un solo equipo, el script basta.
- La extensión se carga sin empaquetar desde `extension/agent-helper` (modo desarrollador).
- `docs/USO.md`: cómo instalar, cómo cargar la extensión, cómo se usa el botón, qué hacen los cuatro ajustes, cómo dar continuidad con un `AGENTS.md` del repositorio y qué hacer cuando algo falla.
- `README.md` corto en la raíz, apuntando a `docs/USO.md`.

## Criterios de aceptación

- [ ] `powershell -ExecutionPolicy Bypass -File scripts\register-host.ps1` deja la herramienta lista en un Chrome limpio de prueba.
- [ ] Juan Diego completa una tarea real sobre un repositorio suyo y lo confirma.
- [ ] `docs/USO.md` describe el flujo completo sin mencionar nada que se haya borrado.

## Evidencia

## Notas

- Registrar el host toca el registro del usuario, que es del equipo y no del perfil: las pruebas guardan y restauran el valor anterior (`scripts/e2e-platform.mjs`).
- No se puede reemplazar un ejecutable en marcha: el script renombra el viejo y mueve el nuevo a su sitio.

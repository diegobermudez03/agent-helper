# TASK-081: Extensión: asistente de instalación y versiones del motor

- Estado: Hecha (en macOS; mensajes de Chrome en Windows: TASK-045)
- Fase: F4-D
- Depende de: TASK-072, TASK-062
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

ADR-0047, puntos 2 a 4: que quien instala la extensión desde la tienda llegue al motor instalado sin saber qué es Native Messaging, y que la extensión diga cuándo hay que actualizar el motor. Reemplaza el "sin motor conectado" de TASK-061 y el aviso "vuelve a ejecutar el instalador" de ADR-0030.

## Alcance

- Detección de cada caso (confirmar los mensajes reales de Chrome):

  | Señal | Caso |
  |---|---|
  | `connectNative`: "Specified native messaging host not found" | Motor no instalado o host no registrado |
  | "Access to the specified native messaging host is forbidden" | Host registrado para otro id de extensión |
  | "Native host has exited" enseguida | El host no arranca (bloqueado por el sistema o dañado) |
  | El host responde y el motor no | Motor instalado pero no disponible (con el error del host) |
  | Versión del motor menor que la mínima / protocolo distinto | Actualización necesaria / incompatible |
  | `chrome.runtime.getPlatformInfo` sin artefacto para ese sistema o arquitectura | Sistema o arquitectura no soportados |

- Pantalla del asistente: qué falta en una frase, botón de descarga directo al artefacto de esa plataforma en GitHub Releases (URL fija de la versión recomendada), pasos cortos por sistema con el aviso de SmartScreen o Gatekeeper explicado sin pedir que se desactive nada, "Comprobar de nuevo" y comprobación automática cada pocos segundos mientras está abierta.
- Versión mínima y recomendada dentro de la extensión; si el motor es más viejo que la recomendada, una línea con el enlace. Sin consultar GitHub ni otro servidor.
- Ayuda → "Reportar un problema": abre GitHub Issues con la plantilla (TASK-082); el informe para soporte lo pega la persona si quiere.
- La extensión nunca descarga ni ejecuta nada por su cuenta.
- Textos en los cuatro idiomas.

## Criterios de aceptación

- [x] E2E: sin host registrado → asistente con el enlace de la plataforma; host que sale enseguida → "no arranca"; motor de prueba sellado con una versión menor → "actualizar"; al registrar el host, el panel pasa solo a la experiencia normal.
- [ ] Capturas del asistente en los cuatro idiomas (pendiente: `E2E_SHOTS` solo captura el español; los textos de los cuatro idiomas los comprueba `i18n-check.mjs`).
- [x] Criterio de Windows (mensajes de Chrome en Windows) anotado en TASK-045 (ya estaba en su ficha).

## Evidencia

- `node scripts/install-check.mjs` → `install-check: ok` (clasificación de cada señal, enlaces por plataforma, sistema y arquitectura sin artefacto).
- `node scripts/i18n-check.mjs` → 869 claves en 4 idiomas, sin problemas; `node scripts/css-check.mjs` en verde.
- `E2E_ONLY=install node scripts/extension-e2e.mjs` → passed (~1 min): sin host registrado → "no instalado" con el enlace `…/releases/download/v0.1.0/agent-helper-darwin-arm64.pkg` y el aviso de "Abrir igualmente"; host que sale enseguida → "no arranca"; host que responde con motor 0.0.5 → "actualizar"; al registrar el host el panel cierra el asistente solo; "Comprobar de nuevo" con clic real. Capturas `95-…` y `96-…` revisadas.
- `E2E_ONLY=support` y `E2E_ONLY=firstrun` siguen en verde (tocan Versiones y el arranque del panel).

## Implementación

- `extension/agent-helper/install.js`: lógica pura (`self.AHInstall`): versiones mínima y recomendada (`0.1.0` ambas), tabla de artefactos por `getPlatformInfo` (`win-x86-64`, `mac-arm64`, `mac-x86-64`), `classify` y `reasonFromChrome`. El service worker y el panel la cargan.
- `background.js`: un puerto que se cierra antes del saludo lleva `reason` (`host_not_found`, `host_forbidden`, `host_exited`); un error del host al lanzar el motor, `engine_down`. `protocol_mismatch` sigue igual.
- Panel: `#view-install` tapa todo (`body[data-install=yes]`, `data-install-state=<caso>`); comprueba cada 4 s mientras está abierto. Con el motor más viejo que el recomendado, una línea en la línea de estado con el enlace. Ayuda tiene "Reportar un problema" (GitHub Issues).
- Extensión 0.42.0. Sin cambio de motor, esquema ni `ipc.ProtocolVersion`.

## Notas

- TASK-080 debe publicar los artefactos con los nombres de `ARTIFACTS` en `install.js` (o cambiarlos allí) y subir `MIN_ENGINE`/`RECOMMENDED_ENGINE` a la versión que publique; la URL es `releases/download/v<recomendada>/<archivo>`. TASK-082 define la plantilla de Issues (hoy el enlace va a `issues/new/choose`).
- Un motor dev (`0.1.0-dev+…`) cuenta como 0.1.0.

- La prueba gratuita empieza cuando la extensión se conecta al motor por primera vez (ADR-0046), no al terminar el asistente.

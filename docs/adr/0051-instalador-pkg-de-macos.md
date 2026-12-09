# ADR-0051: Instalador de macOS: `.pkg` solo para el usuario, sin firma de Apple

- Fecha: 2026-12-09
- Estado: Aceptada en lo técnico (TASK-079). **El veredicto de lanzamiento de macOS (ADR-0047, punto 7) queda pendiente** de la prueba en un equipo limpio que hace Juan Diego (`docs/validacion/macos-pkg-limpio.md`). Concreta ADR-0047 (puntos 6 y 10) y cierra la pregunta abierta de ADR-0032 sobre un LaunchAgent permanente.

## Contexto

ADR-0047 propone un `.pkg` hecho con las herramientas gratuitas del sistema, sin Developer ID ni notarización, y deja como hipótesis que se pueda instalar solo para el usuario actual sin contraseña de administrador, que lo instalado no lleve cuarentena y que Gatekeeper deje abrirlo con "Abrir igualmente". El kit de prueba (`kit/instalar.sh`) pide Terminal y quita la cuarentena con `xattr -dr`, cosa que no se puede pedir al público.

## Decisión

1. **Formato y destino.** `scripts/build-macos-pkg.sh` arma `agent-helper-darwin-<arch>.pkg` con `pkgbuild` y `productbuild` (fuentes en `installer/macos/`). El paquete solo admite el dominio del usuario (`enable_currentUserHome`, sin `enable_localSystem`): el Instalador no pide contraseña de administrador y todo va a la carpeta personal:
   - `~/Library/Application Support/AgentHelper/bin/`: `agentd`, `agentd-host`, `uv`, `uvx`, con firma ad hoc (`codesign -s -`, sin cgo).
   - `~/Library/Application Support/AgentHelper/`: `uninstall.sh`, `licenses/`, `VERSION`.
   - El `postinstall` (corre como el usuario, con su carpeta personal en `$2`/`DSTROOT`) escribe el manifiesto del host en `~/Library/Application Support/Google/Chrome/NativeMessagingHosts/`, comprueba que el host arranca (si no, la instalación falla con un error en vez de quedar a medias) y cierra los hosts de la versión anterior. La carpeta de datos (`~/Library/Application Support/agent-helper`) la crea el motor, como hasta ahora.
   - Los recibos del instalador quedan en `~/Library/Receipts`.
   - Mismas rutas que el kit: el `.pkg` instala encima de un kit y lo reemplaza.
2. **Sin cuarentena que quitar.** Ni el paquete ni el `postinstall` usan `xattr`. Lo que copia el Instalador no lleva la marca aunque el `.pkg` descargado sí la lleve (comprobado con `installer`, ver abajo).
3. **Extensiones autorizadas.** El paquete público autoriza solo el id de la Chrome Web Store (`--extension-id`, TASK-084). Sin ese argumento el paquete es de desarrollo: autoriza solo la extensión de desarrollo (id fijo por su `key`) y su versión lleva `-dev`.
4. **Actualizar.** Instalar encima reemplaza binarios y manifiesto y no toca la carpeta de datos: chats, ajustes, reglas, licencia y prueba gratuita se conservan. El motor que corre no se cierra en el `postinstall`: el host nuevo lo reinicia con el binario instalado en cuanto no tiene una tarea en marcha (ADR-0030). Reinstalar después de desinstalar tampoco reinicia la prueba gratuita, porque los datos se quedan.
5. **Desinstalar.** Un `.pkg` no trae desinstalador: el paquete deja `uninstall.sh` (mensajes en los cuatro idiomas según el idioma del sistema). Quita host, binarios, trabajo de launchd, el Python y el Node descargados y el recibo; deja los datos y el llavero. Con `--delete-data` borra también los datos y los elementos del llavero del servicio `agent-helper`. Nunca borra las carpetas de los chats (`~/Agent Helper/…`): son archivos de la persona. Se corre desde Terminal; la documentación pública (TASK-082) da el comando.
6. **Motor a pedido, sin LaunchAgent permanente.** Se mantiene ADR-0032: el host carga el trabajo de launchd cuando Chrome lo necesita. Un LaunchAgent en `~/Library/LaunchAgents` arrancaría el motor en cada inicio de sesión aunque no se use Chrome y, desde macOS 13, haría aparecer el aviso de "elemento en segundo plano añadido" en cada instalación; no aporta nada que la carga a pedido no dé. La prueba en limpio anota si la carga a pedido muestra ese aviso.
7. **`internal/quarantine` y `pyenv.clearQuarantine` se quedan.** Bajo launchd lo que escribe el motor ya no lleva la marca (comprobado en la prueba automática), pero siguen cubriendo el lanzamiento directo de respaldo (sin sesión gráfica, ADR-0032, punto 3) y los entornos preparados antes de ADR-0032, y cuestan una pasada por carpeta. `files.Store` sigue usando `quarantine.Clear` para lo que guarda de los conectores.
8. **Textos del Instalador** (bienvenida y final) en inglés, español, portugués de Brasil y francés (`installer/macos/resources/<idioma>.lproj`, ADR-0048). `productbuild` guarda `pt_BR.lproj` como `pt-BR.lproj`.
9. **Arquitecturas.** arm64 es la validada. `--arch amd64` compila y arma el paquete Intel (con el `uv` de Intel), pero no se publica sin probarlo en un Intel (ADR-0047). Versión mínima de macOS en el paquete: 12.0 (la que exige el Go del motor).

## Hechos y supuestos

| Afirmación | Estado |
|---|---|
| Un `.pkg` sin firma descargado con Chrome no pasa Gatekeeper por sí solo (`spctl --assess --type install`: `rejected`, `source=no usable signature`) | Verificado (`scripts/pkg-e2e.mjs`) |
| Instalado solo para el usuario, sin contraseña ni `sudo`; recibos en la carpeta personal | Verificado con `installer -target CurrentUserHomeDirectory` |
| Lo instalado no lleva cuarentena ni otros atributos aunque el `.pkg` sí | Verificado con `installer`; **con el Instalador gráfico, hipótesis** hasta la prueba en limpio |
| El `postinstall` corre como el usuario; el destino llega en `$2` y `DSTROOT` | Verificado |
| Chrome lanza el host instalado y el motor corre bajo launchd sin marca | Verificado (Chrome headless, carpeta personal falsa) |
| Actualizar con el motor en marcha: el host lo reinicia con la versión nueva y la prueba gratuita conserva su fecha | Verificado |
| "Abrir igualmente" aparece en Privacidad y seguridad para el `.pkg` y deja instalarlo | **Hipótesis**: prueba en limpio |
| El Python y el Node que descarga el motor corren en un Mac limpio | **Hipótesis**: prueba en limpio (en desarrollo ya corren, ADR-0032) |
| macOS pide los permisos de carpetas a nombre de `agentd` y los vuelve a pedir tras actualizar | **Hipótesis** (ADR-0032): prueba en limpio |
| El Instalador muestra los textos en el idioma del sistema | **Hipótesis**: prueba en limpio |

## Limitaciones conocidas (para TASK-082)

- La primera vez macOS bloquea el instalador porque no está notarizado: hay que ir a Ajustes del Sistema → Privacidad y seguridad → "Abrir igualmente" (el texto exacto lo trae la prueba en limpio). No hace falta desactivar Gatekeeper ni usar Terminal.
- Los permisos de Escritorio, Documentos y Descargas se piden a nombre de `agentd`, y pueden volver a pedirse tras cada actualización (firma ad hoc, ADR-0032).
- Desinstalar pide un comando de Terminal.
- Equipos gestionados por una empresa pueden prohibir instalar paquetes sin firma; es una limitación, no algo a esquivar.
- Solo Apple Silicon mientras Intel no se pruebe.

## Alternativas descartadas

- **Instalar en `/Applications` o en el dominio del sistema**: pide contraseña de administrador y el manifiesto del host igual tendría que escribirse en la carpeta del usuario.
- **`.dmg` con arrastrar a Aplicaciones**: no registra el host sin un paso más (ADR-0047).
- **Quitar la cuarentena en el `postinstall`**: no hace falta (lo instalado no la lleva) y ADR-0047 lo prohíbe como práctica general.
- **Cerrar el motor en el `postinstall`** (como `kit/instalar.sh`): cortaría una tarea en marcha; el reinicio de ADR-0030 espera a que termine.
- **LaunchAgent permanente**: ver el punto 6.

## Consecuencias

- `node scripts/pkg-e2e.mjs` prueba el paquete con el instalador real del sistema sin tocar la carpeta personal real: `installer` respeta `HOME` y `CFFIXED_USER_HOME` para el dominio del usuario.
- El kit de prueba sigue para desarrollo y para las sesiones de TASK-017 hasta el lanzamiento; el `.pkg` lo reemplaza para el público.
- TASK-080 publica el paquete en GitHub Releases con el id de la tienda y la licencia aplicada (`DefaultLicenseMode=enforce`); hoy el paquete se compila con la licencia apagada, como el kit.
- Si la prueba en limpio falla en algo que solo resuelve Developer ID, el lanzamiento es solo Windows (ADR-0047, punto 7) y este paquete queda para pruebas internas.

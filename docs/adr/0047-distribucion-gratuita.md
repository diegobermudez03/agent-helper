# ADR-0047: Distribución gratuita: Chrome Web Store, GitHub Releases e instaladores sin firma comercial

- Fecha: 2026-12-07
- Estado: Aceptada (decisión de Juan Diego del 2026-12-07; diseño de Claude). Decide D6 (sin Apple Developer Program al inicio) y D7 (sin certificado Authenticode al inicio). Sustituye el alcance de TASK-065 (instalador firmado y notarizado) y el de TASK-046 (kit de prueba de Windows). Amplía ADR-0030 (versiones) y ADR-0032 (motor bajo launchd). Depende de ADR-0045.

## Contexto

Hoy se instala con un kit de prueba (`scripts/build-tester-kit.sh`): Terminal, `bash instalar.sh` (que quita la cuarentena con `xattr -dr`) y la extensión cargada en modo de desarrollador. La auditoría del 2026-12-05 lo señaló como el mayor riesgo fuera del plan y recomendó la Chrome Web Store y un instalador firmado (Apple Developer, USD 99 al año). ADR-0045 deja el presupuesto fijo en USD 5 (la cuenta de la tienda) y ningún costo recurrente.

## Decisión

### 1. Canales

| Componente | Distribución |
|---|---|
| Extensión y sus actualizaciones | Chrome Web Store |
| Motor (Windows y macOS) y sus actualizaciones | GitHub Releases |
| Código fuente | Repositorio de GitHub sin licencia, privado desde el lanzamiento (D12, 2026-12-09) |
| Documentación pública | GitHub Pages (o el propio repositorio) |
| Checkout y licencias | Polar (ADR-0045) |
| Reportes de errores | GitHub Issues |

La promoción es orgánica (TikTok, YouTube, comunidades). No hay publicidad pagada ni metas comerciales.

### 2. La extensión es la puerta de entrada

- Nadie debería necesitar entender GitHub, Go, Native Messaging ni la arquitectura para instalar.
- La ficha de la tienda dice claramente que hace falta instalar un componente local.
- La extensión **nunca descarga ni ejecuta software nativo por su cuenta**: muestra el enlace y la persona descarga e instala.

### 3. Asistente de instalación en la extensión

Flujo: la persona instala la extensión → la extensión comprueba si hay conexión con el motor → si no la hay, el asistente detecta el sistema y la arquitectura (`chrome.runtime.getPlatformInfo`) → enlace directo al instalador de GitHub Releases para esa plataforma → la persona descarga e instala → vuelve a Chrome → la extensión comprueba otra vez (sola y con un botón) → con el motor disponible empieza la experiencia normal (y la prueba gratuita, ADR-0046).

Casos que el asistente distingue y explica: motor no instalado, motor instalado pero no disponible, host de Native Messaging no registrado, versión incompatible, actualización necesaria, error de instalación, sistema no soportado y arquitectura no soportada. Cómo se distingue cada uno desde la extensión (el mensaje de error de `connectNative`, la respuesta del host, el saludo del motor) se fija en TASK-081.

### 4. Versiones y actualizaciones

- La extensión lleva, de fábrica, la versión mínima compatible del motor y la recomendada. Si el motor instalado es más viejo que la mínima, el asistente pide actualizar; si es más viejo que la recomendada, una línea con el enlace a la versión nueva. **Sin consultar GitHub ni ningún servidor**: la extensión se actualiza por la tienda y con ella llega la versión recomendada.
- No hay actualizador automático del motor: la persona descarga e instala la versión nueva.
- Actualizar conserva: licencia activada, estado de la prueba, ajustes, chats, historiales, permisos persistentes (reglas), conectores con sus secretos y demás datos. Nunca se pide volver a comprar por actualizar.
- Sigue valiendo ADR-0030: el binario instalado manda y el host reinicia un motor de otra versión.

### 5. Windows

- Plataforma prioritaria para la distribución pública. x86-64 primero; ARM64 se evalúa después según compatibilidad y pruebas.
- Instalador convencional generado con **Inno Setup** (gratuito), alojado en GitHub Releases. Se puede usar otra herramienta gratuita solo con una razón técnica escrita en la ficha.
- Instala ejecutables y dependencias (motor, host, `uv`), registra el host de Native Messaging, escribe los manifiestos, prepara las carpetas de datos, deja el motor listo según la arquitectura existente, permite actualizar conservando datos y licencias, y trae desinstalador.
- **A nivel de usuario, sin administrador**, siempre que se pueda; el host se registra en `HKCU`.
- **Sin firma comercial** al inicio. Se acepta que aparezcan avisos de SmartScreen, bloqueos de Smart App Control o restricciones en equipos de empresa. La extensión y la documentación lo dicen con transparencia. **Nunca** se pide desactivar Windows Defender, SmartScreen, Smart App Control ni otra protección. Si una configuración de seguridad impide instalar, es una limitación conocida documentada.
- Comprar un certificado se reconsidera solo si el proyecto demuestra interés o ingresos que lo justifiquen. No es requisito.
- Sin Microsoft Store en esta etapa.

### 6. macOS

- Sigue siendo la plataforma principal de desarrollo. Se **intenta** distribuir gratis: sin Apple Developer Program, sin Developer ID, sin notarización; firma ad hoc donde haga falta (los binarios arm64 la necesitan; Go ya la pone al enlazar en darwin/arm64). La firma ad hoc no equivale a Developer ID ni a notarización y no garantiza que Gatekeeper deje abrir algo descargado.
- Propuesta inicial: instalador `.pkg` (herramientas gratuitas del sistema: `pkgbuild`, `productbuild`), evaluando otro formato gratuito si da mejor experiencia. Automatiza: ejecutables, dependencias, firma ad hoc de lo que la necesite, registro de Native Messaging, carpetas, configuración del motor, actualización de una instalación existente conservando datos y licencias, y una desinstalación documentada.
- Si macOS pide una autorización, solo se usan los mecanismos oficiales de autorización individual que el sistema ofrece al usuario (p. ej. "Abrir igualmente" en Privacidad y seguridad). **Nunca** se pide desactivar Gatekeeper o SIP, quitar atributos de cuarentena en general, desactivar protecciones del sistema ni ejecutar comandos opacos para esquivarlas.
- Apple Silicon es la arquitectura prioritaria. Intel, solo si se puede compilar, instalar y probar todo.
- **Viabilidad**: la distribución gratuita de macOS vale solo si se demuestra con pruebas reales, en un equipo o entorno limpio (no el de desarrollo, que tiene permisos y excepciones de antes), que: se puede descargar e instalar; el motor arranca tras instalar; Chrome lanza el host y habla con él; los componentes firmados ad hoc funcionan (incluido el Python y el Node que descarga el motor, ADR-0031, ADR-0035); no hace falta desactivar protecciones; y el procedimiento es razonable para alguien no técnico (TASK-079).
- Límite ya conocido (ADR-0032): los permisos de carpetas de macOS (TCC) se atan al binario firmado ad hoc, así que tras actualizar macOS puede volver a pedirlos. Se documenta.

### 7. Decisión de lanzamiento

Objetivo: Windows y macOS. Si macOS supera la prueba de viabilidad, sale en el lanzamiento. Si no se puede distribuir de forma razonable sin pagar Developer ID y notarización, el lanzamiento es solo para Windows y macOS sigue como plataforma de desarrollo y pruebas internas. No se introduce un costo recurrente para macOS sin una decisión explícita nueva.

### 8. Releases

- En GitHub Releases, generados por GitHub Actions con compilación reproducible o verificable en lo razonable (toolchain de Go fijado, `-trimpath`, hashes de `uv` fijados).
- Nombres ilustrativos (los definitivos en TASK-080): `agent-helper-windows-amd64-setup.exe`, `agent-helper-darwin-arm64.pkg`, `agent-helper-darwin-amd64.pkg`, `checksums.sha256`.
- Solo se publican artefactos de plataformas y arquitecturas validadas.
- Cada release lleva: versión, cambios, instaladores, sumas SHA-256, plataformas soportadas, limitaciones conocidas e instrucciones de instalación y actualización. Las sumas y el código público dan transparencia pero no sustituyen una firma reconocida por el sistema.
- La publicación la aprueba Juan Diego: el flujo deja un borrador.

### 9. Transparencia

Agent Helper lee archivos y ejecuta comandos, así que la documentación pública (TASK-082) explica: qué hace, por qué necesita un motor local, qué permisos pide, qué datos se quedan en el equipo, qué se envía a terceros (el sitio de IA, Polar al activar, las descargas del entorno incluido, los conectores que la persona añade, el registro de MCP al buscar), cómo funcionan las aprobaciones, cómo instalar, desinstalar y verificar las descargas, cómo comprar y recuperar una licencia, las limitaciones y por qué pueden aparecer avisos de seguridad al instalar. Más los documentos mínimos de privacidad, condiciones de uso, licencia y reembolsos.

### 10. El kit de prueba queda para desarrollo

`scripts/build-tester-kit.sh`, `kit/instalar.sh` (con su `xattr -dr`) y `scripts/kit-e2e.mjs` siguen sirviendo para desarrollo y para las sesiones de TASK-017 hasta que los instaladores de TASK-079 y TASK-046 los reemplacen. Nunca se ofrecen al público.

## Hechos y supuestos

| Afirmación | Estado |
|---|---|
| Go firma ad hoc al enlazar en darwin/arm64; el kit actual firma con `codesign -s -` | Verificado (kit de TASK-017) |
| Un `.pkg` sin firma se abre con "Abrir igualmente" en Privacidad y seguridad, y lo que instala no lleva cuarentena | Sin cuarentena: **verificado** con `installer` (ADR-0051). "Abrir igualmente" con el Instalador gráfico: **hipótesis** hasta la prueba en limpio de TASK-079 |
| Un `.pkg` puede instalar solo para el usuario actual y registrar el host sin contraseña de administrador | **Verificado** con `installer -target CurrentUserHomeDirectory` (ADR-0051, `scripts/pkg-e2e.mjs`) |
| Inno Setup instala por usuario sin administrador y trae traducciones de inglés, español, portugués de Brasil y francés | **Hipótesis** razonable: TASK-046 |
| La extensión puede distinguir "host no registrado" de "host que no arranca" por el mensaje de error de Chrome | **Hipótesis**: TASK-081 |
| Chrome Web Store acepta una extensión que opera chats de terceros y necesita un programa nativo | **Riesgo abierto**: TASK-084 y TASK-086 |

## Alternativas descartadas

- **Apple Developer Program, Developer ID y notarización** (USD 99 al año, recomendación de la auditoría): costo recurrente que ADR-0045 no admite como requisito inicial; se reconsidera con ingresos.
- **Certificado Authenticode**: igual, costo sin ingresos que lo justifiquen.
- **Microsoft Store**: otra revisión y otro empaquetado; no ahora.
- **`.dmg` con arrastrar a Aplicaciones**: no registra el host de Native Messaging sin un paso más; se evalúa en TASK-079 solo si el `.pkg` falla.
- **Homebrew o winget**: canales para público técnico; quizá después.
- **Que la extensión descargue y lance el instalador**: rechazado por seguridad y por las políticas de la tienda.
- **Actualizador automático del motor o servidor de versiones**: infraestructura y superficie de ataque; la versión recomendada viaja con la extensión.

## Consecuencias

- TASK-065 queda sustituida por TASK-079 (macOS), TASK-081 (asistente), TASK-084 (tienda) y TASK-080 (releases). TASK-046 pasa a ser el instalador de Windows con Inno Setup. TASK-085 valida instalar, activar, actualizar y desinstalar en equipos limpios.
- El aviso de ADR-0030 "vuelve a ejecutar el instalador" pasa al asistente de TASK-081, con enlace a la versión de GitHub Releases.
- El motor quita la cuarentena de lo que él mismo descarga y verifica (`internal/quarantine`, ADR-0031, ADR-0032). No es una eliminación general ni algo que haga la persona; TASK-079 comprueba si con el instalador y launchd sigue haciendo falta.
- El manifiesto publicado no lleva los `matches` del sitio de pruebas ni la `key` de desarrollo; el host acepta el id de la tienda (TASK-084).

## Actualización 2026-12-09: código sin licencia y repositorio privado (D12)

Juan Diego decide no poner licencia al código (todos los derechos reservados) y pasar el repositorio a privado al lanzar; no busca proteger el código más allá de eso. `THIRD_PARTY_NOTICES.txt` sigue (TASK-083): lo exigen las licencias de lo que va dentro de los binarios.

Con el repositorio del código privado, las Releases, los Issues y GitHub Pages de este repositorio dejarían de ser públicos, y el asistente de la extensión (TASK-081) enlaza a ellos. Dónde van queda como D14 (ROADMAP); la recomendación es un repositorio público aparte, solo de distribución. Hasta decidirlo, `install.js` sigue apuntando a este repositorio y TASK-080 y TASK-082 no deben suponer que la documentación y las descargas viven junto al código.


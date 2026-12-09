# Brief de producto

Fuente: [Proyecto_agente_local.docx](Proyecto_agente_local.docx) (29 nov 2026), generado con IA. **Si el documento y lo que dice Juan Diego difieren, manda Juan Diego.** Este archivo es la versión de trabajo. Si cambia algo del alcance, se registra en un ADR y se actualiza aquí. Las referencias `[NN]` apuntan a las fuentes numeradas del Word.

Revisión del 2026-12-07: la estrategia comercial y de distribución del Word (backend de cuentas, Paddle, licencias firmadas, app de escritorio firmada) queda reemplazada por ADR-0045 (modelo comercial), ADR-0046 (licencia local), ADR-0047 (distribución), ADR-0048 (idiomas) y ADR-0049 (plataformas). La forma del producto sigue ADR-0016 (panel lateral), ADR-0043 (solo chats) y ADR-0044 (chats híbridos).

## Qué es

Agent Helper es una extensión de Chrome con un motor local que deja que el chat de IA que la persona ya usa en el navegador (ChatGPT, Gemini, DeepSeek; nunca Claude, ADR-0016) trabaje en su computador: leer y editar archivos de una carpeta, correr comandos, usar conectores (MCP), siempre con los permisos y aprobaciones que la persona elija. Se conversa en el panel lateral de Chrome o directamente en el chat (ADR-0044); el motor ejecuta en el equipo. Chats, archivos, permisos y licencia viven en el equipo. Ollama solo sirve para probar el motor (ADR-0009). La app de escritorio Wails es una consola de desarrollo y no se distribuye (ADR-0011).

## Qué tipo de proyecto es

ADR-0045: un **proyecto personal e independiente**, no una startup ni un negocio que deba sostenerse a largo plazo. Puede ser útil a otras personas y Juan Diego quiere obtener algún beneficio económico de él.

- Es una herramienta local, fácil de replicar con asistentes de programación; depende de sitios de IA que pueden cambiar sus interfaces y condiciones; un precio alto o una suscripción le quitan atractivo frente a herramientas profesionales; y no debe convertirse en una obligación económica, operativa ni profesional.
- Se vende **conveniencia**: pagar unos pocos dólares por algo que ya existe y funciona, en vez de construirlo.
- Prioridades: costo mínimo, sin obligaciones, sin infraestructura propia, ejecución local, seguridad del usuario. La simplicidad prevalece sobre la protección comercial.

## Público y tareas que prueban valor

| Persona | Tarea | Resultado observable |
|---|---|---|
| Profesor | Lee consignas de un PDF, prepara una guía, añade una ilustración de otro chat. | Documento revisable guardado en la carpeta del chat. |
| Estudiante | Encuentra material, resume fragmentos, organiza fechas de estudio. | Notas editables; eventos solo si los autoriza. |
| Usuario general | Actualiza celdas de un Excel o reemplaza texto en un documento local. | Vista previa precisa y archivo guardado. |
| Desarrollador | Busca un fallo, revisa el parche, corre pruebas. | Diff, salida de pruebas y explicación final. |

Primera demostración completa: abrir un PDF local, construir una guía en un chat y continuar en otro sitio sin mover la conversación original. Equivalente para desarrollo: corregir un archivo, aprobar el diff y validar la prueba. A quién se dirige primero el lanzamiento (quien ya paga un plan de chat o el público con cuenta gratuita) es la decisión D8, que ya no afecta al precio.

## Alcance de la primera versión pública

- Solo Chrome (Firefox fuera del alcance).
- Windows x86-64 siempre; macOS Apple Silicon si supera la prueba de distribución gratuita (ADR-0047). Intel y Windows ARM64 después, si se pueden probar. El desarrollo sigue en macOS; la adaptación a Windows va al final, con integración continua desde ya (ADR-0049).
- Interfaz en inglés, español, portugués de Brasil y francés (ADR-0048).
- Sitios: ChatGPT y Gemini probados; DeepSeek con su prueba real antes de publicar (TASK-030). El riesgo de sus condiciones de uso (ADR-0010) se revisa antes del lanzamiento (TASK-086).
- Panel de VS Code, después.

## Arquitectura

| Componente | Tecnología | Responsabilidad |
|---|---|---|
| Extensión de Chrome | JavaScript, Manifest V3, sin paso de compilación | Panel lateral, adaptadores de cada sitio, asistente de instalación del motor, estado de la licencia. No aplica restricciones comerciales. |
| Host de Native Messaging | Go | Puente pequeño entre Chrome y el motor; lanza el motor (launchd en macOS, ADR-0032) y lo reinicia si cambió de versión (ADR-0030). |
| Motor local | Go, SQLite | Ejecuta herramientas, guarda historial, decide permisos y es la fuente de verdad de la licencia y la prueba gratuita (ADR-0046). Único que abre la base en escritura. |
| Almacenamiento local | Base del motor, llavero del sistema, carpeta de datos | Chats, memoria, permisos, métricas locales, estado de la licencia; secretos de conectores y clave de licencia en el llavero. |
| Polar (externo) | Checkout alojado, claves de licencia, comerciante de registro | Cobro, impuestos, reembolsos, entrega y recuperación de licencias; valida la clave una sola vez al activar. Pendiente de validación (TASK-074). |
| Consola de desarrollo | Wails v3 | Solo desarrollo; no se distribuye. |
| Panel de VS Code | Extensión con Webview | Después. Mismo motor por IPC. [35] [36] |

**Sin servidores, bases de datos remotas, cuentas, autenticación, webhooks ni telemetría propios** (ADR-0045). Una instalación activada no depende de ningún servicio mantenido por el desarrollador.

IPC local: el instalador registra un host de Native Messaging restringido al id de la extensión; el host habla con el motor por un socket Unix del usuario en macOS (canal con ACL propio del usuario en Windows, TASK-044). Protocolo versionado. [14]

## Modelo de datos local

- **Chat** (ADR-0043): nombre, memoria por secciones, carpeta de trabajo, adjuntos, reglas de confianza, modo de permisos; una o varias conversaciones del sitio; origen `panel` o `site` (ADR-0044).
- **Ejecución**: id, objetivo, conversación, estado, registro de herramientas, respuesta final. Queda fijada al chat al enviarse; cambiar de pestaña no la redirige.
- **Ajustes globales**: modo de permisos por defecto, idioma de la interfaz, envío por sitio.
- **Licencia** (ADR-0046): inicio de la prueba y estado de activación en la base; la clave en el llavero.
- **Credenciales**: secretos de conectores y tokens de OAuth en el almacén seguro del sistema.

Exportación por chat (ADR-0038): manifiesto versionado, memoria, conversaciones y tareas. Permisos, rutas absolutas, secretos, licencia y sesiones del navegador no se exportan.

## Protocolo de ejecución del agente

Cada mensaje del usuario abre una ejecución. El motor envía objetivo, contexto y las herramientas; el modelo responde con llamadas en un bloque JSON y con los textos largos (respuesta final, memoria, contenido de archivos) en bloques delimitados (protocolo v3, ADR-0018). Lo que ve la IA está en inglés; la IA responde en el idioma de la persona.

- Si la respuesta no cumple, el lector repara lo reparable sin gastar un mensaje; si no, pide una corrección acotada o pausa. Fragmentos de streaming nunca se ejecutan.
- El motor asigna ids de ejecución y acción y conserva el registro.
- Herramientas base: buscar, listar y leer archivos (con intervalos, recortes explícitos y `read_more`), `apply_patch` (con versión base y varios archivos), borrar y mover, `run_command` (cualquier comando, también en segundo plano), `http_request` y MCP. Ninguna herramienta es específica de un lenguaje de programación (ADR-0021).
- Recuperación: transiciones persistidas, una ejecución activa por conversación externa. Si el resultado de una escritura externa es desconocido, estado **indeterminado** y revisión antes de repetir.

## Permisos

El motor decide toda autorización; modelo, páginas, archivos y MCP solo proponen.

- Lectura: solo en las carpetas autorizadas, con acceso resistente a escape (Go `os.Root`), también con symlinks. [33]
- Escritura: diff y aprobación; verificar versión base; escritura atómica; secretos fuera del contexto automático; deshacer (ADR-0028).
- Terminal: cualquier comando por la shell del usuario, con timeout, muerte del árbol de procesos y salida acotada. Lo protege el modo de permisos (ADR-0021).
- HTTP y MCP: mostrar destino y efecto antes de ejecutar, según el modo de permisos.
- Modos de permisos por chat, decididos en el motor: Preguntar (por defecto), Aceptar cambios de archivos, Sin preguntar (con aviso); aprobar por paso y reglas de confianza acotadas (ADR-0021).
- Contenido externo (documentos, descargas, web, conectores) llega marcado como datos; desde que la IA lo lee, comandos, red, MCP y borrados piden aprobación en cualquier modo. Cada sitio muestra antes de la primera tarea qué datos se envían al proveedor (ADR-0029).
- Terceros: confirmar mensajes, eventos con invitados y cambios a documentos compartidos.
- Estas protecciones no dependen de la licencia: se acepta riesgo comercial, nunca riesgo para el usuario (ADR-0045, punto 6).

## Extensión de Chrome

Un adaptador por sitio, varias implementaciones por variante de interfaz. Estados: lista para conectar, estado esperado (login, sin chat, consentimiento, límite), interfaz desconocida (`ui_unrecognized`), fallo en plena ejecución. Solo código empaquetado: no hay configuración remota; un adaptador roto se arregla publicando una versión nueva de la extensión. E2E en Chrome real contra un sitio de pruebas controlado. [15] [40]

Sin camuflaje: nada de aleatoriedad para parecer humano, tecleo simulado ni eventos forzados; si un sitio rechaza el envío de la extensión, ese sitio usa el envío manual (ADR-0016).

## Herramientas y conectores

La IA trabaja como un agente de código con el entorno incluido (Python y Node propios del motor, ADR-0027, ADR-0031, ADR-0035): lee PDF, Word y Excel con herramientas del motor y crea o edita documentos con scripts. La app es cliente MCP: `tools/list`, validación por esquema, `tools/call`; stdio local o HTTP remoto con OAuth + PKCE. [22] [23] [24] Los conectores se configuran en el panel con sus secretos en el llavero; la IA los descubre y puede proponer uno nuevo, que la persona aprueba (ADR-0022, ADR-0041). Criterio para el catálogo: tarea cotidiana demostrable, autenticación entendible para una persona no técnica y plan viable para el público (ADR-0037).

## Comercial y licencias

ADR-0045 y ADR-0046.

- Prueba gratuita de 14 días, sin tarjeta ni cuenta, registrada en el motor; empieza la primera vez que la extensión se conecta al motor.
- Pago único "paga lo que quieras" desde USD 3,99 (sugerido USD 3,99, sin máximo propio), en el checkout alojado de Polar. Todos los compradores tienen las mismas funciones. Formalmente es una licencia de software; se comunica como apoyar un proyecto independiente y desbloquear su uso.
- Licencia sin vencimiento, sin suscripción, sin cuenta de Agent Helper y sin límites comerciales tras activar. Sin SLA, soporte dedicado, mantenimiento ni actualizaciones garantizados; nunca "lifetime support" ni nada que se lea como garantía de funcionamiento.
- Activación: el motor valida la clave una vez con la API pública de Polar, comprobando que es del producto Agent Helper, y guarda la activación en el equipo. Después no vuelve a consultar. Ningún secreto del vendedor viaja en el motor ni en la extensión.
- Prueba vencida: no se pueden empezar tareas nuevas; siguen disponibles el estado de la licencia, comprar, activar y recuperar, la ayuda, los datos propios (historial, deshacer, exportar, ajustes) y desinstalar.
- Otro equipo: volver a introducir la clave mientras Polar la valide. Recuperar una clave perdida depende de Polar; conservar una activación, no.
- Protección comercial mínima y riesgos aceptados (ADR-0045, punto 6): modificar o recompilar, reiniciar la prueba, compartir una clave, seguir usando tras un reembolso.

## Distribución

ADR-0047.

- Extensión en la Chrome Web Store (punto de entrada; la ficha dice que hace falta un componente local). Motor en GitHub Releases. Código en GitHub, sin licencia y privado desde el lanzamiento (D12); Releases, Issues y documentación públicas, dónde: D14. Documentación en GitHub Pages. Errores en GitHub Issues.
- La extensión detecta si falta el motor y muestra un asistente con el enlace directo al instalador de esa plataforma; nunca descarga ni ejecuta software nativo por su cuenta. Detecta versiones incompatibles y avisa de actualizaciones con la versión recomendada que trae ella misma.
- Windows: instalador de Inno Setup por usuario, sin administrador, host en HKCU, sin firma comercial (avisos de SmartScreen documentados; nunca pedir desactivar protecciones).
- macOS: `.pkg` con firma ad hoc, sin Apple Developer Program ni notarización; solo autorizaciones oficiales individuales ("Abrir igualmente"). Sale en el lanzamiento solo si una prueba en un equipo limpio lo demuestra viable; si no, el lanzamiento es solo para Windows.
- Actualizar es manual (descargar e instalar) y conserva licencia, prueba, chats, ajustes, reglas y conectores.
- Releases desde GitHub Actions con sumas SHA-256, cambios, plataformas soportadas, limitaciones conocidas e instrucciones; solo plataformas validadas.

## Idiomas

ADR-0048: inglés (predeterminado y respaldo), español, portugués de Brasil y francés en la extensión, la ficha de la tienda, los mensajes del motor que ve la persona, los instaladores y la documentación pública. La persona puede elegir el idioma. El protocolo con la IA sigue en inglés; la documentación interna, en español.

## Costos

ADR-0045, punto 8. Objetivo: USD 5 fijos (cuenta de la Chrome Web Store) y USD 0 recurrentes. GitHub (Releases, Actions, Pages), Inno Setup, `pkgbuild` y la firma ad hoc no cuestan; no hay Apple Developer Program, certificado de Windows, backend ni base de datos remota. Polar cobra comisión por venta (por medir en TASK-074), aparte de impuestos, reembolsos y el costo de recibir el dinero en Colombia. Los límites gratuitos de terceros no se dan por garantizados. Sin ventas, mantener el proyecto publicado no cuesta nada recurrente.

## Riesgos aceptados

- Comerciales (ADR-0045, punto 6): copias sin pagar, pruebas reiniciadas, claves compartidas, uso tras un reembolso.
- De distribución (ADR-0047): avisos de SmartScreen, Smart App Control y Gatekeeper; equipos de empresa que no dejen instalar; permisos de carpetas de macOS que se piden otra vez tras actualizar.
- De dependencia (ADR-0010): los sitios de IA pueden cambiar su interfaz o sus condiciones y romper o prohibir el uso; las cuentas en riesgo son las de los usuarios.
- De continuidad (ADR-0045, punto 9): el proyecto puede dejar de mantenerse; la recuperación de licencias depende de que Polar siga operando.

Los bloqueantes del lanzamiento y su estado están en [ROADMAP.md](ROADMAP.md), sección "Bloqueantes del lanzamiento".

## Criterios de aceptación antes de publicar

| Área | Criterio |
|---|---|
| Agente local | Cambiar de chat mantiene el destino de la ejecución. Cancelar, desconectar o reintentar no repite escrituras indeterminadas. Un parche sobre versión vieja se bloquea. |
| Chrome | E2E reconoce variantes válidas y una desconocida; simula pestaña cerrada, editor ausente, reconexión. Solo permisos de hosts aprobados. |
| MCP y archivos | OAuth conecta, renueva y desconecta. Límites de raíz. Un chat exportado se restaura en otra instalación. |
| Licencia | La prueba empieza con la primera conexión de la extensión y sobrevive a reinicios y actualizaciones; al vencer solo se bloquean tareas nuevas; una clave válida del producto activa y una de otro producto no; tras activar no hay llamadas a Polar; sin red y con Polar caído la instalación activada funciona; reinstalar y volver a introducir la clave funciona; ni el motor ni la extensión contienen secretos del vendedor. |
| Privacidad | Sin telemetría. Las conexiones de red del producto son solo las que lista la documentación de privacidad (sitio de IA, Polar al activar, descargas del entorno incluido, conectores elegidos, registro de MCP al buscar). |
| Distribución | Instalación, actualización y desinstalación limpias en Windows (y macOS si es viable) sin desactivar protecciones, conservando datos y licencia; sumas SHA-256 publicadas; la ficha de la tienda y la documentación dicen que hace falta un componente local. |
| Idiomas | Los cuatro catálogos completos; ningún texto visible fuera de ellos; ninguna expresión prohibida por ADR-0045. |
| Condiciones | Términos de los sitios de IA, políticas de la tienda y aceptación de Polar revisados (TASK-086); privacidad, condiciones de uso, licencia y reembolsos publicados. |

Criterio de salida de operación: con la licencia activada, sin red y con Polar caído, la instalación sigue funcionando y exportando chats; si el proyecto se deja de mantener, no hay ningún servidor que apagar.

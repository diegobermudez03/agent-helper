# Brief de producto

Fuente: [Proyecto_agente_local.docx](Proyecto_agente_local.docx) (29 nov 2026), generado con IA. **Si el documento y lo que dice Juan Diego difieren, manda Juan Diego.** Este archivo es la versión de trabajo. Si cambia algo del alcance, se registra en un ADR y se actualiza aquí. Las referencias `[NN]` apuntan a las fuentes numeradas del Word.

## Qué es

Una aplicación de escritorio que conecta las cuentas gratuitas que el usuario ya tiene en chats de IA (ChatGPT, Gemini, DeepSeek y similares) y les da capacidad de actuar en su computador: leer y editar archivos del proyecto y correr herramientas, con permisos y aprobación del usuario. Proyectos, archivos y permisos viven en el equipo. La conexión con el chat web va por una extensión de Chrome o, como respaldo, copiando y pegando (adaptador manual). Ollama se usa solo para desarrollo y pruebas (ADR-0009).

Meta comercial: prueba gratuita de 14 días y pago único sin renovación, con costo de infraestructura marginal bajo y una licencia que funciona offline.

## Público y tareas que prueban valor

| Persona | Tarea | Resultado observable |
|---|---|---|
| Profesor | Lee consignas de un PDF, prepara una guía, añade una ilustración de otro chat. | Documento revisable y recurso guardado en el proyecto. |
| Estudiante | Encuentra material, resume fragmentos, organiza fechas de estudio. | Notas editables; eventos solo si los autoriza. |
| Usuario general | Actualiza celdas de un Excel o reemplaza texto en un documento local. | Vista previa precisa y archivo guardado. |
| Desarrollador | Busca un fallo, revisa el parche, corre pruebas. | Diff, salida de pruebas y explicación final. |

Primera demostración completa: abrir un PDF local, construir una guía en un proyecto y continuar en otro chat sin mover la conversación original. Equivalente para desarrollo: corregir un archivo, aprobar el diff y validar la prueba.

## Alcance de la primera versión

- macOS primero, luego Windows. Un solo equipo por usuario (cambiar de máquina = exportar proyecto + reactivar licencia).
- Texto y archivos corrientes con funciones delimitadas. VS Code y catálogo ampliado después del primer recorrido estable.
- El núcleo es usar la cuenta gratuita de chat web del usuario (ADR-0009). Ollama solo sirve para probar el motor. Los términos de OpenAI y Anthropic prohíben que un programa opere su chat web y Google lo restringe (ADR-0010); la vía para conectar la cuenta (copiar y pegar, MCP desde el chat o extensión) es la decisión D3.

## Arquitectura

| Componente | Tecnología | Responsabilidad |
|---|---|---|
| Motor local | Go, SQLite, archivos del proyecto | Ejecuta herramientas, guarda historial, ordena acciones, decide permisos. Único que abre la base en escritura. |
| App de escritorio | Wails v3, Go, React, TypeScript | Chat, proyectos, diffs, permisos, estado de conexión. Requiere Go 1.26+. [34] |
| Extensión Chrome | TypeScript, Manifest V3 | Descubre pestañas habilitadas y enlaza el adaptador con el motor por Native Messaging. [14] |
| Cuentas y compras | Firebase Auth, Cloud Run (Go), Firestore Standard | Identidad, ofertas, compras, activaciones, licencias. Escala a cero, sin proxy de IA. |
| Recepción opcional | Cloudflare Workers Free + Durable Objects | Telemetría por muestra con cupo; se apaga sin afectar licencias. |
| Panel VS Code | Extensión con Webview | Mismo motor por IPC, contexto del editor, diffs nativos. [35] [36] |

IPC local: el instalador registra un host de Native Messaging; el host es un puente pequeño hacia un socket Unix del usuario (named pipe con ACL en Windows). Protocolo versionado y emparejamiento autenticado. [14]

## Modelo de datos local

- **Proyecto**: nombre, instrucciones, preferencias, memoria editable, raíces locales autorizadas, recursos.
- **Chat**: proveedor y transporte, referencia opcional a la sesión externa, historial local, borrador, modelo o modo si el proveedor lo expone.
- **Ejecución**: id, objetivo, conversación, estado, registro de herramientas, respuesta final. Queda fijada a proyecto y chat al enviarse; cambiar de pestaña no la redirige.
- **Credenciales**: secretos, OAuth y clave de instalación en el almacén seguro del sistema.

Exportación: manifiesto versionado, memoria en texto, conversaciones y adjuntos elegidos. Permisos, rutas absolutas y sesiones del navegador no se exportan. El historial exportado se consulta aunque el proveedor ya no exista.

## Protocolo de ejecución del agente

Cada mensaje del usuario abre una ejecución. El motor envía objetivo, contexto y los esquemas de las herramientas básicas. El modelo responde con un contrato común:

```json
{"type":"tool_calls","calls":[{"tool":"read_file","args":{"path":"internal/balance.go","start_line":37,"end_line":70}}]}
{"type":"final","text":"Corregí el cálculo y las pruebas pasaron."}
```

- El adaptador traduce function calling o texto estructurado a este contrato. Si el texto no cumple, pide una corrección acotada o pausa. Fragmentos de streaming nunca se ejecutan.
- El motor asigna ids de ejecución y acción y conserva el registro.
- Herramientas base: `search_files`, `list_dir`, `read_file` (intervalos numerados, truncado explícito y forma de continuar), `apply_patch` (con versión base, diff y verificación de que el archivo no cambió), `delete_path`, `move_path`, `run_command` (cualquier comando de terminal, con código de salida y salida acotada, cancelable), `http_request` y MCP. Ninguna herramienta es específica de un lenguaje de programación: la IA decide qué comandos usar para correr, probar o depurar, y las operaciones propias son facilidades que también puede hacer por terminal (ADR-0021). El resto del catálogo se descubre bajo demanda.
- Recuperación: transiciones persistidas, una ejecución activa por conversación externa. Si el resultado de una escritura externa es desconocido, estado **indeterminado** y revisión antes de repetir.

## Permisos

El motor decide toda autorización; modelo, páginas, archivos y MCP solo proponen.

- Lectura: solo en raíces elegidas, con acceso resistente a escape (Go `os.Root`), también con symlinks. [33]
- Escritura: diff y aprobación; verificar versión base; escritura atómica en la misma carpeta; secretos fuera del contexto automático.
- Terminal: cualquier comando por la shell del usuario, con timeout, muerte del árbol de procesos y salida acotada. Un comando no tiene límites de raíz: lo protege el modo de permisos (ADR-0021).
- HTTP y MCP: mostrar destino y efecto antes de ejecutar, según el modo de permisos.
- Modos de permisos por proyecto, decididos en el motor: Preguntar (por defecto: cambios, comandos, red y MCP se aprueban), Aceptar cambios de archivos, Sin preguntar (con aviso). Las lecturas propias no piden aprobación (ADR-0021).
- Contenido externo (documentos, archivos descargados, web, conectores) llega a la IA marcado como datos; desde que la IA lo lee en una conversación, comandos, red, MCP y borrados piden aprobación en cualquier modo. Cada sitio muestra antes de la primera tarea qué datos se envían al proveedor y cómo apagar el entrenamiento (ADR-0029).
- Terceros: confirmar mensajes, eventos con invitados y cambios a documentos compartidos.
- Límites por ejecución de pasos, tiempo, tamaño de salida y archivos, verificados en el motor.

## Extensión de Chrome

Un adaptador por proveedor, varias implementaciones por variante de interfaz. Estados: lista para conectar, estado esperado (login, sin chat, consentimiento, límite), interfaz desconocida (`ui_unrecognized`), fallo en plena ejecución. Solo código empaquetado; una configuración firmada puede deshabilitar un adaptador. Fixtures de dos variantes válidas, una desconocida y estados de cuenta; E2E con Playwright en un sitio controlado. [15] [40]

Proveedores candidatos: ChatGPT, Gemini, Claude, DeepSeek. La habilitación depende del canal permitido; ChatGPT individual restringe la extracción programática. [17] [18] [19]

## Herramientas y conectores

| Entrega | Herramienta |
|---|---|
| Primera beta | Archivos locales y Excel (hojas, celdas con vista previa); Word (párrafos, tablas, reemplazos) y PDF (extracción por página, generación básica). |
| Conector inicial | Google Drive, Docs, Sheets, Slides vía MCP oficial. [20] |
| Después | Google Calendar, Canva; luego Notion, Gmail, Todoist, Zotero; Classroom y GitHub. |

La app es cliente MCP: `tools/list`, validación por esquema, `tools/call`; stdio local o HTTP remoto con OAuth + PKCE. [22] [23] [24] Los servidores son del motor (valen para todos los proyectos), se configuran en el panel con sus secretos en el llavero del sistema, y la IA los descubre con `mcp_list` y los llama con `mcp_call`, aprobada según el modo de permisos (ADR-0022). Criterio para incluir algo de fábrica: tarea cotidiana demostrable desde instalación nueva, autenticación entendible por una persona no técnica, y plan/cuenta viable para el público.

## Comercial y licencias

- Beta gratuita con apoyo voluntario → pago único por la versión comprada. Precio a decidir por Juan Diego (escenarios USD 3 y USD 4,99); el código consume una oferta vigente sin publicar versión nueva.
- Paddle como comerciante de registro (países, evaluación, montos bajos son condiciones de lanzamiento). Webhook firmado `transaction.completed`; conciliación idempotente en transacción de Firestore. [25]–[29]
- Entidades: `Offer`, `Purchase`, `PaymentEvent`, `License`.
- API: `GET /v1/offer`, `POST /v1/checkout`, `GET /v1/purchases/{order_id}`, `POST /v1/payments/webhooks/{provider}`, `POST /v1/access/activate`.
- Licencia: Ed25519, esquema versionado con id de clave, ligada a la clave pública de la instalación (almacén seguro). Verificación offline al abrir y al iniciar ejecuciones. Hasta 3 instalaciones por cuenta. Prueba vencida: pausa ejecuciones, conserva lectura y exportación.

## Costos

- Reserva conservadora de USD 0,50 por compra para 36 meses de operación.
- Cloud Run por solicitud, mínimo 0 instancias, máximo bajo, timeouts explícitos. Instaladores fuera del API (R2 o releases).
- Apple Developer USD 99/año es el costo fijo principal.
- Telemetría apagada por defecto. La beta arranca **sin receptor**. Si se activa: permiso firmado por cohorte, un envío por instalación y día, cupo X = 1.000 lotes/día en Durable Object, sin fallback a Cloud Run.

## Criterios de aceptación antes de publicar

| Área | Criterio |
|---|---|
| Agente local | Cambiar de chat mantiene el destino de la ejecución. Cancelar, desconectar o reintentar no repite escrituras indeterminadas. Un parche sobre versión vieja se bloquea. |
| Chrome | E2E reconoce dos variantes válidas y una desconocida; simula pestaña cerrada, editor ausente, reconexión. Solo permisos de hosts aprobados. |
| MCP y archivos | OAuth conecta, renueva y desconecta. Límites de raíz. Proyecto exportado se restaura en otra instalación. |
| Pago y licencia | Cambio de precio con checkout pendiente, evento duplicado o desordenado, reembolso, nueva pasarela, reinstalación, arranque offline. |
| Costo y privacidad | 1.000 lotes aceptados y más intentos nunca superan X; telemetría apagada no envía nada; CSV sin campos fuera de contrato. |
| Distribución | Instalación limpia y actualización en equipos objetivo; firma, privacidad y condiciones revisadas. |

Criterio de salida de operación: con licencia pagada activada, se puede desconectar el receptor, estar offline y seguir usando la app y exportando proyectos.

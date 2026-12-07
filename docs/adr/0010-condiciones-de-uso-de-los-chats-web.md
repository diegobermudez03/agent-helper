# ADR-0010: Condiciones de uso de los chats web (investigación de TASK-011)

- Fecha: 2026-11-29
- Estado: Hallazgos aceptados como investigación. La "Decisión propuesta" original queda reemplazada por la sección "Opciones dentro de ADR-0009"; D3 sigue pendiente de Juan Diego. Antes del lanzamiento público se vuelve a leer el texto vigente de cada proveedor (TASK-086, ADR-0045): es un posible bloqueante del lanzamiento.

> Esto no es asesoría legal. Es una lectura del texto de los términos publicados, consultados el 2026-11-29. Lo que conviene revisar con un abogado está al final.

## Contexto

El brief contempla una extensión de Chrome que opera el chat web de un proveedor (escribe el prompt en la pestaña con sesión iniciada y lee la respuesta) para que el usuario reutilice la cuota de su suscripción. El brief ya prohíbe anunciar esa promesa sin un canal permitido (D3). TASK-011 revisa ChatGPT, Gemini, Claude y DeepSeek.

## Hallazgos por proveedor

| Proveedor | Cláusulas relevantes (cita textual, fuente, vigencia) | Riesgo de automatizar el chat web | Alternativa oficial |
|---|---|---|---|
| **ChatGPT** (OpenAI) | Términos de uso, "What you cannot do": *"Automatically or programmatically extract data or Output"*; *"Interfere with or disrupt our Services, including circumvent any rate limits or restrictions"*. Registro: *"You may not share your account credentials or make your account available to anyone else"*. [Terms of Use](https://openai.com/policies/terms-of-use/) (igual a [row-terms-of-use](https://openai.com/policies/row-terms-of-use/)), vigentes desde el 2026-01-01. La [Usage Policy](https://openai.com/policies/usage-policies/) (2026-11-20) pide aprobación previa a quien opere un "model-access intermediary platform". Usuarios del EEE, Suiza y Reino Unido tienen términos propios (no leídos). | **Alto.** Leer la respuesta de la pestaña para pasársela al motor es extracción programática de Output, prohibida literalmente. Escribir el prompt por programa no está nombrado, pero sin leer la respuesta el puente no sirve. | API con clave del usuario (Responses API, con MCP remoto y [Secure MCP Tunnel](https://developers.openai.com/api/docs/guides/tools-connectors-mcp) para servidores locales). Plugins de ChatGPT con servidor MCP propio por HTTPS ([quickstart](https://developers.openai.com/plugins/quickstart.md)): ChatGPT llama a nuestras herramientas. Los MCP locales (stdio) en la app de escritorio están [limitados a socios aprobados](https://developers.openai.com/plugins/deploy/desktop-only.md). |
| **Gemini** (Google) | [Términos de Google](https://policies.google.com/terms), vigentes desde el 2026-07-30, "Don't abuse our services": *"using automated means to access content from any of our services in violation of the machine-readable instructions"* *"(for example, robots.txt files that disallow crawling, training, or other activities)"*; *"bypassing our systems or protective measures"*; *"providing services that appear to originate from us when they do not"*. [gemini.google.com/robots.txt](https://gemini.google.com/robots.txt) (consultado hoy): `User-agent: *` / `Disallow: /app/` / `Disallow: /chat/`. [Política de usos prohibidos de IA generativa](https://policies.google.com/terms/generative-ai/use-policy) (2024-12-17): prohíbe interferir con los servicios y eludir protecciones. | **Alto.** La cláusula de acceso automatizado remite a robots.txt, y ese archivo excluye a todo agente automatizado justo de las rutas del chat (`/app/`, `/chat/`). Se puede discutir si robots.txt aplica a una extensión que actúa en la sesión del usuario, pero esa discusión es la que habría que ganar. No se revisaron los [términos específicos por servicio](https://policies.google.com/terms/service-specific) ni el [Privacy Hub](https://support.google.com/gemini/answer/13594961) completo. | [Gemini API / AI Studio](https://aistudio.google.com/docs/terms) (vigentes desde 2026-03-23), con nivel gratuito. Ojo: en el nivel gratuito Google usa los prompts para mejorar sus productos y pueden leerlos revisores humanos; en el EEE, Suiza y Reino Unido solo se permite el nivel pago para apps que se ofrecen a usuarios; los términos dicen "not for consumer use" y exigen 18 años. Gemini Apps puede llamar herramientas MCP conectadas (dirección inversa). |
| **Claude** (Anthropic) | [Términos de consumidor](https://www.anthropic.com/legal/consumer-terms), vigentes desde el 2025-10-08, sección 3: *"Except when you are accessing our Services via an Anthropic API Key or where we otherwise explicitly permit it,"* *"to access the Services through automated or non-human means, whether through a bot, script, or otherwise."*; *"To crawl, scrape, or otherwise harvest data or information from our Services other than as permitted under these Terms."* [Usage Policy](https://www.anthropic.com/legal/aup) (2026-11-12): *"Resell, proxy, or otherwise provide access to Claude through unauthorized means,"* *"including services that route requests through consumer subscriptions or misrepresent the product or client being used"*. | **Muy alto.** Es la prohibición más explícita de las cuatro: nombra el acceso por script y, en la Usage Policy, justo el modelo de "usar la suscripción de consumidor desde otra herramienta". | API con clave ([Commercial Terms](https://www.anthropic.com/legal/commercial-terms), 2025-06-17). Claude Desktop con [servidores MCP locales](https://modelcontextprotocol.io/quickstart/user) por stdio: Claude llama a nuestras herramientas con aprobación del usuario y usa la suscripción del usuario de forma oficial. Conectores MCP remotos en claude.ai. El plan exacto que habilita cada vía no se verificó. |
| **DeepSeek** | [Terms of Use](https://cdn.deepseek.com/policies/en-US/deepseek-terms-of-use.html), "Last Update: March 27, 2026", leídos el 2026-11-29 en la copia de un archivo independiente ([ai.info](https://ai.info/policies/deepseek/terms-of-use), versión del 2026-11-25), porque el portátil de trabajo bloquea los dominios de DeepSeek. 3.5(3) prohíbe *"capturing, copying any content of the Services, including but not limited to using any robots, spiders, or other automatic setups, setting mirrors"*. **No hay cláusula sobre extensiones, plugins ni herramientas de terceros** que interactúen con el chat. 4.2: las salidas se asignan al usuario y se pueden usar para *"a wide range of use cases"*, incluido desarrollo de productos derivados. 2.3: no usar el servicio *"on behalf of others"* ni prestar la cuenta. 8.2: restringir, suspender o cerrar cuentas por incumplimiento. 10.1: ley de la República Popular China, tribunales de Hangzhou. | **Bajo a moderado.** La prohibición apunta a raspar o copiar contenido con robots; una extensión que solo prepara texto y lee la respuesta que el propio usuario pidió y envió no está nombrada. Es el proveedor más compatible con el modo asistido. Riesgos aparte de los términos: ley y tribunales chinos, y datos procesados en China (conviene avisar al usuario). | API oficial de DeepSeek (Open Platform, misma cuenta). |

Coincidencias en los cuatro (los que se pudieron leer): todos prohíben usar las salidas para entrenar modelos que compitan con ellos, eludir límites o protecciones y prestar la cuenta. Ninguno ofrece un permiso explícito para que un tercero opere su chat web.

## Decisión propuesta original (antes de ADR-0009)

Se escribió en paralelo a ADR-0009, sin conocerlo. Proponía salir de los chats web; Juan Diego decidió después que el núcleo son las cuentas gratuitas del usuario y que Ollama es solo para pruebas. Se conserva como referencia.

1. **Ningún chat web se automatiza con la extensión** mientras no exista un permiso explícito del proveedor. La F2 se construye y prueba solo contra el sitio controlado; ningún adaptador de proveedor real se publica ni se habilita en la configuración firmada.
2. **La promesa comercial deja de ser "reutiliza la cuota de tu chat web"** y pasa a: *"Tus archivos y permisos se quedan en tu computador. Funciona con un modelo local gratuito o con tu propia clave de API, y puedes trabajar con el chat que ya usas copiando y pegando."* Las tres vías son legítimas:
   - **Modelo local** (Ollama): cero costo para el usuario, ya funciona.
   - **Clave propia** (OpenAI, Gemini, Anthropic, DeepSeek): vía sancionada por cada proveedor; el usuario paga por uso.
   - **Adaptador manual** (TASK-010): el usuario copia el prompt y pega la respuesta. Lo hace una persona, sin automatizar el sitio. Se expone en la app como proveedor "Chat web (copiar y pegar)".
3. **Nueva vía a evaluar: el motor como servidor MCP.** En lugar de que nosotros operemos el chat, el chat del proveedor llama a nuestras herramientas por el canal oficial: Claude Desktop con un servidor MCP local por stdio (usa la suscripción del usuario sin violar nada) y, para ChatGPT, un plugin MCP por HTTPS o el canal de socios aprobados. Esto conserva casi todo el valor de "usar la suscripción que ya pagas" y cambia el alcance de F2, por eso lo decide Juan Diego.

## Opciones dentro de ADR-0009

El núcleo decidido es que el usuario use su cuenta gratuita de chat web con una IA que actúa en su equipo. Los hallazgos de arriba no cambian con ese enfoque; lo que cambia es la pregunta: por qué vía conectar esa cuenta con la app. De menor a mayor riesgo:

| Vía | Cómo funciona | Riesgo frente a los términos | Valor para el usuario |
|---|---|---|---|
| **A. Copiar y pegar** (TASK-010) | La app muestra el prompt, el usuario lo pega en su chat y pega la respuesta de vuelta. | Bajo: lo hace una persona; no hay acceso automatizado. | Funciona con cualquier chat y cuenta gratuita. Fricción alta en tareas de muchos pasos. |
| **B. El chat llama a la app por MCP** | La app expone sus herramientas como servidor MCP; el chat del proveedor (Claude Desktop con MCP local, conectores o plugins MCP de ChatGPT, herramientas MCP de Gemini) las llama con la aprobación del usuario. | Bajo: es el canal oficial de cada proveedor. | Experiencia fluida con la cuenta del usuario. **Sin verificar** qué planes gratuitos lo habilitan; ChatGPT limita el MCP local de escritorio a socios aprobados. Una integración por proveedor. |
| **C. La extensión opera el chat web** | La extensión escribe en la pestaña del usuario y lee la respuesta. | Alto o muy alto: OpenAI prohíbe extraer Output por programa, Anthropic prohíbe el acceso por script y enrutar suscripciones de consumidor, Google remite a un robots.txt que excluye el chat; DeepSeek sin verificar. Riesgos: suspensión de la cuenta del usuario, retiro de la extensión de Chrome Web Store, responsabilidad del vendedor (consultar abogado). | La experiencia más directa y con cualquier proveedor web, pero frágil ante cambios de interfaz. |

Productos publicados ya usan la vía C (HARPA AI con "web session connections", MCP SuperAssistant) sin persecución pública de OpenAI; Anthropic sí actuó en 2026 contra el uso de suscripciones por terceros. Detalle en [research/extensiones-de-terceros-chats-web.md](../research/extensiones-de-terceros-chats-web.md).

Recomendación de Claude: construir el producto sobre **A y B** (las dos usan la cuenta gratuita del usuario de forma permitida) y mantener **C** como capacidad técnica probada solo contra el sitio controlado, habilitándola por proveedor únicamente si su texto lo permite (DeepSeek por verificar) o tras consulta legal. Decide Juan Diego (D3).

## Alternativas

- **Construir la extensión para ChatGPT/Gemini/Claude de todos modos, "bajo responsabilidad del usuario".** Rechazada: el texto de OpenAI y Anthropic lo prohíbe literalmente, la cuenta suspendida es la del usuario, y Chrome Web Store podría retirar una extensión que facilita violar términos de terceros. También rompe la meta comercial de un producto que no dependa de algo frágil.
- **Pedir permiso escrito a un proveedor.** Posible a futuro (Anthropic dice "where we otherwise explicitly permit it"; OpenAI tiene un programa de socios para MCP local). No sirve para la beta por plazos.
- **Solo DeepSeek por la extensión.** No se puede evaluar hoy; y aunque sus términos lo permitieran, sería un único proveedor con dudas de jurisdicción de datos.

## Consecuencias

- F2 cambia de foco: el host de Native Messaging y la extensión quedan como capacidad técnica probada contra el sitio controlado, sin proveedor real. Si se acepta el punto 3, entra a F2 (o antes) un servidor MCP del motor por stdio para Claude Desktop.
- El adaptador manual pasa de herramienta de desarrollo a función del producto: requiere el estado "esperando respuesta pegada" en la API de ejecuciones (ADR-0008) y un cuadro para pegar en la app.
- Las condiciones de los proveedores cambian a menudo: se revisan antes de F4 y antes de anunciar cualquier integración nueva.

## Para consultar con un abogado

- Si la cláusula de OpenAI sobre "programmatically extract ... Output" alcanza a una herramienta que el propio usuario instala y controla en su sesión.
- Si la cláusula de Google que remite a robots.txt aplica a una extensión que actúa en la sesión del usuario y no a un rastreador.
- La responsabilidad del vendedor de la app (no solo del usuario) si un usuario la usa para violar términos de un tercero, y cómo redactar los términos propios para eso.
- Términos de OpenAI para el EEE/Suiza/Reino Unido y de DeepSeek (ley aplicable, transferencia de datos), según los países de venta.
- Si ofrecer integración con la API de un proveedor (con la clave del usuario) exige alguna aprobación o mención especial (p. ej. la Usage Policy de OpenAI sobre intermediarios de acceso a modelos, que dice no aplicar solo por integrar sus modelos).

## Pendiente de verificación

- Términos de DeepSeek (consultar desde una red que no los bloquee).
- Términos específicos de Gemini, Google APIs Terms y Gemini CLI.
- Qué planes de consumidor habilitan MCP local en Claude Desktop y plugins MCP en ChatGPT.

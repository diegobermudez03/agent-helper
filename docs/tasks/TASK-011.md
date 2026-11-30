# TASK-011: Investigación del canal permitido para el primer chat web

- Estado: Hecha
- Fase: F0 (en paralelo)
- Depende de: —
- Modelo sugerido: Opus, esfuerzo medio

## Objetivo

Determinar, con las condiciones vigentes de ChatGPT, Gemini, Claude y DeepSeek, si alguno permite que una extensión opere su chat web en nombre del usuario, y bajo qué condiciones. Resultado: ADR con recomendación para la decisión D3.

## Criterios de aceptación

- [x] Tabla por proveedor: cláusulas relevantes con enlace y fecha de consulta, riesgo, alternativa oficial (API, apps, MCP, extensiones oficiales). Completa para los cuatro; DeepSeek se completó el 2026-11-29 con una copia de archivo de sus términos (el portátil bloquea sus dominios).
- [x] Recomendación de posicionamiento comercial si ningún canal es claramente permitido.
- [x] No es asesoría legal; marcar lo que Juan Diego debería consultar con un abogado.

## Evidencia

- [ADR-0010](../adr/0010-condiciones-de-uso-de-los-chats-web.md): tabla con citas textuales, enlaces y vigencia de cada documento, consultados el 2026-11-29.
- Páginas leídas: términos de uso, usage policy y service terms de OpenAI, documentación de MCP y plugins de OpenAI; términos de Google, política de usos prohibidos de IA generativa, Privacy Hub de Gemini y términos de la Gemini API; términos de consumidor, usage policy y commercial terms de Anthropic, guía de MCP local para Claude Desktop.
- `curl -sL https://gemini.google.com/robots.txt` → `User-agent: *`, `Disallow: /app/`, `Disallow: /chat/` (la cláusula de acceso automatizado de Google remite a robots.txt).
- `curl https://cdn.deepseek.com/...` → código 6 (no resuelve el dominio). Lo mismo con `platform.deepseek.com` y `api-docs.deepseek.com`.

## Resultado

Ningún proveedor revisado permite operar su chat web desde una extensión. OpenAI prohíbe extraer Output por programa, Anthropic prohíbe el acceso por script y enrutar pedidos por suscripciones de consumidor, y el robots.txt de Gemini excluye las rutas del chat, al que remite la cláusula de acceso automatizado de Google. La recomendación original (salir de los chats web hacia modelo local o clave de API) se escribió sin conocer ADR-0009 y queda reemplazada: con el núcleo en la cuenta gratuita del usuario, ADR-0010 compara copiar y pegar, MCP desde el chat y extensión que opera la pestaña, y recomienda las dos primeras. Decide Juan Diego (D3). La investigación no se rehace: los hallazgos sobre los términos no dependen del enfoque.

## Notas

- Los dominios de DeepSeek no resuelven desde la red de este equipo (portátil de trabajo). No se intentó saltar el bloqueo. Juan Diego puede revisar desde una red personal sus términos de uso y los de la plataforma de API. La recomendación no depende de DeepSeek: aunque lo permitiera, sería un solo proveedor y quedaría por revisar dónde se guardan los datos.

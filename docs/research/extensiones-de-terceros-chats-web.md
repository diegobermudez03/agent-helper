# Extensiones de terceros sobre chats web: qué hacen, cómo, y si se toleran

Consultado el 2026-11-29 con búsqueda web. Fuentes mayormente secundarias (fichas de tiendas, documentación de los propios productos, prensa); cifras de usuarios no verificadas. No es asesoría legal. Complementa [ADR-0010](../adr/0010-condiciones-de-uso-de-los-chats-web.md) para la decisión D3.

## Tipos de extensiones

| Tipo | Ejemplos | Cómo funciona | ¿Usa la cuenta web del usuario para obtener respuestas? |
|---|---|---|---|
| Mejoras de la interfaz | [Superpower ChatGPT](https://chrome.google.com/webstore/detail/superpower-chatgpt/amhmeenmapldpjdedekalnfifgnpfnkc) (carpetas, búsqueda, exportar chats, gestor de prompts), AIPRM | Modifica la página de chatgpt.com y lee los chats del propio usuario para organizarlos o exportarlos. | No genera respuestas; lee las que ya existen. |
| Barras laterales multi-modelo | [Sider](https://chromewebstore.google.com/detail/sider-chat-with-all-ai-gp/difoiogjjojoaoomphldepapgpbgkhkb), Monica, Merlin | Chat propio en un panel; según [comparativas](https://ai-toolbox.co/alternatives-to-chatgpt/chatgpt-sidebar-extensions-compared-2026), usan créditos de API del propio proveedor de la extensión y cobran suscripción. | En general no: pagan la API. |
| Conexión por sesión web | [HARPA AI "web session connections"](https://harpa.ai/guides/web-session-connections) | Usa la sesión iniciada del usuario en ChatGPT, Claude o Gemini "sin claves de API ni pagos extra"; habla con el proveedor a través de la sesión activa del navegador. Su propia [guía de problemas](https://harpa.ai/guides/harpa-is-not-working) dice que se desconecta "de vez en cuando" sin arreglo estable y recomienda su conexión de pago. | **Sí.** Es justo la vía C. Publicada en Chrome Web Store. |
| Inyección de herramientas en el chat | [MCP SuperAssistant](https://mcpservers.org/servers/srbhptl39/MCP-SuperAssistant) ([Firefox](https://addons.mozilla.org/addon/mcp-superassistant/)) | El usuario pega un prompt con instrucciones; la extensión detecta llamadas a herramientas en la respuesta del chat (ChatGPT, Gemini, DeepSeek, Grok, Perplexity…), ejecuta servidores MCP por un proxy local y devuelve el resultado a la conversación. ~2,5k estrellas en GitHub ([DEV.co](https://dev.co/ai/mcp/mcp-superassistant)). | **Sí.** Es el análogo más cercano a nuestro producto. |
| Envoltorios no oficiales con token de sesión | Proyectos tipo "chatgpt-api" no oficiales, `gpt2agent` | Reutilizan el token de sesión contra el backend privado de ChatGPT. OpenAI los rompió en dic. 2022 con Cloudflare ([ejemplo](https://github.com/josStorer/node-chatgpt-api)); los propios mantenedores advierten riesgo alto de baneo ([gpt2agent](https://pypi.org/project/gpt2agent/0.0.7/)). | Sí, por fuera del navegador. El caso más agresivo. |

## Aplicación de los términos (lo que se encontró)

- **OpenAI**: la cláusula contra extraer Output por programa existe, pero no se encontró ninguna oleada pública de baneos dirigida a extensiones. Lo documentado son barreras técnicas (Cloudflare contra envoltorios, 2022) y restricciones de cuenta por abuso, reventa o volumen ([resumen secundario](https://proxyllm.ai/blog/openai-account-ban-risks-third-party-tools)).
- **Anthropic**: **sí actuó** en 2026 contra herramientas de terceros que usaban suscripciones de consumidor: bloqueos técnicos en enero, aclaración de términos en febrero ([The Register](https://www.theregister.com/2026/02/20/anthropic_clarifies_ban_third_party_claude_access)) y, desde abril, cobro por uso para herramientas como OpenClaw ([VentureBeat](https://venturebeat.com/technology/anthropic-cuts-off-the-ability-to-use-claude-subscriptions-with-openclaw-and)). Apuntó a reutilización de tokens OAuth por agentes a gran volumen, no a extensiones del DOM, pero muestra que un proveedor puede cerrar la puerta de golpe.
- **Chrome Web Store**: no se encontró una política que retire extensiones por violar términos de terceros; las causas de retiro documentadas son suplantación, falsa autorización y engaño ([políticas](https://developer.chrome.com/docs/webstore/program-policies/policies)).
- **Riesgo de seguridad conocido**: extensiones maliciosas que robaban tokens de sesión de ChatGPT ([SC World](https://www.scworld.com/news/researchers-find-16-browser-extensions-stealing-chatgpt-session-tokens)). Una extensión nuestra que toque la sesión heredará esa desconfianza.

## Conclusión

- La vía C existe en productos publicados y usados (HARPA, MCP SuperAssistant), así que hoy es una **zona gris tolerada**, no un caso perseguido de forma sistemática, salvo Anthropic.
- Que se tolere no la vuelve permitida: el texto de OpenAI y Anthropic la prohíbe, el riesgo recae sobre la cuenta del usuario y el precedente de Anthropic muestra cambios bruscos. Un producto de pago es más visible que una extensión gratuita.
- Lo que parece reducir el riesgo, a juzgar por lo que se tolera: operar la pestaña visible como lo haría el usuario (escribir en el cuadro de texto y leer la respuesta en pantalla), volumen humano, cada ejecución iniciada por el usuario, nunca extraer ni reutilizar tokens contra el backend, ningún servidor nuestro en el camino de la sesión, y no ofrecer Claude por esta vía.

## DeepSeek (verificado 2026-11-29)

Sus términos (actualizados el 27 de marzo de 2026, leídos en una copia de archivo) prohíben capturar o copiar contenido con robots o arañas, pero no mencionan extensiones ni herramientas de terceros; asignan las salidas al usuario con uso amplio. Detalle y citas en ADR-0010. Es el proveedor con menos fricción para el modo asistido; los riesgos que quedan son la ley aplicable (China) y dónde se procesan los datos.

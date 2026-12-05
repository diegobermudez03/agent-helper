// Catálogo de conectores (TASK-036, ADR-0037). Lista curada dentro de la
// extensión: no se descarga de ningún servidor (ADR-0003). Ninguno viene
// activado; "Añadir" solo llena la configuración y el usuario inicia sesión o
// pone lo que falte. Un conector entra aquí solo tras revisar sus términos y
// su licencia, y la lista completa la aprueba Juan Diego antes de publicarla.
//
// Campos: name (nombre del conector en el motor), title, publisher, summary,
// sees (qué datos puede ver la IA), docs (página del publicador), kind
// ('remote' | 'local') y:
//   remote: url, transport ('http' | 'sse'), needs: 'login' (OAuth, se pulsa
//     Conectar) | 'token' (una cabecera secreta: tokenHeader y tokenHint).
//   local: command, args, needs: 'uv' (usa el Python incluido) | 'node'.
(function () {
  const ENTRIES = [
    {
      name: 'notion', title: 'Notion', publisher: 'Notion Labs', kind: 'remote', transport: 'http', url: 'https://mcp.notion.com/mcp', needs: 'login',
      summary: 'Buscar, leer y editar páginas y bases de datos de tu espacio de Notion.',
      sees: 'Las páginas y bases de datos de Notion a las que tu cuenta tiene acceso.', docs: 'https://developers.notion.com/docs/mcp',
    },
    {
      name: 'linear', title: 'Linear', publisher: 'Linear', kind: 'remote', transport: 'http', url: 'https://mcp.linear.app/mcp', needs: 'login',
      summary: 'Consultar y crear incidencias, proyectos y comentarios en Linear.',
      sees: 'Las incidencias, proyectos y equipos de tu espacio de Linear.', docs: 'https://linear.app/docs/mcp',
    },
    {
      name: 'sentry', title: 'Sentry', publisher: 'Sentry', kind: 'remote', transport: 'http', url: 'https://mcp.sentry.dev/mcp', needs: 'login',
      summary: 'Revisar errores y problemas de tus proyectos en Sentry.',
      sees: 'Los errores, eventos y proyectos de tus organizaciones de Sentry.', docs: 'https://docs.sentry.io/product/sentry-mcp/',
    },
    {
      name: 'context7', title: 'Context7', publisher: 'Upstash', kind: 'remote', transport: 'http', url: 'https://mcp.context7.com/mcp', needs: 'none',
      summary: 'Documentación al día de bibliotecas y frameworks de programación, para que la IA no la invente.',
      sees: 'Solo lo que pida la IA (nombres de bibliotecas y preguntas de documentación); no ve tus archivos.', docs: 'https://github.com/upstash/context7',
    },
    {
      name: 'fetch', title: 'Fetch (leer páginas web)', publisher: 'Model Context Protocol', kind: 'local', command: 'uvx', args: ['mcp-server-fetch'], needs: 'uv',
      summary: 'Descarga una página web y la convierte en texto para que la IA la lea.',
      sees: 'El contenido de las direcciones que la IA pida abrir, desde tu equipo.', docs: 'https://github.com/modelcontextprotocol/servers/tree/main/src/fetch',
    },
  ]

  // Entradas de desarrollo: solo las pone un escenario de pruebas en
  // chrome.storage.local (nadie más puede escribir ahí). No salen en el kit
  // porque el almacenamiento de un usuario normal nunca las tiene.
  async function all() {
    let dev = []
    try {
      dev = (await chrome.storage.local.get('devCatalog')).devCatalog ?? []
    } catch {}
    return [...ENTRIES, ...(Array.isArray(dev) ? dev : [])]
  }

  self.AHCatalog = { all, ENTRIES }
})()

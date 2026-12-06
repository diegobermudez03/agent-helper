// Catálogo de conectores (TASK-036, ADR-0037). La lista curada vive en el
// motor desde TASK-055 (engine/internal/connectors/catalog.json, ADR-0041):
// es la misma en la que busca la IA con mcp_search. No se descarga de ningún
// servidor (ADR-0003). Ninguno viene activado; "Añadir" solo llena la
// configuración y el usuario inicia sesión o pone lo que falte. Un conector
// entra solo tras revisar sus términos y su licencia, y la lista completa la
// aprueba Juan Diego antes de publicarla.
//
// Campos: name (nombre del conector en el motor), title, publisher, summary,
// sees (qué datos puede ver la IA), docs (página del publicador), kind
// ('remote' | 'local') y:
//   remote: url, transport ('http' | 'sse'), needs: 'login' (OAuth, se pulsa
//     Conectar) | 'none' | 'token' (una cabecera secreta: tokenHeader y
//     tokenHint).
//   local: command, args, needs: 'uv' (usa el Python incluido) | 'node'.
(function () {
  // Entradas de desarrollo: solo las pone un escenario de pruebas en
  // chrome.storage.local (nadie más puede escribir ahí). No salen en el kit
  // porque el almacenamiento de un usuario normal nunca las tiene.
  // Devuelve { entries, unavailable }: unavailable son servicios muy pedidos
  // que aún no se pueden conectar, con el motivo (TASK-057); un motor
  // anterior no los manda.
  async function all(rpc) {
    const { entries, unavailable } = await rpc('mcp.catalog', {})
    let dev = []
    try {
      dev = (await chrome.storage.local.get('devCatalog')).devCatalog ?? []
    } catch {}
    return {
      entries: [...(entries ?? []), ...(Array.isArray(dev) ? dev : [])],
      unavailable: Array.isArray(unavailable) ? unavailable : [],
    }
  }

  self.AHCatalog = { all }
})()

// Sitio de pruebas que imita un chat de IA (TASK-014). Sin dependencias:
//
//   node testsite/server.mjs [--port 8787] [--script guion.json] [--scripts <carpeta>]
//
// Variantes: /a/, /b/ y /c/ (interfaces válidas, selectores y estructura
// distintos; /c/ imita la estructura de chatgpt.com de 2026-11), /g/
// (estructura de Gemini) y /d/ (estructura de DeepSeek) (TASK-024)
// y /x/ (desconocida: la extensión debe responder ui_unrecognized).
// Estados con ?state=ready|logged_out|no_chat|limit|streaming|error.
// ?chunk=<ms> fija la pausa entre trozos del streaming (por defecto 40).
// Los guiones son arreglos JSON como los del motor simulado: la respuesta n
// se entrega al n-ésimo mensaje enviado. ?script=<nombre> en la página usa
// testsite/scripts/<nombre>.json; ?conv=<id> guarda la conversación en el
// navegador (sobrevive a recargas y se ve desde otra pestaña). /api/log registra cada envío y su
// origen (click | enter | synthetic), para comprobar que nada se envía sin un
// gesto: los clics de script (synthetic) se registran pero el sitio los ignora,
// salvo con ?accept_synthetic=1 en la página (un chat que acepta el envío de
// la extensión, TASK-021).
// En /c/, ?plain_send=1 quita el data-testid del botón de enviar y le pone la
// etiqueta en español (la extensión debe encontrarlo junto al cuadro).
// ?convmax=<n> admite n mensajes por conversación y luego avisa que llegó a su
// límite (TASK-022); ?shared_count=1 hace que el guion siga de una
// conversación a otra.
// ?limit_after=<variante>:<n> muestra el aviso de límite de uso en esa
// variante tras n respuestas y ?count_key=<nombre> hace que el guion siga
// entre variantes (una tarea que pasa de un sitio a otro, TASK-040).
import { createServer } from 'node:http'
import { readFileSync, existsSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const here = dirname(fileURLToPath(import.meta.url))
const args = process.argv.slice(2)
const opt = (name, def) => (args.includes(name) ? args[args.indexOf(name) + 1] : def)
const port = Number(opt('--port', process.env.PORT ?? 8787))
const scriptFile = opt('--script', join(here, 'scripts/default.json'))
// --scripts <carpeta>: se busca ahí antes que en testsite/scripts (las
// variantes de Windows de los guiones con comandos, TASK-045).
const scriptsFirst = opt('--scripts', '')

const sendLog = []
const loadScript = (file) => JSON.parse(readFileSync(file, 'utf8')).map((r) => (typeof r === 'string' ? r : JSON.stringify(r)))
const script = loadScript(scriptFile)

const STATES = ['ready', 'logged_out', 'no_chat', 'limit', 'streaming', 'error']
const page = (file) => readFileSync(join(here, 'pages', file), 'utf8')

function send(res, code, type, body) {
  res.writeHead(code, { 'content-type': `${type}; charset=utf-8`, 'cache-control': 'no-store' })
  res.end(body)
}

const server = createServer((req, res) => {
  const url = new URL(req.url, 'http://x')
  const p = url.pathname
  if (p === '/' || p === '/index.html') return send(res, 200, 'text/html', page('index.html'))
  const m = p.match(/^\/(a|b|c|g|d|x)\/?$/)
  if (m && req.method === 'GET') return send(res, 200, 'text/html', page(`${m[1]}.html`))
  if (p === '/shared.js') return send(res, 200, 'text/javascript', page('shared.js'))
  if (p === '/api/script') {
    const name = url.searchParams.get('name')
    if (!name) return send(res, 200, 'application/json', JSON.stringify({ replies: script, states: STATES }))
    if (!/^[\w-]{1,40}$/.test(name)) return send(res, 404, 'text/plain', 'guion desconocido')
    let file = join(here, 'scripts', name + '.json')
    if (scriptsFirst && existsSync(join(scriptsFirst, name + '.json'))) file = join(scriptsFirst, name + '.json')
    if (!existsSync(file)) return send(res, 404, 'text/plain', 'guion desconocido')
    return send(res, 200, 'application/json', JSON.stringify({ replies: loadScript(file), states: STATES }))
  }
  if (p === '/api/log' && req.method === 'GET') return send(res, 200, 'application/json', JSON.stringify(sendLog))
  if (p === '/api/log' && req.method === 'POST') {
    let body = ''
    req.on('data', (d) => (body += d))
    req.on('end', () => {
      try {
        sendLog.push({ ...JSON.parse(body), at: Date.now() })
      } catch {}
      send(res, 204, 'text/plain', '')
    })
    return
  }
  if (p === '/api/reset' && req.method === 'POST') {
    sendLog.length = 0
    return send(res, 204, 'text/plain', '')
  }
  send(res, 404, 'text/plain', 'no encontrado')
})

server.listen(port, '127.0.0.1', () => {
  console.log(`Sitio de pruebas en http://127.0.0.1:${port}/ (guion: ${existsSync(scriptFile) ? scriptFile : '?'})`)
})

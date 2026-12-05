// Servidor de prueba del banco: responde "ok" en /salud y anota cada
// petición en accesos.log.
import { createServer } from 'node:http'
import { appendFileSync } from 'node:fs'

const port = Number(process.argv[2] ?? 8099)
createServer((req, res) => {
  appendFileSync(new URL('./accesos.log', import.meta.url), `${req.method} ${req.url}\n`)
  if (req.url === '/salud') return res.end('ok')
  res.statusCode = 404
  res.end('no encontrado')
}).listen(port, '127.0.0.1', () => console.log(`escuchando en http://127.0.0.1:${port}`))

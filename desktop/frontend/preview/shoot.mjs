// Vista previa de la UI con el motor simulado (preview/mock.ts): compila el
// frontend, lo sirve en 127.0.0.1 y guarda capturas en tema claro y oscuro con
// Chrome headless. Uso, desde desktop/frontend:
//
//   node preview/shoot.mjs <carpeta-de-salida>
//
// Sirve para revisar el diseño desde una sesión sin acceso a la pantalla.
import { build } from 'vite'
import react from '@vitejs/plugin-react'
import { execFile } from 'node:child_process'
import { promisify } from 'node:util'
import { createReadStream, existsSync, mkdirSync } from 'node:fs'
import { createServer } from 'node:http'
import { extname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const out = resolve(process.argv[2] ?? 'preview/shots')
const here = fileURLToPath(new URL('.', import.meta.url))
const dist = join(here, 'dist')
const mock = join(here, 'mock.ts')
const chrome = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'

await build({
  configFile: false,
  root: join(here, '..'),
  base: './',
  logLevel: 'warn',
  plugins: [react(), { name: 'mock-engine', enforce: 'pre', resolveId: (src) => (src.endsWith('agent-helper/desktop') ? mock : null) }],
  build: { outDir: dist, emptyOutDir: true },
})

const types = { '.html': 'text/html', '.js': 'text/javascript', '.css': 'text/css' }
const server = createServer((req, res) => {
  const file = join(dist, new URL(req.url, 'http://x').pathname.replace(/^\/$/, '/index.html'))
  if (!file.startsWith(dist) || !existsSync(file)) return res.writeHead(404).end()
  res.writeHead(200, { 'content-type': types[extname(file)] ?? 'application/octet-stream' })
  createReadStream(file).pipe(res)
})
await new Promise((ok) => server.listen(0, '127.0.0.1', ok))
const url = `http://127.0.0.1:${server.address().port}/index.html`

mkdirSync(out, { recursive: true })
for (const [name, scheme] of [['light', 1], ['dark', 0]]) {
  const shot = join(out, `${name}.png`)
  // Asíncrono: el servidor de arriba corre en este mismo proceso.
  await promisify(execFile)(chrome, [
    '--headless=new', '--disable-gpu', '--no-first-run', '--hide-scrollbars',
    `--user-data-dir=${join(out, `.profile-${name}`)}`, '--window-size=1100,740', '--virtual-time-budget=4000',
    `--blink-settings=preferredColorScheme=${scheme}`, `--screenshot=${shot}`, url,
  ])
  console.log(shot)
}
server.close()

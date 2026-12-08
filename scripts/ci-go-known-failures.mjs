#!/usr/bin/env node
// Corre `go test -json ./...` en engine/ y compara los fallos con una lista de
// fallos conocidos (TASK-073). Un fallo nuevo rompe el trabajo; una entrada de
// la lista que ya pasa avisa para quitarla.
//
// Uso: node scripts/ci-go-known-failures.mjs <lista> [-- <banderas de go test>]
// Cada línea de la lista es un paquete (`internal/run`) o una prueba
// (`internal/run TestX`). Las líneas con # son comentarios.
import { spawn } from 'node:child_process'
import { readFileSync } from 'node:fs'
import { resolve, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const [listPath, ...rest] = process.argv.slice(2)
if (!listPath) {
  console.error('uso: ci-go-known-failures.mjs <lista> [-- banderas]')
  process.exit(2)
}
const extra = rest[0] === '--' ? rest.slice(1) : rest
const mod = 'github.com/diegobermudez03/agent-helper/engine/'
const short = (p) => (p.startsWith(mod) ? p.slice(mod.length) : p === mod.slice(0, -1) ? '.' : p)

const known = new Set(
  readFileSync(resolve(root, listPath), 'utf8')
    .split('\n')
    .map((l) => l.replace(/#.*/, '').trim())
    .filter(Boolean)
    .map((l) => l.split(/\s+/).join(' ')),
)

const failed = new Set() // "pkg" o "pkg Test"
const passed = new Set()
const pkgBuildFail = new Set()
let buffer = ''
const outputs = new Map() // "pkg Test" o "pkg" -> texto
const child = spawn('go', ['test', '-json', '-count=1', ...extra, './...'], {
  cwd: resolve(root, 'engine'),
  stdio: ['ignore', 'pipe', 'inherit'],
})
child.stdout.on('data', (d) => {
  buffer += d
  let i
  while ((i = buffer.indexOf('\n')) >= 0) {
    handle(buffer.slice(0, i))
    buffer = buffer.slice(i + 1)
  }
})
function handle(line) {
  let e
  try {
    e = JSON.parse(line)
  } catch {
    if (line.trim()) console.log(line)
    return
  }
  if (e.Action === 'output' && e.Output) process.stdout.write(e.Output)
  if (!e.Package) return
  const pkg = short(e.Package)
  if (e.Action === 'output' && e.Output) {
    const k = e.Test ? `${pkg} ${e.Test}` : pkg
    outputs.set(k, ((outputs.get(k) ?? '') + e.Output).slice(-1500))
  }
  if (e.Action === 'fail') {
    if (e.Test) failed.add(`${pkg} ${e.Test}`)
    else pkgBuildFail.add(pkg)
  } else if (e.Action === 'pass' && e.Test) passed.add(`${pkg} ${e.Test}`)
  else if (e.Action === 'pass') passed.add(pkg)
}
child.on('close', () => {
  // Un paquete que falla sin pruebas fallidas no compiló o murió: cuenta como paquete.
  const pkgsWithFailedTests = new Set([...failed].map((f) => f.split(' ')[0]))
  const failures = new Set(failed)
  for (const p of pkgBuildFail) if (!pkgsWithFailedTests.has(p)) failures.add(p)
  const covered = (f) => known.has(f) || known.has(f.split(' ')[0])
  const fresh = [...failures].filter((f) => !covered(f)).sort()
  const stale = [...known].filter((k) => {
    if (k.includes(' ')) return passed.has(k)
    // paquete: debe haber pasado completo
    return passed.has(k) && !failures.has(k) && ![...failed].some((f) => f.startsWith(k + ' '))
  })
  for (const k of stale.sort()) console.log(`::warning::${k} está en la lista de fallos conocidos pero ya pasa: quítala de ${listPath}`)
  if (fresh.length) {
    // Las anotaciones se cortan en 10: un resumen con todos los nombres.
    const all = `${fresh.length} fallo(s) nuevo(s):\n${fresh.join('\n')}`.slice(0, 3800).replace(/%/g, '%25').replace(/\n/g, '%0A')
    console.log(`::error title=Resumen::${all}`)
    // Las anotaciones se cortan en 4096 caracteres: los paquetes van aparte y cortos.
    const pk = new Map()
    for (const f of fresh) pk.set(f.split(' ')[0], (pk.get(f.split(' ')[0]) ?? 0) + 1)
    console.log(`::error title=Paquetes::${[...pk].map(([k, v]) => `${k} ${v}`).join('%0A')}`)
    for (const f of fresh.slice(0, 5)) {
      // Las anotaciones se leen sin entrar al registro: llevan el final de la salida.
      const tail = (outputs.get(f) ?? '').trim().split('\n').slice(-12).join('\n')
      const msg = `Fallo nuevo: ${f}\n${tail}`.replace(/%/g, '%25').replace(/\r/g, '%0D').replace(/\n/g, '%0A')
      console.log(`::error::${msg}`)
    }
    console.log(`\n${fresh.length} fallo(s) nuevo(s) fuera de ${listPath}`)
    process.exit(1)
  }
  console.log(`\nSin fallos nuevos (${failures.size} conocidos, ${stale.length} ya pasan).`)
})

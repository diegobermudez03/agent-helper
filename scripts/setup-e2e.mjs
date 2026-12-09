// Prueba del instalador de Windows (TASK-046, ADR-0052), sin tocar la
// instalación ni los datos del usuario:
//
//   node scripts/setup-e2e.mjs
//
// 1. Arma el instalador (scripts/build-windows-setup.ps1).
// 2. Lo instala en silencio en una carpeta temporal (/DIR), con una carpeta
//    de datos falsa (AGENT_HELPER_DIR): binarios, manifiesto del host,
//    registro en HKCU y VERSION.
// 3. Comprueba que el motor y el puente arrancan y que lo instalado no lleva
//    la marca de descarga (Zone.Identifier).
// 4. Instala encima con el motor en marcha: se reemplaza sin fallar.
// 5. Desinstala en silencio: no quedan archivos ni registro, y los datos se
//    conservan.
// 6. Reinstala y desinstala con /DELETEDATA=1: los datos sí se borran.
//
// El registro del host es del usuario (no del perfil de Chrome): se guarda lo
// que hubiera y se devuelve al terminar.
import { execFileSync, spawn } from 'node:child_process'
import { existsSync, mkdirSync, openSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { testBase } from './e2e-platform.mjs'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const HOST = 'io.github.diegobermudez03.agent_helper'
const REG_KEY = `HKCU\\Software\\Google\\Chrome\\NativeMessagingHosts\\${HOST}`

if (process.platform !== 'win32') {
  console.log('setup e2e: solo en Windows')
  process.exit(0)
}

let failed = false
const check = (cond, what) => {
  console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`)
  if (!cond) failed = true
}
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
const ps = (cmd) => execFileSync('powershell.exe', ['-NoLogo', '-NonInteractive', '-NoProfile', '-Command', cmd], { encoding: 'utf8' })

function regRead() {
  try {
    const out = execFileSync('reg.exe', ['query', REG_KEY, '/ve'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
    const m = out.match(/REG_SZ\s+(.+)/)
    return m ? m[1].trim() : ''
  } catch {
    return ''
  }
}

const base = testBase('setupe2e')
const appDir = join(base, 'app')
const dataDir = join(base, 'data')
mkdirSync(dataDir, { recursive: true })
const previousReg = regRead()
const env = { ...process.env, AGENT_HELPER_DIR: dataDir }

// Al instalar/desinstalar, Inno lanza un proceso que vuelve enseguida: hay
// que esperar a que el de verdad termine.
function run(exe, args) {
  execFileSync(exe, args, { env, stdio: 'inherit' })
}

try {
  console.log('armando el instalador…')
  const out = execFileSync('powershell.exe', ['-NoLogo', '-NonInteractive', '-NoProfile', '-ExecutionPolicy', 'Bypass',
    '-File', join(root, 'scripts/build-windows-setup.ps1'), '-Out', join(base, 'dist')], { encoding: 'utf8' })
  const setup = join(base, 'dist', 'agent-helper-windows-amd64-setup.exe')
  check(existsSync(setup), `el instalador se armó (${out.trim()})`)

  // 1. Instalar.
  run(setup, ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', `/DIR=${appDir}`, '/LOG=' + join(base, 'install.log')])
  for (const f of ['bin\\agentd.exe', 'bin\\agentd-host.exe', 'bin\\uv.exe', 'bin\\uvx.exe', 'THIRD_PARTY_NOTICES.txt', 'VERSION', `${HOST}.json`]) {
    check(existsSync(join(appDir, f)), `instalado: ${f}`)
  }
  const manifest = JSON.parse(readFileSync(join(appDir, `${HOST}.json`), 'utf8'))
  check(manifest.name === HOST && manifest.path === join(appDir, 'bin', 'agentd-host.exe') && manifest.type === 'stdio',
    `el manifiesto apunta al puente instalado (${manifest.path})`)
  check(manifest.allowed_origins.length === 1 && manifest.allowed_origins[0].startsWith('chrome-extension://'),
    `el manifiesto autoriza la extensión (${manifest.allowed_origins.join(', ')})`)
  check(regRead() === join(appDir, `${HOST}.json`), `el registro apunta al manifiesto (${regRead()})`)

  const version = readFileSync(join(appDir, 'VERSION'), 'utf8').trim()
  const engineVersion = execFileSync(join(appDir, 'bin', 'agentd.exe'), ['--version'], { encoding: 'utf8' })
  check(engineVersion.includes(version), `el motor arranca y dice su versión (${engineVersion.trim()})`)
  const hostVersion = execFileSync(join(appDir, 'bin', 'agentd-host.exe'), ['--version'], { encoding: 'utf8' })
  check(hostVersion.includes(version), `el puente arranca y dice su versión (${hostVersion.trim()})`)

  // Marca de descarga: lo que copia el instalador no la lleva.
  const zone = ps(`Get-Item -LiteralPath '${join(appDir, 'bin', 'agentd.exe')}' -Stream * | ForEach-Object { $_.Stream }`)
  check(!zone.includes('Zone.Identifier'), `lo instalado no lleva marca de descarga (${zone.trim().split('\n').join(' ') || 'sin flujos'})`)

  // 2. Instalar encima con el motor en marcha.
  const engineLog = openSync(join(base, 'engine.log'), 'a')
  const engine = spawn(join(appDir, 'bin', 'agentd.exe'), ['serve', '--dir', dataDir, '--keyring', 'memory', '--trash', 'off'],
    { env, stdio: ['ignore', engineLog, engineLog], detached: true })
  // existsSync() no ve un socket de dominio Unix en Windows (stat falla):
  // hay que mirar la carpeta.
  const serving = () => readdirSync(dataDir).includes('agentd.sock')
  for (let i = 0; i < 100 && !serving(); i++) await sleep(100)
  check(serving(), `el motor instalado sirve su socket (${readFileSync(join(base, 'engine.log'), 'utf8').trim()})`)
  run(setup, ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', `/DIR=${appDir}`, '/LOG=' + join(base, 'update.log')])
  check(existsSync(join(appDir, 'bin', 'agentd.exe')), 'actualizar con el motor en marcha deja el binario nuevo')
  try { process.kill(engine.pid) } catch {}
  await sleep(300)

  // 3. Desinstalar conservando los datos.
  writeFileSync(join(dataDir, 'agentd.db'), 'datos de prueba')
  const uninstaller = join(appDir, 'unins000.exe')
  check(existsSync(uninstaller), 'el desinstalador queda instalado')
  run(uninstaller, ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART'])
  for (let i = 0; i < 100 && existsSync(join(appDir, 'bin', 'agentd.exe')); i++) await sleep(100)
  check(!existsSync(join(appDir, 'bin', 'agentd.exe')), 'desinstalar quita los binarios')
  check(regRead() === '', 'desinstalar quita el registro del host')
  check(existsSync(join(dataDir, 'agentd.db')), 'desinstalar conserva los datos')

  // 4. Reinstalar y desinstalar borrando los datos.
  run(setup, ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', `/DIR=${appDir}`])
  check(existsSync(join(appDir, 'bin', 'agentd.exe')), 'reinstalar vuelve a dejar los binarios')
  run(join(appDir, 'unins000.exe'), ['/VERYSILENT', '/SUPPRESSMSGBOXES', '/NORESTART', '/DELETEDATA=1'])
  for (let i = 0; i < 100 && existsSync(join(dataDir, 'agentd.db')); i++) await sleep(100)
  check(!existsSync(join(dataDir, 'agentd.db')), 'desinstalar con /DELETEDATA=1 borra los datos')
} catch (err) {
  console.error(err)
  failed = true
} finally {
  try {
    if (previousReg) execFileSync('reg.exe', ['add', REG_KEY, '/ve', '/d', previousReg, '/f'], { stdio: 'ignore' })
    else execFileSync('reg.exe', ['delete', REG_KEY, '/f'], { stdio: 'ignore' })
  } catch {}
  await sleep(500)
  if (!process.env.E2E_KEEP) rmSync(base, { recursive: true, force: true })
  else console.log('se conserva', base)
}
console.log(failed ? 'setup e2e: FAILED' : 'setup e2e: passed')
process.exit(failed ? 1 : 0)

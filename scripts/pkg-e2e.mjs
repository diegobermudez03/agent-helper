// Prueba de punta a punta del instalador .pkg de macOS (TASK-079, ADR-0051)
// con el instalador real del sistema y Chrome real headless, en una carpeta
// personal falsa en /tmp:
//
//   node scripts/pkg-e2e.mjs
//
// 1. Arma dos paquetes (versiones 1 y 2) con scripts/build-macos-pkg.sh y les
//    pone la marca de cuarentena de una descarga de Chrome.
// 2. Instala el 1 con `installer -target CurrentUserHomeDirectory` y HOME
//    falso: sin contraseña, y nada toca la carpeta personal real (ni sus
//    recibos ni el registro del host).
// 3. Chrome, con su carpeta de datos en ese HOME, carga la extensión de
//    desarrollo y saluda al motor: el host instalado lanza el motor instalado
//    bajo launchd; la prueba gratuita empieza (motor con licencia aplicada).
// 4. Instala el 2 encima con Chrome abierto: el host reinicia el motor con la
//    versión nueva y la prueba conserva su fecha.
// 5. Desinstala sin borrar datos, reinstala (la prueba sigue) y desinstala
//    con --delete-data.
// El Python y el Node reales los prueba Juan Diego en el equipo limpio
// (docs/validacion/macos-pkg-limpio.md); aquí el motor no los descarga.
import { spawn, execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, rmSync, readFileSync, existsSync, copyFileSync, statSync, realpathSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

if (process.platform !== 'darwin') {
  console.log('El instalador .pkg es solo de macOS; en Windows, scripts/setup-e2e.mjs.')
  process.exit(0)
}

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const chromeBin = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const devId = 'hnpdfckddgpkleccllneojefccdpmefn'
const hostName = 'io.github.diegobermudez03.agent_helper'
const pkgId = 'io.github.diegobermudez03.agent_helper.engine'

// Ruta resuelta (/private/tmp): es la que el instalador da como destino.
const base = realpathSync(mkdtempSync('/tmp/pkge2e'))
const home = join(base, 'home')
const appSupport = join(home, 'Library/Application Support')
const appDir = join(appSupport, 'AgentHelper')
const binDir = join(appDir, 'bin')
const chromeData = join(appSupport, 'Google/Chrome')
const manifestPath = join(chromeData, 'NativeMessagingHosts', hostName + '.json')
const engineDir = join(appSupport, 'agent-helper')
mkdirSync(home)

let failed = false
const check = (cond, what) => { console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`); if (!cond) failed = true }
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
// El motor no descarga Python ni Node, guarda los secretos en memoria, no usa
// la papelera y aplica la licencia (para ver que la prueba sobrevive).
// AGENT_HELPER_KEEP_KEYCHAIN: el desinstalador no toca el llavero real.
const env = {
  ...process.env, HOME: home, CFFIXED_USER_HOME: home,
  AGENTD_UV: 'off', AGENTD_NODE: 'off', AGENTD_KEYRING: 'memory', AGENTD_TRASH: 'off', AGENTD_LICENSE: 'enforce',
  AGENT_HELPER_KEEP_KEYCHAIN: '1',
}
const run = (cmd, args) => execFileSync(cmd, args, { env, encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] })
const xattrs = (p) => execFileSync('xattr', [p], { encoding: 'utf8' }).trim()
const quarantined = (p) => { try { execFileSync('xattr', ['-p', 'com.apple.quarantine', p], { stdio: 'ignore' }); return true } catch { return false } }
const engineRunning = () => { try { execFileSync('pgrep', ['-f', `${binDir}/agentd serve`], { stdio: 'ignore' }); return true } catch { return false } }
// pkgutil sale con 1 si el volumen no tiene ningún recibo.
const receipts = (args) => { try { return run('pkgutil', [...args, '--pkgs']).split('\n') } catch { return [] } }
const realReceipt = () => receipts([]).includes(pkgId)
const realManifest = join(process.env.HOME, 'Library/Application Support/Google/Chrome/NativeMessagingHosts', hostName + '.json')
const fingerprint = (p) => (existsSync(p) ? `${statSync(p).mtimeMs}:${readFileSync(p, 'utf8')}` : 'none')

// 1. Dos versiones "descargadas".
const pkgs = {}
for (const n of [1, 2]) {
  const out = join(base, `out${n}`)
  const log = execFileSync(join(root, 'scripts/build-macos-pkg.sh'), ['--out', out, '--version', `0.9.${n}-e2e`], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] })
  const version = log.match(/\((.+)\)\s*$/)[1]
  const dl = join(base, `Downloads${n}`)
  mkdirSync(dl)
  const file = join(dl, 'agent-helper-darwin-arm64.pkg')
  copyFileSync(join(out, 'agent-helper-darwin-arm64.pkg'), file)
  execFileSync('xattr', ['-w', 'com.apple.quarantine', `0083;${Math.floor(Date.now() / 1000).toString(16)};Chrome;`, file])
  pkgs[n] = { file, version }
}
check(quarantined(pkgs[1].file), 'downloaded pkg is quarantined')
let assess = ''
try { assess = execFileSync('spctl', ['--assess', '--type', 'install', '-vv', pkgs[1].file], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'pipe'] }) } catch (e) { assess = `${e.stdout}${e.stderr}` }
check(/rejected/.test(assess), `Gatekeeper does not accept the unsigned pkg by itself: the person uses "Open Anyway" (${assess.trim().split('\n').pop()})`)
const files = execFileSync('pkgutil', ['--payload-files', pkgs[1].file], { encoding: 'utf8' })
check(['agentd', 'agentd-host', 'uv', 'uvx'].every((b) => files.includes(`./Library/Application Support/AgentHelper/bin/${b}`)) && files.includes('AgentHelper/uninstall.sh') && files.includes('AgentHelper/THIRD_PARTY_NOTICES.txt'),
  'payload carries engine, host, uv, uvx, the uninstaller and the third-party notices')
const receiptBefore = realReceipt()
const manifestBefore = fingerprint(realManifest)

let chrome
const install = (n) => run('installer', ['-pkg', pkgs[n].file, '-target', 'CurrentUserHomeDirectory'])

// Chrome con la carpeta personal falsa; probe() saluda al motor y lee la licencia.
async function startChrome() {
  chrome = spawn(chromeBin, [
    '--headless=new', '--no-first-run', '--no-default-browser-check', '--use-mock-keychain', `--user-data-dir=${chromeData}`,
    '--remote-debugging-pipe', '--enable-unsafe-extension-debugging', 'about:blank',
  ], { env, stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] })
  let buf = '', nextId = 0
  const pending = new Map()
  chrome.stdio[4].on('data', (d) => {
    buf += d
    for (let i; (i = buf.indexOf('\0')) >= 0; buf = buf.slice(i + 1)) {
      const msg = JSON.parse(buf.slice(0, i))
      if (msg.id && pending.has(msg.id)) { pending.get(msg.id)(msg); pending.delete(msg.id) }
    }
  })
  const cdp = (method, params = {}, sessionId) => new Promise((ok, fail) => {
    const id = ++nextId
    pending.set(id, (m) => (m.error ? fail(new Error(`${method}: ${m.error.message}`)) : ok(m.result)))
    chrome.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + '\0')
  })
  const { id } = await cdp('Extensions.loadUnpacked', { path: join(root, 'extension/agent-helper') })
  check(id === devId, `development extension loads with its fixed id ${id}`)
  let worker
  for (let i = 0; i < 40 && !worker; i++) {
    const { targetInfos } = await cdp('Target.getTargets')
    worker = targetInfos.find((t) => t.type === 'service_worker' && t.url.startsWith(`chrome-extension://${id}/`))
    if (!worker) await sleep(250)
  }
  if (!worker) throw new Error('service worker of the extension not found')
  const { sessionId } = await cdp('Target.attachToTarget', { targetId: worker.targetId, flatten: true })
  // Un puerto propio, aparte del de background.js: hello y license.status.
  const expression = `new Promise((resolve) => {
    const port = chrome.runtime.connectNative(${JSON.stringify(hostName)})
    const replies = []
    port.onMessage.addListener((m) => {
      replies.push(m)
      if (m.id === 1 && !m.error) return port.postMessage({ id: 2, method: 'license.status' })
      port.disconnect(); resolve({ replies })
    })
    port.onDisconnect.addListener(() => resolve({ replies, closed: chrome.runtime.lastError?.message ?? 'closed' }))
    port.postMessage({ id: 1, method: 'hello', params: { protocol: 4, client: 'pkg-e2e' } })
  })`
  return async () => {
    const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, sessionId)
    const res = r.result.value
    console.log('probe:', JSON.stringify(res))
    return { hello: res.replies?.[0]?.result, license: res.replies?.[1]?.result }
  }
}

const label = () => execFileSync('plutil', ['-extract', 'Label', 'raw', join(engineDir, 'agentd.plist')]).toString().trim()
const jobLoaded = (l) => execFileSync('launchctl', ['list']).toString().split('\n').some((x) => x.endsWith('\t' + l))
let jobLabel = ''

try {
  // 2. Instalar la versión 1.
  install(1)
  check(['agentd', 'agentd-host', 'uv', 'uvx'].every((b) => existsSync(join(binDir, b))), 'installer put the binaries in ~/Library/Application Support/AgentHelper/bin')
  check(['agentd', 'agentd-host', 'uv', 'uvx', '../uninstall.sh'].every((b) => xattrs(join(binDir, b)) === ''), 'installed files carry no extended attributes (no quarantine)')
  check(['agentd', 'agentd-host', 'uv', 'uvx'].every((b) => { try { execFileSync('codesign', ['-v', join(binDir, b)], { stdio: 'ignore' }); return true } catch { return false } }),
    'installed binaries have a valid ad hoc signature')
  check(statSync(join(binDir, 'agentd')).uid === process.getuid(), 'installed files belong to the user')
  const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'))
  check(manifest.path === join(binDir, 'agentd-host'), 'host manifest points to the installed host')
  check(JSON.stringify(manifest.allowed_origins) === JSON.stringify([`chrome-extension://${devId}/`]), 'a development package authorizes only the development extension')
  check(receipts(['--volume', home]).includes(pkgId), 'the receipt lives in the (fake) home')
  check(realReceipt() === receiptBefore && fingerprint(realManifest) === manifestBefore, 'the real home is untouched (receipts and host registration)')
  check(readFileSync(join(appDir, 'VERSION'), 'utf8').trim() === pkgs[1].version, `installed version ${pkgs[1].version}`)

  // 3. Chrome habla con el motor instalado.
  const probe = await startChrome()
  const first = await probe()
  check(first.hello?.engine === pkgs[1].version && first.hello?.pid > 0, `the installed engine answers (${first.hello?.engine})`)
  check(engineRunning(), 'the engine running is the installed one')
  jobLabel = label()
  check(jobLoaded(jobLabel), `the engine runs as launchd job ${jobLabel}`)
  let mark = ''
  try { mark = execFileSync('xattr', ['-p', 'com.apple.quarantine', join(engineDir, 'agentd.db')], { stdio: ['ignore', 'pipe', 'ignore'] }).toString() } catch {}
  check(mark === '', `engine files carry no quarantine mark (${mark.trim() || 'none'})`)
  const trial = first.license?.trial_started_at
  check(first.license?.enforced && trial > 0, 'the free trial started on the first contact from the extension')

  // 4. Actualizar con Chrome abierto y el motor en marcha.
  const oldPid = first.hello.pid
  install(2)
  check(readFileSync(join(appDir, 'VERSION'), 'utf8').trim() === pkgs[2].version, `update installed ${pkgs[2].version}`)
  check(xattrs(join(binDir, 'agentd')) === '', 'updated binaries carry no extended attributes')
  let second = {}
  for (let i = 0; i < 20; i++) {
    second = await probe()
    if (second.hello?.engine === pkgs[2].version) break
    await sleep(500)
  }
  check(second.hello?.engine === pkgs[2].version && second.hello.pid !== oldPid, `after the update the host runs the new engine (${second.hello?.engine}, pid ${second.hello?.pid})`)
  check(second.license?.trial_started_at === trial, 'the update keeps the trial start date (data and license kept)')

  // 5. Desinstalar sin borrar datos, reinstalar y desinstalar con datos.
  chrome.kill()
  chrome = null
  run('bash', [join(appDir, 'uninstall.sh')])
  await sleep(300)
  check(!existsSync(appDir) && !existsSync(manifestPath), 'uninstall removes binaries and host registration')
  check(!receipts(['--volume', home]).includes(pkgId), 'uninstall forgets the receipt')
  check(!engineRunning() && !jobLoaded(jobLabel), 'uninstall stops the engine and unloads its launchd job')
  check(existsSync(join(engineDir, 'agentd.db')), 'uninstall keeps the engine data by default')

  install(2)
  const probe2 = await startChrome()
  const third = await probe2()
  check(third.hello?.engine === pkgs[2].version, 'reinstalling after an uninstall works')
  check(third.license?.trial_started_at === trial, 'a reinstall keeps the trial (no new trial by reinstalling)')
  chrome.kill()
  chrome = null
  run('bash', [join(appDir, 'uninstall.sh'), '--delete-data'])
  await sleep(300)
  check(!existsSync(engineDir) && !existsSync(appDir), '--delete-data removes the engine data too')
} catch (err) {
  console.error(err)
  failed = true
} finally {
  chrome?.kill()
  try { execFileSync('pkill', ['-TERM', '-f', `${binDir}/agentd`]) } catch {}
  if (jobLabel) try { execFileSync('launchctl', ['bootout', `gui/${process.getuid()}/${jobLabel}`], { stdio: 'ignore' }) } catch {}
  await sleep(500)
  rmSync(base, { recursive: true, force: true })
}
console.log(failed ? 'pkg e2e: FAILED' : 'pkg e2e: passed')
process.exit(failed ? 1 : 0)

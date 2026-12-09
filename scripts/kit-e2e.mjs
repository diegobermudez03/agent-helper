// Prueba de punta a punta del kit de validación (TASK-017) en Chrome real
// headless, con una carpeta personal falsa en /tmp:
//
//   node scripts/kit-e2e.mjs
//
// 1. Arma el kit (scripts/build-tester-kit.sh) y lo descomprime marcándolo
//    como descargado de internet (com.apple.quarantine), como le llega a un
//    tester.
// 2. Corre instalar.sh con HOME apuntando a /tmp: nada toca la instalación
//    de desarrollo ni los datos reales.
// 3. Abre Chrome con su carpeta de datos dentro de ese HOME (ahí busca el
//    manifiesto del host), carga la extensión instalada y, desde su service
//    worker, saluda al motor por Native Messaging: el host instalado lanza el
//    motor instalado.
// 4. Reinstala con --reiniciar-practica y desinstala con --borrar-datos.
import { spawn, execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, rmSync, readFileSync, writeFileSync, existsSync, readdirSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

if (process.platform !== 'darwin') {
  console.log('El kit de prueba es solo de macOS; en Windows, scripts/setup-e2e.mjs.')
  process.exit(0)
}

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const chromeBin = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const expectedId = 'hnpdfckddgpkleccllneojefccdpmefn'
const hostName = 'io.github.diegobermudez03.agent_helper'

const base = mkdtempSync('/tmp/kite2e')
const home = join(base, 'home')
const appSupport = join(home, 'Library/Application Support')
const binDir = join(appSupport, 'AgentHelper/bin')
const chromeData = join(appSupport, 'Google/Chrome')
const manifestPath = join(chromeData, 'NativeMessagingHosts', hostName + '.json')
const engineDir = join(appSupport, 'agent-helper')
const work = join(home, 'AgentHelper')
mkdirSync(home)

let failed = false
const check = (cond, what) => { console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`); if (!cond) failed = true }
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
// AGENTD_UV=off: el motor instalado no descarga el Python incluido en la
// prueba (eso lo prueba Juan Diego a mano, TASK-031); sí se comprueba que uv
// queda instalado.
// AGENT_HELPER_KEEP_KEYCHAIN: el desinstalador no toca el llavero (real aunque HOME sea falso).
const env = { ...process.env, HOME: home, AGENTD_UV: 'off', AGENT_HELPER_KEEP_KEYCHAIN: '1' }
const sh = (file, args = []) => execFileSync('bash', [file, ...args], { env, encoding: 'utf8' })
const quarantined = (p) => { try { execFileSync('xattr', ['-p', 'com.apple.quarantine', p], { stdio: 'ignore' }); return true } catch { return false } }
const engineRunning = () => { try { execFileSync('pgrep', ['-f', `${binDir}/agentd serve`], { stdio: 'ignore' }); return true } catch { return false } }

// 1. Kit "descargado".
const out = join(base, 'out')
execFileSync(join(root, 'scripts/build-tester-kit.sh'), ['--out', out], { stdio: ['ignore', 'ignore', 'inherit'] })
const zip = readdirSync(out).find((f) => f.endsWith('.zip'))
const dl = join(base, 'Downloads')
mkdirSync(dl)
execFileSync('ditto', ['-x', '-k', join(out, zip), dl])
const kit = join(dl, zip.replace(/\.zip$/, ''))
const qtn = `0083;${Math.floor(Date.now() / 1000).toString(16)};Chrome;`
execFileSync('find', [kit, '-exec', 'xattr', '-w', 'com.apple.quarantine', qtn, '{}', ';'])
check(quarantined(join(kit, 'bin/agentd-host')), 'downloaded kit is quarantined')

let chrome
try {
  // 2. Instalar.
  const log = sh(join(kit, 'instalar.sh'))
  check(log.includes('quedó instalado'), 'instalar.sh finished')
  const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'))
  check(manifest.path === join(binDir, 'agentd-host'), 'host manifest points to the installed host')
  check(JSON.stringify(manifest.allowed_origins) === JSON.stringify([`chrome-extension://${expectedId}/`]), 'only the Agent Helper extension may use the host')
  check(!quarantined(join(binDir, 'agentd-host')) && !quarantined(join(binDir, 'agentd')), 'installed binaries are not quarantined')
  check(['uv', 'uvx'].every((b) => existsSync(join(binDir, b)) && !quarantined(join(binDir, b))), 'uv and uvx installed next to the engine, not quarantined')
  check(existsSync(join(kit, 'THIRD_PARTY_NOTICES.txt')), 'kit carries the third-party notices')
  check(existsSync(join(kit, 'licencias/uv-LICENSE-MIT')) && existsSync(join(kit, 'licencias/uv-LICENSE-APACHE')), 'kit carries the uv licenses')
  check(!quarantined(join(work, 'extension/manifest.json')), 'installed extension is not quarantined')
  check(existsSync(join(work, 'practica/gastos-noviembre.csv')), 'practice files copied')
  const extManifest = JSON.parse(readFileSync(join(work, 'extension/manifest.json'), 'utf8'))
  check(extManifest.content_scripts[0].matches.every((m) => !m.includes('127.0.0.1')), 'kit extension has no test-site matches')
  check(['sidepanel/panel.html', 'sidepanel/panel.js', 'sidepanel/panel.css', 'i18n.js', 'install.js', 'background.js', '_locales/en/messages.json', '_locales/es/messages.json', '_locales/pt_BR/messages.json', '_locales/fr/messages.json', ...extManifest.content_scripts[0].js].every((f) => existsSync(join(work, 'extension', f))),
    'kit extension has the side panel, the catalogs and every content script')

  // 3. Chrome real con la carpeta personal falsa.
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

  const { id } = await cdp('Extensions.loadUnpacked', { path: join(work, 'extension') })
  check(id === expectedId, `installed extension loads with its fixed id ${id}`)
  let worker
  for (let i = 0; i < 40 && !worker; i++) {
    const { targetInfos } = await cdp('Target.getTargets')
    worker = targetInfos.find((t) => t.type === 'service_worker' && t.url.startsWith(`chrome-extension://${id}/`))
    if (!worker) await sleep(250)
  }
  if (!worker) throw new Error('service worker of the extension not found')
  const { sessionId } = await cdp('Target.attachToTarget', { targetId: worker.targetId, flatten: true })
  // Un puerto propio, aparte del que usa background.js: hello y ping.
  const probe = `new Promise((resolve) => {
    const port = chrome.runtime.connectNative(${JSON.stringify(hostName)})
    const replies = []
    port.onMessage.addListener((m) => {
      replies.push(m)
      if (m.id === 1 && !m.error) return port.postMessage({ id: 2, method: 'ping' })
      port.disconnect(); resolve({ replies })
    })
    port.onDisconnect.addListener(() => resolve({ replies, closed: chrome.runtime.lastError?.message ?? 'closed' }))
    port.postMessage({ id: 1, method: 'hello', params: { protocol: 4, client: 'kit-e2e' } })
  })`
  const r = await cdp('Runtime.evaluate', { expression: probe, awaitPromise: true, returnByValue: true }, sessionId)
  const res = r.result.value
  console.log('probe:', JSON.stringify(res))
  check(res.replies?.[0]?.result?.pid > 0, 'hello answered through the installed host')
  check(res.replies?.[1]?.id === 2 && !res.replies[1].error, 'ping answered by the engine')
  check(engineRunning(), 'the engine running is the installed one')
  check(existsSync(join(engineDir, 'agentd-host.log')), 'engine data lives in the (fake) home')
  // ADR-0032: el motor corre bajo launchd y escribe sin la marca de cuarentena de Chrome.
  let mark = ''
  try {
    mark = execFileSync('xattr', ['-p', 'com.apple.quarantine', join(engineDir, 'agentd.db')], { stdio: ['ignore', 'pipe', 'ignore'] }).toString()
  } catch {}
  check(mark === '', `engine files carry no quarantine mark (${mark.trim() || 'none'})`)
  const label = execFileSync('plutil', ['-extract', 'Label', 'raw', join(engineDir, 'agentd.plist')]).toString().trim()
  const jobLoaded = () => execFileSync('launchctl', ['list']).toString().split('\n').some((l) => l.endsWith('\t' + label))
  check(jobLoaded(), `the engine runs as launchd job ${label}`)

  chrome.kill()
  chrome = null

  // 4. Reinstalar con la práctica limpia: detiene el motor y guarda la práctica anterior.
  writeFileSync(join(work, 'practica/gastos-noviembre.csv'), 'editado\n')
  sh(join(kit, 'instalar.sh'), ['--reiniciar-practica'])
  await sleep(500)
  check(!engineRunning(), 'reinstalling stops the old engine')
  check(readFileSync(join(work, 'practica/gastos-noviembre.csv'), 'utf8').startsWith('fecha,'), 'practice files reset')
  const saved = readdirSync(work).find((f) => f.startsWith('practica-anterior-'))
  check(saved && readFileSync(join(work, saved, 'gastos-noviembre.csv'), 'utf8') === 'editado\n', 'previous practice folder kept with a date')
  sh(join(kit, 'instalar.sh'))
  check(readdirSync(work).filter((f) => f.startsWith('practica-anterior-')).length === 1, 'a plain reinstall leaves the practice folder alone')

  // Desinstalar sin y con datos.
  mkdirSync(join(engineDir, 'pyenv', 'envs'), { recursive: true })
  mkdirSync(join(engineDir, 'nodeenv', 'npm-cache'), { recursive: true })
  sh(join(kit, 'desinstalar.sh'))
  check(!existsSync(join(engineDir, 'pyenv')), 'uninstall removes the bundled Python')
  check(!existsSync(join(engineDir, 'nodeenv')), 'uninstall removes the bundled Node.js and its npm cache')
  check(!jobLoaded(), 'uninstall unloads the launchd job')
  check(!existsSync(manifestPath) && !existsSync(binDir) && !existsSync(join(work, 'extension')), 'uninstall removes host, binaries and extension copy')
  check(existsSync(engineDir) && existsSync(join(work, 'practica')), 'uninstall keeps data by default')
  sh(join(kit, 'desinstalar.sh'), ['--borrar-datos'])
  check(!existsSync(engineDir) && !existsSync(work), '--borrar-datos removes engine data and ~/AgentHelper')
} catch (err) {
  console.error(err)
  failed = true
} finally {
  chrome?.kill()
  try { execFileSync('pkill', ['-TERM', '-f', `${binDir}/agentd serve`]) } catch {}
  await sleep(500)
  rmSync(base, { recursive: true, force: true })
}
console.log(failed ? 'kit e2e: FAILED' : 'kit e2e: passed')
process.exit(failed ? 1 : 0)

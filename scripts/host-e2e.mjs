// Prueba de punta a punta del host de Native Messaging (TASK-012) en Chrome
// real, sin tocar el perfil ni el motor del usuario:
//
//   node scripts/host-e2e.mjs
//
// 1. Crea un perfil de Chrome y un directorio del motor en /tmp.
// 2. Registra el host en ese perfil (scripts/register-host.sh --profile), con
//    los binarios también en /tmp: Chrome no puede ejecutarlos en ~/Documents.
// 3. Abre Chrome headless con --remote-debugging-pipe y carga
//    extension/host-test con Extensions.loadUnpacked (Chrome de marca ignora
//    --load-extension).
// 4. Llama a selfTest() en el service worker: hello y ping a través del host,
//    que lanza agentd. Lo repite para comprobar que el segundo puerto reutiliza
//    el motor.
// 5. Detiene el motor y borra el perfil.
import { spawn, execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdtempSync, rmSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const chromeBin = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const extDir = join(root, 'extension/host-test')
const expectedId = 'pjblliehkdopjgodmphmpkmchkofknmd'

const base = mkdtempSync('/tmp/nme2e')
const profile = join(base, 'profile')
const engineDir = join(base, 'engine')
// unloadJob descarga el trabajo de launchd del motor de prueba (etiqueta de
// enginelink.JobLabel): matar el proceso no basta y quedaría registrado.
const unloadJob = (dir) => {
  const label = 'dev.agenthelper.agentd.' + createHash('sha256').update(dir).digest('hex').slice(0, 16)
  try { execFileSync('launchctl', ['bootout', `gui/${process.getuid()}/${label}`], { stdio: 'ignore' }) } catch {}
}

execFileSync(join(root, 'scripts/register-host.sh'), ['--profile', profile, '--engine-dir', engineDir, '--bin-dir', join(base, 'bin')], { stdio: 'inherit' })

const chrome = spawn(chromeBin, [
  '--headless=new', '--no-first-run', '--no-default-browser-check', `--user-data-dir=${profile}`,
  '--remote-debugging-pipe', '--enable-unsafe-extension-debugging', 'about:blank',
], { stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] })

let buf = ''
let nextId = 0
const pending = new Map()
chrome.stdio[4].on('data', (d) => {
  buf += d
  for (let i; (i = buf.indexOf('\0')) >= 0; buf = buf.slice(i + 1)) {
    const msg = JSON.parse(buf.slice(0, i))
    if (msg.id && pending.has(msg.id)) {
      pending.get(msg.id)(msg)
      pending.delete(msg.id)
    }
  }
})
function cdp(method, params = {}, sessionId) {
  return new Promise((ok, fail) => {
    const id = ++nextId
    pending.set(id, (m) => (m.error ? fail(new Error(`${method}: ${m.error.message}`)) : ok(m.result)))
    chrome.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + '\0')
  })
}
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))

let failed = false
const check = (cond, what) => {
  console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`)
  if (!cond) failed = true
}

try {
  const { id } = await cdp('Extensions.loadUnpacked', { path: extDir })
  check(id === expectedId, `extension loaded with fixed id ${id}`)

  let worker
  for (let i = 0; i < 40 && !worker; i++) {
    const { targetInfos } = await cdp('Target.getTargets')
    worker = targetInfos.find((t) => t.type === 'service_worker' && t.url.startsWith(`chrome-extension://${id}/`))
    if (!worker) await sleep(250)
  }
  if (!worker) throw new Error('service worker of the test extension not found')
  const { sessionId } = await cdp('Target.attachToTarget', { targetId: worker.targetId, flatten: true })

  const selfTest = async () => {
    const r = await cdp('Runtime.evaluate', { expression: 'selfTest()', awaitPromise: true, returnByValue: true }, sessionId)
    return r.result.value
  }

  const first = await selfTest()
  console.log('first port:', JSON.stringify(first))
  const hello = first.replies?.[0]?.result
  check(first.ok, 'hello and ping answered through the host')
  check(hello?.launched === true && hello?.pid > 0, 'the host launched agentd')
  check(first.replies?.[1]?.id === 2 && JSON.stringify(first.replies[1].result) === '{}', 'ping result is {}')

  const second = await selfTest()
  console.log('second port:', JSON.stringify(second))
  const hello2 = second.replies?.[0]?.result
  check(second.ok && hello2?.launched === false && hello2?.pid === hello?.pid, 'a second port reuses the running engine')

  const log = readFileSync(join(engineDir, 'agentd-host.log'), 'utf8')
  check(log.includes(`origin "chrome-extension://${expectedId}/"`), 'host log records the extension origin')
  if (process.platform === 'darwin') {
    // ADR-0032: el motor no desciende de Chrome, así que no hereda su marca de
    // cuarentena (macOS mataría el Python que descarga uv y lo que compile la IA).
    check(log.includes('launched via launchd'), 'the host launched the engine through launchd')
    let mark = ''
    try {
      mark = execFileSync('xattr', ['-p', 'com.apple.quarantine', join(engineDir, 'agentd.db')], { stdio: ['ignore', 'pipe', 'ignore'] }).toString()
    } catch {}
    check(mark === '', `files written by the engine carry no quarantine mark (${mark.trim() || 'none'})`)
  }
} catch (err) {
  console.error(err)
  failed = true
} finally {
  chrome.kill()
  try {
    execFileSync('pkill', ['-TERM', '-f', `agentd serve --dir ${engineDir}`])
  } catch {}
  unloadJob(engineDir)
  await sleep(500)
  if (!process.env.E2E_KEEP) rmSync(base, { recursive: true, force: true }); else console.log("kept", base)
}
console.log(failed ? 'host e2e: FAILED' : 'host e2e: passed')
process.exit(failed ? 1 : 0)

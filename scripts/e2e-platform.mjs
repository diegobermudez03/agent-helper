// Lo que cambia de un sistema a otro en las pruebas de punta a punta con
// Chrome real (TASK-045, ADR-0052): dónde está Chrome, dónde se crean las
// carpetas de prueba, cómo se registra el host de Native Messaging y cómo se
// para el motor.
//
// En macOS el host se registra en el perfil de Chrome de la prueba
// (<perfil>/NativeMessagingHosts), así que el Chrome del usuario no se toca.
// En Windows, Chrome solo busca los hosts en el registro, que es del usuario
// y no del perfil: la prueba guarda lo que hubiera y lo devuelve al terminar.
import { execFileSync } from 'node:child_process'
import { mkdtempSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { tmpdir } from 'node:os'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
export const isWindows = process.platform === 'win32'

// El nombre del host, igual que en los scripts de registro.
export const HOST_NAME = 'io.github.diegobermudez03.agent_helper'
const REG_KEY = `HKCU\\Software\\Google\\Chrome\\NativeMessagingHosts\\${HOST_NAME}`

// chromeBin es el Chrome de marca de este sistema ($CHROME lo cambia).
export function chromeBin() {
  if (process.env.CHROME) return process.env.CHROME
  if (isWindows) {
    return 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe'
  }
  return '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
}

// testBase crea la carpeta de la prueba. En macOS cuelga de /tmp: las rutas
// de la carpeta temporal del usuario no caben en sun_path.
export function testBase(prefix) {
  return mkdtempSync(join(isWindows ? tmpdir() : '/tmp', prefix))
}

// exeSuffix es lo que lleva al final un ejecutable en este sistema.
export const exeSuffix = isWindows ? '.exe' : ''

// registerHost registra el host para la prueba y devuelve una función que
// deshace el registro.
export function registerHost({ profile, engineDir, binDir, picker, opener, extensionIds = [] }) {
  if (!isWindows) {
    const args = ['--profile', profile, '--engine-dir', engineDir, '--bin-dir', binDir]
    if (picker) args.push('--picker', picker)
    if (opener) args.push('--opener', opener)
    for (const id of extensionIds) args.push('--extension-id', id)
    execFileSync(join(root, 'scripts/register-host.sh'), args, { stdio: 'inherit' })
    return () => {}
  }
  const previous = regRead()
  const args = ['-NoLogo', '-NonInteractive', '-NoProfile', '-ExecutionPolicy', 'Bypass',
    '-File', join(root, 'scripts/register-host.ps1'), '-EngineDir', engineDir, '-BinDir', binDir, '-NoUv']
  if (picker) args.push('-Picker', picker)
  if (opener) args.push('-Opener', opener)
  if (extensionIds.length) args.push('-ExtensionId', extensionIds.join(','))
  execFileSync('powershell.exe', args, { stdio: 'inherit' })
  return () => {
    try {
      if (previous) execFileSync('reg.exe', ['add', REG_KEY, '/ve', '/d', previous, '/f'], { stdio: 'ignore' })
      else execFileSync('reg.exe', ['delete', REG_KEY, '/f'], { stdio: 'ignore' })
    } catch {}
  }
}

// regRead devuelve el manifiesto del host registrado, o "" si no hay.
function regRead() {
  try {
    const out = execFileSync('reg.exe', ['query', REG_KEY, '/ve'], { encoding: 'utf8' })
    const m = out.match(/REG_SZ\s+(.+)/)
    return m ? m[1].trim() : ''
  } catch {
    return ''
  }
}

// stopEngine para el motor que sirve engineDir.
export function stopEngine(engineDir) {
  if (!isWindows) {
    try { execFileSync('pkill', ['-TERM', '-f', `agentd serve --dir ${engineDir}`]) } catch {}
    return
  }
  const ps = `Get-CimInstance Win32_Process -Filter "Name='agentd.exe' OR Name='agentd-host.exe'" |` +
    ` Where-Object { $_.CommandLine -like '*${engineDir.replace(/'/g, "''")}*' } |` +
    ` ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`
  try {
    execFileSync('powershell.exe', ['-NoLogo', '-NonInteractive', '-NoProfile', '-Command', ps], { stdio: 'ignore' })
  } catch {}
}

// unloadJob descarga el trabajo de launchd del motor de prueba (macOS): matar
// el proceso no basta y quedaría registrado con un binario ya borrado.
export async function unloadJob(dir) {
  if (isWindows) return
  const { createHash } = await import('node:crypto')
  const label = 'dev.agenthelper.agentd.' + createHash('sha256').update(dir).digest('hex').slice(0, 16)
  try { execFileSync('launchctl', ['bootout', `gui/${process.getuid()}/${label}`], { stdio: 'ignore' }) } catch {}
}

// Lo que cambia de un equipo a otro en las pruebas de punta a punta con
// Chrome real (ADR-0053: solo Windows y solo Chrome): dónde está Chrome,
// dónde se crean las carpetas de prueba, cómo se registra el host de Native
// Messaging y cómo se para el motor.
//
// Chrome solo busca los hosts de Native Messaging en el registro, que es del
// usuario y no del perfil: la prueba guarda lo que hubiera y lo devuelve al
// terminar.
import { execFileSync } from 'node:child_process'
import { mkdtempSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { tmpdir } from 'node:os'
import { createRequire } from 'node:module'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))

// El nombre del host, igual que en scripts/register-host.ps1.
export const HOST_NAME = 'io.github.diegobermudez03.agent_helper'
const REG_KEY = `HKCU\\Software\\Google\\Chrome\\NativeMessagingHosts\\${HOST_NAME}`

// chromeBin es el Chrome de marca de este equipo ($CHROME lo cambia).
export function chromeBin() {
  return process.env.CHROME || 'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe'
}

// testBase crea la carpeta de la prueba.
export function testBase(prefix) {
  return mkdtempSync(join(tmpdir(), prefix))
}

// registerHost registra el host para la prueba y devuelve una función que
// deshace el registro.
export function registerHost({ profile, engineDir, binDir, picker, opener, extensionIds = [] }) {
  const previous = regRead()
  const args = ['-NoLogo', '-NonInteractive', '-NoProfile', '-ExecutionPolicy', 'Bypass',
    '-File', join(root, 'scripts/register-host.ps1'), '-EngineDir', engineDir, '-BinDir', binDir]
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
    const out = execFileSync('reg.exe', ['query', REG_KEY, '/ve'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
    const m = out.match(/REG_SZ\s+(.+)/)
    return m ? m[1].trim() : ''
  } catch {
    return ''
  }
}

// stopEngine para el motor que sirve engineDir (y su host).
export function stopEngine(engineDir) {
  const ps = `Get-CimInstance Win32_Process -Filter "Name='agentd.exe' OR Name='agentd-host.exe'" |` +
    ` Where-Object { $_.CommandLine -like '*${engineDir.replace(/'/g, "''")}*' } |` +
    ` ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`
  try {
    execFileSync('powershell.exe', ['-NoLogo', '-NonInteractive', '-NoProfile', '-Command', ps], { stdio: 'ignore' })
  } catch {}
}

// sqlite ejecuta una consulta sobre una base SQLite y devuelve el texto de
// las filas (una por línea, columnas separadas por "|").
export function sqlite(db, query) {
  const { DatabaseSync } = createRequire(import.meta.url)('node:sqlite')
  const d = new DatabaseSync(db, { readOnly: false })
  try {
    const rows = d.prepare(query).all()
    return rows.map((r) => Object.values(r).join('|')).join('\n').trim()
  } finally {
    d.close()
  }
}

// writeFakePicker escribe el selector de carpetas simulado: devuelve la ruta
// escrita en nextPick y la borra; sin ese archivo, el usuario cancela.
export function writeFakePicker(dir, nextPick) {
  const p = join(dir, 'pick.cmd')
  writeFileSync(p, ['@echo off', `if not exist "${nextPick}" exit /b 1`, `type "${nextPick}"`, `del "${nextPick}"`, ''].join('\r\n'))
  return p
}

// writeFakeOpener escribe el abridor simulado (host.open_path): anota cada
// pedido en logFile en lugar de abrir un programa.
export function writeFakeOpener(dir, logFile) {
  const p = join(dir, 'open.cmd')
  writeFileSync(p, ['@echo off', `echo %~1 %~2>> "${logFile}"`, ''].join('\r\n'))
  return p
}

// untilMs es cuánto espera una comprobación del panel.
export const untilMs = 30000

// killStaleTestEngines mata los motores que dejó viva una prueba anterior
// (su carpeta lleva uno de estos prefijos y ya no existe). Una prueba que se
// corta deja el motor corriendo y le quita CPU a la siguiente, que empieza a
// fallar por los plazos.
export function killStaleTestEngines(prefixes = ['exte2e', 'nme2e']) {
  const pats = prefixes.map((p) => join(tmpdir(), p))
  const where = pats.map((p) => `$_.CommandLine -like '*${p.replace(/'/g, "''")}*'`).join(' -or ')
  const ps = `Get-CimInstance Win32_Process | Where-Object { $_.Name -eq 'agentd.exe' -and (${where}) }` +
    ` | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`
  try {
    execFileSync('powershell.exe', ['-NoLogo', '-NonInteractive', '-NoProfile', '-Command', ps], { stdio: 'ignore' })
  } catch {}
}

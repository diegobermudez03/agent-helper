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
import { chmodSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { tmpdir } from 'node:os'
import { inflateRawSync } from 'node:zlib'
import { createRequire } from 'node:module'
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
    const out = execFileSync('reg.exe', ['query', REG_KEY, '/ve'], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
    const m = out.match(/REG_SZ\s+(.+)/)
    return m ? m[1].trim() : ''
  } catch {
    return ''
  }
}

// stopEngine para el motor que sirve engineDir; con force lo mata de golpe
// (para probar qué pasa si el motor muere a mitad de un comando).
export function stopEngine(engineDir, force = false) {
  if (!isWindows) {
    try { execFileSync('pkill', [force ? '-KILL' : '-TERM', '-f', `agentd serve --dir ${engineDir}`]) } catch {}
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

// --- utilidades que en macOS daban programas del sistema -------------------

// sqlite ejecuta una consulta sobre una base SQLite y devuelve el texto de
// las filas (una por línea, columnas separadas por "|"), como hacía el
// programa sqlite3.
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

// zipText devuelve el texto de todas las entradas de un .zip, como hacía
// "unzip -p".
export function zipText(file) {
  const buf = readFileSync(file)
  // Fin del directorio central: la firma 0x06054b50 cerca del final.
  let end = buf.length - 22
  while (end >= 0 && buf.readUInt32LE(end) !== 0x06054b50) end--
  if (end < 0) throw new Error(`${file}: no parece un .zip`)
  const count = buf.readUInt16LE(end + 10)
  let p = buf.readUInt32LE(end + 16)
  let out = ''
  for (let i = 0; i < count; i++) {
    if (buf.readUInt32LE(p) !== 0x02014b50) throw new Error(`${file}: directorio central dañado`)
    const method = buf.readUInt16LE(p + 10)
    const size = buf.readUInt32LE(p + 20)
    const nameLen = buf.readUInt16LE(p + 28)
    const extraLen = buf.readUInt16LE(p + 30)
    const commentLen = buf.readUInt16LE(p + 32)
    const offset = buf.readUInt32LE(p + 42)
    // Cabecera local: su extra puede medir otra cosa que la del directorio.
    const lNameLen = buf.readUInt16LE(offset + 26)
    const lExtraLen = buf.readUInt16LE(offset + 28)
    const data = buf.subarray(offset + 30 + lNameLen + lExtraLen, offset + 30 + lNameLen + lExtraLen + size)
    out += method === 0 ? data.toString() : inflateRawSync(data).toString()
    p += 46 + nameLen + extraLen + commentLen
  }
  return out
}

// --- programas simulados de las pruebas -----------------------------------
//
// En macOS son guiones de shell; en Windows, guiones .cmd (los que solo
// imprimen) o un pequeño programa de Go compilado al vuelo (los que tienen
// que ser un ejecutable de verdad: uv.exe, python.exe, node.exe).

// writeFakePicker escribe el selector de carpetas simulado: devuelve la ruta
// escrita en nextPick y la borra; sin ese archivo, el usuario cancela.
export function writeFakePicker(dir, nextPick) {
  if (!isWindows) {
    const p = join(dir, 'pick.sh')
    writeFileSync(p, `#!/bin/sh\n[ -f '${nextPick}' ] || exit 1\ncat '${nextPick}'\nrm -f '${nextPick}'\n`)
    chmodSync(p, 0o755)
    return p
  }
  const p = join(dir, 'pick.cmd')
  writeFileSync(p, ['@echo off', `if not exist "${nextPick}" exit /b 1`, `type "${nextPick}"`, `del "${nextPick}"`, ''].join('\r\n'))
  return p
}

// writeFakeOpener escribe el abridor simulado (host.open_path): anota cada
// pedido en logFile en lugar de abrir un programa.
export function writeFakeOpener(dir, logFile) {
  if (!isWindows) {
    const p = join(dir, 'open.sh')
    writeFileSync(p, `#!/bin/sh\nprintf '%s %s\n' "$1" "$2" >> '${logFile}'\n`)
    chmodSync(p, 0o755)
    return p
  }
  const p = join(dir, 'open.cmd')
  writeFileSync(p, ['@echo off', `echo %~1 %~2>> "${logFile}"`, ''].join('\r\n'))
  return p
}

// buildFakeTool compila el programa que hace de uv, python y node en
// Windows, donde tienen que ser ejecutables de verdad. Devuelve su ruta.
export function buildFakeTool(dir) {
  const out = join(dir, 'faketool.exe')
  // -s -w: el binario se copia varias veces (el "python" del entorno y el
  // paquete de Node simulados), así que cuanto más pequeño, mejor.
  execFileSync('go', ['build', '-ldflags', '-s -w', '-o', out, './cmd/faketool'], { cwd: join(root, 'engine'), stdio: 'inherit' })
  return out
}

// writeZip escribe un .zip sin comprimir con las entradas dadas
// ({name, data}): sirve para imitar el paquete de nodejs.org de Windows.
export function writeZip(file, entries) {
  const locals = []
  const central = []
  let offset = 0
  for (const e of entries) {
    const name = Buffer.from(e.name)
    const crc = crc32(e.data)
    const local = Buffer.alloc(30)
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(20, 4) // versión necesaria
    local.writeUInt16LE(0, 8) // sin comprimir
    local.writeUInt32LE(crc, 14)
    local.writeUInt32LE(e.data.length, 18)
    local.writeUInt32LE(e.data.length, 22)
    local.writeUInt16LE(name.length, 26)
    locals.push(local, name, e.data)

    const dir = Buffer.alloc(46)
    dir.writeUInt32LE(0x02014b50, 0)
    dir.writeUInt16LE(20, 4)
    dir.writeUInt16LE(20, 6)
    dir.writeUInt16LE(0, 10)
    dir.writeUInt32LE(crc, 16)
    dir.writeUInt32LE(e.data.length, 20)
    dir.writeUInt32LE(e.data.length, 24)
    dir.writeUInt16LE(name.length, 28)
    // Permisos de Unix en los 16 bits altos: 0755 para que el ejecutable lo
    // siga siendo al abrirlo.
    dir.writeUInt32LE((0o100755 << 16) >>> 0, 38)
    dir.writeUInt32LE(offset, 42)
    central.push(dir, name)
    offset += local.length + name.length + e.data.length
  }
  const centralBuf = Buffer.concat(central)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt16LE(entries.length, 8)
  end.writeUInt16LE(entries.length, 10)
  end.writeUInt32LE(centralBuf.length, 12)
  end.writeUInt32LE(offset, 16)
  writeFileSync(file, Buffer.concat([...locals, centralBuf, end]))
}

let crcTable
function crc32(buf) {
  if (!crcTable) {
    crcTable = new Int32Array(256)
    for (let n = 0; n < 256; n++) {
      let c = n
      for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1
      crcTable[n] = c
    }
  }
  let c = -1
  for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8)
  return (c ^ -1) >>> 0
}

// untilMs es cuánto espera una comprobación del panel. En Windows todo va
// más lento: el motor prepara los entornos simulados copiando binarios de
// varios megas mientras corren los primeros escenarios.
export const untilMs = isWindows ? 30000 : 15000

// envRefPrefix es como el motor le nombra a la IA una variable de entorno
// (command.EnvRef): "$VAR" en Unix, "$env:VAR" en Windows.
export const envRefPrefix = isWindows ? '$env:ATTACHED_' : '$ATTACHED_'

// scriptsOverlay es la carpeta de guiones del sitio de pruebas que va antes
// que testsite/scripts: en Windows, los guiones con comandos de PowerShell.
export function scriptsOverlay() {
  return isWindows ? join(root, 'testsite/scripts/windows') : ''
}

// cmds son los comandos exactos que esperan las comprobaciones de los
// escenarios con terminal (los guiones de arriba los traen escritos).
export const cmds = isWindows
  ? {
    // Primer comando de command.json: crea sub/, escribe salida.txt.
    mkdirPrefix: 'New-Item -ItemType Directory -Force sub',
    touch: 'New-Item -ItemType File rechazado.txt',
    failing: 'Get-Item salida.txt; exit 3',
    slow: 'Write-Output empieza; Start-Sleep -Seconds 30',
    // Cuenta las líneas de juntos.txt; la regla de confianza se guarda con
    // este texto normalizado.
    count: 'Write-Output "$(@(Get-Content juntos.txt).Count) juntos.txt"',
    // El comando que no llega a correr porque falla el anterior del paso.
    touchNever: 'New-Item -ItemType File nunca.txt',
    // Trozo del comando del servidor en segundo plano, como lo muestra el panel.
    serverMarker: 'while ($true)',
    // La caché de npm del motor, tal como sale en el resultado que va al
    // chat: es JSON, así que las barras invertidas van dobles.
    npmCache: 'nodeenv\\\\npm-cache',
    // Copia hola.txt en copia.txt y lo dice (guion permissions).
    copyHola: 'Copy-Item hola.txt copia.txt; Write-Output copiado',
    // Principio del comando largo del guion crash, como lo muestra la
    // tarjeta de "¿Se ejecutó?".
    slowStart: '[IO.File]::WriteAllText(',
  }
  : {
    mkdirPrefix: 'mkdir -p sub && cd sub',
    touch: 'touch rechazado.txt',
    failing: 'ls salida.txt; exit 3',
    slow: 'echo empieza; sleep 30',
    count: 'wc -l juntos.txt',
    touchNever: 'touch nunca.txt',
    serverMarker: 'while true',
    npmCache: 'nodeenv/npm-cache',
    copyHola: 'cp hola.txt copia.txt && echo copiado',
    slowStart: 'echo empieza',
  }

// --- asistente de instalación (TASK-081) ----------------------------------

// hostManifest es el archivo del manifiesto del host que usa Chrome: en
// macOS, dentro del perfil; en Windows, el que señala el registro (lo deja
// register-host.ps1 junto a los binarios).
export function hostManifest(profile, binDir) {
  return isWindows
    ? join(binDir, `${HOST_NAME}.json`)
    : join(profile, 'NativeMessagingHosts', `${HOST_NAME}.json`)
}

// installAsset es el archivo que el asistente ofrece descargar en este
// sistema (install.js lo arma con getPlatformInfo).
export const installAsset = isWindows
  ? /\/releases\/download\/v[\d.]+\/agent-helper-windows-amd64-setup\.exe$/
  : /\/releases\/download\/v[\d.]+\/agent-helper-darwin-(arm64|amd64)\.pkg$/

// writeExitingHost escribe un host que sale enseguida sin contestar.
export function writeExitingHost(dir) {
  if (!isWindows) {
    const p = join(dir, 'host-exits.sh')
    writeFileSync(p, '#!/bin/sh\nexit 0\n')
    chmodSync(p, 0o755)
    return p
  }
  const p = join(dir, 'host-exits.cmd')
  writeFileSync(p, ['@echo off', 'exit /b 0', ''].join('\r\n'))
  return p
}

// writeOldHost escribe un host que contesta a todo con la versión 0.0.5 (la
// mínima que pide la extensión es otra).
export function writeOldHost(dir) {
  const js = join(dir, 'host-old.mjs')
  writeFileSync(js, `let buf = Buffer.alloc(0)
process.stdin.on('data', (d) => {
  buf = Buffer.concat([buf, d])
  while (buf.length >= 4 && buf.length >= 4 + buf.readUInt32LE(0)) {
    const n = buf.readUInt32LE(0)
    const req = JSON.parse(buf.subarray(4, 4 + n))
    buf = buf.subarray(4 + n)
    const out = Buffer.from(JSON.stringify({ id: req.id, result: { engine: '0.0.5', protocol: 4, host: '0.0.5' } }))
    const head = Buffer.alloc(4); head.writeUInt32LE(out.length)
    process.stdout.write(Buffer.concat([head, out]))
  }
})
`)
  if (!isWindows) {
    // En Unix basta el guion con su línea de intérprete.
    const p = join(dir, 'host-old.sh')
    writeFileSync(p, `#!${process.execPath}\n${readFileSync(js, 'utf8')}`)
    chmodSync(p, 0o755)
    return p
  }
  // En Windows, Chrome solo lanza un .exe o un .bat/.cmd.
  const p = join(dir, 'host-old.cmd')
  writeFileSync(p, ['@echo off', `"${process.execPath}" "${js}" %*`, ''].join('\r\n'))
  return p
}

// killStaleTestEngines mata los motores que dejó viva una prueba anterior
// (su carpeta lleva uno de estos prefijos y ya no existe). Una prueba que
// se corta deja el motor corriendo y le quita tiempo de CPU a la siguiente,
// que empieza a fallar por los plazos.
export function killStaleTestEngines(prefixes = ['exte2e', 'nme2e', 'setupe2e']) {
  const pats = prefixes.map((p) => join(isWindows ? tmpdir() : '/tmp', p))
  if (!isWindows) {
    for (const pat of pats) {
      try { execFileSync('pkill', ['-TERM', '-f', `agentd serve --dir ${pat}`], { stdio: 'ignore' }) } catch {}
    }
    return
  }
  const where = pats.map((p) => `$_.CommandLine -like '*${p.replace(/'/g, "''")}*'`).join(' -or ')
  const ps = `Get-CimInstance Win32_Process | Where-Object { $_.Name -eq 'agentd.exe' -and (${where}) }` +
    ` | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`
  try {
    execFileSync('powershell.exe', ['-NoLogo', '-NonInteractive', '-NoProfile', '-Command', ps], { stdio: 'ignore' })
  } catch {}
}

// setHostManifest pone (o quita) el manifiesto del host que verá Chrome.
// json null = no hay host.
//
// En Windows no se reescribe el mismo archivo: Chrome se queda con el primer
// resultado de la búsqueda y seguiría diciendo que no hay host. Se escribe un
// manifiesto nuevo cada vez y se apunta el registro a él, que es como cambia
// de verdad una instalación.
let manifestSeq = 0
export function setHostManifest(profile, binDir, json) {
  if (!isWindows) {
    const p = join(profile, 'NativeMessagingHosts', `${HOST_NAME}.json`)
    if (json === null) rmSync(p, { force: true })
    else writeFileSync(p, json)
    return p
  }
  if (json === null) {
    try { execFileSync('reg.exe', ['delete', REG_KEY, '/f'], { stdio: 'ignore' }) } catch {}
    return ''
  }
  const p = join(binDir, `${HOST_NAME}.${++manifestSeq}.json`)
  writeFileSync(p, json)
  execFileSync('reg.exe', ['add', REG_KEY, '/ve', '/d', p, '/f'], { stdio: 'ignore' })
  return p
}

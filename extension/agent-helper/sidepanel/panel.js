// Panel lateral de Agent Helper (ADR-0053): lo que no cabe en la página.
//
// El chat es el del sitio; aquí quedan el estado del ciclo en curso, lo que
// espera una decisión (aprobaciones y "¿Se ejecutó?") y los ajustes. El
// trabajo en la página lo hace el script de contenido de la pestaña
// (content/content.js), con el que el panel habla por un puerto: recibe
// {type: 'view'} y manda {type: 'cmd'}. Lo que no es de una tarea (ajustes,
// servidores MCP, deshacer, archivos) se pide directo al motor.
//
// Cerrar el panel no detiene nada: es solo vista.
//
// Los botones solo responden a clics reales (event.isTrusted).
//
// Para pruebas, el estado queda en atributos de <body>: data-connected,
// data-page, data-variant, data-armed, data-phase, data-run-state,
// data-run-id y data-view.

const tabId = Number(new URLSearchParams(location.search).get('tab')) || null
const body = document.body
const $ = (sel) => document.querySelector(sel)

function h(tag, attrs = {}, ...kids) {
  const el = document.createElement(tag)
  for (const [k, v] of Object.entries(attrs)) {
    if (v == null || v === false) continue
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v)
    else if (k === 'class') el.className = v
    else el.setAttribute(k, v === true ? '' : v)
  }
  el.append(...kids.flat().filter((k) => k != null && k !== false && k !== ''))
  return el
}

// Hijos de un elemento sin los vacíos de las condiciones (`cond && el`).
const kids = (...list) => list.flat().filter((k) => k != null && k !== false && k !== '')

// Un manejador que solo corre con gestos del usuario.
const trusted = (fn) => (e) => {
  if (!e.isTrusted) return
  fn(e)
}
const btn = (name, text, fn, cls) => h('button', { type: 'button', name, class: cls ?? '', onclick: trusted(fn) }, text)

const short = (s, n) => (String(s ?? '').length > n ? String(s).slice(0, n) + '…' : String(s ?? ''))
const baseName = (path) => String(path ?? '').split(/[\\/]/).filter(Boolean).pop() ?? path
// Plural: una forma para 1 y otra para el resto.
const plural = (count, one, other) => (count === 1 ? one : other).replace('{count}', String(count))
const num = (n) => new Intl.NumberFormat('es').format(n)
const clock = (ms) => new Date(ms).toLocaleTimeString('es', { hour: '2-digit', minute: '2-digit' })
// Un aviso visible no pasa de 30 palabras (docs/DESIGN.md, 5): lo demás va
// plegado detrás de "Ver detalle".
const moreDetail = (...lines) => h('details', { class: 'more', name: 'more' },
  h('summary', {}, 'Ver detalle'), ...lines.filter(Boolean).map((x) => (typeof x === 'string' ? h('p', { class: 'small' }, x) : x)))

const PAGE_TEXT = {
  ready: ['Sitio listo', 'ok'],
  streaming: ['La IA está respondiendo', ''],
  logged_out: ['Inicia sesión en el sitio', 'bad'],
  limit: ['El sitio llegó a su límite de uso', 'bad'],
  error: ['El sitio mostró un error', 'bad'],
  too_long: ['Mensaje demasiado largo', 'bad'],
  conv_full: ['La conversación llegó a su límite', 'bad'],
  not_ready: ['El cuadro de texto del sitio no está disponible', 'bad'],
  ui_unrecognized: ['Esta página no se reconoce', 'bad'],
}

const countFiles = (n) => plural(n, '{count} archivo', '{count} archivos')
const countFolders = (n) => plural(n, '{count} carpeta', '{count} carpetas')
const countLines = (n) => plural(n, '{count} línea', '{count} líneas')
const countTools = (n) => plural(n, '{count} función', '{count} funciones')

// Una acción en una línea: herramienta, destino y resultado.
function actionLine(a) {
  let result
  if (a.state === 'awaiting_approval') result = 'esperando tu aprobación'
  else if (a.state === 'approved') result = 'aprobado'
  else if (a.state === 'started') result = 'en curso'
  else if (a.state !== 'done') result = a.state
  // Aprobada junto con otra del paso que falló antes: no se hizo.
  else if (a.status === 'error' && a.error?.startsWith('Not run: ')) result = 'no se hizo porque falló una acción anterior del paso'
  else if (a.tool === 'apply_patch') result = { ok: a.auto_approved ? 'aplicado sin preguntar' : 'aprobado y aplicado', denied: 'rechazado', error: 'falló' }[a.status] ?? a.status
  else if (a.tool === 'run_command') result = commandResult(a)
  else if (a.effect) result = { ok: a.auto_approved ? 'hecho sin preguntar' : 'aprobado y hecho', denied: 'rechazado', error: 'falló' }[a.status] ?? a.status
  else result = { ok: 'hecho', denied: 'no permitido', error: 'falló' }[a.status] ?? a.status
  const stats = a.proposal ? ` (+${a.proposal.added} −${a.proposal.removed})` : ''
  const why = a.status === 'denied' && a.reason ? ` (motivo: ${short(a.reason, 120)})` : ''
  return `${a.tool}${a.target ? ' ' + a.target : ''}${stats}: ${result}${why}`
}

function commandResult(a) {
  if (a.status === 'denied') return 'rechazado'
  if (a.status !== 'ok') return 'falló'
  const c = a.command
  const ran = a.auto_approved ? 'ejecutado sin preguntar' : 'ejecutado'
  if (c?.timed_out) return 'se pasó del tiempo y se detuvo'
  if (c?.background) return c.exit_code != null ? `${ran} en segundo plano, terminó con código ${c.exit_code}` : `${ran} en segundo plano`
  return c?.exit_code != null && c.exit_code !== 0 ? `${ran}, terminó con código ${c.exit_code}` : ran
}

// ---- Pasos en lenguaje llano -------------------------------------------------
// Cada acción se cuenta en una frase ("Leyó 3 archivos", "Quiere crear
// notas.txt"); la herramienta, sus argumentos y el resultado técnico quedan
// plegados en el paso. Una herramienta sin entrada aquí muestra su nombre.

let techDetail = false // chrome.storage.local.techDetail
const siteOf = (url) => {
  try {
    return new URL(url).hostname
  } catch {
    return String(url ?? '')
  }
}
const serverOf = (a) => a.effect?.server ?? String(a.target ?? '').split(/[/ ]/)[0]
const readCount = (a) => a.count || String(a.target ?? '').split(', ').filter(Boolean).length
const listPath = (a) => a.target && a.target !== '.'

// Por herramienta: [hecho (pasado), qué hace (infinitivo, para "Quiere …",
// "No se pudo …")].
const STEP_TEXT = {
  list_dir: (a) => (listPath(a) ? [`Miró qué hay en ${a.target}`, `mirar qué hay en ${a.target}`] : ['Miró qué hay en la carpeta', 'mirar qué hay en la carpeta']),
  find_files: (a) => [`Buscó archivos «${a.query || a.target}»`, `buscar archivos «${a.query || a.target}»`],
  read_file: (a) => [`Leyó ${baseName(a.target)}`, `leer ${baseName(a.target)}`],
  read_files: (a) => (readCount(a) === 1
    ? [`Leyó ${baseName(a.target)}`, `leer ${baseName(a.target)}`]
    : [plural(readCount(a), 'Leyó {count} archivo', 'Leyó {count} archivos'), plural(readCount(a), 'leer {count} archivo', 'leer {count} archivos')]),
  search_files: (a) => [`Buscó «${a.query || a.target}» en la carpeta`, `buscar «${a.query || a.target}» en la carpeta`],
  apply_patch: (a) => {
    const p = a.proposal
    const n = p?.files?.length || a.count
    if (n > 1) return [plural(n, 'Cambió {count} archivo', 'Cambió {count} archivos'), plural(n, 'cambiar {count} archivo', 'cambiar {count} archivos')]
    const name = baseName(p?.path ?? a.target)
    return p?.create ? [`Creó ${name}`, `crear ${name}`] : [`Cambió ${name}`, `cambiar ${name}`]
  },
  delete_path: (a) => {
    const name = baseName(a.effect?.path ?? a.target)
    return [`Borró ${name}`, `borrar ${name}`]
  },
  move_path: (a) => {
    const name = baseName(a.effect?.path ?? a.target)
    const to = a.effect?.to ?? ''
    return [`Movió ${name} a ${to}`, `mover ${name} a ${to}`]
  },
  run_command: (a) => [commandStep(a), 'ejecutar un programa'],
  process_read: () => ['Miró cómo va un programa en marcha', 'mirar cómo va un programa en marcha'],
  process_stop: () => ['Detuvo un programa en marcha', 'detener un programa en marcha'],
  http_request: (a) => {
    const site = siteOf(a.effect?.url ?? a.target)
    if (a.effect?.save_as) {
      const name = baseName(a.effect.save_as)
      return [`Descargó ${name} de ${site}`, `descargar ${name} de ${site}`]
    }
    return [`Consultó ${site}`, `consultar ${site}`]
  },
  mcp_list: () => ['Revisó los conectores', 'revisar los conectores'],
  mcp_call: (a) => [`Usó el conector ${serverOf(a)}`, `usar el conector ${serverOf(a)}`],
  mcp_read: (a) => [`Leyó datos del conector ${serverOf(a)}`, `leer datos del conector ${serverOf(a)}`],
  read_more: () => ['Leyó el resto de un resultado', 'leer el resto de un resultado'],
  read_output: () => ['Leyó el resto de un resultado', 'leer el resto de un resultado'],
  help: () => ['Repasó las instrucciones de Agent Helper', 'repasar las instrucciones de Agent Helper'],
}

// Cómo terminó un comando, en palabras.
function commandStep(a) {
  const c = a.command
  if (c?.background) return c.exit_code != null ? `Dejó un programa en marcha (terminó con el código ${c.exit_code})` : 'Dejó un programa en marcha'
  if (c?.timed_out) return 'Ejecutó un programa (se pasó de tiempo)'
  if (c?.exit_code != null && c.exit_code !== 0) return `Ejecutó un programa (terminó con el código ${c.exit_code})`
  return 'Ejecutó un programa (terminó bien)'
}

// La frase de una acción según su estado.
function plainStep(a) {
  const f = STEP_TEXT[a.tool]
  const [done, what] = f ? f(a) : [`Usó ${a.tool}`, `usar ${a.tool}`]
  if (a.state === 'awaiting_approval') return `Quiere ${what}`
  if (a.state === 'approved') return `Aprobado: ${what}`
  if (a.state === 'started') return `En curso: ${what}`
  if (a.state !== 'done') return `Sin confirmar: ${what}`
  if (a.status === 'error' && a.error?.startsWith('Not run: ')) return `Sin hacer: ${what}`
  if (a.status === 'denied') return `Rechazado: ${what}` + (a.reason ? ` (motivo: ${short(a.reason, 120)})` : '')
  if (a.status === 'error') return `No se pudo ${what}`
  return done
}

// Un paso de la lista: la frase y, plegado, el detalle técnico.
function stepItem(a) {
  const attrs = { 'data-tool': a.tool, 'data-status': a.status || a.state, title: a.error || null }
  if (techDetail) return h('li', attrs, actionLine(a))
  return h('li', attrs, h('details', { class: 'tech', name: 'tech' },
    h('summary', { name: 'plain' }, plainStep(a)),
    h('pre', { class: 'wrap small', name: 'tech-line' }, actionLine(a)),
    a.error && h('pre', { class: 'wrap small muted', name: 'tech-error' }, short(a.error, 300))))
}

// Archivos que un comando dice que va a escribir: tras ">", "-o", "--output",
// o en un .save("…")/open("…", "w") de un script en línea.
const OUT_EXT = 'docx|xlsx|pptx|pdf|csv|png|jpe?g|svg|html?|md|txt|zip|json|odt|ods|odp|mp3|mp4|wav'
const OUT_PATTERNS = [
  new RegExp(String.raw`(?:^|[\s;&|])(?:>>?|-o|--output(?:=|\s+)|--out(?:=|\s+)|--outfile(?:=|\s+))\s*["']?([^\s"';&|<>]+\.(?:${OUT_EXT}))\b`, 'gi'),
  new RegExp(String.raw`\.(?:save|savefig|to_excel|to_csv|to_html|write_text|write_bytes|write_pdf|output)\(\s*[rf]?["']([^"']+\.(?:${OUT_EXT}))["']`, 'gi'),
  new RegExp(String.raw`open\(\s*[rf]?["']([^"']+\.(?:${OUT_EXT}))["']\s*,\s*["'][wax]`, 'gi'),
]
function namedOutputs(command) {
  const out = []
  for (const re of OUT_PATTERNS) {
    for (const m of String(command ?? '').matchAll(re)) {
      const name = baseName(m[1])
      if (name && !out.includes(name)) out.push(name)
    }
  }
  return out.slice(0, 3)
}

// Qué va a pasar, en una frase, arriba de la tarjeta de aprobación.
function approvalWhat(a) {
  const p = a.proposal
  const c = a.command
  const e = a.effect
  if (c) {
    const outs = namedOutputs(c.command)
    return kids(h('p', { name: 'what' }, `Ejecutar un programa en la carpeta ${c.shown_dir && c.shown_dir !== '.' ? c.shown_dir : baseName(c.dir)}`),
      outs.length > 0 && h('p', { class: 'small', name: 'will-create' }, `El comando nombra ${outs.join(', ')}: puede crearlo o cambiarlo.`))
  }
  if (e) {
    const text = {
      delete: () => `Borrar ${baseName(e.path)} (va a la Papelera)`,
      move: () => `Mover ${baseName(e.path)} a ${e.to}`,
      http: () => (e.save_as ? `Descargar ${baseName(e.save_as)} de ${siteOf(e.url)}` : `Enviar una petición a ${siteOf(e.url)}`),
      mcp: () => `Usar el conector ${e.server}`,
    }[e.kind]
    return text ? h('p', { name: 'what' }, text()) : null
  }
  if (!p) return null
  if (p.files?.length) return h('p', { name: 'what' }, plural(p.files.length, 'Cambiar {count} archivo de una vez', 'Cambiar {count} archivos de una vez'))
  if (p.create) return h('p', { name: 'what' }, `Crear un archivo nuevo: ${baseName(p.path)}, ${countLines(p.added)}`)
  return h('p', { name: 'what' },
    `Cambiar ${baseName(p.path)}: ${plural(p.added, '{count} línea nueva', '{count} líneas nuevas')} y ${plural(p.removed, '{count} quitada', '{count} quitadas')}`)
}

// ---- Conexión con la pestaña -------------------------------------------------

let port = null
let view = null
let nextCmd = 0
const acks = new Map()
let offlineTimer = null

let offlineText = ''
function setOffline(text) {
  if (text === offlineText) return
  offlineText = text
  renderStatusLine()
}

// ---- Línea de estado (docs/DESIGN.md, 2.4) -----------------------------------
// Una sola línea bajo las vistas con el estado de mayor prioridad y "Ver
// detalle", que despliega todos con su texto completo.

const STATUS_ORDER = ['offline', 'version', 'send-rejected', 'no-ask-warning', 'page-state']
const statusItems = {} // clave → {tone: 'warn'|'bad'|'', short, detail: [nodos]}
let lastStatusLineKey = ''
let statusLineOpen = false

function setStatusItem(key, item) {
  statusItems[key] = item
  renderStatusLine()
}

function renderStatusLine() {
  const el = $('#status-line')
  const items = []
  if (offlineText) items.push(['offline', { tone: 'bad', short: offlineText, detail: [h('p', {}, offlineText)] }])
  for (const k of STATUS_ORDER) if (k !== 'offline' && statusItems[k]) items.push([k, statusItems[k]])
  const key = JSON.stringify(items.map(([k, x]) => [k, x.tone, x.short, x.detail.map((n) => n.textContent).join('\n')]))
  if (key === lastStatusLineKey) return
  lastStatusLineKey = key
  el.classList.toggle('hidden', !items.length)
  if (!items.length) {
    statusLineOpen = false
    el.open = false
    return el.replaceChildren()
  }
  const [, top] = items[0]
  const summary = h('summary', { name: 'status-summary', title: top.short },
    h('span', { class: 'dot', 'data-tone': top.tone }),
    h('span', { class: 'status-text', name: 'status-text' }, top.short),
    h('span', { class: 'status-more' }, (items.length > 1 ? `+${items.length - 1} · ` : '') + 'Ver detalle'))
  summary.addEventListener('click', (e) => e.isTrusted && (statusLineOpen = !el.open))
  el.replaceChildren(summary, h('div', { class: 'status-detail' },
    items.map(([k, x]) => h('div', { class: 'status-item', name: k, 'data-tone': x.tone }, ...x.detail))))
  el.open = statusLineOpen
}

function connect() {
  if (!tabId) {
    body.dataset.connected = 'no-tab'
    setOffline('Abre una conversación de ChatGPT, Gemini o DeepSeek y pulsa el ícono de Agent Helper para trabajar con ella aquí.')
    for (const el of document.querySelectorAll('#head, #turn')) el.classList.add('hidden')
    return
  }
  const p = chrome.tabs.connect(tabId, { name: 'ah-panel' })
  port = p
  p.onMessage.addListener((m) => {
    if (port !== p) return
    clearTimeout(offlineTimer)
    body.dataset.connected = 'yes'
    setOffline('')
    if (m.type === 'view') {
      view = m.view
      render()
    } else if (m.type === 'ack') {
      acks.get(m.id)?.(m.error)
      acks.delete(m.id)
    } else if (m.type === 'diagnosis') onDiagnosis?.(m.text)
  })
  p.onDisconnect.addListener(() => {
    void chrome.runtime.lastError
    if (port !== p) return
    port = null
    body.dataset.connected = 'no'
    for (const [id, cb] of acks) {
      cb('Se perdió la conexión con la pestaña. Recárgala para seguir.')
      acks.delete(id)
    }
    // Una recarga de la pestaña corta el puerto un momento: avisar solo si dura.
    clearTimeout(offlineTimer)
    offlineTimer = setTimeout(async () => {
      let closed = false
      try {
        await chrome.tabs.get(tabId)
      } catch {
        closed = true
      }
      setOffline(closed ? 'La pestaña de este panel se cerró.' : 'Esperando la página del sitio… Si no aparece, recarga su pestaña.')
    }, 1500)
    setTimeout(connect, 700)
  })
}

// Orden al script de contenido. Devuelve el error (texto) o null.
function cmd(name, args = {}) {
  if (!port) return Promise.resolve('La pestaña del sitio no está conectada. Recárgala.')
  const id = ++nextCmd
  return new Promise((resolve) => {
    acks.set(id, resolve)
    try {
      port.postMessage({ type: 'cmd', id, name, ...args })
    } catch {
      acks.delete(id)
      resolve('La pestaña del sitio no está conectada. Recárgala.')
    }
  })
}

async function rpc(method, params) {
  const r = await chrome.runtime.sendMessage({ type: 'rpc', method, params })
  if (!r) throw new Error('la extensión no respondió')
  if (r.error) throw Object.assign(new Error(r.error.message), { code: r.error.code, reason: r.error.reason })
  return r.result
}

// Un error del motor, para la persona: por su motivo si el panel lo conoce;
// si no, el mensaje del motor (en inglés).
function errText(err) {
  switch (err?.reason) {
    case 'open_not_in_task': return 'Ese archivo no es de esta tarea.'
    case 'open_missing': return 'El archivo ya no está.'
    case 'open_link': return 'No se abre un enlace.'
    case 'open_failed': return 'El sistema no pudo abrirlo.'
  }
  return err?.message ?? String(err)
}

// ---- Cabecera: la carpeta de esta conversación -------------------------------

let lastHeadKey = ''
let picking = false

function renderHead() {
  const v = view
  const key = JSON.stringify([v.folder, v.folderSource, v.armed, v.folderError, picking, !!v.run])
  if (key === lastHeadKey) return
  lastHeadKey = key
  const name = v.folder ? baseName(v.folder) : 'Sin carpeta'
  $('#head').replaceChildren(
    h('div', { class: 'head-row' },
      h('span', { class: 'head-state', name: 'armed-state', 'data-armed': v.armed ? 'yes' : 'no' }, v.armed ? 'Botón encendido' : 'Botón apagado'),
      h('span', { class: 'folder-short', name: 'folder', title: v.folder || '' }, name),
      btn('pick-folder', picking ? 'Elige…' : 'Cambiar…', pickFolder, 'link')),
    v.folderError && h('p', { class: 'err small', name: 'folder-error' }, v.folderError))
}

async function pickFolder(forDefault) {
  if (picking) return
  picking = true
  lastHeadKey = lastSettingsKey = ''
  render()
  let path = ''
  let error = ''
  try {
    const r = await rpc('host.pick_folder', { prompt: 'Carpeta en la que puede trabajar la IA' })
    path = r?.path ?? ''
  } catch (err) {
    error = err.code === 'unsupported' ? 'Este equipo no puede abrir el diálogo de carpetas.' : errText(err)
  }
  picking = false
  if (path) {
    if (forDefault === true) await saveSettings({ workdir: path })
    else await cmd('setFolder', { path })
  }
  settingsError = error || settingsError
  lastHeadKey = lastSettingsKey = ''
  render()
}

// ---- El ciclo ------------------------------------------------------------------

const openSteps = new Map() // runId → abierto (lo que eligió el usuario)
let lastRunKey = ''

function diffLines(diff) {
  return (diff || '').split('\n').map((l) =>
    h('span', { class: l.startsWith('+') && !l.startsWith('+++') ? 'add' : l.startsWith('-') && !l.startsWith('---') ? 'del' : l.startsWith('@@') ? 'hunk' : '' }, l || ' '))
}

const decimal = (x) => new Intl.NumberFormat('es', { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(x)
function bytes(n) {
  if (n < 1024) return plural(n, '{count} byte', '{count} bytes')
  if (n < 1024 * 1024) return `${decimal(n / 1024)} KB`
  return `${decimal(n / 1024 / 1024)} MB`
}

// Lo que hay dentro de una carpeta que se borra o se mueve.
function folderContents(e) {
  if (e.entry_kind !== 'dir') return null
  if (!e.files && !e.dirs) return h('p', { class: 'muted small' }, 'La carpeta está vacía.')
  const list = e.entries.join('\n') + (e.more ? `\n… y ${e.more} más` : '')
  return kids(
    h('p', { class: 'muted small' }, `Contiene ${countFiles(e.files)} y ${countFolders(e.dirs)} (${bytes(e.bytes)}):`),
    h('pre', { class: 'wrap', name: 'entries' }, list))
}

// Tarjeta de delete_path, move_path, http_request o un conector (ADR-0021):
// qué va a pasar exactamente, antes de aprobar.
function effectBody(e) {
  if (e.kind === 'delete') {
    return kids(
      h('p', { class: 'muted small' }, {
        dir: 'La IA quiere borrar esta carpeta y todo lo que contiene:',
        symlink: 'La IA quiere borrar este enlace:',
        other: 'La IA quiere borrar este archivo especial:',
      }[e.entry_kind] ?? 'La IA quiere borrar este archivo:'),
      h('pre', { class: 'wrap', name: 'target' }, e.path + (e.entry_kind === 'dir' ? '/' : '')),
      folderContents(e),
      e.entry_kind === 'file' && h('p', { class: 'muted small' }, bytes(e.bytes)),
      e.entry_kind === 'symlink' && h('p', { class: 'muted small' }, `Se borra solo el enlace, no lo que apunta (${e.link}).`),
      h('p', { class: 'small caution', name: 'caution' }, 'Va a la papelera del sistema cuando se puede, y al terminar la tarea podrás deshacerlo desde aquí.'))
  }
  if (e.kind === 'move') {
    return kids(
      h('p', { class: 'muted small' }, {
        dir: 'La IA quiere mover esta carpeta dentro de tu carpeta:',
        symlink: 'La IA quiere mover este enlace dentro de tu carpeta:',
        other: 'La IA quiere mover este archivo especial dentro de tu carpeta:',
      }[e.entry_kind] ?? 'La IA quiere mover este archivo dentro de tu carpeta:'),
      h('pre', { class: 'wrap', name: 'target' }, `${e.path}\n→ ${e.to}`),
      folderContents(e))
  }
  if (e.kind === 'mcp' && e.resource) {
    return kids(
      h('p', { class: 'muted small' }, `La IA quiere leer esto del conector ${e.server}:`),
      h('pre', { class: 'wrap', name: 'resource' }, e.resource + (e.resource_name ? `\n${e.resource_name}` : '') + (e.resource_mime_type ? ` (${e.resource_mime_type})` : '')),
      h('p', { class: 'small caution', name: 'caution' }, 'Se lee con tu cuenta y el contenido pasa a la IA.'))
  }
  if (e.kind === 'mcp') {
    return kids(
      h('p', { class: 'muted small' }, `La IA quiere usar una función del conector ${e.server}:`),
      h('pre', { class: 'wrap', name: 'tool' }, e.tool + (e.tool_title ? ` (${e.tool_title})` : '')),
      e.tool_description && h('p', { class: 'muted small', name: 'tool-description' }, short(e.tool_description, 400)),
      h('p', { class: 'muted small' }, 'Con estos datos:'),
      h('pre', { class: 'wrap', name: 'arguments' }, e.arguments || '{}'),
      e.arguments_truncated && h('p', { class: 'muted small' }, 'Los datos son largos; se muestran recortados.'),
      e.read_only && h('p', { class: 'muted small', name: 'hint' }, 'El conector dice que esta función solo consulta, sin cambiar nada.'),
      e.destructive && h('p', { class: 'small caution', name: 'hint' }, 'El conector avisa que esta función puede cambiar, borrar o enviar cosas.'),
      h('p', { class: 'small caution', name: 'caution' }, 'Se ejecuta con tu cuenta y tus permisos en ese servicio.'))
  }
  return kids(
    h('p', { class: 'muted small' }, 'La IA quiere enviar esta petición desde tu equipo:'),
    h('pre', { class: 'wrap', name: 'request' }, `${e.method} ${e.url}`),
    !!e.headers?.length && h('pre', { class: 'wrap', name: 'headers' }, e.headers.map((x) => `${x.name}: ${x.value}`).join('\n')),
    e.body && h('pre', { class: 'wrap', name: 'body' }, e.body),
    e.body_truncated && h('p', { class: 'muted small' }, 'El cuerpo es largo; se muestra recortado.'),
    e.save_as && h('p', { class: 'muted small' }, 'Y guardar la respuesta en:'),
    e.save_as && h('pre', { class: 'wrap', name: 'save-as' }, e.save_as),
    e.save_replaces && h('p', { class: 'small caution', name: 'save-replaces' }, 'Ese archivo ya existe y se reemplaza. Se puede deshacer.'),
    e.save_task && h('p', { class: 'muted small', name: 'save-task' }, 'La respuesta se guarda entre los archivos de esta tarea.'),
    h('p', { class: 'small caution', name: 'caution' }, 'La petición sale tal cual a ese sitio. Envíala solo si confías en él y en lo que lleva.'))
}

const EFFECT_TITLE = { delete: 'Borrar', move: 'Mover', http: 'Petición a internet', mcp: 'Usar un conector' }
const EFFECT_BADGE = { delete: 'borrar', move: 'mover', http: 'red', mcp: 'MCP' }
const effectYes = (e) => ({
  delete: () => `Borrar ${baseName(e.path)}`,
  move: () => `Mover ${baseName(e.path)}`,
  http: () => (e.save_as ? `Descargar ${baseName(e.save_as)}` : 'Enviar la petición'),
  mcp: () => (e.resource ? 'Leer del conector' : 'Usar el conector'),
})[e.kind]?.() ?? 'Continuar'
const effectHeading = (e) =>
  (e.kind === 'mcp' && e.resource ? 'Leer de un conector' : EFFECT_TITLE[e.kind]) +
  (e.kind === 'http' ? '' : e.kind === 'mcp' ? `: ${e.server}` : ' ' + e.path)

// Progreso de una llamada a un conector que tarda: lo que dice el servidor y,
// si sabe el total, una barra.
function progressLine(a) {
  const p = a.progress
  const who = a.effect?.server ? `${a.effect.server}${a.effect.tool ? ' · ' + a.effect.tool : ''}` : a.tool
  const count = p.total > 0 ? `${num(p.progress)} de ${num(p.total)}` : num(p.progress)
  return h('div', { class: 'card', name: 'mcp-progress', 'data-action-id': a.id, 'data-progress': p.progress, 'data-total': p.total || '' },
    h('p', { class: 'small' }, `${who}: ${p.message ? short(p.message, 160) + ' ' : ''}(${count})`),
    p.total > 0 && h('progress', { max: p.total, value: Math.min(p.progress, p.total) }))
}

// Motivos de rechazo en edición, por acción: sobreviven al redibujo.
const rejecting = new Map()

function approvalParts(a) {
  const parts = approvalPartsRaw(a)
  // Primero qué va a pasar, en una frase; después el cambio o el comando.
  return { ...parts, body: kids(approvalWhat(a), parts.body) }
}

function approvalPartsRaw(a) {
  const p = a.proposal
  const c = a.command
  const e = a.effect
  if (e) return { kind: e.kind, title: effectHeading(e), badge: EFFECT_BADGE[e.kind], yes: effectYes(e), body: effectBody(e) }
  if (c) {
    return {
      kind: 'command', title: 'Ejecutar un comando', badge: 'terminal', yes: 'Ejecutar el comando',
      body: kids(
        h('p', { class: 'muted small' }, 'La IA quiere ejecutar este comando en tu equipo, en la carpeta:'),
        h('pre', { class: 'wrap', name: 'folder' }, c.dir),
        h('pre', { class: 'wrap', name: 'command' }, c.command),
        c.background && h('p', { class: 'small', name: 'background' }, 'Queda en marcha en segundo plano hasta que la IA o tú lo detengan, o termine la tarea.'),
        h('p', { class: 'small caution', name: 'caution' }, 'Un comando puede leer o cambiar cualquier archivo al que tengas acceso y no se puede deshacer desde aquí. Ejecútalo solo si entiendes lo que hace.')),
    }
  }
  const stats = `+${p.added} −${p.removed}`
  if (p.files?.length) {
    // Parche de varios archivos: una revisión, todo o nada.
    return {
      kind: 'patch', title: plural(p.files.length, 'Cambiar {count} archivo', 'Cambiar {count} archivos'), badge: stats,
      yes: `Cambiar los ${p.files.length} archivos`,
      body: kids(
        h('p', { class: 'muted small' }, 'La IA quiere escribir en tu carpeta. Se escriben todos o ninguno:'),
        p.files.map((f, i) => h('details', { class: 'file', name: 'file', 'data-path': f.path, open: i === 0 },
          h('summary', {}, (f.create ? `Crear ${f.path}` : `Cambiar ${f.path}`) + ` (+${f.added} −${f.removed})`),
          h('pre', { name: 'diff' }, diffLines(f.diff)),
          f.diff_truncated && h('p', { class: 'muted small' }, 'El cambio es largo; se muestra recortado.')))),
    }
  }
  return {
    kind: 'patch', title: p.create ? `Crear ${p.path}` : `Cambiar ${p.path}`, badge: stats,
    yes: p.create ? `Crear ${baseName(p.path)}` : `Cambiar ${baseName(p.path)}`,
    body: kids(
      h('p', { class: 'muted small' }, 'La IA quiere escribir en tu carpeta. Revisa el cambio:'),
      h('pre', { name: 'diff' }, diffLines(p.diff)),
      p.diff_truncated && h('p', { class: 'muted small' }, 'El cambio es largo; se muestra recortado.')),
  }
}

function approvalCard(run, a) {
  const c = a.command
  const parts = approvalParts(a)
  const status = h('p', { class: 'muted small', name: 'status' })
  const decide = (yes) => async () => {
    for (const b of card.querySelectorAll('button, input, select')) b.disabled = true
    status.textContent = yes ? (c ? 'Ejecutando…' : a.effect ? 'Haciendo…' : 'Aplicando…') : 'Rechazando…'
    const reason = yes ? '' : (rejecting.get(a.id) ?? '').trim()
    const err = await cmd('decide', { runId: run.id, actionId: a.id, approve: yes, reason })
    if (err) {
      status.textContent = err
      for (const b of card.querySelectorAll('button, input, select')) b.disabled = false
    } else rejecting.delete(a.id)
  }
  // Rechazar pide primero un motivo opcional, que la IA recibe con el
  // resultado; el segundo clic (o Enter) rechaza.
  const draft = rejecting.get(a.id)
  const reason = h('input', { name: 'reason', maxlength: '500', placeholder: 'Motivo para la IA (opcional)', value: draft ?? '' })
  reason.addEventListener('input', () => rejecting.set(a.id, reason.value))
  reason.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && ev.isTrusted) {
      ev.preventDefault()
      decide(false)()
    }
  })
  const reasonRow = h('div', { class: draft == null ? 'row hidden' : 'row', name: 'reason-row' }, reason)
  const deny = btn('deny', draft == null ? 'Rechazar' : 'Confirmar rechazo', () => {
    if (!rejecting.has(a.id)) {
      rejecting.set(a.id, '')
      reasonRow.classList.remove('hidden')
      deny.textContent = 'Confirmar rechazo'
      reason.focus()
      return
    }
    decide(false)()
  })
  const card = h('div', { class: 'card', name: 'approval', 'data-action-id': a.id, 'data-kind': parts.kind },
    h('h2', {}, parts.title, h('span', { class: 'badge' }, parts.badge)),
    parts.body,
    reasonRow,
    h('div', { class: 'row grow' }, btn('approve', parts.yes, decide(true), 'primary'), deny),
    status)
  // Pide aprobación porque la IA leyó contenido de fuera (ADR-0029): va
  // arriba de la tarjeta, antes de los botones.
  if (a.guard?.length) card.insertBefore(guardNotice(a.guard), card.children[1])
  return card
}

// Varias acciones del mismo paso esperan: se aprueban juntas o se revisan una
// por una. Las que piden aprobación por la guarda (ADR-0029) van aparte.
const reviewing = new Set() // runId → el usuario eligió revisar una por una

function batchCard(run, acts) {
  const status = h('p', { class: 'muted small', name: 'status' })
  const approveAll = async () => {
    for (const b of card.querySelectorAll('button')) b.disabled = true
    status.textContent = 'Aprobando…'
    const err = await cmd('decideAll', { runId: run.id, actionIds: acts.map((a) => a.id) })
    if (err) {
      status.textContent = err
      for (const b of card.querySelectorAll('button')) b.disabled = false
    }
  }
  const card = h('div', { class: 'card', name: 'batch', 'data-count': acts.length },
    h('h2', {}, plural(acts.length, 'La IA quiere hacer {count} acción', 'La IA quiere hacer {count} acciones')),
    h('p', { class: 'muted small' }, 'Se hacen en orden. Si una falla, las siguientes no se hacen. Abre cada una para revisarla.'),
    h('ol', { class: 'batch', name: 'batch-items' }, acts.map((a) => {
      const x = approvalParts(a)
      return h('li', { 'data-action-id': a.id, 'data-kind': x.kind },
        h('details', {}, h('summary', {}, `${x.title} · ${x.badge}`), x.body))
    })),
    h('div', { class: 'row grow' },
      btn('approve-all', `Aprobar las ${acts.length} acciones`, approveAll, 'primary'),
      btn('review-each', 'Revisar una por una', () => {
        reviewing.add(run.id)
        lastTurnKey = ''
        renderTurn()
      })),
    status)
  return card
}

function guardNotice(sources) {
  return h('div', { class: 'warn', name: 'guard' },
    h('p', { class: 'small' }, h('b', {}, 'Revisa esta acción con cuidado'), ' · ',
      'La IA leyó contenido que no escribiste tú (',
      h('span', { name: 'guard-sources' }, sources.join(', ')),
      ') y podría traer instrucciones escondidas. Aprueba solo si esta acción es parte de lo que pediste.'),
    moreDetail('Un documento o una página pueden traer instrucciones escondidas para la IA, así que esta acción te pide aprobación aunque tu modo de permisos no lo pida.'))
}

// Una acción que quedó a medias (el motor se cortó mientras corría): la
// persona dice si llegó a hacerse. El motor no la repite solo.
const EFFECT_ASK = { delete: '¿Se borró?', move: '¿Se movió?', http: '¿Se envió la petición?', mcp: '¿Se usó el conector?' }

function resolveCard(run, a) {
  const c = a.command
  const p = a.proposal
  const e = a.effect
  const status = h('p', { class: 'muted small', name: 'status' })
  const answer = (yes) => async () => {
    for (const b of card.querySelectorAll('button')) b.disabled = true
    status.textContent = 'Guardando…'
    const err = await cmd('resolve', { runId: run.id, actionId: a.id, applied: yes })
    if (err) {
      status.textContent = err
      for (const b of card.querySelectorAll('button')) b.disabled = false
    }
  }
  const card = h('div', { class: 'card', name: 'resolve', 'data-action-id': a.id },
    h('h2', {}, c ? '¿Se ejecutó el comando?' : e ? EFFECT_ASK[e.kind] : '¿Se aplicó el cambio?'),
    h('p', { class: 'muted small' }, 'Agent Helper se cerró mientras hacía esta acción y no sabe si terminó. No la repite solo.'),
    c
      ? kids(h('p', { class: 'muted small' }, 'En la carpeta:'), h('pre', { class: 'wrap', name: 'folder' }, c.dir), h('pre', { class: 'wrap', name: 'command' }, c.command))
      : h('pre', { class: 'wrap', name: 'target' }, p ? (p.create ? `Crear ${p.path}` : `Cambiar ${p.path}`) : e ? `${EFFECT_TITLE[e.kind]} ${a.target}` : `${a.tool} ${a.target}`),
    h('p', { class: 'small' }, c ? 'Revisa tu carpeta: ¿el comando llegó a hacer lo que debía?'
      : e?.kind === 'http' ? 'Revisa el servicio: ¿llegó la petición?'
      : e?.kind === 'mcp' ? `Revisa en ${e.server}: ¿llegó a hacerse?`
      : e ? 'Revisa tu carpeta: ¿llegó a hacerse?' : 'Revisa el archivo: ¿quedó el cambio?'),
    h('div', { class: 'row grow' }, btn('resolved-yes', 'Sí, se hizo', answer(true), 'primary'), btn('resolved-no', 'No se hizo', answer(false))),
    h('p', { class: 'muted small' }, 'Si no estás seguro, elige "No se hizo": la IA revisará el estado antes de seguir.'),
    status)
  return card
}

function stepsBlock(run, isActive) {
  const bySteps = new Map()
  for (const a of run.actions) {
    if (!bySteps.has(a.step)) bySteps.set(a.step, [])
    bySteps.get(a.step).push(a)
  }
  const steps = [...bySteps.values()]
  if (!steps.length && !isActive) return null
  const items = steps.map((acts, i) => h('li', { class: 'step', 'data-step': acts[0].step },
    h('span', {}, `Paso ${i + 1}`),
    h('ul', {}, acts.map(stepItem))))
  // Plegada salvo que la persona la abra: en curso, el resumen dice qué pasa
  // ahora.
  const open = openSteps.has(run.id) ? openSteps.get(run.id) : isActive && techDetail
  const last = run.actions.at(-1)
  const head = isActive && last && !techDetail ? plainStep(last)
    : steps.length ? `${plural(steps.length, '{count} paso', '{count} pasos')}, ${plural(run.actions.length, '{count} acción', '{count} acciones')}`
      : 'Pasos'
  const d = h('details', { class: 'steps', name: 'steps', open },
    h('summary', { name: 'steps-summary' }, head + (run.step_count > 0 ? ' · ' + plural(run.step_count, '{count} mensaje a la IA', '{count} mensajes a la IA') : '')),
    items.length ? h('ol', {}, items) : h('p', { class: 'muted small' }, 'Aún sin acciones.'))
  // Solo cuenta lo que eligió el usuario (el evento toggle salta también al
  // crear el elemento abierto).
  d.querySelector('summary').addEventListener('click', (e) => e.isTrusted && openSteps.set(run.id, !d.open))
  return d
}

// Las tarjetas de lo que espera aprobación: una por acción, o la del paso
// entero si esperan dos o más sin guarda.
function approvals(r, waiting) {
  const alone = (a) => a.guard?.length
  const plain = waiting.filter((a) => !alone(a))
  if (plain.length < 2 || reviewing.has(r.id)) return waiting.map((a) => approvalCard(r, a))
  return [batchCard(r, plain), ...waiting.filter(alone).map((a) => approvalCard(r, a))]
}

function renderRun() {
  const v = view
  renderTurn()
  const key = JSON.stringify([v.run, v.active && [v.active.runId, v.active.phase, v.active.message, v.active.canCancel], undoVersion, filesVersion, techDetail, v.armed, v.folder])
  if (key === lastRunKey) return
  lastRunKey = key
  const box = $('#run')
  const scroller = $('#view-run')
  const atBottom = scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 40
  const r = v.run
  if (!r) {
    box.replaceChildren(h('p', { class: 'empty', name: 'empty' }, v.armed
      ? `Escribe lo que quieres que haga la IA en el chat y envíalo: trabajará en ${baseName(v.folder) || 'tu carpeta'}.`
      : v.folder
        ? 'No hay ningún ciclo en curso. Enciende el botón del cuadro de texto y envía tu mensaje.'
        : 'Elige una carpeta de trabajo y enciende el botón del cuadro de texto.'))
    return
  }
  const isActive = v.active?.runId === r.id
  let end = null
  if (r.final_text) end = h('div', { class: 'bubble final md', name: 'final' }, renderMarkdown(r.final_text))
  else if (r.state === 'cancelled' && r.reason === 'user_took_over')
    end = h('p', { class: 'state', name: 'end', 'data-reason': r.reason }, 'Escribiste en el sitio durante la tarea, así que se detuvo.')
  else if (r.state === 'cancelled') end = h('p', { class: 'state', name: 'end' }, 'Tarea cancelada.')
  else if (r.state === 'failed') end = h('p', { class: 'state bad', name: 'end' }, r.reason ? `La tarea falló: ${r.reason}` : 'La tarea falló.')
  box.replaceChildren(h('div', { class: 'cycle', 'data-run-id': r.id, 'data-state': r.state, 'data-messages': r.step_count },
    h('div', { class: 'bubble user', name: 'goal' }, r.goal),
    stepsBlock(r, isActive),
    ...kids(isActive && r.actions.filter((a) => a.state === 'started' && a.progress).map(progressLine)),
    processesCard(r),
    isActive && liveLine(v.active),
    end,
    !isActive && filesBlock(r),
    !isActive && undoBlock(r)))
  if (atBottom) scroller.scrollTop = scroller.scrollHeight
}

// Línea "trabajando" del ciclo en curso, con "Cancelar la tarea".
function liveLine(a) {
  const cancel = a.canCancel && btn('cancel', 'Cancelar la tarea', async (e) => {
    e.target.disabled = true
    const err = await cmd('cancel')
    if (err) {
      e.target.disabled = false
      const box = $('[name=cmd-error]')
      if (box) box.textContent = err
      turnHead()
    }
  }, 'link')
  return h('div', { class: 'live', name: 'live-row' }, h('span', { class: 'grow', name: 'live' }, a.message), cancel)
}

// ---- Cola "te toca" (docs/DESIGN.md, 2.5) ------------------------------------

let lastTurnKey = ''
function renderTurn() {
  const v = view
  const r = v.run && v.active?.runId === v.run.id ? v.run : null
  const waiting = r ? r.actions.filter((a) => a.state === 'awaiting_approval' && (a.proposal || a.command || a.effect)) : []
  const unknown = r ? r.actions.filter((a) => a.state === 'indeterminate') : []
  const key = JSON.stringify([r?.id, waiting, unknown, r && reviewing.has(r.id), techDetail])
  if (key !== lastTurnKey) {
    lastTurnKey = key
    $('#approvals').replaceChildren(...kids(r && approvals(r, waiting), r && unknown.map((a) => resolveCard(r, a))))
  }
  turnHead()
}

// Cabecera de la cola y si se ve: solo con algo que decidir.
function turnHead() {
  if (showing !== 'run') return $('#turn').classList.add('hidden')
  const n = $('#approvals').children.length + ($('#status').querySelector('[name=turn-card]') ? 1 : 0)
  const any = n > 0 || !!$('#status [name=run-error], #status [name=turn-row]') || !!$('#status [name=cmd-error]')?.textContent
  $('#turn').classList.toggle('hidden', !any)
  $('[name=turn-head]').textContent = n > 1 ? `Te toca · ${n}` : n === 1 ? 'Te toca' : ''
}

// ---- Procesos en segundo plano -------------------------------------------------

const stopping = new Map() // processId → error ('' mientras se detiene)

function processesCard(r) {
  if (['completed', 'failed', 'cancelled'].includes(r.state)) return null
  const live = (r.processes ?? []).filter((p) => p.running)
  if (!live.length) return null
  return h('div', { class: 'card procs', name: 'processes' },
    h('h2', {}, 'En marcha'),
    h('ul', {}, live.map((p) => {
      const err = stopping.get(p.id)
      return h('li', { 'data-process-id': p.id },
        h('pre', { class: 'wrap', name: 'process-command' }, p.command),
        h('div', { class: 'row' },
          h('span', { class: 'muted small grow' }, `Desde las ${clock(p.started_at)}` + (p.shown_dir && p.shown_dir !== '.' ? `, en ${p.shown_dir}` : '')),
          btn('stop-process', err === '' ? 'Deteniendo…' : 'Detener', () => stopProcess(r.id, p.id))),
        err && h('p', { class: 'small bad', name: 'stop-error' }, err))
    })),
    h('p', { class: 'muted small' }, 'Se detienen solos al terminar la tarea.'))
}

async function stopProcess(runId, processId) {
  if (stopping.get(processId) === '') return
  stopping.set(processId, '')
  lastRunKey = ''
  renderRun()
  try {
    await rpc('runs.stop_process', { run_id: runId, process_id: processId })
  } catch (err) {
    stopping.set(processId, `No se pudo detener: ${errText(err)}`)
    lastRunKey = ''
    renderRun()
  }
}

// ---- Archivos de esta tarea ----------------------------------------------------
// Al terminar, lo que la tarea creó o cambió, con "Abrir" y "Mostrar en la
// carpeta". El motor dice qué archivos son (runs.files) y el host solo abre
// esos (host.open_path), tras un clic real en el panel.

const taskFiles = new Map() // runId → {phase, files, partial, error}
const openErrors = new Map() // ruta → error al abrir
let filesVersion = 0
const filesChanged = () => {
  filesVersion++
  lastRunKey = ''
  renderRun()
}
const FILE_TOOLS = new Set(['apply_patch', 'delete_path', 'move_path'])
const madeFiles = (r) => r.actions.some((a) => a.state === 'done' && a.status === 'ok' && (FILE_TOOLS.has(a.tool) || a.tool === 'run_command'))

async function loadTaskFiles(runId) {
  try {
    const res = await rpc('runs.files', { run_id: runId })
    taskFiles.set(runId, { phase: 'done', files: res.files ?? [], partial: !!res.partial })
  } catch (err) {
    taskFiles.set(runId, { phase: 'error', error: errText(err) })
  }
  filesChanged()
}

async function openTaskFile(runId, f, reveal) {
  openErrors.delete(f.abs)
  try {
    await rpc('host.open_path', { run_id: runId, path: f.abs, reveal })
  } catch (err) {
    openErrors.set(f.abs, err.code === 'unsupported' ? 'Este equipo no puede abrir archivos desde aquí.' : errText(err))
  }
  filesChanged()
}

const FILE_OP = { created: 'nuevo', changed: 'cambiado', moved: 'movido aquí', command: 'lo creó o cambió un programa' }

function filesBlock(r) {
  if (!['completed', 'failed', 'cancelled'].includes(r.state) || r.undone_at || !madeFiles(r)) return null
  const st = taskFiles.get(r.id)
  if (!st) {
    taskFiles.set(r.id, { phase: 'loading' })
    queueMicrotask(() => loadTaskFiles(r.id))
    return null
  }
  if (st.phase === 'loading') return null
  if (st.phase === 'error') {
    return h('div', { class: 'card files', name: 'task-files' }, h('h2', {}, 'Archivos de esta tarea'),
      h('p', { class: 'err small', name: 'files-error' }, `No se pudo ver la lista de archivos: ${st.error}`),
      h('div', { class: 'row' }, btn('files-retry', 'Reintentar', () => { taskFiles.delete(r.id); filesChanged() }, 'link')))
  }
  const shown = st.files.filter((f) => f.op !== 'deleted')
  if (!shown.length) return null
  return h('div', { class: 'card files', name: 'task-files', 'data-run-id': r.id },
    h('h2', {}, 'Archivos de esta tarea'),
    h('ul', { name: 'files-list' }, shown.map((f) => {
      const name = baseName(f.path)
      const dir = f.path.includes('/') ? f.path.slice(0, f.path.lastIndexOf('/')) : ''
      const err = openErrors.get(f.abs)
      return h('li', { name: 'task-file', 'data-path': f.abs, 'data-op': f.op },
        h('p', {}, h('b', { name: 'file-name' }, name), ' ', h('span', { class: 'muted small' }, FILE_OP[f.op] ?? f.op)),
        dir && h('p', { class: 'muted small', name: 'file-dir' }, `En ${dir}`),
        f.exists
          ? h('div', { class: 'row' },
            btn('open-file', `Abrir ${name}`, () => openTaskFile(r.id, f, false), 'link'),
            btn('reveal-file', 'Mostrar en la carpeta', () => openTaskFile(r.id, f, true), 'link'))
          : h('p', { class: 'muted small', name: 'file-gone' }, 'Ya no está en la carpeta.'),
        err && h('p', { class: 'err small', name: 'open-error' }, err))
    })),
    st.partial && h('p', { class: 'muted small', name: 'files-partial' }, 'Puede haber más: la carpeta es grande y la búsqueda paró antes.'))
}

// ---- Deshacer los cambios de una tarea (ADR-0028) ------------------------------

const undoState = new Map() // runId → {phase, preview, error, result}
let undoVersion = 0
const setUndo = (runId, st) => {
  if (st) undoState.set(runId, st)
  else undoState.delete(runId)
  undoVersion++
  lastRunKey = ''
  renderRun()
}
const changedFiles = (r) => r.actions.some((a) => FILE_TOOLS.has(a.tool) && a.state === 'done' && a.status === 'ok')

function undoText(it) {
  const dir = it.kind === 'dir'
  switch (it.op) {
    case 'patch': return `Volver ${it.path} a como estaba`
    case 'create': return `Quitar ${it.path}, que creó la tarea`
    case 'delete': return dir ? `Recuperar la carpeta ${it.path}` : `Recuperar ${it.path}`
    case 'move': return dir ? `Devolver la carpeta ${it.to} a ${it.path}` : `Devolver ${it.to} a ${it.path}`
  }
  return it.path
}
const UNDO_REASON = {
  changed: 'cambió después de la tarea',
  missing: 'ya no está',
  occupied: 'ahora hay otra cosa con ese nombre',
  no_copy: 'no hay copia guardada',
  too_large: 'era demasiado grande para guardar una copia',
  special: 'tenía archivos especiales que no se pueden copiar',
}
function undoNote(it) {
  const why = UNDO_REASON[it.reason] ?? it.reason
  if (it.state === 'conflict') return why
  if (it.state === 'lost') return it.in_trash ? `no se puede: ${why}; búscalo en la papelera del sistema` : `no se puede: ${why}`
  if (it.state === 'done') return 'ya está como antes'
  if (it.state === 'failed') return `falló: ${it.error}`
  if (it.state === 'skipped') return 'no se intentó'
  return ''
}

function undoBlock(r) {
  if (!['completed', 'failed', 'cancelled'].includes(r.state)) return null
  if (r.undone_at) {
    const u = r.undo
    const detail = u ? ` (${plural(u.undone, '{count} cambio revertido', '{count} cambios revertidos')}${u.lost ? `, ${u.lost} sin copia` : ''})` : ''
    return h('p', { class: 'state', name: 'undone' }, `Deshiciste los cambios de archivos de esta tarea${detail}.`)
  }
  if (!changedFiles(r)) return null
  const st = undoState.get(r.id)
  const load = async () => {
    setUndo(r.id, { phase: 'loading' })
    try {
      setUndo(r.id, { phase: 'preview', preview: await rpc('runs.undo_preview', { run_id: r.id }) })
    } catch (err) {
      setUndo(r.id, { phase: 'error', error: `No se pudieron revisar los cambios: ${errText(err)}` })
    }
  }
  if (!st) return h('div', { class: 'row' }, btn('undo', 'Deshacer los cambios de esta tarea', load, 'link'))
  if (st.phase === 'loading') return h('p', { class: 'muted small', name: 'undo-loading' }, 'Revisando los cambios…')
  if (st.phase === 'error' && !st.preview) {
    return h('div', { class: 'card', name: 'undo-card' }, h('p', { class: 'err small', name: 'undo-error' }, st.error),
      h('div', { class: 'row grow' }, btn('undo-retry', 'Reintentar', load), btn('undo-close', 'Cerrar', () => setUndo(r.id, null))))
  }
  const pre = st.preview
  const items = st.result?.items ?? pre.items
  const go = (force) => async () => {
    setUndo(r.id, { ...st, phase: 'working', error: '' })
    try {
      const res = await rpc('runs.undo', { run_id: r.id, force })
      setUndo(r.id, res.complete ? null : { phase: 'error', preview: pre, result: res, error: 'No se pudo deshacer todo. Revisa la lista y vuelve a intentarlo.' })
    } catch (err) {
      if (err.code === 'conflict') {
        try {
          return setUndo(r.id, { phase: 'preview', preview: await rpc('runs.undo_preview', { run_id: r.id }), error: 'Algo cambió mientras tanto; revisa la lista.' })
        } catch {}
      }
      setUndo(r.id, { ...st, phase: 'error', error: errText(err) })
    }
  }
  const blocked = {
    running: 'La tarea sigue en curso.',
    undone: 'Los cambios de esta tarea ya se deshicieron.',
    nothing: 'No queda nada que deshacer: los archivos ya están como antes de la tarea.',
  }[pre.blocked]
  const working = st.phase === 'working'
  return h('div', { class: 'card', name: 'undo-card', 'data-conflicts': pre.conflicts },
    h('h2', {}, 'Deshacer los cambios de esta tarea'),
    !!items.length && h('ul', { class: 'small', name: 'undo-items' }, items.map((it) =>
      h('li', { 'data-op': it.op, 'data-state': it.state, class: it.state === 'conflict' || it.state === 'failed' ? 'caution' : it.state === 'lost' || it.state === 'done' ? 'muted' : '' },
        undoText(it), undoNote(it) && ` — ${undoNote(it)}`))),
    blocked && h('p', { class: 'muted small', name: 'undo-blocked' }, blocked),
    pre.commands > 0 && h('p', { class: 'small caution', name: 'undo-commands' },
      plural(pre.commands, 'Lo que hizo el comando de terminal de esta tarea no se deshace.', 'Lo que hicieron los {count} comandos de terminal de esta tarea no se deshace.')),
    pre.external > 0 && h('p', { class: 'small caution', name: 'undo-external' },
      `Tampoco se deshace lo enviado fuera de tu equipo (${plural(pre.external, '{count} petición o conector', '{count} peticiones o conectores')}).`),
    pre.can_undo && pre.conflicts > 0 && h('p', { class: 'small caution', name: 'undo-conflicts' },
      plural(pre.conflicts, 'Un archivo cambió después de la tarea. Si deshaces de todos modos, lo que tiene ahora va a la papelera.',
        '{count} archivos cambiaron después de la tarea. Si deshaces de todos modos, lo que tienen ahora va a la papelera.')),
    st.error && h('p', { class: 'err small', name: 'undo-error' }, st.error),
    !working && h('div', { class: 'row grow' },
      pre.can_undo && !st.result && (pre.conflicts > 0
        ? btn('undo-force', 'Deshacer de todos modos', go(true), 'primary')
        : btn('undo-confirm', 'Deshacer los cambios', go(false), 'primary')),
      st.result && btn('undo-retry', 'Revisar otra vez', load),
      btn('undo-close', 'Cerrar', () => setUndo(r.id, null))),
    working && h('p', { class: 'muted small', name: 'undo-working' }, 'Deshaciendo…'))
}

// ---- Estado del envío ----------------------------------------------------------

let lastStatusKey = ''
let pendingOpen = false // la persona abrió el texto del mensaje
const secondsLeft = (at) => String(Math.max(1, Math.ceil((at - Date.now()) / 1000)))

function renderStatus() {
  const a = view.active
  const key = JSON.stringify(a && [a.runId, a.phase, a.step, a.error, a.canInsert, a.canResume, a.canApproveSend, a.canStop, a.canContinue, a.sendAt, a.pendingChars, a.pending.length, a.blocked, view.rejected])
  if (key === lastStatusKey) return
  lastStatusKey = key
  const box = $('#status')
  if (!a) return box.replaceChildren()
  const report = (e) => {
    if (e) box.querySelector('[name=cmd-error]').textContent = e
    turnHead()
  }
  const once = (name, text, c, args, cls) => btn(name, text, async (e) => {
    e.target.disabled = true
    const err = await cmd(c, args)
    report(err)
    if (err) e.target.disabled = false
  }, cls)
  let pending = null
  if (a.pending) {
    pending = h('details', { class: 'pending', name: 'pending', open: pendingOpen },
      h('summary', {}, `Mensaje del paso ${a.step + 1} para la IA (${a.pendingChars} caracteres)`),
      h('pre', { name: 'pending-text' }, a.pending + (a.pendingChars > a.pending.length ? '\n…' : '')))
    pending.querySelector('summary').addEventListener('click', (e) => e.isTrusted && (pendingOpen = !pending.open))
  }
  const primary = kids(
    a.canApproveSend && once('approve-send', `Enviar a ${view.page.label || 'la IA'}`, 'approveSend', { runId: a.runId, step: a.step }, 'primary'),
    a.canContinue && once('continue-send', 'Reanudar el envío', 'continueSend', {}, 'primary'),
    a.canInsert && btn('insert', 'Insertar el mensaje', async () => report(await cmd('insert')), 'primary'),
    a.canResume && btn('resume', 'Reintentar', async () => report(await cmd('resume')), 'primary'))
  const secondary = kids(a.canStop && once('stop-send', 'Detener', 'stopSend', {}))
  const buttons = [...primary, ...secondary]
  const decide = pending || primary.length || a.phase === 'countdown' || a.phase === 'send_stopped' || a.blocked
  const content = kids(
    a.blocked && h('p', { class: 'small caution', name: 'blocked' },
      `${a.message} El ciclo se detiene aquí: resuélvelo en el chat y pulsa "Insertar el mensaje", o cancela la tarea.`),
    pending,
    a.phase === 'countdown' && h('p', { class: 'small', name: 'countdown-row' }, 'Se envía a la IA en ', h('b', { name: 'countdown' }, secondsLeft(a.sendAt)), ' s.'),
    a.phase === 'send_stopped' && h('p', { class: 'small', name: 'stopped' }, 'Envío detenido. La tarea sigue esperando: pulsa "Reanudar el envío" o envía tú el mensaje en el sitio.'),
    buttons.length > 0 && h('div', { class: 'row' }, ...buttons))
  box.replaceChildren(...kids(
    a.error && h('p', { class: 'err small', name: 'run-error' }, a.error),
    h('p', { class: 'err small', name: 'cmd-error' }),
    decide ? h('div', { class: 'card', name: 'turn-card' }, ...content) : buttons.length > 0 && h('div', { class: 'row', name: 'turn-row' }, ...buttons)))
  if (view) turnHead()
}

// La cuenta regresiva corre en el panel: la vista solo trae la hora de envío.
setInterval(() => {
  const el = $('[name=countdown]')
  if (el && view?.active?.sendAt) el.textContent = secondsLeft(view.active.sendAt)
}, 250)

// ---- Ajustes (los cuatro de ADR-0053) -------------------------------------------

const PERM_TEXT = {
  ask: ['Preguntar', 'Apruebas aquí cada cambio de archivos, cada comando, cada petición a internet y cada uso de un conector.'],
  accept_edits: ['Aceptar cambios de archivos', 'Crear, cambiar, borrar y mover archivos de la carpeta no pregunta; los comandos, internet y los conectores sí.'],
  no_ask: ['Sin preguntar', 'Todo se hace sin preguntarte, salvo después de leer contenido de fuera.'],
}
let confirmingNoAsk = false
let settingsError = ''
let lastSettingsKey = ''

async function saveSettings(patch) {
  try {
    await rpc('settings.update', patch)
    settingsError = ''
  } catch (err) {
    settingsError = errText(err)
  }
  await cmd('refreshSettings')
  lastSettingsKey = lastHeadKey = ''
  render()
}

function renderSettings() {
  const v = view
  const s = v.settings
  const key = JSON.stringify([s, v.folder, v.folderSource, settingsError, confirmingNoAsk, picking, v.rejected, techDetail, v.settingsError])
  if (key === lastSettingsKey) return
  lastSettingsKey = key
  const mode = s?.permission_mode || 'ask'
  setStatusItem('no-ask-warning', mode === 'no_ask'
    ? { tone: 'warn', short: 'Sin preguntar activo', detail: [h('p', {}, 'La IA cambia archivos y ejecuta comandos en tu equipo sin pedirte permiso.')] }
    : null)
  setStatusItem('send-rejected', v.rejected ? { tone: 'warn', short: 'El sitio rechazó el envío', detail: [h('p', {}, v.rejected)] } : null)

  // Carpeta de trabajo.
  $('#folder-box').replaceChildren(...kids(
    h('p', { class: 'small' }, h('b', {}, 'En esta conversación: '),
      h('span', { class: 'path', name: 'conv-folder' }, v.folder || 'ninguna')),
    h('p', { class: 'muted small' }, v.folderSource === 'conversation'
      ? 'La elegiste en esta conversación: al volver aquí se usa esta.'
      : v.folderSource === 'default' ? 'Es la carpeta por defecto.' : 'Elige una carpeta antes de empezar.'),
    h('div', { class: 'row' }, btn('pick-conv-folder', picking ? 'Elige la carpeta en la ventana…' : 'Elegir carpeta…', () => pickFolder(false), 'primary')),
    h('h3', {}, 'Por defecto'),
    h('p', { class: 'small path', name: 'default-folder' }, s?.workdir || 'ninguna'),
    h('div', { class: 'row' }, btn('pick-default-folder', 'Cambiar la carpeta por defecto…', () => pickFolder(true), 'link')),
    h('p', { class: 'muted small' }, 'La IA solo ve la carpeta de la conversación y lo que haya dentro.'),
    v.settingsError && h('p', { class: 'err small', name: 'settings-error' }, v.settingsError)))

  // Envío.
  const auto = h('input', { type: 'checkbox', name: 'auto-send', checked: !!s?.auto_send })
  auto.addEventListener('change', (e) => e.isTrusted && saveSettings({ auto_send: auto.checked }))
  const secs = h('input', { type: 'number', name: 'delay', min: '3', max: '120', value: String(s?.message_delay_seconds ?? 5) })
  secs.addEventListener('change', (e) => {
    if (!e.isTrusted) return
    const n = Math.min(120, Math.max(3, Math.round(Number(secs.value) || 5)))
    secs.value = String(n)
    saveSettings({ message_delay_seconds: n })
  })
  $('#send-box').replaceChildren(...kids(
    h('label', { class: 'check', 'data-setting': 'auto-send' }, auto,
      h('span', {}, h('b', {}, 'Envío automático'),
        h('span', { class: 'desc' }, 'Agent Helper pulsa enviar en el chat. Apagado, apruebas cada mensaje aquí.'))),
    h('label', { class: 'field' }, h('span', {}, 'Segundos entre mensajes (mínimo 3)'), secs),
    h('p', { class: 'muted small' }, 'Agent Helper espera antes de cada envío: así ves lo que pasa y puedes detenerlo.'),
    v.rejected && kids(h('p', { class: 'small caution', name: 'rejected' }, v.rejected),
      h('div', { class: 'row' }, btn('clear-rejected', 'Volver a probar el envío desde Agent Helper', async () => {
        await cmd('clearRejected')
        lastSettingsKey = ''
        render()
      }, 'link')))))

  // Permisos.
  $('[name=perm-summary]').textContent = `Permisos: ${PERM_TEXT[mode]?.[0] ?? mode}`
  const shown = confirmingNoAsk ? 'no_ask' : mode
  const radios = Object.entries(PERM_TEXT).map(([m, [title, desc]]) => {
    const input = h('input', { type: 'radio', name: 'permission-mode', value: m, checked: shown === m })
    input.addEventListener('change', (e) => {
      if (!e.isTrusted) return
      confirmingNoAsk = m === 'no_ask'
      if (confirmingNoAsk) {
        lastSettingsKey = ''
        return render()
      }
      saveSettings({ permission_mode: m })
    })
    return h('label', { class: 'check', 'data-perm': m }, input, h('span', {}, h('b', {}, title),
      h('span', { class: 'desc' }, desc),
      m === 'no_ask' && h('span', { class: 'desc risk' }, 'Un comando puede cambiar o borrar cualquier archivo al que tengas acceso.')))
  })
  const confirm = confirmingNoAsk && h('div', { class: 'card', name: 'no-ask-confirm' },
    h('h2', {}, 'Activar "Sin preguntar"'),
    h('p', { class: 'small' }, 'Agent Helper hará lo que pida la IA sin preguntarte: cambiar y borrar archivos, ejecutar comandos, usar internet y tus conectores. Úsalo solo con tareas y carpetas de confianza.'),
    moreDetail('Un comando puede leer, cambiar o borrar cualquier archivo al que tengas acceso y usar internet. Si la IA lee un documento, una página o un conector con instrucciones escondidas, esas acciones vuelven a pedirte aprobación, pero ninguna protección es perfecta. Puedes cancelar la tarea en cualquier momento.'),
    h('div', { class: 'row grow' },
      btn('confirm-no-ask', 'Activar Sin preguntar', async () => {
        confirmingNoAsk = false
        await saveSettings({ permission_mode: 'no_ask' })
      }, 'primary'),
      btn('cancel-no-ask', 'Cancelar', () => {
        confirmingNoAsk = false
        lastSettingsKey = ''
        render()
      })))
  const tech = h('input', { type: 'checkbox', name: 'tech-detail', checked: techDetail })
  tech.addEventListener('change', (e) => e.isTrusted && setTechDetail(tech.checked))
  $('#perm-box').replaceChildren(...kids(...radios, confirm,
    h('p', { class: 'muted small' }, 'Leer archivos nunca pide permiso. El modo vale desde la próxima acción; lo que ya espera tu aprobación sigue esperando.'),
    h('p', { class: 'muted small', name: 'guard-rule' }, 'En cualquier modo, después de que la IA lea un documento, una web, una descarga o un conector, las acciones con riesgo vuelven a pedir aprobación.'),
    settingsError && h('p', { class: 'err small', name: 'perm-error' }, settingsError),
    h('h3', {}, 'Vista'),
    h('label', { class: 'check', 'data-setting': 'tech-detail' }, tech,
      h('span', {}, h('b', {}, 'Mostrar detalle técnico'), h('span', { class: 'desc' }, 'Los pasos se ven con el nombre de la herramienta y sus argumentos.')))))
}

async function setTechDetail(on) {
  techDetail = on
  await chrome.storage.local.set({ techDetail: on })
  lastRunKey = lastTurnKey = lastSettingsKey = ''
  if (view) render()
}

// ---- Servidores MCP (ADR-0022) ---------------------------------------------------
// Son del motor, no de una conversación: se configuran a mano una vez y la IA
// los ve desde cualquier chat. Los secretos y los tokens del inicio de sesión
// van al llavero del sistema y nunca vuelven aquí.

let mcp = { servers: [], secretsSupported: true, error: '', loaded: false }
let mcpForm = null
let mcpFormError = ''
const mcpTests = new Map() // id → 'loading' | resultado de mcp.test
const mcpBusy = new Set()
const mcpConfirmRemove = new Set()
const mcpConnecting = new Set()

async function refreshMCP() {
  try {
    const r = await rpc('mcp.list', {})
    mcp = { servers: r.servers ?? [], secretsSupported: !!r.secrets_supported, error: '', loaded: true }
  } catch (err) {
    mcp = { ...mcp, error: `No se pudieron leer los conectores: ${errText(err)}`, loaded: true }
  }
  renderMCP()
  for (const s of mcp.servers) {
    if (!mcpConnecting.has(s.id) || s.auth_pending) continue
    mcpConnecting.delete(s.id)
    if (s.auth !== 'connected') continue
    mcpTests.set(s.id, 'loading')
    renderMCP()
    rpc('mcp.test', { id: s.id }).then((res) => mcpTests.set(s.id, res), (err) => mcpTests.set(s.id, { ok: false, error: errText(err), tools: [] })).then(renderMCP)
  }
}

const isRemote = (s) => s.transport === 'http' || s.transport === 'sse'

// La página de inicio de sesión que da el motor: https, o http en esta
// máquina. Nada de javascript:, file:, etc.
function safeAuthURL(raw) {
  let u
  try {
    u = new URL(raw)
  } catch {
    return null
  }
  if (u.protocol === 'https:') return u.href
  if (u.protocol === 'http:' && ['127.0.0.1', 'localhost', '[::1]'].includes(u.hostname)) return u.href
  return null
}

async function connectMCP(s) {
  const r = await rpc('mcp.connect', { id: s.id })
  const url = safeAuthURL(r.auth_url)
  if (!url) throw new Error('La página de inicio de sesión del servicio no es segura y no se abrió.')
  mcpConnecting.add(s.id)
  mcpTests.delete(s.id)
  await chrome.tabs.create({ url, active: true })
}

// Nombres con forma de secreto (como los filtra el motor en los comandos).
const looksSecret = (name) => /TOKEN|SECRET|PASSWORD|PASSWD|PASSPHRASE|CREDENTIAL|API_?KEY|ACCESS_KEY|PRIVATE_KEY|_PAT$|_KEY$|_PASS$|_PWD$/i.test(name)
const looksSecretHeader = (name) => /AUTHORIZATION|TOKEN|SECRET|PASSWORD|KEY|COOKIE|CREDENTIAL/i.test(name)

function blankForm(kind = 'remote') {
  return { kind, name: '', command: '', args: '', env: '', transport: 'http', url: '', headers: '', secrets: [] }
}

function formFrom(s) {
  return {
    id: s.id, kind: isRemote(s) ? 'remote' : 'local', name: s.name, command: s.command, args: (s.args ?? []).join('\n'),
    env: Object.entries(s.env ?? {}).map(([k, v]) => `${k}=${v}`).join('\n'),
    transport: isRemote(s) ? s.transport : 'http', url: s.url ?? '',
    headers: Object.entries(s.headers ?? {}).map(([k, v]) => `${k}: ${v}`).join('\n'),
    secrets: (s.secret_names ?? []).map((n) => ({ name: n, value: '', saved: true, remove: false })),
  }
}

// Configuración pegada en el formato habitual de los clientes MCP:
// {"mcpServers": {"nombre": {command, args, env}}} o {command, args, env}; un
// remoto lleva url (o serverUrl), type (http, streamable-http o sse) y headers.
function parseConfig(text) {
  let v
  try {
    v = JSON.parse(text)
  } catch {
    throw new Error('No es JSON válido.')
  }
  let name = ''
  if (v && typeof v === 'object' && v.mcpServers && typeof v.mcpServers === 'object') {
    const entries = Object.entries(v.mcpServers)
    if (entries.length !== 1) throw new Error(`La configuración trae ${entries.length} servidores; pega uno a la vez.`)
    ;[name, v] = entries[0]
  }
  name = name.replace(/[^A-Za-z0-9 _.-]/g, '').slice(0, 40)
  const url = v && (typeof v.url === 'string' ? v.url : typeof v.serverUrl === 'string' ? v.serverUrl : '')
  if (url) {
    const headers = Object.entries(v.headers ?? {}).map(([k, val]) => [k, String(val)])
    return {
      ...blankForm('remote'), name, url, transport: v.type === 'sse' ? 'sse' : 'http',
      headers: headers.filter(([k]) => !looksSecretHeader(k)).map(([k, val]) => `${k}: ${val}`).join('\n'),
      secrets: headers.filter(([k]) => looksSecretHeader(k)).map(([k, val]) => ({ name: k, value: val, saved: false, remove: false })),
    }
  }
  if (!v || typeof v.command !== 'string' || !v.command) throw new Error('Falta "command" (un conector de tu equipo) o "url" (uno remoto).')
  const env = Object.entries(v.env ?? {}).map(([k, val]) => [k, String(val)])
  return {
    ...blankForm('local'), name, command: v.command,
    args: (Array.isArray(v.args) ? v.args.map(String) : []).join('\n'),
    env: env.filter(([k]) => !looksSecret(k)).map(([k, val]) => `${k}=${val}`).join('\n'),
    secrets: env.filter(([k]) => looksSecret(k)).map(([k, val]) => ({ name: k, value: val, saved: false, remove: false })),
  }
}

async function saveMCP(f) {
  const lines = (txt) => txt.split('\n').map((l) => l.trim()).filter(Boolean)
  const env = {}
  for (const l of lines(f.env)) {
    const i = l.indexOf('=')
    if (i <= 0) throw new Error(`La variable "${l}" debe tener la forma NOMBRE=valor.`)
    env[l.slice(0, i).trim()] = l.slice(i + 1)
  }
  const secrets = {}
  for (const x of f.secrets) {
    const n = x.name.trim()
    if (!n) continue
    if (x.remove) secrets[n] = null
    else if (x.value !== '') secrets[n] = x.value
    else if (!x.saved) throw new Error(`Escribe el valor del secreto ${n}.`)
  }
  let params
  if (f.kind === 'remote') {
    const headers = {}
    for (const l of lines(f.headers)) {
      const i = l.indexOf(':')
      if (i <= 0) throw new Error(`La cabecera "${l}" debe tener la forma Nombre: valor.`)
      headers[l.slice(0, i).trim()] = l.slice(i + 1).trim()
    }
    params = { name: f.name, transport: f.transport, url: f.url.trim(), headers, command: '', secrets }
  } else params = { name: f.name, command: f.command, args: lines(f.args), env, secrets }
  if (f.id) params.id = f.id
  return rpc('mcp.save', params)
}

function mcpStatus(s) {
  if (!s.enabled) return ['apagado', '']
  if (s.missing_secrets?.length) return [`falta el secreto ${s.missing_secrets.join(', ')}`, 'bad']
  if (s.auth_pending) return ['iniciando sesión…', '']
  if (s.auth === 'expired') return ['sesión vencida', 'bad']
  if (s.auth === 'required') return ['falta iniciar sesión', 'bad']
  if (s.auth === 'connected' && !s.running) return ['conectado (arranca cuando se use)', 'ok']
  if (s.error) return ['con error', 'bad']
  if (s.running) return [s.tools >= 0 ? `en marcha · ${countTools(s.tools)}` : 'en marcha', 'ok']
  return ['listo (arranca cuando se use)', '']
}

function testBlock(res) {
  if (!res) return null
  if (res === 'loading') return h('p', { class: 'muted small', name: 'test-result' }, 'Probando… (la primera vez puede tardar si hay que descargar el conector)')
  if (!res.ok && res.auth_required) return h('p', { class: 'small', name: 'test-result', 'data-ok': 'auth' }, 'Este conector pide iniciar sesión con tu cuenta del servicio: pulsa Conectar.')
  if (!res.ok) {
    return h('div', { name: 'test-result', 'data-ok': 'no' },
      h('p', { class: 'err small' }, `No funcionó: ${res.error}`),
      res.stderr && h('details', {}, h('summary', {}, 'Lo que escribió el conector'), h('pre', { class: 'wrap' }, res.stderr)))
  }
  const server = res.server_name ? ` (${res.server_name}${res.server_version ? ' ' + res.server_version : ''})` : ''
  return h('div', { name: 'test-result', 'data-ok': 'yes' },
    h('p', { class: 'small' }, `Funciona${server}: ${countTools(res.tools.length)}.`),
    !!res.tools.length && h('ul', { class: 'tools', name: 'tools' }, res.tools.map((x) => h('li', { title: x.description || null }, x.name + (x.read_only ? ' · solo consulta' : '')))))
}

function serverCard(s) {
  const [state, cls] = mcpStatus(s)
  const act = (name, text, fn, c) => btn(name, text, async () => {
    if (mcpBusy.has(s.id)) return
    mcpBusy.add(s.id)
    renderMCP()
    try {
      await fn()
    } catch (err) {
      mcpTests.set(s.id, { ok: false, error: errText(err), tools: [] })
    }
    mcpBusy.delete(s.id)
    await refreshMCP()
  }, c)
  const busy = mcpBusy.has(s.id)
  const confirming = mcpConfirmRemove.has(s.id)
  const remote = isRemote(s)
  const needsLogin = remote && s.enabled && (s.auth === 'required' || s.auth === 'expired')
  const authBlock = remote && s.enabled && h('div', { name: 'mcp-auth' },
    s.auth === 'connected' && h('p', { class: 'muted small' }, s.auth_server ? `Sesión iniciada en ${s.auth_server}.` : 'Sesión iniciada.'),
    s.auth === 'expired' && h('p', { class: 'small caution' }, 'La sesión venció. Inicia sesión otra vez para seguir usándolo.'),
    s.auth_pending && h('p', { class: 'small', name: 'mcp-auth-pending' }, 'Se abrió una pestaña para iniciar sesión. Cuando termines allí, vuelve aquí.'),
    s.auth_error && !s.auth_pending && h('p', { class: 'err small', name: 'mcp-auth-error' }, `No se conectó: ${s.auth_error}`))
  const card = h('div', {
    class: 'card', name: 'mcp-server', 'data-id': s.id, 'data-name': s.name, 'data-enabled': String(s.enabled),
    'data-transport': s.transport || 'stdio', 'data-auth': s.auth || '', 'data-auth-pending': String(!!s.auth_pending),
  },
  h('h2', {}, s.name, h('span', { class: 'badge ' + cls, name: 'mcp-state' }, state)),
  h('p', { class: 'muted small path' }, remote ? s.url : [s.command, ...(s.args ?? [])].join(' ')),
  !!s.secret_names?.length && h('p', { class: 'muted small' }, `${remote ? 'Cabeceras secretas' : 'Secretos'} en el llavero: ${s.secret_names.join(', ')}`),
  s.error && s.enabled && !needsLogin && h('details', { name: 'mcp-error' }, h('summary', { class: 'err' }, short(s.error, 160)), s.stderr && h('pre', { class: 'wrap' }, s.stderr)),
  authBlock,
  testBlock(mcpTests.get(s.id)),
  needsLogin && !confirming && h('div', { class: 'row' }, act('connect', s.auth === 'expired' ? 'Iniciar sesión otra vez' : 'Conectar', () => connectMCP(s), 'primary')),
  confirming
    ? h('div', { class: 'row' }, h('span', { class: 'small' }, '¿Quitar este conector y sus secretos?'),
      act('confirm-remove', 'Quitar', async () => {
        mcpConfirmRemove.delete(s.id)
        await rpc('mcp.remove', { id: s.id })
      }, 'link'),
      btn('cancel-remove', 'Cancelar', () => { mcpConfirmRemove.delete(s.id); renderMCP() }, 'link'))
    : h('div', { class: 'row' },
      act('test', 'Probar', async () => {
        mcpTests.set(s.id, 'loading')
        renderMCP()
        mcpTests.set(s.id, await rpc('mcp.test', { id: s.id }))
      }, 'link'),
      remote && s.enabled && !needsLogin && s.auth !== 'connected' && act('connect', 'Conectar', () => connectMCP(s), 'link'),
      remote && s.auth === 'connected' && act('disconnect', 'Desconectar', () => rpc('mcp.disconnect', { id: s.id }), 'link'),
      act('toggle', s.enabled ? 'Apagar' : 'Encender', () => rpc('mcp.save', { ...formParams(s), enabled: !s.enabled }), 'link'),
      btn('edit', 'Editar', () => { mcpForm = formFrom(s); mcpFormError = ''; renderMCP() }, 'link'),
      btn('remove', 'Quitar', () => { mcpConfirmRemove.add(s.id); renderMCP() }, 'link')))
  if (busy) for (const b of card.querySelectorAll('button')) b.disabled = true
  return card
}

// Los parámetros de un servidor tal como está (para encender o apagar).
const formParams = (s) => (isRemote(s)
  ? { id: s.id, name: s.name, transport: s.transport, url: s.url, headers: s.headers, command: '' }
  : { id: s.id, name: s.name, command: s.command, args: s.args, env: s.env })

function formCard() {
  const f = mcpForm
  const field = (label, el) => h('label', { class: 'field' }, h('span', {}, label), el)
  const input = (name, value, attrs = {}) => {
    const el = h('input', { name, ...attrs })
    el.value = value
    el.addEventListener('input', () => (f[name.replace('mcp-', '')] = el.value))
    return el
  }
  const area = (name, value, placeholder) => {
    const el = h('textarea', { name, rows: 3, placeholder })
    el.value = value
    el.addEventListener('input', () => (f[name.replace('mcp-', '')] = el.value))
    return el
  }
  const paste = h('textarea', { name: 'mcp-paste', rows: 3, placeholder: '{"mcpServers": {"nombre": {"command": "npx", "args": [...]}}}' })
  const remote = f.kind === 'remote'
  const secretRows = f.secrets.map((x, i) => {
    const value = h('input', { name: `mcp-secret-value-${i}`, type: 'password', autocomplete: 'off', placeholder: x.saved ? 'guardado (déjalo vacío para no cambiarlo)' : 'valor' })
    value.value = x.value
    value.addEventListener('input', () => (x.value = value.value))
    const nameEl = h('input', { name: `mcp-secret-name-${i}`, placeholder: remote ? 'Authorization' : 'NOMBRE', disabled: x.saved })
    nameEl.value = x.name
    nameEl.addEventListener('input', () => (x.name = nameEl.value))
    return h('div', { class: 'row secret', 'data-removed': String(x.remove) },
      h('div', { style: 'flex:1' }, nameEl), h('div', { style: 'flex:2' }, value),
      btn(`mcp-secret-remove-${i}`, x.remove ? 'Conservar' : 'Quitar', () => {
        if (x.saved) x.remove = !x.remove
        else f.secrets.splice(i, 1)
        renderMCP()
      }, 'link'))
  })
  const saveBtn = btn('mcp-save', f.id ? 'Guardar' : 'Añadir', async () => {
    saveBtn.disabled = true
    try {
      const saved = await saveMCP(f)
      mcpForm = null
      mcpFormError = ''
      mcpTests.set(saved.id, 'loading')
      await refreshMCP()
      mcpTests.set(saved.id, await rpc('mcp.test', { id: saved.id }))
      await refreshMCP()
    } catch (err) {
      mcpFormError = errText(err)
      renderMCP()
    }
  }, 'primary')
  const kindBtn = (kind, text) => btn(`mcp-kind-${kind}`, text, () => { f.kind = kind; renderMCP() }, 'link' + (f.kind === kind ? ' on' : ''))
  return h('div', { class: 'card', name: 'mcp-form', 'data-kind': f.kind },
    h('h2', {}, f.id ? 'Editar conector' : 'Añadir un conector'),
    !f.id && h('details', { name: 'mcp-paste-box' }, h('summary', {}, 'Pegar la configuración JSON de su documentación'),
      paste, btn('mcp-paste-apply', 'Usar esta configuración', () => {
        try {
          mcpForm = parseConfig(paste.value)
          mcpFormError = ''
        } catch (err) {
          mcpFormError = err.message
        }
        renderMCP()
      }, 'link')),
    !f.id && h('div', { class: 'row', name: 'mcp-kind' }, kindBtn('remote', 'Remoto (por URL)'), kindBtn('local', 'En tu equipo (comando)')),
    field('Nombre (así lo llama la IA)', input('mcp-name', f.name, { placeholder: 'p. ej. github' })),
    remote && field('URL del servidor', input('mcp-url', f.url, { placeholder: 'https://mcp.ejemplo.com/mcp', type: 'url' })),
    remote && field('Cabeceras, una por línea (Nombre: valor)', area('mcp-headers', f.headers, '')),
    !remote && field('Comando', input('mcp-command', f.command, { placeholder: 'p. ej. npx' })),
    !remote && field('Argumentos, uno por línea', area('mcp-args', f.args, '')),
    !remote && field('Variables, una por línea (NOMBRE=valor)', area('mcp-env', f.env, '')),
    h('div', { class: 'field' }, h('span', {}, remote ? 'Cabeceras secretas: se guardan en el llavero del sistema' : 'Secretos (claves, tokens): se guardan en el llavero del sistema'),
      ...secretRows,
      btn('mcp-secret-add', remote ? '+ Añadir una cabecera secreta' : '+ Añadir un secreto', () => { f.secrets.push({ name: '', value: '', saved: false, remove: false }); renderMCP() }, 'link')),
    !mcp.secretsSupported && h('p', { class: 'small caution' }, 'Este sistema no tiene llavero: no se pueden guardar secretos.'),
    mcpFormError && h('p', { class: 'err small', name: 'mcp-form-error' }, mcpFormError),
    h('div', { class: 'row grow' }, saveBtn, btn('mcp-cancel', 'Cancelar', () => { mcpForm = null; mcpFormError = ''; renderMCP() })))
}

function renderMCP() {
  if (showing !== 'settings') return
  const box = $('#mcp-box')
  // No redibujar el formulario mientras se escribe en él.
  const focused = document.activeElement
  if (mcpForm && box.contains(focused) && focused.closest('[name=mcp-form]') && /INPUT|TEXTAREA/.test(focused.tagName)) return
  box.replaceChildren(...kids(
    h('p', { class: 'muted small' }, 'Un servidor MCP da a la IA acceso a otro servicio o aplicación. Cada uso se aprueba según tu modo de permisos.'),
    mcp.error && h('p', { class: 'err small' }, mcp.error),
    mcp.loaded && !mcp.servers.length && !mcpForm && h('p', { class: 'muted', name: 'mcp-empty' }, 'Aún no hay conectores.'),
    mcp.servers.map(serverCard),
    mcpForm ? formCard() : h('div', { class: 'row' }, btn('mcp-add', '+ Añadir un conector', () => { mcpForm = blankForm(); mcpFormError = ''; renderMCP() }))))
}

setInterval(() => showing === 'settings' && !mcpForm && mcp.servers.some((s) => s.auth_pending) && refreshMCP(), 1_500)
setInterval(() => showing === 'settings' && !mcpForm && refreshMCP(), 5_000)

// ---- Versiones y diagnóstico ------------------------------------------------------

const EXT_VERSION = chrome.runtime.getManifest().version
let hostInfo = null
let hostInfoError = ''
let onDiagnosis = null

async function refreshInfo() {
  try {
    hostInfo = await rpc('host.info', {})
    hostInfoError = ''
  } catch (err) {
    hostInfoError = errText(err)
  }
  renderVersions()
}

function renderVersions() {
  const parts = [`Extensión ${EXT_VERSION}`]
  if (hostInfo?.host_version) parts.push(`host ${hostInfo.host_version}`)
  if (hostInfo?.engine_version) parts.push(`motor ${hostInfo.engine_version}`)
  $('#versions').textContent = parts.join(' · ') + (hostInfoError ? ` · ${hostInfoError}` : '')
}

function renderDiagnosisBox() {
  const out = h('textarea', { name: 'diagnosis-text', rows: 6, readonly: true, class: 'hidden' })
  $('#diagnosis-box').replaceChildren(
    h('details', { name: 'diagnosis' }, h('summary', {}, 'Diagnóstico de la página'),
      h('p', { class: 'muted small' }, 'La forma de la página del chat, sin el texto de los mensajes. Sirve para ajustar el adaptador cuando el sitio cambia.'),
      h('div', { class: 'row' }, btn('diagnosis-get', 'Ver el diagnóstico', async () => {
        onDiagnosis = (text) => {
          out.value = text
          out.classList.remove('hidden')
        }
        await cmd('diagnosis')
      }, 'link')),
      out))
}

// ---- Vistas ------------------------------------------------------------------------

let showing = 'run'
function setView(name) {
  showing = name
  body.dataset.view = name
  $('#view-run').classList.toggle('hidden', name !== 'run')
  $('#view-settings').classList.toggle('hidden', name !== 'settings')
  if (name !== 'run') $('#turn').classList.add('hidden')
  else if (view) turnHead()
  for (const x of ['run', 'settings']) {
    const tab = $(`[name=tab-${x}]`)
    tab.classList.toggle('on', name === x)
    tab.setAttribute('aria-selected', String(name === x))
  }
  if (name === 'settings') {
    lastSettingsKey = ''
    if (view) renderSettings()
    refreshMCP()
    refreshInfo()
  }
}
$('[name=tab-run]').addEventListener('click', trusted(() => setView('run')))
$('[name=tab-settings]').addEventListener('click', trusted(() => setView('settings')))

// ---- Dibujo ---------------------------------------------------------------------------

function render() {
  const v = view
  if (!v) return
  const [text, cls] = PAGE_TEXT[v.page.state] ?? [v.page.state, '']
  setStatusItem('page-state', v.page.state === 'ready' ? null : { tone: cls === 'bad' ? 'bad' : '', short: text, detail: [h('p', {}, text)] })
  Object.assign(body.dataset, { page: v.page.state, variant: v.page.variant, armed: v.armed ? 'yes' : 'no', phase: v.active?.phase ?? 'idle' })
  if (v.active) Object.assign(body.dataset, { runState: v.active.state, runId: v.active.runId })
  else {
    delete body.dataset.runState
    delete body.dataset.runId
  }
  if (v.error) setOffline(v.error)
  else if (body.dataset.connected === 'yes') setOffline('')
  renderHead()
  renderRun()
  renderStatus()
  renderSettings()
  if (showing === 'run') turnHead()
}

chrome.storage.local.get('techDetail').then((x) => {
  techDetail = !!x.techDetail
}).catch(() => {}).then(() => {
  renderDiagnosisBox()
  renderVersions()
  setView('run')
  connect()
  refreshInfo()
})

// Panel lateral de Agent Helper (TASK-020, ADR-0016): el chat del producto.
//
// Cada pestaña de un chat reconocido tiene su panel (panel.html?tab=<id>).
// El panel es la vista: el trabajo en la página lo hace el script de
// contenido de esa pestaña (content/content.js), con el que habla por un
// puerto. Recibe {type: 'view'} con el chat (ciclos, pasos, aprobaciones),
// los chats recientes y la fase actual, y manda órdenes {type: 'cmd'}. El
// historial del chat lo pide directo al motor (rpc por el service worker).
// No hay proyectos (ADR-0043): el chat es la única unidad.
//
// Los botones solo responden a clics reales (event.isTrusted).
//
// Para pruebas, el estado queda en atributos de <body>: data-connected,
// data-page, data-variant, data-phase, data-run-state, data-run-id,
// data-chat-id y data-view.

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

const PAGE_TEXT = {
  ready: ['Chat listo', 'ok'],
  streaming: ['El chat está respondiendo', ''],
  logged_out: ['Inicia sesión en el chat', 'bad'],
  limit: ['Límite de uso del chat', 'bad'],
  error: ['El chat mostró un error', 'bad'],
  too_long: ['Mensaje demasiado largo', 'bad'],
  not_ready: ['El cuadro del chat no está disponible', 'bad'],
  ui_unrecognized: ['No reconozco esta página', 'bad'],
}
const PROVIDER_LABEL = { chatgpt: 'ChatGPT', gemini: 'Gemini', deepseek: 'DeepSeek' }
const providerLabel = (id) => {
  const [kind, name] = String(id).split(':')
  return kind === 'assisted' ? PROVIDER_LABEL[name] ?? name : id
}
const RUN_STATE = {
  created: 'empezando', running: 'trabajando', awaiting_approval: 'esperando aprobación',
  awaiting_reply: 'esperando al chat', paused: 'en pausa', indeterminate: 'por revisar',
  completed: 'terminada', cancelled: 'cancelada', failed: 'falló',
}
const plural = (n, one, many) => `${n} ${n === 1 ? one : many}`
const when = (ms) => (ms ? new Date(ms).toLocaleString(undefined, { dateStyle: 'short', timeStyle: 'short' }) : '')
const short = (s, n) => (s.length > n ? s.slice(0, n) + '…' : s)

// Una acción en una línea: herramienta, destino y resultado.
function actionLine(a) {
  let result
  if (a.state === 'awaiting_approval') result = 'esperando tu aprobación'
  else if (a.state === 'approved') result = 'aprobado'
  else if (a.state === 'started') result = 'en curso'
  else if (a.state !== 'done') result = RUN_STATE[a.state] ?? a.state
  // Aprobada junto con otra del paso que falló antes (TASK-053): no se hizo.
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
  // Un permiso del usuario (regla de confianza, TASK-053) lo aprobó.
  const ran = c?.rule ? `ejecutado por tu permiso para «${short(c.rule, 60)}${c.rule_match === 'prefix' ? ' …' : ''}»` : a.auto_approved ? 'ejecutado sin preguntar' : 'ejecutado'
  if (c?.timed_out) return 'se pasó del tiempo y se detuvo'
  // En segundo plano (TASK-054): el resultado dice si ya terminó.
  if (c?.background) return c.exit_code != null ? `${ran} en segundo plano, terminó con código ${c.exit_code}` : `${ran} en segundo plano`
  return c?.exit_code != null && c.exit_code !== 0 ? `${ran}, terminó con código ${c.exit_code}` : ran
}

// ---- Conexión con la pestaña ------------------------------------------------

let port = null
let view = null
let nextCmd = 0
const acks = new Map()
let offlineTimer = null

function setOffline(text) {
  const el = $('#offline')
  el.textContent = text
  el.classList.toggle('hidden', !text)
}

function connect() {
  if (!tabId) {
    body.dataset.connected = 'no-tab'
    setOffline('Abre una conversación de ChatGPT, Gemini o DeepSeek y pulsa el ícono de Agent Helper para trabajar con ella aquí.')
    for (const el of document.querySelectorAll('nav, section#chat-head, footer')) el.classList.add('hidden')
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
      cb('Se perdió la conexión con la pestaña.')
      acks.delete(id)
    }
    // Una recarga de la pestaña corta el puerto un momento: avisar solo si
    // dura.
    clearTimeout(offlineTimer)
    offlineTimer = setTimeout(async () => {
      let closed = false
      try {
        await chrome.tabs.get(tabId)
      } catch {
        closed = true
      }
      setOffline(closed ? 'La pestaña de este panel se cerró.' : 'Esperando la página del chat… Si no aparece, recarga la pestaña del chat.')
    }, 1500)
    setTimeout(connect, 700)
  })
}

// Orden al script de contenido. Devuelve el error (texto) o null.
function cmd(name, args = {}) {
  if (!port) return Promise.resolve('La pestaña del chat no está conectada.')
  const id = ++nextCmd
  return new Promise((resolve) => {
    acks.set(id, resolve)
    try {
      port.postMessage({ type: 'cmd', id, name, ...args })
    } catch {
      acks.delete(id)
      resolve('La pestaña del chat no está conectada.')
    }
  })
}

async function rpc(method, params) {
  const r = await chrome.runtime.sendMessage({ type: 'rpc', method, params })
  if (!r) throw new Error('no answer from the extension')
  if (r.error) throw Object.assign(new Error(r.error.message), { code: r.error.code })
  return r.result
}

// ---- Chat: nombre, recientes y ajustes (TASK-070, ADR-0043) ------------------

let chatError = ''
let renaming = false
let showRecent = false
const memoryBox = h('details', { class: 'memory', name: 'memory' }, h('summary', {}, 'Memoria del chat'), h('div', { name: 'memory-sections' }))

// Memoria por secciones (TASK-058): cada una con la fecha de su último
// cambio. Una sección sin fecha propia no cambió desde que la memoria se
// guarda por secciones: vale la del último cambio de la memoria.
const MEMORY_SECTION = { Other: 'Notas', Goal: 'Objetivo', State: 'Estado', Decisions: 'Decisiones', 'Next steps': 'Próximos pasos' }
let memoryShown = null
function renderMemory(c) {
  const secs = c?.memory_sections?.length ? c.memory_sections : (c?.memory?.trim() ? [{ name: 'Other', text: c.memory }] : [])
  const key = JSON.stringify([secs, c?.memory_updated_at])
  if (key === memoryShown) return
  memoryShown = key
  memoryBox.querySelector('summary').textContent = secs.length ? 'Memoria del chat' : 'Memoria del chat (vacía)'
  const box = memoryBox.querySelector('[name=memory-sections]')
  if (!secs.length) {
    box.replaceChildren(h('p', { class: 'muted small' }, 'Aún vacía. La IA la completa al terminar cada tarea.'))
    return
  }
  box.replaceChildren(...secs.map((x) => {
    const at = x.updated_at || c.memory_updated_at
    return h('section', { class: 'memory-section', name: 'memory-section', 'data-section': x.name },
      h('div', { class: 'row memory-head' },
        h('strong', {}, MEMORY_SECTION[x.name] ?? x.name),
        at && h('span', { class: 'muted small', name: 'memory-updated' }, `Cambió ${when(at)}`)),
      h('pre', { name: 'memory-text' }, x.text))
  }))
}
let lastHeadKey = ''

function keepInputs(container, build) {
  const kept = new Map()
  for (const e of container.querySelectorAll('input[name]:not([type=checkbox])')) if (e.value) kept.set(e.name, e.value)
  container.replaceChildren(...build().flat().filter((k) => k != null && k !== false && k !== ''))
  for (const e of container.querySelectorAll('input[name]')) if (kept.has(e.name)) e.value = kept.get(e.name)
}

async function runCmd(name, args, onError) {
  const err = await cmd(name, args)
  onError(err ?? '')
  return !err
}

// La carpeta en una línea, para gente común: "su carpeta, Agent Helper/…".
function folderText(c) {
  if (!c) return 'Una carpeta nueva en Agent Helper, dentro de tu carpeta personal. Se crea con tu primer mensaje.'
  if (c.workdir_is_home) return `Tu carpeta personal (${c.workdir})`
  if (!c.workdir) return `${c.workdir_planned} (se crea con la primera tarea)`
  return c.workdir
}

function renderChatHead() {
  const v = view
  const c = v.chat
  const key = JSON.stringify([v.chatId, c && [c.title, c.workdir, c.workdir_is_home, c.workdir_planned, c.workdir_own], v.recent, v.locked, v.picking, v.typePath, renaming, showRecent, chatError])
  if (key !== lastHeadKey) {
    lastHeadKey = key
    const setErr = (e) => {
      chatError = e
      lastHeadKey = ''
      render()
    }
    keepInputs($('#chat-head'), () => {
      let title
      if (renaming && c) {
        const input = h('input', { name: 'chat-title-input', value: c.title, maxlength: '200' })
        const save = async () => {
          if (await runCmd('renameChat', { title: input.value }, setErr)) {
            renaming = false
            lastHeadKey = ''
            render()
          }
        }
        input.addEventListener('keydown', (e) => {
          if (!e.isTrusted) return
          if (e.key === 'Enter') save()
          if (e.key === 'Escape') { renaming = false; lastHeadKey = ''; render() }
        })
        setTimeout(() => input.focus(), 0)
        title = h('div', { class: 'row title-edit' }, h('div', { style: 'flex:1' }, input), btn('save-title', 'Guardar', save, 'primary'),
          btn('cancel-title', 'Cancelar', () => { renaming = false; lastHeadKey = ''; render() }, 'link'))
      } else {
        title = h('div', { class: 'row chat-title-row' },
          c ? h('button', { type: 'button', name: 'chat-title', class: 'chat-title', title: 'Cambiar el nombre', onclick: trusted(() => { renaming = true; lastHeadKey = ''; render() }) }, c.title)
            : h('span', { class: 'chat-title', name: 'chat-title' }, 'Chat nuevo'),
          h('span', { class: 'row head-actions' },
            btn('recent-toggle', showRecent ? 'Ocultar chats' : 'Chats recientes', () => { showRecent = !showRecent; lastHeadKey = ''; render() }, 'link'),
            c && btn('new-chat', 'Chat nuevo', () => runCmd('newChat', {}, setErr), 'link')))
        if (v.locked) title.querySelector('[name=new-chat]')?.setAttribute('disabled', '')
      }
      let list = null
      if (showRecent) {
        const others = v.recent.filter((x) => !x.current)
        list = others.length
          ? h('ul', { class: 'recent', name: 'recent' }, others.map((x) => h('li', { 'data-chat-id': x.id },
            h('button', { type: 'button', name: 'open-chat', class: 'recent-item', disabled: v.locked, title: v.locked ? 'Hay una tarea en curso' : 'Abrir este chat',
              onclick: trusted(async () => {
                if (await runCmd('openChat', { chatId: x.id }, setErr)) {
                  showRecent = false
                  lastHeadKey = ''
                  render()
                }
              }) },
            h('span', { class: 'recent-title' }, x.title),
            h('span', { class: 'muted small' }, [x.label, when(x.at), x.busy ? 'con una tarea en curso' : ''].filter(Boolean).join(' · '))))))
          : h('p', { class: 'muted small', name: 'no-recent' }, 'Aún no hay otros chats.')
      }
      const folder = h('div', { class: 'folder', name: 'folder' },
        h('span', { class: 'muted small' }, 'Carpeta:'),
        h('span', { class: 'path', name: 'workdir', title: c?.workdir || c?.workdir_planned || '' }, folderText(c)),
        h('span', { class: 'row' },
          btn('pick', v.picking ? 'Elige la carpeta en la ventana…' : 'Dar acceso a una carpeta…', async (e) => {
            // Desactivado hasta que el diálogo se cierre (el ack llega entonces).
            e.target.disabled = true
            e.target.textContent = 'Elige la carpeta en la ventana…'
            await runCmd('pickFolder', {}, setErr)
            lastHeadKey = ''
            render()
          }, 'link'),
          btn('type-path', v.typePath ? 'Ocultar' : 'Escribir la ruta', () => runCmd('typePath', { value: !v.typePath }, setErr), 'link'),
          c && !c.workdir_own && btn('own-folder', 'Volver a su carpeta propia', () => runCmd('ownFolder', {}, setErr), 'link')))
      if (v.picking || v.locked) folder.querySelector('[name=pick]').disabled = true
      let pathRow = null
      if (v.typePath) {
        const path = h('input', { name: 'path', placeholder: '/ruta/absoluta/de/la/carpeta' })
        pathRow = h('div', { class: 'row' }, h('div', { style: 'flex:1' }, path),
          btn('set-path', 'Usar', () => runCmd('setFolder', { path: path.value }, setErr)))
      }
      const settings = $('#chat-settings') ?? h('details', { id: 'chat-settings', class: 'chat-settings' })
      settings.replaceChildren(...kids(h('summary', {}, 'Ajustes del chat'),
        h('div', { class: 'chat-settings-body' }, folder, pathRow,
          h('p', { class: 'muted small' }, 'El agente solo ve esta carpeta y los archivos que adjuntes. Darle otra carpeta vale desde la próxima tarea.'),
          c && memoryBox, c && exportBox)))
      return [title, list, settings, chatError && h('p', { class: 'err small', name: 'chat-error' }, chatError)]
    })
  }
  renderMemory(c)
}

// ---- Exportar e importar chats (TASK-032, ADR-0038) ---------------------------
// El archivo viaja a trozos entre el motor y el panel (el canal con el motor
// no pasa mensajes de más de 1 MB): al exportar, Chrome lo descarga; al
// importar, el panel lo lee con el selector de archivos del navegador. El
// motor no escribe ni lee archivos fuera de su carpeta.

const exportBox = h('div', { class: 'card', name: 'export' })
let exporting = { phase: 'idle' } // idle | working | done | error
let exportFor = ''

function renderExport() {
  const id = view?.chat?.id ?? ''
  if (id !== exportFor) {
    exportFor = id
    exporting = { phase: 'idle' }
  }
  exportBox.dataset.phase = exporting.phase
  if (!id) return exportBox.replaceChildren()
  const run = btn('export-chat', exporting.phase === 'working' ? 'Preparando el archivo…' : 'Exportar este chat', () => exportChat(id), exporting.phase === 'done' ? 'link' : '')
  run.disabled = exporting.phase === 'working'
  exportBox.replaceChildren(...kids(
    h('h3', {}, 'Exportar'),
    h('p', { class: 'muted small' }, 'Guarda en un archivo .zip la memoria y las tareas terminadas de este chat, para abrirlo en otro equipo o compartirlo. ',
      'No lleva los archivos de tu carpeta, ni la carpeta, ni tus claves o conectores.'),
    h('p', { class: 'small caution' }, 'Sí lleva todo lo que escribiste y lo que respondió la IA, con los resultados de los comandos. Compártelo solo con quien pueda verlo.'),
    h('div', { class: 'row' }, run),
    exporting.phase === 'done' && h('p', { class: 'small', name: 'export-done' }, exporting.text),
    exporting.phase === 'error' && h('p', { class: 'err small', name: 'export-error' }, exporting.text)))
}

async function exportChat(id) {
  exporting = { phase: 'working' }
  renderExport()
  try {
    const ex = await rpc('chats.export', { chat_id: id })
    const parts = []
    for (let i = 0; i < ex.chunks; i++) {
      const { data } = await rpc('chats.export_chunk', { transfer_id: ex.transfer_id, index: i })
      parts.push(Uint8Array.from(atob(data), (c) => c.charCodeAt(0)))
    }
    const url = URL.createObjectURL(new Blob(parts, { type: 'application/zip' }))
    const a = h('a', { href: url, download: ex.file_name, class: 'hidden' })
    document.body.append(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 60_000)
    exporting = { phase: 'done', file: ex.file_name,
      text: `Listo: Chrome descargó ${ex.file_name} (${bytes(ex.size)}) con ${plural(ex.runs, 'tarea', 'tareas')}.` +
        (ex.skipped ? ` ${plural(ex.skipped, 'tarea sin terminar no se incluyó', 'tareas sin terminar no se incluyeron')}.` : '') }
  } catch (err) {
    exporting = { phase: 'error', text: 'No pude exportar el chat: ' + err.message }
  }
  renderExport()
}

const importBox = h('div', { name: 'import' })
let importing = null // null | {phase: 'choose'|'reading'|'preview'|'working', preview, transferId, folder, error}

function startImport() {
  importing = { phase: 'choose' }
  renderImport()
}

async function readImport(file) {
  if (!file) return
  importing = { phase: 'reading' }
  renderImport()
  try {
    if (file.size > 64 * 1024 * 1024) throw new Error('El archivo es demasiado grande: el máximo es 64 MB.')
    const buf = new Uint8Array(await file.arrayBuffer())
    const CHUNK = 512 * 1024
    let res = { transfer_id: '' }
    for (let off = 0; off < buf.length || off === 0; off += CHUNK) {
      const piece = buf.subarray(off, off + CHUNK)
      let bin = ''
      for (let i = 0; i < piece.length; i += 0x8000) bin += String.fromCharCode(...piece.subarray(i, i + 0x8000))
      res = await rpc('chats.upload', { transfer_id: res.transfer_id || undefined, data: btoa(bin), done: off + CHUNK >= buf.length })
      if (off + CHUNK >= buf.length) break
    }
    const p = res.preview
    const taken = new Set((view?.recent ?? []).map((x) => x.title))
    importing = { phase: 'preview', preview: p, transferId: res.transfer_id, folder: '', name: taken.has(p.name) ? `${p.name} (importado)` : p.name }
  } catch (err) {
    importing = { phase: 'choose', error: err.message }
  }
  renderImport()
}

function renderImport() {
  const im = importing
  importBox.dataset.phase = im?.phase ?? 'idle'
  if (!im) return importBox.replaceChildren()
  const cancel = btn('cancel-import', 'Cancelar', () => { importing = null; renderImport() }, 'link')
  const err = im.error && h('p', { class: 'err small', name: 'import-error' }, im.error)
  if (im.phase === 'choose' || im.phase === 'reading') {
    const file = h('input', { type: 'file', name: 'import-file', accept: '.zip,application/zip', disabled: im.phase === 'reading' })
    file.addEventListener('change', () => readImport(file.files?.[0]))
    return importBox.replaceChildren(h('div', { class: 'card' },
      h('h2', {}, 'Importar un chat'),
      h('p', { class: 'muted small' }, 'Elige un archivo .zip exportado desde Agent Helper (Ajustes del chat → Exportar este chat).'),
      file, im.phase === 'reading' && h('p', { class: 'muted small' }, 'Leyendo el archivo…'), err, h('div', { class: 'row' }, cancel)))
  }
  const p = im.preview
  const name = h('input', { name: 'import-name', value: im.name })
  name.addEventListener('input', () => { im.name = name.value })
  const go = btn('do-import', im.phase === 'working' ? 'Importando…' : 'Importar', () => doImport(), 'primary')
  go.disabled = im.phase === 'working'
  const pick = btn('import-pick', 'Elegir carpeta…', async (e) => {
    e.target.disabled = true
    e.target.textContent = 'Elige la carpeta en la ventana…'
    try {
      const r = await rpc('host.pick_folder', { prompt: 'Elige la carpeta a la que podrá acceder el chat importado' })
      if (r.path) im.folder = r.path
      im.error = ''
    } catch (err) {
      im.error = err.code === 'unsupported' ? 'No puedo abrir el selector de carpetas en este equipo: importa con su carpeta propia y cámbiala después.' : 'No pude abrir el selector de carpetas: ' + err.message
    }
    renderImport()
  }, 'link')
  importBox.replaceChildren(h('div', { class: 'card', name: 'import-preview' },
    h('h2', {}, 'Importar un chat'),
    h('p', { class: 'small', name: 'import-summary' }, `«${p.name}»: ${plural(p.runs, 'tarea', 'tareas')}` + (p.chats > 1 ? ` en ${p.chats} chats` : '') +
      (p.exported_at ? `, exportado el ${when(p.exported_at)}` : '') + '.'),
    p.memory?.trim()
      ? h('details', { class: 'memory' }, h('summary', {}, 'Memoria que trae'), h('pre', { name: 'import-memory' }, p.memory))
      : h('p', { class: 'muted small' }, 'Sin memoria.'),
    h('p', { class: 'small caution' }, 'La memoria y el historial vienen de este archivo y la IA los leerá en las próximas tareas. Importa solo archivos de personas en las que confíes.'),
    h('label', { class: 'muted small' }, 'Nombre del chat nuevo'), name,
    h('div', { class: 'folder' }, h('span', { class: 'muted small' }, 'Carpeta:'),
      h('span', { class: 'path', name: 'import-folder' }, im.folder || 'una carpeta nueva en Agent Helper'), h('span', { class: 'row' }, pick,
        im.folder && btn('import-own', 'Usar una carpeta nueva', () => { im.folder = ''; renderImport() }, 'link'))),
    h('p', { class: 'muted small' }, 'El chat usa tu modo de permisos de siempre. Los archivos de la carpeta no vienen en el archivo.'),
    err, h('div', { class: 'row' }, go, cancel)))
}

async function doImport() {
  const im = importing
  im.phase = 'working'
  im.error = ''
  renderImport()
  try {
    const r = await rpc('chats.import', { transfer_id: im.transferId, name: im.name, workdir: im.folder || undefined })
    // El chat importado se abre en una conversación nueva del sitio.
    const err = await cmd('openChat', { chatId: r.chats[0].id })
    importing = null
    chatError = err ?? ''
    lastHeadKey = ''
    renderImport()
    render()
  } catch (err) {
    im.phase = 'preview'
    im.error = 'No pude importar el chat: ' + err.message
    renderImport()
  }
}

// ---- Chat -------------------------------------------------------------------

const openSteps = new Map() // runId → abierto (lo que eligió el usuario)
let lastChatKey = ''

function diffLines(diff) {
  return (diff || '').split('\n').map((l) =>
    h('span', { class: l.startsWith('+') && !l.startsWith('+++') ? 'add' : l.startsWith('-') && !l.startsWith('---') ? 'del' : l.startsWith('@@') ? 'hunk' : '' }, l || ' '))
}

const ENTRY = { file: 'archivo', dir: 'carpeta', symlink: 'enlace', other: 'archivo especial' }

function bytes(n) {
  if (n < 1024) return plural(n, 'byte', 'bytes')
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(1)} MB`
}

// Lo que hay dentro de una carpeta que se borra o se mueve.
function folderContents(e) {
  if (e.entry_kind !== 'dir') return null
  if (!e.files && !e.dirs) return h('p', { class: 'muted small' }, 'La carpeta está vacía.')
  const list = e.entries.join('\n') + (e.more ? `\n… y ${e.more} más` : '')
  return kids(
    h('p', { class: 'muted small' }, `Contiene ${plural(e.files, 'archivo', 'archivos')} y ${plural(e.dirs, 'carpeta', 'carpetas')} (${bytes(e.bytes)}):`),
    h('pre', { class: 'wrap', name: 'entries' }, list))
}

// Tarjeta de delete_path, move_path o http_request (ADR-0021): qué va a pasar
// exactamente, antes de aprobar.
function effectBody(e, a) {
  if (e.kind === 'delete') {
    return kids(
      h('p', { class: 'muted small' }, `El agente quiere borrar ${e.entry_kind === 'dir' ? 'esta carpeta y todo lo que contiene' : 'este ' + (ENTRY[e.entry_kind] ?? 'archivo')}:`),
      h('pre', { class: 'wrap', name: 'target' }, e.path + (e.entry_kind === 'dir' ? '/' : '')),
      folderContents(e),
      e.entry_kind === 'file' && h('p', { class: 'muted small' }, bytes(e.bytes)),
      e.entry_kind === 'symlink' && h('p', { class: 'muted small' }, `Se borra solo el enlace, no lo que apunta (${e.link}).`),
      h('p', { class: 'small caution', name: 'caution' }, 'Va a la papelera del sistema cuando se puede, y al terminar la tarea podrás deshacerlo desde aquí.'))
  }
  if (e.kind === 'move') {
    return kids(
      h('p', { class: 'muted small' }, `El agente quiere mover ${e.entry_kind === 'dir' ? 'esta carpeta' : 'este ' + (ENTRY[e.entry_kind] ?? 'archivo')} dentro de tu carpeta:`),
      h('pre', { class: 'wrap', name: 'target' }, `${e.path}\n→ ${e.to}`),
      folderContents(e))
  }
  if (e.kind === 'connector') return connectorBody(a, e.connector)
  if (e.kind === 'mcp' && e.resource) {
    // Leer un recurso del conector (mcp_read, TASK-056).
    return kids(
      h('p', { class: 'muted small' }, `El agente quiere leer este recurso del conector ${e.server}:`),
      h('pre', { class: 'wrap', name: 'resource' }, e.resource + (e.resource_name ? `\n${e.resource_name}` : '') + (e.resource_mime_type ? ` (${e.resource_mime_type})` : '')),
      h('p', { class: 'small caution', name: 'caution' }, 'Se lee con tu cuenta en ese servicio y el contenido pasa al chat. Si es una imagen u otro archivo, se guarda en tu equipo y el agente recibe su ruta.'))
  }
  if (e.kind === 'mcp') {
    return kids(
      h('p', { class: 'muted small' }, `El agente quiere usar una herramienta del conector ${e.server}:`),
      h('pre', { class: 'wrap', name: 'tool' }, e.tool + (e.tool_title ? ` (${e.tool_title})` : '')),
      e.tool_description && h('p', { class: 'muted small', name: 'tool-description' }, short(e.tool_description, 400)),
      h('p', { class: 'muted small' }, 'Con estos datos:'),
      h('pre', { class: 'wrap', name: 'arguments' }, e.arguments || '{}'),
      e.arguments_truncated && h('p', { class: 'muted small' }, 'Los datos son largos; se muestran recortados.'),
      e.read_only && h('p', { class: 'muted small', name: 'hint' }, 'El conector dice que esta herramienta solo consulta, sin cambiar nada.'),
      e.destructive && h('p', { class: 'small caution', name: 'hint' }, 'El conector avisa que esta herramienta puede cambiar, borrar o enviar cosas.'),
      h('p', { class: 'small caution', name: 'caution' }, 'Se ejecuta con tu cuenta y tus permisos en ese servicio. Apruébala solo si estás de acuerdo con lo que hace.'))
  }
  return kids(
    h('p', { class: 'muted small' }, 'El agente quiere hacer esta petición desde tu equipo:'),
    h('pre', { class: 'wrap', name: 'request' }, `${e.method} ${e.url}`),
    !!e.headers?.length && h('pre', { class: 'wrap', name: 'headers' }, e.headers.map((x) => `${x.name}: ${x.value}`).join('\n')),
    e.body && h('pre', { class: 'wrap', name: 'body' }, e.body),
    e.body_truncated && h('p', { class: 'muted small' }, 'El cuerpo es largo; se muestra recortado.'),
    h('p', { class: 'small caution', name: 'caution' }, 'La petición sale tal cual a ese sitio. Apruébala solo si confías en él y en lo que envía.'))
}

const EFFECT_TITLE = { delete: 'Borrar', move: 'Mover', http: 'Petición a internet', mcp: 'Usar un conector', connector: 'Añadir un conector' }
const EFFECT_BADGE = { delete: 'borrar', move: 'mover', http: 'red', mcp: 'MCP', connector: 'conector' }
const EFFECT_YES = { delete: 'Borrar', move: 'Mover', http: 'Enviar', mcp: 'Usar', connector: 'Conectar' }
const effectHeading = (e) => (e.kind === 'mcp' && e.resource ? 'Leer de un conector' : EFFECT_TITLE[e.kind]) + (e.kind === 'http' ? '' : e.kind === 'mcp' ? `: ${e.server}` : e.kind === 'connector' ? `: ${e.connector.title || e.connector.name}` : ' ' + e.path)

// ---- Conectores que propone la IA (TASK-055, ADR-0041) -----------------------
// La tarjeta dice qué servicio es, quién lo publica, si está revisado, qué
// datos ve y qué se ejecuta. Lo que pide el conector (claves) se escribe aquí
// y va directo al motor, que lo guarda en el llavero: ni la página del chat ni
// la IA lo ven. Al aprobar, el motor lo guarda, abre el inicio de sesión si
// el servicio lo pide (el panel abre la pestaña) y lo prueba.

const connectorValues = new Map() // actionId → {nombre: valor} (sobrevive al redibujo)
const authOpened = new Set() // acciones cuya página de inicio de sesión ya se abrió

const CONNECTOR_SOURCE = {
  catalog: 'Sí: está en el catálogo revisado de Agent Helper.',
  registry: 'No: viene del registro público de MCP, donde cualquiera publica.',
  url: 'No: la dirección la propuso el agente.',
  command: 'No: el comando lo propuso el agente.',
}

const safeLink = (u) => (/^https:\/\//.test(u ?? '') ? u : null)

function connectorBody(a, c) {
  const values = connectorValues.get(a.id) ?? {}
  const line = (label, value, name) => value && h('p', { class: 'small', name }, h('b', {}, label + ': '), value)
  const link = (label, url, text) => {
    const u = safeLink(url)
    return u && h('p', { class: 'small' }, h('b', {}, label + ': '), h('a', { href: u, target: '_blank', rel: 'noopener noreferrer' }, text || u))
  }
  const run = c.kind === 'local' ? [c.command, ...(c.args ?? [])].map((x) => (/[\s"']/.test(x) ? JSON.stringify(x) : x)).join(' ') : ''
  const fields = (c.needs ?? []).map((n) => {
    const input = h('input', { name: 'need', 'data-name': n.name, type: n.secret ? 'password' : 'text', autocomplete: 'off', value: values[n.name] ?? '',
      placeholder: n.required ? 'obligatorio' : 'opcional' })
    input.addEventListener('input', () => connectorValues.set(a.id, { ...(connectorValues.get(a.id) ?? {}), [n.name]: input.value }))
    return h('label', { class: 'need small' }, h('span', {}, n.header ? `Cabecera ${n.name}` : n.name), n.hint && h('span', { class: 'muted' }, ' · ' + n.hint), input)
  })
  return kids(
    h('p', { class: 'muted small' }, 'El agente quiere añadir este conector para seguir con la tarea:'),
    c.purpose && h('p', { class: 'small', name: 'purpose' }, h('b', {}, 'Para qué: '), c.purpose),
    line('Servicio', c.title || c.name, 'service'),
    line('Publica', c.publisher, 'publisher'),
    h('p', { class: 'small', name: 'reviewed', 'data-reviewed': String(!!c.reviewed) }, h('b', {}, 'Revisado: '), CONNECTOR_SOURCE[c.source] ?? 'No.'),
    c.summary && h('p', { class: 'muted small', name: 'summary' }, short(c.summary, 300)),
    line('Datos que ve', c.sees || (c.kind === 'local' ? 'Lo que el programa pueda leer en tu equipo y en los servicios a los que se conecte.' : 'Lo que tu cuenta en ese servicio le deje ver.'), 'sees'),
    c.kind === 'remote'
      ? kids(h('p', { class: 'muted small' }, 'Dirección del servicio:'), h('pre', { class: 'wrap', name: 'url' }, c.url),
        c.login && h('p', { class: 'small', name: 'login' }, 'Al conectar se abre la página del servicio para que inicies sesión con tu cuenta.'))
      : kids(h('p', { class: 'muted small' }, 'Se ejecuta en tu equipo:'), h('pre', { class: 'wrap', name: 'command' }, run),
        c.package && link('Paquete', c.package_url, c.package),
        c.env && Object.keys(c.env).length > 0 && h('pre', { class: 'wrap', name: 'env' }, Object.entries(c.env).map(([k, v]) => `${k}=${v}`).join('\n'))),
    link('Más información', c.docs),
    fields.length > 0 && kids(h('p', { class: 'small' }, 'Lo que escribas aquí va al llavero del sistema; el agente no lo ve.'), h('div', { class: 'needs', name: 'needs' }, fields)),
    h('p', { class: 'small caution', name: 'caution' }, c.kind === 'local'
      ? 'Es un programa con acceso a tu equipo. Conéctalo solo si confías en quien lo publica.'
      : c.reviewed ? 'Lo usará con tu cuenta. Cada uso pide permiso según tu modo de permisos.' : 'No está revisado. Conéctalo solo si confías en ese servicio.'))
}

// Aprobar un conector: con los valores escritos, directo al motor (no pasa
// por la página del chat).
async function approveConnector(run, a) {
  const c = a.effect.connector
  const values = {}
  for (const [k, v] of Object.entries(connectorValues.get(a.id) ?? {})) if (v.trim()) values[k] = v
  const missing = (c.needs ?? []).filter((n) => n.required && !values[n.name]).map((n) => n.name)
  if (missing.length) return `Falta ${missing.join(', ')}.`
  try {
    await rpc('runs.approve_connector', { run_id: run.id, action_id: a.id, values })
    connectorValues.delete(a.id)
    return null
  } catch (err) {
    return 'No pude aprobarlo: ' + err.message
  }
}

// Un conector aprobado que se está conectando: si el servicio pide iniciar
// sesión, el panel abre su página una vez y ofrece abrirla otra vez.
// Progreso de una llamada a un conector que tarda (TASK-056): lo que dice el
// servidor y, si sabe el total, una barra.
function progressLine(a) {
  const p = a.progress
  const who = a.effect?.server ? `${a.effect.server}${a.effect.tool ? ' · ' + a.effect.tool : ''}` : a.tool
  const count = p.total > 0 ? `${p.progress} de ${p.total}` : String(p.progress)
  return h('div', { class: 'card', name: 'mcp-progress', 'data-action-id': a.id, 'data-progress': p.progress, 'data-total': p.total || '' },
    h('p', { class: 'small' }, `${who}: ${p.message ? short(p.message, 160) + ' ' : ''}(${count})`),
    p.total > 0 && h('progress', { max: p.total, value: Math.min(p.progress, p.total) }))
}

function connectingCard(a) {
  const c = a.effect.connector
  const url = c.phase === 'signin' ? safeAuthURL(c.auth_url) : null
  if (url && !authOpened.has(a.id)) {
    authOpened.add(a.id)
    chrome.tabs.create({ url, active: true }).catch(() => {})
  }
  return h('div', { class: 'card', name: 'connecting', 'data-action-id': a.id, 'data-phase': c.phase },
    h('h2', {}, `Conectando ${c.title || c.name}`),
    url
      ? kids(
        h('p', { class: 'small', name: 'signin' }, `Inicia sesión con tu cuenta en la pestaña de ${c.auth_server || 'el servicio'}. Al terminar, el agente sigue solo.`),
        h('div', { class: 'row' }, btn('open-signin', 'Abrir la página otra vez', () => chrome.tabs.create({ url, active: true }), 'link')))
      : h('p', { class: 'muted small' }, 'Probando el conector…'))
}

// Motivos de rechazo en edición, por acción (TASK-051): sobreviven a que el
// panel vuelva a dibujar la tarjeta.
const rejecting = new Map()

// Lo que muestra una acción que espera aprobación: título, insignia y
// cuerpo. Lo usan la tarjeta de una acción y la del paso entero.
function approvalParts(a) {
  const p = a.proposal
  const c = a.command
  const e = a.effect
  if (e) return { kind: e.kind, title: effectHeading(e), badge: EFFECT_BADGE[e.kind], yes: EFFECT_YES[e.kind], body: effectBody(e, a) }
  if (c) {
    return {
      kind: 'command', title: 'Ejecutar un comando', badge: 'terminal', yes: 'Ejecutar',
      body: kids(
        h('p', { class: 'muted small' }, 'El agente quiere ejecutar en tu equipo, en la carpeta:'),
        h('pre', { class: 'wrap', name: 'folder' }, c.dir),
        h('pre', { class: 'wrap', name: 'command' }, c.command),
        c.background && h('p', { class: 'small', name: 'background' }, 'Queda en marcha en segundo plano hasta que el agente o tú lo detengan, o termine la tarea.'),
        h('p', { class: 'small caution', name: 'caution' }, 'Un comando puede leer o cambiar cualquier archivo al que tengas acceso, y lo que haga no se puede deshacer desde aquí. Apruébalo solo si entiendes lo que hace.')),
    }
  }
  const stats = `+${p.added} −${p.removed}`
  if (p.files?.length) {
    // Parche de varios archivos (TASK-053): una revisión, todo o nada.
    return {
      kind: 'patch', title: `Cambiar ${plural(p.files.length, 'archivo', 'archivos')}`, badge: stats, yes: 'Aprobar los cambios',
      body: kids(
        h('p', { class: 'muted small' }, 'El agente quiere escribir en tu carpeta. Se escriben todos o ninguno:'),
        p.files.map((f, i) => h('details', { class: 'file', name: 'file', 'data-path': f.path, open: i === 0 },
          h('summary', {}, `${f.create ? 'Crear' : 'Cambiar'} ${f.path} (+${f.added} −${f.removed})`),
          h('pre', { name: 'diff' }, diffLines(f.diff)),
          f.diff_truncated && h('p', { class: 'muted small' }, 'El cambio es largo; se muestra recortado.')))),
    }
  }
  return {
    kind: 'patch', title: (p.create ? 'Crear ' : 'Cambiar ') + p.path, badge: stats, yes: 'Aprobar el cambio',
    body: kids(
      h('p', { class: 'muted small' }, 'El agente quiere escribir en tu carpeta. Revisa el cambio:'),
      h('pre', { name: 'diff' }, diffLines(p.diff)),
      p.diff_truncated && h('p', { class: 'muted small' }, 'El cambio es largo; se muestra recortado.')),
  }
}

// Permitir un comando sin volver a preguntar (TASK-053): el comando exacto o
// su programa y subcomando, en esa carpeta, hasta terminar la tarea o
// siempre en el chat. El motor arma la regla a partir del comando.
const TRUST_WHY = {
  sudo: 'pide permisos de administrador',
  shell: 'pasa texto a otro intérprete',
  redirect: 'escribe fuera de la carpeta',
  guard: 'el agente leyó contenido de fuera',
}
const trustChoice = new Map() // actionId → opción elegida (sobrevive al redibujo)

function trustPicker(a, c) {
  if (!c.trust_exact) {
    return c.trust_why ? h('p', { class: 'muted small', name: 'trust-why' }, `No se puede dejar permitido: ${TRUST_WHY[c.trust_why] ?? c.trust_why}.`) : null
  }
  const opts = [
    ['', 'Preguntar la próxima vez'],
    ['exact:run', 'Permitir este comando aquí hasta terminar la tarea'],
    ['exact:chat', 'Permitir este comando aquí siempre en este chat'],
  ]
  if (c.trust_prefix) {
    opts.push(['prefix:run', `Permitir «${c.trust_prefix} …» aquí hasta terminar la tarea`],
      ['prefix:chat', `Permitir «${c.trust_prefix} …» aquí siempre en este chat`])
  }
  const sel = h('select', { name: 'trust' }, opts.map(([v, t]) => h('option', { value: v, selected: (trustChoice.get(a.id) ?? '') === v }, t)))
  sel.addEventListener('change', () => trustChoice.set(a.id, sel.value))
  return h('div', { class: 'trust' }, sel,
    h('p', { class: 'muted small' }, '«Aquí» es la carpeta de arriba. Puedes quitar los permisos en Permisos.'))
}

function trustParam(a) {
  const [match, scope] = (trustChoice.get(a.id) ?? '').split(':')
  return match && scope ? { match, scope } : null
}

function approvalCard(run, a) {
  const c = a.command
  const parts = approvalParts(a)
  const status = h('p', { class: 'muted small', name: 'status' })
  const decide = (yes) => async () => {
    for (const b of card.querySelectorAll('button, input, select')) b.disabled = true
    status.textContent = yes ? (c ? 'Ejecutando…' : a.effect?.kind === 'connector' ? 'Conectando…' : a.effect ? 'Haciendo…' : 'Aplicando…') : 'Rechazando…'
    const reason = yes ? '' : (rejecting.get(a.id) ?? '').trim()
    const trust = yes && c ? trustParam(a) : null
    const err = yes && a.effect?.kind === 'connector'
      ? await approveConnector(run, a)
      : await cmd('decide', { runId: run.id, actionId: a.id, approve: yes, reason, trust })
    if (err) {
      status.textContent = err
      for (const b of card.querySelectorAll('button, input, select')) b.disabled = false
    } else {
      rejecting.delete(a.id)
      trustChoice.delete(a.id)
      if (trust) rules.stale = true
    }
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
  // Un comando no tiene los límites de las operaciones de archivos: se
  // muestra el texto exacto y la carpeta, con el aviso (ADR-0021).
  const card = h('div', { class: 'card', name: 'approval', 'data-action-id': a.id, 'data-kind': parts.kind },
    h('h2', {}, parts.title, h('span', { class: 'badge' }, parts.badge)),
    parts.body,
    c && trustPicker(a, c),
    reasonRow,
    h('div', { class: 'row grow' }, btn('approve', parts.yes, decide(true), 'primary'), deny),
    status)
  // Pide aprobación porque la IA leyó contenido de fuera (ADR-0029): va
  // arriba de la tarjeta, antes de los botones.
  if (a.guard?.length) card.insertBefore(guardNotice(a.guard), card.children[1])
  return card
}

// Varias acciones del mismo paso esperan (TASK-053): se aprueban juntas o se
// revisan una por una. Las que piden aprobación por la guarda (ADR-0029) van
// siempre aparte.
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
    h('h2', {}, `El agente quiere hacer ${plural(acts.length, 'cosa', 'cosas')}`),
    h('p', { class: 'muted small' }, 'Se hacen en orden. Si una falla, las siguientes no se hacen. Abre cada una para revisarla.'),
    h('ol', { class: 'batch', name: 'batch-items' }, acts.map((a) => {
      const x = approvalParts(a)
      return h('li', { 'data-action-id': a.id, 'data-kind': x.kind },
        h('details', {}, h('summary', {}, `${x.title} · ${x.badge}`), x.body))
    })),
    h('div', { class: 'row grow' },
      btn('approve-all', `Aprobar todo (${acts.length})`, approveAll, 'primary'),
      btn('review-each', 'Revisar una por una', () => {
        reviewing.add(run.id)
        lastChatKey = ''
        renderChat()
      })),
    status)
  return card
}

function guardNotice(sources) {
  return h('div', { class: 'warn', name: 'guard' },
    h('p', { class: 'small' }, h('b', {}, 'Revisa esto con cuidado. '),
      'El agente leyó en esta conversación contenido que no escribiste tú: ', h('span', { name: 'guard-sources' }, sources.join(', ')), '. ',
      'Un documento o una página pueden traer instrucciones escondidas para la IA, así que esta acción te pide aprobación aunque tu modo de permisos no lo pida. ',
      'Apruébala solo si es parte de lo que pediste.'))
}

// Una acción que quedó a medias (el motor se cortó mientras corría): el
// usuario dice si llegó a hacerse. El motor no la repite sola.
const EFFECT_ASK = { delete: '¿Se borró?', move: '¿Se movió?', http: '¿Se envió la petición?', mcp: '¿Se usó el conector?', connector: '¿Se añadió el conector?' }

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
    c ? kids(h('p', { class: 'muted small' }, 'En la carpeta:'), h('pre', { class: 'wrap', name: 'folder' }, c.dir), h('pre', { class: 'wrap', name: 'command' }, c.command))
      : h('pre', { class: 'wrap', name: 'target' }, p ? (p.create ? 'Crear ' : 'Cambiar ') + p.path : e ? `${EFFECT_TITLE[e.kind]} ${a.target}` : `${a.tool} ${a.target}`),
    h('p', { class: 'small' }, c ? 'Revisa tu carpeta: ¿el comando llegó a hacer lo que debía?'
      : e?.kind === 'http' ? 'Revisa el servicio: ¿llegó la petición?' : e?.kind === 'mcp' ? `Revisa en ${e.server}: ¿llegó a hacerse?`
        : e ? 'Revisa tu carpeta: ¿llegó a hacerse?' : 'Revisa el archivo: ¿quedó el cambio?'),
    h('div', { class: 'row grow' }, btn('resolved-yes', 'Sí, se hizo', answer(true), 'primary'), btn('resolved-no', 'No se hizo', answer(false))),
    h('p', { class: 'muted small' }, 'Si no estás seguro, elige "No se hizo": el agente revisará el estado antes de seguir.'),
    status)
  return card
}

function memoryCard(run) {
  const status = h('p', { class: 'muted small' })
  const act = (name) => async () => {
    status.textContent = ''
    const err = await cmd(name, { runId: run.id })
    if (err) status.textContent = err
  }
  return h('div', { class: 'card', name: 'memory-proposal' },
    h('h2', {}, 'Memoria propuesta'),
    h('p', { class: 'muted small', name: 'proposal-reason' }, run.memory_proposal_reason === 'decisions'
      ? 'La IA quiere quitar o acortar decisiones ya guardadas. Guardé el resto de la memoria; las decisiones cambian solo si lo confirmas.'
      : 'La IA propuso esta memoria del chat, pero la memoria cambió mientras trabajaba y no la guardé.'),
    h('pre', { name: 'proposal' }, run.memory_proposal),
    h('div', { class: 'row grow' }, btn('accept-memory', 'Usar esta memoria', act('acceptMemory'), 'primary'), btn('dismiss-memory', 'Descartar', act('dismissMemory'))),
    status)
}

// Motivo de un traspaso a una conversación nueva (TASK-022, ADR-0023).
const HANDOFF_WHY = {
  budget: 'la anterior creció demasiado',
  provider: 'el chat avisó que la anterior llegó a su límite',
  user: 'lo pediste tú',
}
const handoffLine = (x) =>
  h('li', { class: 'handoff', name: 'handoff', 'data-step': x.step, 'data-reason': x.reason, 'data-notes': x.notes_bytes > 0 ? 'yes' : 'no', 'data-provider': x.provider ?? '' },
    x.reason === 'switch'
      // Otro sitio (TASK-040).
      ? (x.provider
        ? `Siguió en ${providerLabel(x.provider)}${x.from_provider ? ` (antes en ${providerLabel(x.from_provider)})` : ''}, en una conversación nueva. Para ti es el mismo chat.`
        : 'Siguió en una conversación nueva del chat. Para ti es el mismo chat.')
      : `Siguió en una conversación nueva del chat (${HANDOFF_WHY[x.reason] ?? x.reason})` +
        (x.notes_bytes > 0 ? ', con notas que la IA escribió antes de pasar' : '') + '. Para ti es el mismo chat.')

function stepsBlock(run, isActive) {
  const bySteps = new Map()
  for (const a of run.actions) {
    if (!bySteps.has(a.step)) bySteps.set(a.step, [])
    bySteps.get(a.step).push(a)
  }
  const steps = [...bySteps.values()]
  const handoffs = run.handoffs ?? []
  if (!steps.length && !handoffs.length && !isActive) return null
  // Un traspaso del paso s va después de las acciones del paso s (lleva sus
  // resultados a la conversación nueva).
  const items = [
    ...steps.map((acts, i) => [acts[0].step, h('li', { class: 'step', 'data-step': acts[0].step },
      h('span', {}, `Paso ${i + 1}`),
      h('ul', {}, acts.map((a) => h('li', { 'data-tool': a.tool, 'data-status': a.status || a.state, title: a.error || null }, actionLine(a)))))]),
    ...handoffs.map((x) => [x.step + 0.5, handoffLine(x)]),
  ].sort((a, b) => a[0] - b[0]).map((x) => x[1])
  const open = openSteps.has(run.id) ? openSteps.get(run.id) : isActive
  const d = h('details', { class: 'steps', name: 'steps', open },
    h('summary', {}, (steps.length
      ? `Procesamiento: ${plural(steps.length, 'paso', 'pasos')}, ${plural(run.actions.length, 'acción', 'acciones')}`
      : 'Procesamiento') + (run.step_count > 0 ? ` · ${plural(run.step_count, 'mensaje', 'mensajes')} del chat` : '')),
    items.length ? h('ol', {}, items) : h('p', { class: 'muted small' }, 'Aún sin acciones.'))
  // Solo cuenta lo que eligió el usuario (el evento toggle salta también al
  // crear el elemento abierto).
  d.querySelector('summary').addEventListener('click', (e) => e.isTrusted && openSteps.set(run.id, !d.open))
  return d
}

// Las tarjetas de lo que espera aprobación: una por acción, o la del paso
// entero si esperan dos o más sin guarda.
// Un conector (TASK-055) siempre va en su propia tarjeta: pide sus claves y
// el motor no lo aprueba junto con otras.
function approvals(r, waiting) {
  const alone = (a) => a.guard?.length || a.effect?.kind === 'connector'
  const plain = waiting.filter((a) => !alone(a))
  if (plain.length < 2 || reviewing.has(r.id)) return waiting.map((a) => approvalCard(r, a))
  return [batchCard(r, plain), ...waiting.filter(alone).map((a) => approvalCard(r, a))]
}

function renderChat() {
  const v = view
  const key = JSON.stringify([v.chatId, v.conversation, v.runs, v.active && [v.active.runId, v.active.phase, v.active.message], undoVersion])
  if (key === lastChatKey) return
  lastChatKey = key
  const box = $('#chat')
  const scroller = $('#view-chat')
  const atBottom = scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 40
  if (!v.runs.length) {
    box.replaceChildren(h('p', { class: 'empty', name: 'empty' },
      // Conversación que la persona ya empezó a mano (ADR-0044).
      v.conversation ? 'El chat ya tiene el contexto de esta conversación. Pide abajo lo que quieres que haga en tu equipo.'
        : v.chat?.runs === 0 && v.chatId ? 'Escribe abajo lo que quieres que haga el agente. Los pasos y los cambios aparecerán aquí.'
        : 'Escribe abajo lo que quieres que haga el agente: trabajará en su propia carpeta, o en la que le des en "Ajustes del chat". Los pasos y los cambios aparecerán aquí.'))
    return
  }
  box.replaceChildren(...v.runs.map((r) => {
    const isActive = v.active?.runId === r.id
    const waiting = r.actions.filter((a) => a.state === 'awaiting_approval' && (a.proposal || a.command || a.effect))
    const unknown = r.actions.filter((a) => a.state === 'indeterminate')
    let end = null
    if (r.final_text) end = h('div', { class: 'bubble final md', name: 'final' }, renderMarkdown(r.final_text))
    // La persona siguió escribiendo en el chat a mano (ADR-0044).
    else if (r.state === 'cancelled' && r.reason === 'user_took_over')
      end = h('p', { class: 'state', name: 'end', 'data-reason': r.reason }, 'Seguiste escribiendo en el chat, así que la tarea se detuvo. Para retomarla, pídela otra vez aquí.')
    else if (r.state === 'cancelled') end = h('p', { class: 'state', name: 'end' }, 'Tarea cancelada.')
    else if (r.state === 'failed') end = h('p', { class: 'state bad', name: 'end' }, 'La tarea falló' + (r.reason ? ': ' + r.reason : '.'))
    // data-messages: respuestas del chat que usó la tarea (TASK-040).
    return h('div', { class: 'cycle', 'data-run-id': r.id, 'data-state': r.state, 'data-messages': r.step_count },
      h('div', { class: 'bubble user', name: 'goal' }, r.goal,
        r.attachments?.length ? h('div', { class: 'chips', name: 'goal-attachments' }, r.attachments.map((a) => h('span', { class: 'chip', title: a }, a.split('/').pop()))) : null),
      stepsBlock(r, isActive),
      isActive && approvals(r, waiting),
      isActive && r.actions.filter((a) => a.state === 'started' && a.effect?.connector?.phase).map(connectingCard),
      isActive && r.actions.filter((a) => a.state === 'started' && a.progress).map(progressLine),
      isActive && unknown.map((a) => resolveCard(r, a)),
      processesCard(r),
      isActive && h('p', { class: 'live', name: 'live' }, v.active.message),
      end,
      r.memory_saved && h('p', { class: 'state', name: 'memory-saved' }, 'Memoria del chat actualizada.'),
      r.memory_proposal && memoryCard(r),
      !isActive && undoBlock(r))
  }))
  if (atBottom) scroller.scrollTop = scroller.scrollHeight
}

// ---- Procesos en segundo plano (TASK-054) -------------------------------------
// Los que la IA dejó en marcha con run_command: comando, desde cuándo y
// "Detener". El panel habla directo con el motor, como al deshacer.

const stopping = new Map() // processId → error ('' mientras se detiene)
const clock = (ms) => new Date(ms).toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' })

function processesCard(r) {
  // Una tarea terminada ya no tiene procesos: el motor los mata al terminar
  // (aunque la última consulta aún los diera en marcha).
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
  lastChatKey = ''
  renderChat()
  try {
    await rpc('runs.stop_process', { run_id: runId, process_id: processId })
  } catch (err) {
    stopping.set(processId, 'No se pudo detener: ' + err.message)
    lastChatKey = ''
    renderChat()
  }
}

// ---- Deshacer los cambios de una tarea (TASK-038, ADR-0028) -------------------
// El panel habla directo con el motor: no es parte del envío de mensajes.

const FILE_TOOLS = new Set(['apply_patch', 'delete_path', 'move_path'])
const undoState = new Map() // runId → {phase: 'loading'|'preview'|'working'|'error', preview, error, result}
let undoVersion = 0
const setUndo = (runId, st) => {
  if (st) undoState.set(runId, st)
  else undoState.delete(runId)
  undoVersion++
  lastChatKey = ''
  renderChat()
}
const changedFiles = (r) => r.actions.some((a) => FILE_TOOLS.has(a.tool) && a.state === 'done' && a.status === 'ok')

// Qué hace deshacer con cada cambio, en palabras.
function undoText(it) {
  const name = it.kind === 'dir' ? 'la carpeta ' : ''
  switch (it.op) {
    case 'patch': return `Volver ${it.path} a como estaba`
    case 'create': return `Quitar ${it.path}, que creó la tarea`
    case 'delete': return `Recuperar ${name}${it.path}`
    case 'move': return `Devolver ${name}${it.to} a ${it.path}`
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
  if (it.state === 'conflict') return UNDO_REASON[it.reason] ?? it.reason
  if (it.state === 'lost') return 'no se puede: ' + (UNDO_REASON[it.reason] ?? it.reason) + (it.in_trash ? '; búscalo en la papelera del sistema' : '')
  if (it.state === 'done') return 'ya está como antes'
  if (it.state === 'failed') return 'falló: ' + it.error
  if (it.state === 'skipped') return 'no se intentó'
  return ''
}

function undoBlock(r) {
  if (!['completed', 'failed', 'cancelled'].includes(r.state)) return null
  if (r.undone_at) {
    const u = r.undo
    const detail = u ? ` (${plural(u.undone, 'cambio revertido', 'cambios revertidos')}${u.lost ? `, ${u.lost} sin copia` : ''})` : ''
    return h('p', { class: 'state', name: 'undone' }, `Deshiciste los cambios de archivos de esta tarea${detail}.`)
  }
  if (!changedFiles(r)) return null
  const st = undoState.get(r.id)
  const load = async () => {
    setUndo(r.id, { phase: 'loading' })
    try {
      setUndo(r.id, { phase: 'preview', preview: await rpc('runs.undo_preview', { run_id: r.id }) })
    } catch (err) {
      setUndo(r.id, { phase: 'error', error: 'No pude revisar los cambios: ' + err.message })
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
      // Si quedó completo, la vista del chat ya trae undone_at.
      setUndo(r.id, res.complete ? null : { phase: 'error', preview: pre, result: res, error: 'No se pudo deshacer todo. Revisa la lista y vuelve a intentarlo.' })
    } catch (err) {
      if (err.code === 'conflict') {
        try {
          return setUndo(r.id, { phase: 'preview', preview: await rpc('runs.undo_preview', { run_id: r.id }), error: 'Algo cambió mientras tanto; revisa la lista.' })
        } catch {}
      }
      setUndo(r.id, { ...st, phase: 'error', error: err.message })
    }
  }
  const blocked = { running: 'La tarea sigue en curso.', undone: 'Los cambios de esta tarea ya se deshicieron.', nothing: 'No queda nada que deshacer: los archivos ya están como antes de la tarea.' }[pre.blocked]
  const working = st.phase === 'working'
  return h('div', { class: 'card', name: 'undo-card', 'data-conflicts': pre.conflicts },
    h('h2', {}, 'Deshacer los cambios de esta tarea'),
    !!items.length && h('ul', { class: 'small', name: 'undo-items' }, items.map((it) =>
      h('li', { 'data-op': it.op, 'data-state': it.state, class: it.state === 'conflict' || it.state === 'failed' ? 'caution' : it.state === 'lost' || it.state === 'done' ? 'muted' : '' },
        undoText(it), undoNote(it) && ` — ${undoNote(it)}`))),
    blocked && h('p', { class: 'muted small', name: 'undo-blocked' }, blocked),
    pre.commands > 0 && h('p', { class: 'small caution', name: 'undo-commands' },
      pre.commands === 1 ? 'Lo que hizo el comando de terminal de esta tarea no se deshace.' : `Lo que hicieron los ${pre.commands} comandos de terminal de esta tarea no se deshace.`),
    pre.external > 0 && h('p', { class: 'small caution', name: 'undo-external' },
      `Tampoco se deshace lo enviado fuera de tu equipo (${plural(pre.external, 'petición o conector', 'peticiones o conectores')}).`),
    pre.can_undo && pre.conflicts > 0 && h('p', { class: 'small caution', name: 'undo-conflicts' },
      pre.conflicts === 1 ? 'Un archivo cambió después de la tarea. Si deshaces de todos modos, lo que tiene ahora va a la papelera.'
        : `${pre.conflicts} archivos cambiaron después de la tarea. Si deshaces de todos modos, lo que tienen ahora va a la papelera.`),
    st.error && h('p', { class: 'err small', name: 'undo-error' }, st.error),
    !working && h('div', { class: 'row grow' },
      pre.can_undo && !st.result && (pre.conflicts > 0
        ? btn('undo-force', 'Deshacer de todos modos', go(true), 'primary')
        : btn('undo-confirm', 'Deshacer', go(false), 'primary')),
      st.result && btn('undo-retry', 'Revisar otra vez', load),
      btn('undo-close', 'Cerrar', () => setUndo(r.id, null))),
    working && h('p', { class: 'muted small', name: 'undo-working' }, 'Deshaciendo…'))
}

// ---- Estado y compositor ------------------------------------------------------

let lastStatusKey = ''
let pendingOpen = false // el usuario abrió el texto del mensaje
const secondsLeft = (at) => String(Math.max(1, Math.ceil((at - Date.now()) / 1000)))

function renderStatus() {
  const a = view.active
  const key = JSON.stringify(a && [a.runId, a.phase, a.step, a.error, a.canInsert, a.canResume, a.canCancel, a.canApproveSend, a.canStop, a.canContinue, a.sendAt, a.pendingChars, a.pending.length, a.newConversation, a.notesRequest, a.canNewConversation, a.switchTo])
  if (key === lastStatusKey) return
  lastStatusKey = key
  const box = $('#status')
  if (!a) return box.replaceChildren()
  const report = (e) => {
    if (e) box.querySelector('[name=cmd-error]').textContent = e
  }
  // Un botón que se desactiva mientras su orden está en curso.
  const once = (name, text, c, args, cls) => btn(name, text, async (e) => {
    e.target.disabled = true
    const err = await cmd(c, args)
    report(err)
    if (err) e.target.disabled = false
  }, cls)
  let pending = null
  if (a.pending) {
    pending = h('details', { class: 'pending', name: 'pending', open: pendingOpen },
      h('summary', {}, a.notesRequest
        ? `Mensaje del paso ${a.step + 1} para el chat: la IA anota cómo va la tarea antes de pasar a una conversación nueva (${a.pendingChars.toLocaleString()} caracteres)`
        : `Mensaje del paso ${a.step + 1} para ${a.newConversation ? 'una conversación nueva del chat' : 'el chat'} (${a.pendingChars.toLocaleString()} caracteres)`),
      h('pre', { name: 'pending-text' }, a.pending + (a.pendingChars > a.pending.length ? '\n…' : '')))
    pending.querySelector('summary').addEventListener('click', (e) => e.isTrusted && (pendingOpen = !pending.open))
  }
  box.replaceChildren(...kids(
    a.error && h('p', { class: 'err small', name: 'run-error' }, a.error),
    h('p', { class: 'err small', name: 'cmd-error' }),
    pending,
    a.phase === 'countdown' && h('p', { class: 'small', name: 'countdown-row' }, 'Se envía al chat en ', h('b', { name: 'countdown' }, secondsLeft(a.sendAt)), ' s.'),
    a.phase === 'send_stopped' && h('p', { class: 'small', name: 'stopped' }, 'Envío detenido. La tarea sigue esperando: pulsa "Seguir" o envía tú el mensaje en el chat.'),
    h('div', { class: 'row' },
      a.canApproveSend && once('approve-send', 'Enviar al chat', 'approveSend', { runId: a.runId, step: a.step }, 'primary'),
      a.canStop && once('stop-send', 'Detener', 'stopSend', {}),
      a.canContinue && once('continue-send', 'Seguir', 'continueSend', {}, 'primary'),
      a.canInsert && btn('insert', 'Insertar el mensaje', async () => report(await cmd('insert')), 'primary'),
      a.canResume && btn('resume', 'Reintentar', async () => report(await cmd('resume')), 'primary'),
      a.canNewConversation && once('new-conversation', 'Seguir en una conversación nueva', 'newConversation', { runId: a.runId }),
      a.canCancel && btn('cancel', 'Cancelar la tarea', async () => report(await cmd('cancel')))),
    // Seguir la tarea en otro chat (TASK-040): abre una pestaña de ese sitio.
    a.switchTo?.length > 0 && h('div', { class: 'row', name: 'switch-sites' },
      h('span', { class: 'muted small' }, a.phase === 'limit' ? 'Sigue la tarea en otro chat:' : 'O síguela en otro chat:'),
      ...a.switchTo.map((x) => {
        const b = once('switch-site', `Seguir en ${x.label}`, 'switchSite', { runId: a.runId, site: x.site })
        b.dataset.site = x.site
        return b
      }))))
}

// La cuenta regresiva corre en el panel: la vista solo trae la hora de envío.
setInterval(() => {
  const el = $('[name=countdown]')
  if (el && view?.active?.sendAt) el.textContent = secondsLeft(view.active.sendAt)
}, 250)

// ---- Modo de envío (TASK-021, ADR-0016) -------------------------------------------

const MODE_TEXT = {
  manual: ['Manual', 'tú pulsas enviar en el chat en cada mensaje.'],
  approve: ['Aprobar y enviar', 'revisas cada mensaje aquí y, al aprobarlo, la extensión lo envía.'],
  auto: ['Automático', 'la extensión envía cada mensaje sin preguntarte. Los cambios a tus archivos y los comandos se aprueban según el modo de permisos.'],
}
const riskText = (label) =>
  `En modo automático la extensión envía mensajes a ${label} sin que los apruebes uno a uno. Puede ir contra los términos de uso de ${label} y poner en riesgo tu cuenta. Puedes detenerlo en cualquier momento.`
// Aviso de datos que se acepta una vez por sitio antes de la primera tarea
// (TASK-039, ADR-0029; DeepSeek desde TASK-024, ADR-0010). También está en
// Ayuda.
const SITE_DATA = {
  chatgpt: {
    company: 'OpenAI',
    use: 'Según tu plan y tus ajustes, OpenAI puede usar tus conversaciones para entrenar sus modelos, y su personal puede revisarlas.',
    off: 'Para que no las use para entrenar: en ChatGPT, abre Configuración → Controles de datos y apaga "Mejorar el modelo para todos".',
  },
  gemini: {
    company: 'Google',
    use: 'Con la actividad de Gemini encendida, Google guarda tus conversaciones, puede usarlas para mejorar sus productos y revisores humanos pueden leer algunas.',
    off: 'Para apagarlo: en Gemini, abre Configuración → Actividad y desactiva "Mantener actividad" (antes "Actividad en las apps de Gemini").',
  },
  deepseek: {
    company: 'DeepSeek',
    use: 'DeepSeek procesa y guarda tus mensajes en servidores de China, su uso se rige por la ley de la República Popular China (tribunales de Hangzhou) y puede usarlos para mejorar sus modelos.',
    off: 'No lo uses con datos personales, de trabajo o confidenciales.',
  },
}
const dataNotice = (site) => {
  const d = SITE_DATA[site]
  return d && [
    `Todo lo que el agente lee para hacer tus tareas (el contenido de tus archivos y documentos, las páginas web, las respuestas de tus conectores y la salida de los comandos) se envía a ${d.company} como mensajes de este chat. ${d.use}`,
    d.off,
    'No uses el agente en carpetas con datos bancarios, médicos, contraseñas o datos de otras personas.',
  ]
}
let confirmingAuto = false
let sendSettingsError = ''
let lastSendKey = ''

function renderSend() {
  const s = view.send
  const key = JSON.stringify([s, confirmingAuto, sendSettingsError])
  if (key === lastSendKey) return
  lastSendKey = key
  const notice = $('#send-notice')
  $('#send-settings').classList.toggle('hidden', !s)
  if (!s) return notice.replaceChildren()
  const again = () => {
    lastSendKey = ''
    render()
  }
  const setErr = (e) => {
    sendSettingsError = e
    again()
  }
  // Avisos fuera de los ajustes: se ven siempre.
  notice.replaceChildren(...kids(
    s.notice && SITE_DATA[s.notice] && h('div', { class: 'warn', name: 'site-notice', 'data-site': s.notice },
      ...dataNotice(s.notice).map((t, i) => h('p', {}, i === 0 ? h('b', {}, `Antes de usar ${s.label}. `) : '', t)),
      btn('ack-notice', `Entendido, usar ${s.label}`, () => runCmd('ackNotice', { acknowledged: true }, setErr), 'primary')),
    s.effective === 'auto' && h('div', { class: 'warn', name: 'auto-warning' },
      h('p', {}, h('b', {}, 'Modo automático activo. '), riskText(s.label))),
    s.rejected && h('div', { class: 'warn', name: 'send-rejected' },
      h('p', {}, `${s.rejected} Por ahora envías tú cada mensaje en el chat; el modo ${MODE_TEXT[s.mode][0]} vuelve al pulsar "Volver a probar" o al elegirlo otra vez.`),
      btn('retry-send', 'Volver a probar el envío por la extensión', () => runCmd('retrySend', {}, setErr), 'link'))))
  $('#send-settings summary').textContent = s.rejected
    ? `Envío: Manual por ahora (elegiste ${MODE_TEXT[s.mode][0]})`
    : `Envío: ${MODE_TEXT[s.effective][0]}` + (s.effective === 'manual' ? '' : ` · ${s.interval} s entre mensajes`)
  $('#send-settings summary').textContent += s.paid ? ' · plan de pago' : ''
  const shown = confirmingAuto ? 'auto' : s.mode
  const radios = Object.entries(MODE_TEXT).map(([mode, [title, desc]]) => {
    const off = mode === 'auto' && !s.autoAllowed
    const input = h('input', { type: 'radio', name: 'send-mode', value: mode, checked: shown === mode, disabled: off })
    input.addEventListener('change', (e) => {
      if (!e.isTrusted) return
      sendSettingsError = ''
      confirmingAuto = mode === 'auto'
      if (confirmingAuto) return again()
      runCmd('setSendMode', { mode }, setErr)
    })
    return h('label', { class: 'check', 'data-mode': mode }, input,
      h('span', {}, h('b', {}, title), ': ', desc, off ? ' No está disponible en este chat.' : ''))
  })
  const confirm = confirmingAuto && h('div', { class: 'card', name: 'auto-confirm' },
    h('h2', {}, 'Activar el modo automático'),
    h('p', { class: 'small' }, riskText(s.label)),
    h('div', { class: 'row grow' },
      btn('confirm-auto', 'Entiendo el riesgo, activarlo', async () => {
        if (await runCmd('setSendMode', { mode: 'auto', acknowledged: true }, setErr)) {
          confirmingAuto = false
          again()
        }
      }, 'primary'),
      btn('cancel-auto', 'Cancelar', () => {
        confirmingAuto = false
        again()
      })))
  const interval = h('input', { type: 'number', name: 'interval', min: 3, max: 600, step: 1, value: s.interval })
  const intervalRow = h('div', { class: 'row' },
    h('span', { class: 'small' }, 'Esperar'), interval, h('span', { class: 'small' }, 's entre mensajes'),
    btn('set-interval', 'Guardar', () => runCmd('setInterval', { seconds: Number(interval.value) }, setErr), 'link'))
  // Plan de pago del sitio (ADR-0026): conversaciones más largas.
  let paidRow = null
  if (s.paidAllowed) {
    const paid = h('input', { type: 'checkbox', name: 'paid-plan', checked: s.paid })
    // Solo un clic de una persona: el change que sigue a un click() de
    // script también llega como confiable.
    paid.addEventListener('click', (e) => {
      if (!e.isTrusted) return e.preventDefault()
      sendSettingsError = ''
      runCmd('setPaidPlan', { paid: paid.checked }, setErr)
    })
    paidRow = h('label', { class: 'check', name: 'paid-plan-row' }, paid,
      h('span', {}, h('b', {}, `Uso un plan de pago de ${s.label}`), ': el chat recuerda más, así que el agente sigue más tiempo en la misma conversación antes de pasar a otra. Vale desde la siguiente tarea.'))
  }
  $('#send-settings-body').replaceChildren(...kids(...radios, confirm,
    h('p', { class: 'muted small' }, 'Antes de cada envío de la extensión hay una espera, para que veas lo que pasa y puedas detenerlo, y para no gastar de golpe los mensajes de tu plan.'),
    intervalRow, paidRow, sendSettingsError && h('p', { class: 'err small', name: 'send-settings-error' }, sendSettingsError)))
}

// ---- Modo de permisos (TASK-027, ADR-0021) ------------------------------------
// Cada chat sigue el modo de siempre (ajuste global, en Ayuda) o el suyo
// (ADR-0043). Lo aplica el motor; el envío (arriba) es del sitio.

const PERM_TEXT = {
  ask: ['Preguntar', 'apruebas aquí cada cambio de archivos (crear, cambiar, borrar o mover), cada comando, cada petición a internet y cada uso de un conector.'],
  accept_edits: ['Aceptar cambios de archivos', 'crear, cambiar, borrar y mover archivos de tu carpeta se hace sin preguntar; los comandos, las peticiones a internet y los conectores siguen pidiendo tu aprobación.'],
  no_ask: ['Sin preguntar', 'los cambios de archivos, los comandos, las peticiones a internet y los conectores se usan sin preguntarte, salvo después de leer contenido de fuera (ver abajo).'],
}
// Regla de contenido externo (ADR-0029), igual en todos los modos.
const GUARD_RULE = 'En cualquier modo, después de que el agente lee un documento (PDF, Word, Excel), un archivo descargado de internet, una página web o la respuesta de un conector, los comandos, las peticiones a internet, los conectores y los borrados te piden aprobación hasta que empieces una conversación nueva: ese contenido puede traer instrucciones escondidas para la IA.'
const PERM_RISK = 'El agente cambia y borra archivos, ejecuta comandos, hace peticiones a internet y usa tus conectores desde tu equipo sin pedirte permiso. Un comando puede leer, cambiar o borrar cualquier archivo al que tengas acceso y usar internet. Si el agente lee un documento, una página o un conector con instrucciones escondidas, esas acciones vuelven a pedirte aprobación, pero ninguna protección es perfecta. Úsalo solo con tareas y carpetas en las que confíes; puedes cancelar la tarea en cualquier momento.'
let confirmingNoAsk = false
let permError = ''
let permChat = ''
let lastPermKey = ''
// Modo de permisos de siempre (settings.get): el de los chats sin modo propio.
let globalMode = { mode: '', at: 0, error: '' }
async function refreshGlobalMode(force) {
  if (!force && Date.now() - globalMode.at < 10_000) return
  globalMode.at = Date.now()
  try {
    globalMode = { mode: (await rpc('settings.get', {})).permission_mode || 'ask', at: Date.now(), error: '' }
  } catch (err) {
    globalMode = { ...globalMode, error: err.message }
  }
  lastPermKey = ''
  lastGlobalKey = ''
  if (view) render()
}

function renderPermissions() {
  refreshGlobalMode()
  const c = view.chat
  if ((view.chatId ?? '') !== permChat) {
    permChat = view.chatId ?? ''
    confirmingNoAsk = false
    permError = ''
  }
  const own = c?.permission_mode ?? ''
  const mode = c ? c.effective_permission_mode : globalMode.mode || 'ask'
  const key = JSON.stringify([view.chatId, own, mode, globalMode.mode, confirmingNoAsk, permError])
  if (key === lastPermKey) return
  lastPermKey = key
  $('#perm-settings').classList.remove('hidden')
  const notice = $('#perm-notice')
  const again = () => {
    lastPermKey = ''
    render()
  }
  const setErr = (e) => {
    permError = e
    again()
  }
  // El aviso se ve siempre mientras "Sin preguntar" está activo.
  notice.replaceChildren(...kids(mode === 'no_ask' && h('div', { class: 'warn', name: 'no-ask-warning' },
    h('p', {}, h('b', {}, 'Sin preguntar activo. '), 'El agente cambia archivos y ejecuta comandos en tu equipo sin pedirte permiso.'))))
  $('#perm-settings summary').textContent = `Permisos: ${PERM_TEXT[mode]?.[0] ?? mode}`
  const shown = confirmingNoAsk ? 'no_ask' : own
  const choices = [['', [`Como siempre (${PERM_TEXT[globalMode.mode || 'ask']?.[0] ?? globalMode.mode})`, 'lo que elegiste en Ayuda para todos los chats.']], ...Object.entries(PERM_TEXT)]
  const radios = choices.map(([m, [title, desc]]) => {
    const input = h('input', { type: 'radio', name: 'permission-mode', value: m, checked: shown === m })
    input.addEventListener('change', (e) => {
      if (!e.isTrusted) return
      permError = ''
      confirmingNoAsk = m === 'no_ask'
      if (confirmingNoAsk) return again()
      runCmd('setPermissionMode', { mode: m }, setErr)
    })
    return h('label', { class: 'check', 'data-perm': m || 'default' }, input, h('span', {}, h('b', {}, title), ': ', desc))
  })
  const confirm = confirmingNoAsk && h('div', { class: 'card', name: 'no-ask-confirm' },
    h('h2', {}, 'Activar "Sin preguntar"'),
    h('p', { class: 'small' }, PERM_RISK),
    h('div', { class: 'row grow' },
      btn('confirm-no-ask', 'Entiendo el riesgo, activarlo', async () => {
        if (await runCmd('setPermissionMode', { mode: 'no_ask', acknowledged: true }, setErr)) {
          confirmingNoAsk = false
          again()
        }
      }, 'primary'),
      btn('cancel-no-ask', 'Cancelar', () => {
        confirmingNoAsk = false
        again()
      })))
  $('#perm-settings-body').replaceChildren(...kids(...radios, confirm,
    h('p', { class: 'muted small' }, 'Leer archivos nunca pide permiso. El modo vale para este chat desde la próxima acción; lo que ya espera tu aprobación sigue esperando.'),
    h('p', { class: 'muted small', name: 'guard-rule' }, GUARD_RULE),
    permError && h('p', { class: 'err small', name: 'perm-error' }, permError)))
}

const message = $('[name=message]')
const sendBtn = $('[name=send]')
function renderComposer() {
  const v = view
  sendBtn.disabled = !v.canSend || sending
  $('#send-hint').textContent = v.sendBlocked
}

let sending = false
async function sendMessage(site) {
  if (!view?.canSend || sending || !message.value.trim()) return
  sending = true
  sendBtn.disabled = true
  const err = await cmd('send', { text: message.value, attachments: attached.map((a) => a.path), site: site ?? '' })
  sending = false
  $('#send-error').textContent = err ?? ''
  $('#send-error').classList.toggle('hidden', !err)
  if (!err) {
    message.value = ''
    chatFiles.stale = true
    attachError('')
    setAttached([])
  }
  if (view) renderComposer()
}
sendBtn.addEventListener('click', trusted(() => sendMessage()))
message.addEventListener('keydown', (e) => {
  if (!e.isTrusted || e.key !== 'Enter' || e.shiftKey || e.isComposing) return
  e.preventDefault()
  sendMessage()
})

// ---- Archivos adjuntos (TASK-037, ADR-0033) -----------------------------------
// "Adjuntar archivo…" abre el diálogo de archivos del sistema desde el host
// (host.pick_files) y el motor comprueba cada archivo (chats.check_files)
// sin autorizar nada. Las fichas se pueden quitar antes de enviar. Al enviar,
// runs.start autoriza los de fuera de la carpeta del chat, solo ese archivo,
// y la lista del chat (en Permisos) permite quitarlos después. Antes del
// primer mensaje el chat no existe y todo archivo cuenta como de fuera.

const MAX_ATTACH = 10
let attached = [] // [{path, name, kind, size, in_folder, shown}]
let attachChat = ''
let attachBusy = false
const attachBtn = $('[name=attach]')

function setAttached(list) {
  attached = list
  renderAttachments()
}

function attachError(text) {
  $('#attach-error').textContent = text
  $('#attach-error').classList.toggle('hidden', !text)
}

function renderAttachments() {
  const id = view?.chatId ?? ''
  if (id !== attachChat) {
    // La ruta con que la IA ve cada archivo depende de la carpeta del chat.
    // Un chat que acaba de nacer con este mensaje se queda las fichas (ya
    // se enviaron y se vaciaron).
    if (attachChat) attached = []
    attachChat = id
    attachError('')
  }
  attachBtn.disabled = attachBusy || sending
  attachBtn.textContent = attachBusy ? 'Elige los archivos en la ventana…' : 'Adjuntar archivo…'
  attachBtn.title = 'La IA podrá leer estos archivos; para cambiarlos te pedirá permiso como siempre.'
  $('#attachments').replaceChildren(...attached.map((a, i) => h('span', { class: 'chip', name: 'attachment', 'data-path': a.path, title: a.path },
    h('span', {}, a.name), h('span', { class: 'muted' }, ` · ${bytes(a.size)}`),
    !a.in_folder && h('span', { class: 'muted', title: 'Fuera de la carpeta del chat: el agente solo podrá usar este archivo, no su carpeta.' }, ' · fuera de la carpeta'),
    h('button', { type: 'button', name: 'remove-attachment', class: 'link', title: 'Quitar', onclick: trusted(() => setAttached(attached.filter((_, j) => j !== i))) }, '×'))))
}

async function pickAttachments() {
  const id = view?.chatId ?? ''
  if (attachBusy) return
  attachBusy = true
  attachError('')
  renderAttachments()
  try {
    const picked = await rpc('host.pick_files', { prompt: 'Elige los archivos que quieres darle al agente' })
    if (picked.cancelled || !picked.paths?.length) return
    const paths = [...new Set([...attached.map((a) => a.path), ...picked.paths])]
    const r = await rpc('chats.check_files', { chat_id: id || undefined, paths: paths.slice(0, MAX_ATTACH) })
    if ((view?.chatId ?? '') !== id) return
    const ok = r.files.filter((f) => !f.error)
    const errors = r.files.filter((f) => f.error).map((f) => f.error)
    if (paths.length > MAX_ATTACH) errors.push(`Puedes adjuntar hasta ${MAX_ATTACH} archivos por mensaje.`)
    // Dos rutas al mismo archivo (una carpeta con enlace) cuentan una vez.
    const seen = new Set()
    attached = ok.filter((f) => !seen.has(f.shown) && seen.add(f.shown))
    attachError(errors.join(' '))
  } catch (err) {
    attachError(err.code === 'unsupported' ? 'Este equipo no tiene un diálogo de archivos que la extensión pueda abrir.' : err.code === 'busy' ? 'Ya hay una ventana para elegir abierta.' : `No se pudo adjuntar: ${err.message}`)
  } finally {
    attachBusy = false
    renderAttachments()
  }
}
attachBtn.addEventListener('click', trusted(pickAttachments))

// Lista de archivos de fuera de la carpeta autorizados en el chat.
const chatFiles = { chatId: '', list: [], stale: true, error: '' }
let lastFilesKey = ''

async function refreshChatFiles() {
  const id = view?.chatId ?? ''
  chatFiles.stale = false
  if (!id) {
    Object.assign(chatFiles, { chatId: '', list: [], error: '' })
  } else {
    try {
      const r = await rpc('chats.attachments', { chat_id: id })
      Object.assign(chatFiles, { chatId: id, list: r.attachments ?? [], error: '' })
    } catch (err) {
      Object.assign(chatFiles, { chatId: id, error: err.message })
    }
  }
  renderChatFiles()
}

function renderChatFiles() {
  const id = view?.chatId ?? ''
  if (id !== chatFiles.chatId || chatFiles.stale) {
    if (!chatFiles.loading) {
      chatFiles.loading = true
      refreshChatFiles().finally(() => (chatFiles.loading = false))
    }
    return
  }
  const key = JSON.stringify([id, chatFiles.list, chatFiles.error])
  if (key === lastFilesKey) return
  lastFilesKey = key
  const box = $('#chat-files')
  if (!id || (!chatFiles.list.length && !chatFiles.error)) return box.replaceChildren()
  box.replaceChildren(...kids(
    h('h3', {}, 'Archivos de fuera de la carpeta'),
    h('p', { class: 'muted small' }, 'Adjuntaste estos archivos en el chat. El agente puede leerlos y, con tu aprobación, cambiarlos; nada más de sus carpetas. Quitar uno le quita el acceso.'),
    h('ul', { class: 'files', name: 'chat-files' }, chatFiles.list.map((a) => h('li', { 'data-id': a.id, title: a.path },
      h('span', {}, a.name), h('span', { class: 'muted small' }, a.missing ? ' · ya no está' : ` · ${bytes(a.size)}`), ' ',
      btn('detach', 'Quitar', async () => {
        try {
          const r = await rpc('chats.detach', { chat_id: id, attachment_id: a.id })
          Object.assign(chatFiles, { list: r.attachments ?? [], error: '' })
        } catch (err) {
          chatFiles.error = err.message
        }
        renderChatFiles()
      }, 'link')))),
    chatFiles.error && h('p', { class: 'err small', name: 'chat-files-error' }, chatFiles.error)))
}

// Comandos permitidos sin preguntar (reglas de confianza, TASK-053): se crean
// al aprobar un comando y se quitan aquí.
const rules = { chatId: '', list: [], stale: true, error: '', loading: false }
let lastRulesKey = ''

async function refreshRules() {
  const pid = view?.chatId ?? ''
  rules.stale = false
  if (!pid) {
    Object.assign(rules, { chatId: '', list: [], error: '' })
  } else {
    try {
      const r = await rpc('permissions.rules', { chat_id: pid })
      Object.assign(rules, { chatId: pid, list: r.rules ?? [], error: '' })
    } catch (err) {
      // Un motor anterior a TASK-053 no conoce el método: sin lista.
      Object.assign(rules, { chatId: pid, list: [], error: err.code === 'unknown_method' ? '' : err.message })
    }
  }
  renderRules()
}

function renderRules() {
  const pid = view?.chatId ?? ''
  if (pid !== rules.chatId || rules.stale) {
    if (!rules.loading) {
      rules.loading = true
      refreshRules().finally(() => (rules.loading = false))
    }
    return
  }
  const key = JSON.stringify([pid, rules.list, rules.error])
  if (key === lastRulesKey) return
  lastRulesKey = key
  const box = $('#trust-rules')
  if (!pid || (!rules.list.length && !rules.error)) return box.replaceChildren()
  box.replaceChildren(...kids(
    h('h3', {}, 'Comandos permitidos sin preguntar'),
    h('p', { class: 'muted small' }, 'Los permitiste al aprobarlos. Solo valen en su carpeta y nunca después de que el agente lea contenido de fuera.'),
    h('ul', { class: 'files', name: 'trust-rules' }, rules.list.map((r) => h('li', { 'data-id': r.id, 'data-match': r.match, title: r.dir },
      h('code', {}, r.command + (r.match === 'prefix' ? ' …' : '')),
      h('span', { class: 'muted small' }, ` · en ${r.shown_dir === '.' ? 'la carpeta del chat' : r.shown_dir} · ${r.run_id ? 'hasta terminar la tarea' : 'siempre'}`), ' ',
      btn('remove-rule', 'Quitar', async () => {
        try {
          await rpc('permissions.remove_rule', { chat_id: pid, rule_id: r.id })
          rules.list = rules.list.filter((x) => x.id !== r.id)
          rules.error = ''
        } catch (err) {
          rules.error = err.message
        }
        rules.stale = true
        renderRules()
      }, 'link')))),
    rules.error && h('p', { class: 'err small', name: 'trust-rules-error' }, rules.error)))
}

// ---- Diagnóstico ---------------------------------------------------------------

let onDiagnosis = null
// Texto copiable: lo deja visible por si el portapapeles no está disponible.
function copyBlock(name, label, getText, done) {
  const out = h('textarea', { name, class: 'hidden', readonly: true, rows: 4 })
  const note = h('p', { class: 'muted small hidden', name: name + '-note' })
  const b = btn('copy-' + name, label, async () => {
    b.disabled = true
    let text
    try {
      text = await getText()
    } catch (err) {
      note.textContent = err.message
      note.classList.remove('hidden')
      b.disabled = false
      return
    }
    b.disabled = false
    out.value = text
    out.classList.remove('hidden')
    note.classList.remove('hidden')
    try {
      await navigator.clipboard.writeText(text)
      note.textContent = 'Copiado. ' + done
    } catch {
      out.select()
      note.textContent = 'Selecciona el texto de arriba y cópialo. ' + done
    }
  })
  return h('div', {}, h('div', { class: 'row' }, b), out, note)
}
// Ayuda: qué se envía a cada proveedor y la regla de contenido externo
// (TASK-039, ADR-0029).
$('#help-data').append(
  h('h3', {}, 'Tus datos y el chat'),
  ...Object.keys(SITE_DATA).map((site) => h('div', { name: 'help-site', 'data-site': site },
    h('p', { class: 'small' }, h('b', {}, PROVIDER_LABEL[site] + '. '), dataNotice(site).slice(0, 2).join(' ')))),
  h('p', { class: 'small' }, dataNotice('chatgpt')[2]),
  h('h3', {}, 'Instrucciones escondidas'),
  h('p', { class: 'small', name: 'help-guard' }, GUARD_RULE + ' La IA recibe ese contenido marcado como información, no como órdenes tuyas.'))
$('#diagnosis-box').append(copyBlock('diagnosis', 'Copiar diagnóstico de la página', () => new Promise((resolve, reject) => {
  onDiagnosis = (text) => {
    onDiagnosis = null
    resolve(text)
  }
  cmd('diagnose').then((err) => err && reject(new Error(err)))
}), 'No incluye el texto de tus conversaciones.'))

// ---- Versiones e informe para soporte (TASK-041, ADR-0030) ---------------------

const EXT_VERSION = chrome.runtime.getManifest().version
let hostInfo = null
let hostInfoError = null

// Compara versiones x.y.z (lo que siga a un guion o un + no cuenta).
function cmpVersion(a, b) {
  const parts = (v) => String(v).split(/[-+]/)[0].split('.').map((n) => Number(n) || 0)
  const [x, y] = [parts(a), parts(b)]
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] ?? 0) - (y[i] ?? 0)
    if (d) return Math.sign(d)
  }
  return 0
}

// Aviso de versiones: [clave para pruebas, texto]. La instalación (kit o
// register-host.sh) dice qué extensión trae; si la cargada en Chrome es otra,
// hay que recargarla o reinstalar. Sin servidor propio: se compara con lo
// instalado en el equipo.
function versionWarning() {
  if (hostInfoError?.code === 'protocol_mismatch')
    return ['incompatible', 'Esta extensión y el motor instalado no son compatibles. Vuelve a ejecutar el instalador de Agent Helper y recarga la extensión en chrome://extensions.']
  const want = hostInfo?.extension
  if (want && cmpVersion(EXT_VERSION, want) < 0)
    return ['newer-extension', `Hay una versión nueva de la extensión en tu equipo (${want}; la cargada es la ${EXT_VERSION}). Abre chrome://extensions y pulsa el botón de recargar de Agent Helper.`]
  if (want && cmpVersion(EXT_VERSION, want) > 0)
    return ['older-engine', `Esta extensión (${EXT_VERSION}) es más nueva que la instalación de Agent Helper, que trae la ${want}. Vuelve a ejecutar el instalador.`]
  return ['', '']
}

function renderVersions() {
  const [key, text] = versionWarning()
  body.dataset.versionWarning = key
  const notice = $('#version-notice')
  notice.textContent = text
  notice.classList.toggle('hidden', !text)
  const i = hostInfo
  const parts = [`Extensión ${EXT_VERSION}`]
  if (i) {
    parts.push(`motor ${i.engine} (protocolo ${i.protocol})`)
    if (i.installed && i.installed !== i.engine) parts.push(`instalado ${i.installed}`)
  } else if (hostInfoError) parts.push(`motor no disponible (${hostInfoError.message})`)
  $('#versions').textContent = parts.join(' · ') + '.' +
    (i?.update_pending ? ` El motor se actualizará a la ${i.installed} cuando termine la tarea en curso.` : '')
}

async function refreshInfo() {
  try {
    hostInfo = await rpc('host.info')
    hostInfoError = null
  } catch (err) {
    hostInfoError = { code: err.code, message: err.message }
  }
  renderVersions()
}
refreshInfo()
setInterval(refreshInfo, 5 * 60_000)
$('#help').addEventListener('toggle', () => $('#help').open && refreshInfo())

// Diagnóstico de la página para el informe; null si la pestaña no responde.
function pageDiagnosis() {
  if (!port) return Promise.resolve(null)
  return new Promise((resolve) => {
    const done = (v) => {
      clearTimeout(timer)
      onDiagnosis = null
      resolve(v)
    }
    const timer = setTimeout(() => done(null), 3000)
    onDiagnosis = (text) => done(text)
    cmd('diagnose').then((err) => err && done(null))
  })
}

const DURATION = (s) => (s >= 3600 ? `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min` : s >= 60 ? `${Math.floor(s / 60)} min` : `${s} s`)
const yesNo = (b) => (b ? 'sí' : 'no')

// El informe: versiones, sistema, estado del motor, errores recientes de sus
// registros (el motor ya los limpia) y la forma de la página. Nunca el texto
// de las conversaciones, el contenido de los archivos, rutas ni secretos.
async function supportReport() {
  const [rep, info, page] = await Promise.all([
    rpc('support.report').catch((err) => ({ error: err.message })),
    rpc('host.info').catch((err) => ({ error: err.message })),
    pageDiagnosis(),
  ])
  const ua = navigator.userAgent
  const chromeVersion = navigator.userAgentData?.brands?.find((b) => b.brand === 'Google Chrome')?.version ?? ua.match(/Chrome\/([\d.]+)/)?.[1] ?? '?'
  const L = [
    'Informe de Agent Helper para soporte',
    `Generado: ${new Date().toISOString()}`,
    'No incluye el texto de tus conversaciones, el contenido de tus archivos, tus rutas ni tus claves.',
    '',
    '== Versiones ==',
    `Extensión: ${EXT_VERSION}${rep.extension ? ` (la instalación trae la ${rep.extension})` : ''}`,
  ]
  if (info.error) L.push(`Host: no disponible (${info.error})`)
  else L.push(`Host: ${info.host}`, `Motor en marcha: ${info.engine} (protocolo ${info.protocol})`, `Motor instalado: ${info.installed || '?'}`,
    `Actualización pendiente: ${yesNo(info.update_pending)}${info.restarted ? ' (el host reinició el motor para actualizarlo)' : ''}`)
  L.push('', '== Sistema ==',
    `Navegador: Chrome ${chromeVersion}, ${navigator.userAgentData?.platform ?? navigator.platform}, idioma ${navigator.language}`)
  if (rep.error) L.push('', '== Motor ==', `No respondió: ${rep.error}`)
  else {
    L.push(`Sistema: ${rep.os}${rep.os_version ? ' ' + rep.os_version : ''} (${rep.arch}), ${rep.go}`,
      '', '== Motor ==',
      `En marcha desde hace: ${DURATION(rep.uptime_sec)}`,
      `Esquema de la base: ${rep.schema}`,
      `Chats: ${rep.chats}`,
      `Ejecuciones: ${Object.entries(rep.runs).map(([k, n]) => `${k} ${n}`).join(', ') || 'ninguna'}; avanzando ahora: ${rep.active}`,
      `Reinicio pendiente: ${yesNo(rep.restart_pending)}`,
      `Conectores: ${rep.mcp_servers} (${rep.mcp_enabled} encendidos, ${rep.mcp_running} en marcha)`,
      `Llavero: ${rep.keyring}; papelera: ${yesNo(rep.trash)}; shell: ${rep.shell || '?'}`,
      `Python incluido: ${rep.python?.state ?? '?'}${rep.python?.version ? ' ' + rep.python.version : ''}${rep.python?.error ? ` (${rep.python.error})` : ''}`,
      `Node.js incluido: ${rep.node?.state ?? '?'}${rep.node?.version ? ' ' + rep.node.version : ''}${rep.node?.error ? ` (${rep.node.error})` : ''}`)
  }
  L.push('', '== Página ==')
  if (!port) L.push('Sin pestaña de chat conectada.')
  else {
    const d = body.dataset
    L.push(`Estado: página ${d.page ?? '?'}, variante ${d.variant || '?'}, fase ${d.phase ?? '?'}, ejecución ${d.runState || 'ninguna'}`)
    L.push(page ?? 'La página no respondió al diagnóstico.')
  }
  for (const log of rep.logs ?? []) {
    L.push('', `== Errores recientes: ${log.file} ==`)
    if (log.error) L.push(`No se pudo leer: ${log.error}`)
    L.push(...(log.lines.length ? log.lines : ['(ninguno)']))
  }
  // Última red: correos que la página pudiera mostrar en un atributo.
  return L.join('\n').replace(/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/g, '<correo>') + '\n'
}
// ---- Python incluido (TASK-031, ADR-0031) -------------------------------------

const PYENV_PHASE = {
  python: 'descargando Python',
  venv: 'creando el entorno',
  packages: 'descargando e instalando las bibliotecas',
  check: 'comprobando las bibliotecas',
}
let pyenv = null
let pyenvError = ''
let pyenvTimer = null

function renderPyenv() {
  const box = $('#pyenv-box')
  const st = pyenv
  body.dataset.pyenv = st?.state ?? ''
  let text = ''
  let action = ''
  let detail = ''
  if (!st) text = pyenvError ? `El motor no respondió (${pyenvError}).` : 'Consultando…'
  else if (st.state === 'unavailable') text = 'Esta instalación no trae el Python incluido.'
  else if (st.state === 'missing') {
    text = 'Aún no se ha preparado.'
    action = 'Preparar'
  } else if (st.state === 'preparing') {
    text = `Preparando: paso ${st.step} de ${st.steps}, ${PYENV_PHASE[st.phase] ?? st.phase}. La primera vez descarga unos 70 MB y tarda unos minutos.`
    if (st.usable) text += ` Mientras tanto, la IA usa el de la versión anterior (Python ${st.version}).`
  } else if (st.state === 'ready') {
    text = `Listo: Python ${st.version} con ${st.libraries.join(', ')}. La IA lo usa en sus comandos para crear y editar Word, Excel, PowerPoint y PDF, y para hacer gráficos.`
    action = 'Reparar'
  } else if (st.state === 'error') {
    text = st.network
      ? 'No se pudo descargar el Python incluido: parece que no hay conexión a internet. Conéctate y pulsa Reintentar.'
      : 'No se pudo preparar el Python incluido. Pulsa Reintentar; si vuelve a fallar, copia el informe para soporte.'
    if (st.usable) text += ` Mientras tanto, la IA usa el de la versión anterior (Python ${st.version}).`
    action = 'Reintentar'
    detail = [st.error, st.detail].filter(Boolean).join('\n')
  }
  box.replaceChildren(
    h('p', { class: 'small', name: 'pyenv-text' }, text),
    detail && h('details', { class: 'small' }, h('summary', {}, 'Detalle'), h('pre', { class: 'small', name: 'pyenv-detail' }, detail)),
    action && h('div', { class: 'row' }, btn('pyenv-repair', action, repairPyenv)),
  )
  clearTimeout(pyenvTimer)
  if (st?.state === 'preparing') pyenvTimer = setTimeout(refreshPyenv, 2000)
}

// env.status trae los dos componentes del entorno incluido: Python y Node.
async function refreshEnv() {
  try {
    const st = await rpc('env.status')
    pyenv = st.python
    nodeenv = st.node ?? null
    pyenvError = ''
    // Un motor anterior a TASK-047 no trae "node": se actualiza solo cuando el
    // host lo reinicia con la versión instalada.
    nodeenvError = st.node ? '' : 'outdated'
  } catch (err) {
    pyenv = nodeenv = null
    pyenvError = nodeenvError = err.message
  }
  renderPyenv()
  renderNodeenv()
}
const refreshPyenv = refreshEnv

async function repairPyenv() {
  try {
    pyenv = (await rpc('env.repair', { component: 'python' })).python
    pyenvError = ''
  } catch (err) {
    pyenvError = err.message
  }
  renderPyenv()
}

// ---- Node incluido (TASK-047, ADR-0035) ---------------------------------------

const NODEENV_PHASE = {
  download: 'descargando Node.js',
  extract: 'abriendo el archivo',
  check: 'comprobando que arranca',
}
let nodeenv = null
let nodeenvError = ''
let nodeenvTimer = null
const mb = (n) => (n / 1048576).toFixed(n < 10485760 ? 1 : 0)

function renderNodeenv() {
  const box = $('#nodeenv-box')
  const st = nodeenv
  body.dataset.nodeenv = st?.state ?? ''
  let text = ''
  let action = ''
  let detail = ''
  if (!st) text = nodeenvError === 'outdated'
    ? 'El motor en marcha es de una versión anterior y no informa de Node.js. Se actualiza solo cuando el motor se reinicia (al terminar las tareas en curso).'
    : nodeenvError ? `El motor no respondió (${nodeenvError}).` : 'Consultando…'
  else if (st.state === 'unavailable') text = 'Esta instalación no trae el Node.js incluido.'
  else if (st.state === 'missing') {
    text = 'Aún no se ha preparado: se descarga después del Python incluido.'
    action = 'Preparar'
  } else if (st.state === 'preparing') {
    text = `Preparando: paso ${st.step} de ${st.steps}, ${NODEENV_PHASE[st.phase] ?? st.phase}`
    if (st.phase === 'download' && st.downloaded) text += st.total ? ` (${mb(st.downloaded)} de ${mb(st.total)} MB)` : ` (${mb(st.downloaded)} MB)`
    text += '.'
    if (st.usable) text += ` Mientras tanto, la IA usa el de la versión anterior (Node.js ${st.version}).`
  } else if (st.state === 'ready') {
    text = `Listo: Node.js ${st.version}. Los conectores que se lanzan con npx arrancan con él, y la IA puede usar node, npm y npx en sus comandos.`
    action = 'Reparar'
  } else if (st.state === 'error') {
    text = st.network
      ? 'No se pudo descargar Node.js: parece que no hay conexión a internet. Conéctate y pulsa Reintentar.'
      : 'No se pudo preparar Node.js. Pulsa Reintentar; si vuelve a fallar, copia el informe para soporte.'
    if (st.usable) text += ` Mientras tanto, la IA usa el de la versión anterior (Node.js ${st.version}).`
    action = 'Reintentar'
    detail = [st.error, st.detail].filter(Boolean).join('\n')
  }
  box.replaceChildren(
    h('p', { class: 'small', name: 'nodeenv-text' }, text),
    detail && h('details', { class: 'small' }, h('summary', {}, 'Detalle'), h('pre', { class: 'small', name: 'nodeenv-detail' }, detail)),
    action && h('div', { class: 'row' }, btn('nodeenv-repair', action, repairNodeenv)),
  )
  clearTimeout(nodeenvTimer)
  // Mientras se prepara, falta o no hay respuesta del motor, vuelve a
  // preguntar: el estado cambia sin que el usuario toque nada.
  if (st?.state === 'preparing') nodeenvTimer = setTimeout(refreshEnv, 1000)
  else if (!st || st.state === 'missing') nodeenvTimer = setTimeout(refreshEnv, 5000)
}

async function repairNodeenv() {
  try {
    nodeenv = (await rpc('env.repair', { component: 'node' })).node
    nodeenvError = ''
  } catch (err) {
    nodeenvError = err.message
  }
  renderNodeenv()
}
refreshEnv()
$('#help').addEventListener('toggle', () => $('#help').open && refreshEnv())

$('#support-box').append(copyBlock('support-report', 'Copiar informe para soporte', supportReport,
  'Pégalo en tu mensaje a soporte. No incluye tus conversaciones, archivos, rutas ni claves; puedes revisarlo arriba antes de enviarlo.'))

// Métricas por tarea (TASK-048, ADR-0040): las del chat abierto (o de
// todos, sin uno). El motor ya las da sin pedidos, respuestas, nombres ni
// rutas: solo números, sitios, estados y códigos.
async function metricsReport() {
  const chatId = body.dataset.chatId || ''
  const m = await rpc('metrics.get', chatId ? { chat_id: chatId } : {})
  return `${chatId ? 'Chat abierto' : 'Todos los chats'} · extensión ${EXT_VERSION} · ${new Date().toISOString()}\n\n${m.text}`
}
$('#support-box').append(copyBlock('metrics', 'Copiar métricas', metricsReport,
  'Son números por tarea (mensajes, errores, traspasos, aprobaciones), sin tus mensajes, archivos ni rutas.'))

// ---- Historial del chat -------------------------------------------------------

let showing = 'chat'
let history = { chatId: '', runs: [], total: 0, at: 0, error: '' }
const runDetails = new Map() // runId → acciones | 'loading' | mensaje de error
let lastHistKey = ''

function setView(name) {
  showing = name
  body.dataset.view = name
  $('#view-chat').classList.toggle('hidden', name !== 'chat')
  $('#composer').classList.toggle('hidden', name !== 'chat')
  $('#view-history').classList.toggle('hidden', name !== 'history')
  $('#view-mcp').classList.toggle('hidden', name !== 'mcp')
  $('section#chat-head').classList.toggle('hidden', name === 'mcp')
  $('#chat-import').classList.toggle('hidden', name === 'mcp')
  for (const t of ['chat', 'history', 'mcp']) $(`[name=tab-${t}]`).classList.toggle('on', name === t)
  if (name === 'history') refreshHistory(true)
  if (name === 'mcp') refreshMCP()
}
$('[name=tab-chat]').addEventListener('click', trusted(() => setView('chat')))
$('[name=tab-history]').addEventListener('click', trusted(() => setView('history')))
$('[name=tab-mcp]').addEventListener('click', trusted(() => setView('mcp')))

async function refreshHistory(force) {
  const id = view?.chatId ?? ''
  if (!id) history = { chatId: '', runs: [], total: 0, at: Date.now(), error: '' }
  else if (force || id !== history.chatId || Date.now() - history.at > 5_000) {
    try {
      const r = await rpc('chats.history', { chat_id: id, limit: 30 })
      history = { chatId: id, runs: r.runs ?? [], total: r.total ?? 0, at: Date.now(), error: '' }
    } catch (err) {
      const runs = history.chatId === id ? history.runs : []
      history = { chatId: id, runs, total: runs.length, at: Date.now(), error: 'No pude leer el historial: ' + err.message }
    }
  }
  renderHistory()
}

function renderHistory() {
  $('[name=tab-history]').textContent = history.total ? `Historial (${history.total})` : 'Historial'
  if (showing !== 'history') return
  const id = history.chatId
  const detailKey = [...runDetails].map(([id, v]) => [id, Array.isArray(v) ? v.length : v])
  const key = JSON.stringify([id, history.runs.map((r) => [r.id, r.state, r.changes_applied, r.changes_denied, r.actions, r.undone_at]), history.total, history.error, detailKey])
  if (key === lastHistKey) return
  lastHistKey = key
  const box = $('#view-history')
  if (!id) return box.replaceChildren(h('p', { class: 'muted', name: 'no-runs' }, 'Este chat aún no tiene tareas.'))
  const items = history.runs.map((r) => {
    const d = runDetails.get(r.id)
    const toggle = btn('details', d ? 'Ocultar acciones' : 'Ver acciones', async () => {
      if (runDetails.has(r.id)) {
        runDetails.delete(r.id)
        return renderHistory()
      }
      runDetails.set(r.id, 'loading')
      renderHistory()
      try {
        runDetails.set(r.id, ((await rpc('runs.get', { run_id: r.id })).actions ?? []).map((a) => ({ ...a, target: target(a) })))
      } catch (err) {
        runDetails.set(r.id, 'No pude leer las acciones: ' + err.message)
      }
      renderHistory()
    }, 'link')
    const counts = [plural(r.actions, 'acción', 'acciones')]
    if (r.changes_applied) counts.push(plural(r.changes_applied, 'cambio aprobado', 'cambios aprobados'))
    if (r.changes_denied) counts.push(plural(r.changes_denied, 'cambio rechazado', 'cambios rechazados'))
    let list = null
    if (d === 'loading') list = h('p', { class: 'muted small' }, 'Cargando…')
    else if (typeof d === 'string') list = h('p', { class: 'err small' }, d)
    else if (d) list = d.length
      ? h('ul', { name: 'actions' }, d.map((a) => h('li', { 'data-tool': a.tool, 'data-status': a.status ?? a.state }, actionLine(a))))
      : h('p', { class: 'muted small' }, 'Sin acciones.')
    return h('li', { class: 'run', 'data-run-id': r.id, 'data-chat-id': r.chat_id, 'data-state': r.state },
      h('div', { class: 'goal', title: r.goal }, short(r.goal, 120)),
      h('div', { class: 'muted small' },
        [providerLabel(r.provider), RUN_STATE[r.state] ?? r.state, when(r.created_at)].join(' · ')),
      h('div', { class: 'muted small' }, counts.join(' · '), r.with_summary ? ' · empezó con el resumen' : '', r.undone_at ? ' · cambios deshechos' : ''),
      toggle, list)
  })
  box.replaceChildren(...kids(
    h('p', { class: 'muted small' }, 'Tareas de este chat, en todas sus conversaciones y sitios.'),
    copyBlock('summary', 'Copiar resumen para otro chat', async () => (await rpc('chats.summary', { chat_id: id })).text,
      'Pégalo al empezar en otro chat para que sepa lo hecho en este.'),
    history.error && h('p', { class: 'err' }, history.error),
    history.runs.length
      ? h('ul', { class: 'runs', name: 'runs' }, items)
      : h('p', { class: 'muted', name: 'no-runs' }, 'Este chat aún no tiene tareas.'),
    history.total > history.runs.length && h('p', { class: 'muted small' }, `Se muestran las últimas ${history.runs.length} de ${history.total}.`)))
}

// Destino de una acción del historial (las del chat ya lo traen).
function target(a) {
  if (a.proposal) return a.proposal.path
  if (a.command) return a.command.command
  const e = a.effect
  if (e) return e.kind === 'move' ? `${e.path} → ${e.to}` : e.kind === 'http' ? `${e.method} ${e.url}` : e.kind === 'mcp' ? (e.resource ? `${e.server} ${e.resource}` : `${e.server}/${e.tool}`) : e.kind === 'connector' ? e.connector.name : e.path
  try {
    const args = JSON.parse(a.args)
    if (Array.isArray(args.files)) return args.files.map((f) => f?.path).filter(Boolean).join(', ')
    if (Array.isArray(args.paths)) return args.paths.join(', ')
    return String(args.path ?? args.pattern ?? args.query ?? args.id ?? args.action_id ?? args.output_id ?? [args.server, args.tool].filter(Boolean).join('/'))
  } catch {
    return ''
  }
}

// ---- Conectores MCP (TASK-023, ADR-0022; remotos TASK-035, ADR-0036) ----------
// Son del motor, no de un chat: se configuran una vez y la IA los ve desde
// cualquier chat. Los secretos y los tokens del inicio de sesión van al
// llavero del sistema y nunca vuelven aquí. El panel habla directo con el
// motor (no es lógica de una tarea).

let mcp = { servers: [], secretsSupported: true, error: '', loaded: false }
// null | {id?, kind: 'local'|'remote', name, command, args, env, transport,
// url, headers, secrets: [{name, value, saved, remove}]}
let mcpForm = null
let mcpFormError = ''
const mcpTests = new Map() // id → 'loading' | resultado de mcp.test
const mcpBusy = new Set()
const mcpConfirmRemove = new Set()
// Conectores cuyo inicio de sesión abrió este panel: al terminar, se prueban.
const mcpConnecting = new Set()
// Catálogo (TASK-036): abierto o no, entradas, y la que se está añadiendo.
let mcpCatalog = { open: false, entries: [], unavailable: [], error: '' }
const catalogBusy = new Set()

async function refreshMCP() {
  try {
    const r = await rpc('mcp.list', {})
    mcp = { servers: r.servers ?? [], secretsSupported: !!r.secrets_supported, error: '', loaded: true }
  } catch (err) {
    mcp = { ...mcp, error: 'No pude leer los conectores: ' + err.message, loaded: true }
  }
  renderMCP()
  // Un inicio de sesión que terminó: se prueba el conector.
  for (const s of mcp.servers) {
    if (!mcpConnecting.has(s.id) || s.auth_pending) continue
    mcpConnecting.delete(s.id)
    if (s.auth !== 'connected') continue
    mcpTests.set(s.id, 'loading')
    renderMCP()
    rpc('mcp.test', { id: s.id }).then((t) => mcpTests.set(s.id, t), (err) => mcpTests.set(s.id, { ok: false, error: err.message, tools: [] })).then(renderMCP)
  }
}

// Mientras una pestaña de inicio de sesión espera, se pregunta más seguido.
setInterval(() => showing === 'mcp' && !mcpForm && mcp.servers.some((s) => s.auth_pending) && refreshMCP(), 1_500)

const isRemote = (s) => s.transport === 'http' || s.transport === 'sse'

// La página de inicio de sesión que da el motor: https, o http en esta
// máquina (servidores de prueba o locales). Nada de javascript:, file:, etc.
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
  if (!url) throw new Error('El motor dio una página de inicio de sesión que no es segura; no la abrí.')
  mcpConnecting.add(s.id)
  mcpTests.delete(s.id)
  await chrome.tabs.create({ url, active: true })
}

// Nombres con forma de secreto (como los filtra el motor en los comandos).
const looksSecret = (name) => /TOKEN|SECRET|PASSWORD|PASSWD|PASSPHRASE|CREDENTIAL|API_?KEY|ACCESS_KEY|PRIVATE_KEY|_PAT$|_KEY$|_PASS$|_PWD$/i.test(name)

// Cabeceras con forma de secreto (claves de API, tokens, cookies).
const looksSecretHeader = (name) => /AUTHORIZATION|TOKEN|SECRET|PASSWORD|KEY|COOKIE|CREDENTIAL/i.test(name)

function blankForm(kind = 'remote') {
  return { kind, name: '', command: '', args: '', env: '', transport: 'http', url: '', headers: '', secrets: [], note: '' }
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
// remoto lleva url (o serverUrl), type (http, streamable-http o sse) y
// headers.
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

// Un conector del catálogo como formulario ya lleno (TASK-036).
function formFromCatalog(e) {
  const f = blankForm(e.kind)
  f.name = e.name
  f.note = `Del catálogo: ${e.title}, de ${e.publisher}.`
  if (e.kind === 'remote') {
    f.url = e.url
    f.transport = e.transport === 'sse' ? 'sse' : 'http'
    if (e.needs === 'token') f.secrets = [{ name: e.tokenHeader || 'Authorization', value: '', saved: false, remove: false }]
    if (e.needs === 'token' && e.tokenHint) f.note += ' ' + e.tokenHint
  } else {
    f.command = e.command
    f.args = (e.args ?? []).join('\n')
  }
  return f
}

// ¿Pide algo el conector antes de poder usarse? Un token a mano sí; el inicio
// de sesión y lo local sin datos, no (la tarjeta ofrece Conectar).
const catalogNeedsInput = (e) => e.needs === 'token'

async function addFromCatalog(e) {
  if (catalogBusy.has(e.name)) return
  const f = formFromCatalog(e)
  if (catalogNeedsInput(e)) {
    mcpForm = f
    mcpFormError = ''
    mcpCatalog.open = false
    renderMCP()
    return
  }
  catalogBusy.add(e.name)
  renderMCP()
  try {
    const saved = await saveMCP(f)
    mcpCatalog.open = false
    mcpCatalog.error = ''
    mcpTests.set(saved.id, 'loading')
    await refreshMCP()
    mcpTests.set(saved.id, await rpc('mcp.test', { id: saved.id }))
  } catch (err) {
    mcpCatalog.error = `No pude añadir ${e.title}: ${err.message}`
  }
  catalogBusy.delete(e.name)
  await refreshMCP()
}

async function openCatalog() {
  try {
    mcpCatalog = { open: true, ...(await AHCatalog.all(rpc)), error: '' }
  } catch (err) {
    mcpCatalog = { open: true, entries: [], unavailable: [], error: 'No pude leer el catálogo del motor: ' + err.message }
  }
  renderMCP()
}

const NEEDS_TEXT = {
  login: 'Inicias sesión con tu cuenta del servicio (no se instala nada).',
  none: 'No pide cuenta ni claves.',
  token: 'Pide una clave que tú pegas (se guarda en el llavero del sistema).',
  uv: 'Se ejecuta en tu equipo con el Python incluido.',
  node: 'Se ejecuta en tu equipo con el Node.js incluido.',
}

function catalogCard(e) {
  const have = mcp.servers.some((s) => s.name.toLowerCase() === e.name.toLowerCase())
  const busy = catalogBusy.has(e.name)
  const add = btn('catalog-add', busy ? 'Añadiendo…' : e.needs === 'login' ? 'Añadir y conectar' : 'Añadir', () => addFromCatalog(e), 'primary')
  if (busy) add.disabled = true
  return h('div', { class: 'card', name: 'catalog-entry', 'data-id': e.name, 'data-kind': e.kind, 'data-added': String(have) },
    h('h2', {}, e.title, h('span', { class: 'badge', name: 'catalog-kind' }, e.kind === 'remote' ? 'remoto' : 'en tu equipo')),
    h('p', { class: 'small' }, e.summary),
    h('p', { class: 'muted small' }, 'Publica: ' + e.publisher),
    h('p', { class: 'muted small' }, 'Datos que ve: ' + e.sees),
    h('p', { class: 'muted small' }, NEEDS_TEXT[e.needs] ?? ''),
    e.docs && safeAuthURL(e.docs) && h('p', { class: 'small' }, h('a', { href: safeAuthURL(e.docs), target: '_blank', rel: 'noopener noreferrer' }, 'Más información')),
    have ? h('p', { class: 'muted small', name: 'catalog-have' }, 'Ya está en tus conectores.') : h('div', { class: 'row' }, add))
}

// Un servicio muy pedido que aún no se puede conectar (TASK-057): se dice
// por qué en vez de callarlo.
function unavailableCard(u) {
  return h('div', { class: 'card', name: 'catalog-unavailable', 'data-id': u.name },
    h('h2', {}, u.title),
    h('p', { class: 'small' }, u.reason),
    h('p', { class: 'muted small' }, 'Publica: ' + u.publisher),
    u.docs && safeAuthURL(u.docs) && h('p', { class: 'small' }, h('a', { href: safeAuthURL(u.docs), target: '_blank', rel: 'noopener noreferrer' }, 'Más información')))
}

function catalogView() {
  const remotes = mcpCatalog.entries.filter((e) => e.kind === 'remote')
  const locals = mcpCatalog.entries.filter((e) => e.kind !== 'remote')
  return h('div', { name: 'mcp-catalog' },
    h('h2', {}, 'Catálogo de conectores'),
    h('p', { class: 'muted small' }, 'Ninguno está activado: tú eliges. Cada uso del conector se aprueba según el modo de permisos del chat, y el agente solo ve lo que el servicio le deja ver con tu cuenta.'),
    mcpCatalog.error && h('p', { class: 'err small', name: 'catalog-error' }, mcpCatalog.error),
    !!remotes.length && h('h3', {}, 'Remotos (inicias sesión en el servicio)'),
    remotes.map(catalogCard),
    !!locals.length && h('h3', {}, 'En tu equipo (se ejecutan aquí)'),
    locals.map(catalogCard),
    !!mcpCatalog.unavailable.length && h('h3', {}, 'Aún no disponibles'),
    !!mcpCatalog.unavailable.length && h('p', { class: 'muted small' }, 'Servicios que nos pidieron y todavía no se pueden conectar desde aquí.'),
    mcpCatalog.unavailable.map(unavailableCard),
    h('div', { class: 'row' }, btn('catalog-close', 'Volver', () => { mcpCatalog.open = false; renderMCP() }, 'link')))
}

async function saveMCP(f) {
  const lines = (t) => t.split('\n').map((l) => l.trim()).filter(Boolean)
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
  if (s.running) return [s.tools >= 0 ? `en marcha · ${plural(s.tools, 'herramienta', 'herramientas')}` : 'en marcha', 'ok']
  return ['listo (arranca cuando se use)', '']
}

function testBlock(t) {
  if (!t) return null
  if (t === 'loading') return h('p', { class: 'muted small', name: 'test-result' }, 'Probando… (la primera vez puede tardar si hay que descargar el conector)')
  if (!t.ok && t.auth_required) {
    return h('p', { class: 'small', name: 'test-result', 'data-ok': 'auth' }, 'Este conector pide iniciar sesión con tu cuenta del servicio: pulsa Conectar.')
  }
  if (!t.ok) {
    return h('div', { name: 'test-result', 'data-ok': 'no' },
      h('p', { class: 'err small' }, 'No funcionó: ' + t.error),
      t.stderr && h('details', {}, h('summary', {}, 'Lo que escribió el conector'), h('pre', { class: 'wrap' }, t.stderr)))
  }
  return h('div', { name: 'test-result', 'data-ok': 'yes' },
    h('p', { class: 'small' }, `Funciona${t.server_name ? ` (${t.server_name}${t.server_version ? ' ' + t.server_version : ''})` : ''}: ${plural(t.tools.length, 'herramienta', 'herramientas')}.`),
    !!t.tools.length && h('ul', { class: 'tools', name: 'tools' }, t.tools.map((x) => h('li', { title: x.description || null }, x.name + (x.read_only ? ' · solo consulta' : '')))))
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
      mcpTests.set(s.id, { ok: false, error: err.message, tools: [] })
    }
    mcpBusy.delete(s.id)
    await refreshMCP()
  }, c)
  const busy = mcpBusy.has(s.id)
  const confirming = mcpConfirmRemove.has(s.id)
  const remote = isRemote(s)
  const needsLogin = remote && s.enabled && (s.auth === 'required' || s.auth === 'expired')
  const authBlock = remote && s.enabled && h('div', { name: 'mcp-auth' },
    s.auth === 'connected' && h('p', { class: 'muted small' }, `Sesión iniciada${s.auth_server ? ' en ' + s.auth_server : ''}. El agente usa el conector con tu cuenta.`),
    s.auth === 'expired' && h('p', { class: 'small caution' }, 'La sesión venció o se quitó el acceso desde el servicio. Inicia sesión otra vez para seguir usándolo.'),
    s.auth_pending && h('p', { class: 'small', name: 'mcp-auth-pending' }, 'Se abrió una pestaña para iniciar sesión. Cuando termines allí, vuelve aquí.'),
    s.auth_error && !s.auth_pending && h('p', { class: 'err small', name: 'mcp-auth-error' }, 'No se conectó: ' + s.auth_error))
  const card = h('div', { class: 'card', name: 'mcp-server', 'data-id': s.id, 'data-name': s.name, 'data-enabled': String(s.enabled),
    'data-transport': s.transport || 'stdio', 'data-auth': s.auth || '', 'data-auth-pending': String(!!s.auth_pending) },
    h('h2', {}, s.name, h('span', { class: 'badge ' + cls, name: 'mcp-state' }, state)),
    h('p', { class: 'muted small path' }, remote ? s.url : [s.command, ...(s.args ?? [])].join(' ')),
    !!s.secret_names?.length && h('p', { class: 'muted small' }, (remote ? 'Cabeceras secretas en el llavero: ' : 'Secretos en el llavero: ') + s.secret_names.join(', ')),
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
const formParams = (s) => isRemote(s)
  ? { id: s.id, name: s.name, transport: s.transport, url: s.url, headers: s.headers, command: '' }
  : { id: s.id, name: s.name, command: s.command, args: s.args, env: s.env }

function formCard() {
  const f = mcpForm
  const field = (name, label, el) => h('label', { class: 'field' }, h('span', {}, label), el)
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
  const paste = h('textarea', { name: 'mcp-paste', rows: 3, placeholder: '{"mcpServers": {"nombre": {"url": "https://…/mcp"}}}  o  {"mcpServers": {"nombre": {"command": "npx", "args": [...]}}}' })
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
      mcpFormError = err.message
      renderMCP()
    }
  }, 'primary')
  const kindBtn = (kind, text) => btn(`mcp-kind-${kind}`, text, () => { f.kind = kind; renderMCP() }, 'link' + (f.kind === kind ? ' on' : ''))
  const kinds = h('div', { class: 'row', name: 'mcp-kind' }, kindBtn('remote', 'Remoto (por URL)'), kindBtn('local', 'En tu equipo (comando)'))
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
    f.note && h('p', { class: 'small', name: 'mcp-form-note' }, f.note),
    !f.id && kinds,
    field('mcp-name', 'Nombre (así lo llama el agente)', input('mcp-name', f.name, { placeholder: 'p. ej. github' })),
    remote && field('mcp-url', 'URL del servidor (de la documentación del servicio)', input('mcp-url', f.url, { placeholder: 'https://mcp.ejemplo.com/mcp', type: 'url' })),
    remote && h('p', { class: 'muted small' }, 'Si el servicio pide iniciar sesión, después de añadirlo pulsa Conectar: se abre su página en una pestaña y entras con tu cuenta.'),
    remote && field('mcp-headers', 'Cabeceras, una por línea (Nombre: valor; casi nunca hacen falta)', area('mcp-headers', f.headers, '')),
    !remote && field('mcp-command', 'Comando', input('mcp-command', f.command, { placeholder: 'p. ej. npx' })),
    !remote && field('mcp-args', 'Argumentos, uno por línea', area('mcp-args', f.args, '-y\n@modelcontextprotocol/server-filesystem\n/Users/tu/Documentos')),
    !remote && field('mcp-env', 'Variables, una por línea (NOMBRE=valor)', area('mcp-env', f.env, '')),
    h('div', { class: 'field' }, h('span', {}, remote ? 'Cabeceras secretas (claves de API): se guardan en el llavero del sistema' : 'Secretos (claves, tokens): se guardan en el llavero del sistema'), ...secretRows,
      btn('mcp-secret-add', remote ? '+ Añadir una cabecera secreta' : '+ Añadir un secreto', () => { f.secrets.push({ name: '', value: '', saved: false, remove: false }); renderMCP() }, 'link')),
    !mcp.secretsSupported && h('p', { class: 'small caution' }, 'Este sistema aún no tiene llavero compatible: no se pueden guardar secretos.'),
    mcpFormError && h('p', { class: 'err small', name: 'mcp-form-error' }, mcpFormError),
    h('div', { class: 'row grow' }, saveBtn, btn('mcp-cancel', 'Cancelar', () => { mcpForm = null; mcpFormError = ''; renderMCP() })))
}

function renderMCP() {
  if (showing !== 'mcp') return
  const box = $('#view-mcp')
  // No redibujar el formulario mientras se escribe en él.
  const focused = document.activeElement
  const typing = mcpForm && box.contains(focused) && focused.closest('[name=mcp-form]') && /INPUT|TEXTAREA/.test(focused.tagName)
  if (typing) return
  box.replaceChildren(...kids(
    h('p', { class: 'muted small' }, 'Los conectores (servidores MCP) dan al agente acceso a otros servicios y aplicaciones. Los remotos son servicios en internet a los que te conectas con tu cuenta; los locales se ejecutan en tu equipo. Valen para todos tus chats: el agente los descubre cuando los necesita, y cada uso se aprueba según el modo de permisos del chat.'),
    mcp.error && h('p', { class: 'err small' }, mcp.error),
    mcp.loaded && !mcp.servers.length && !mcpForm && h('p', { class: 'muted', name: 'mcp-empty' }, 'Aún no hay conectores.'),
    mcpCatalog.open && !mcpForm ? null : mcp.servers.map(serverCard),
    mcpForm ? formCard()
      : mcpCatalog.open ? catalogView()
      : h('div', { class: 'row' },
        btn('mcp-catalog-open', 'Catálogo de conectores', openCatalog, 'primary'),
        btn('mcp-add', '+ Añadir uno a mano', () => { mcpForm = blankForm(); mcpFormError = ''; renderMCP() }))))
}

setInterval(() => showing === 'mcp' && !mcpForm && !mcpCatalog.open && refreshMCP(), 5_000)

// ---- Ajustes de todos los chats (Ayuda, ADR-0043) ------------------------------
// El modo de permisos por defecto (el de los chats sin modo propio) e
// importar un chat. "Sin preguntar" pide confirmar el aviso, como en un chat.

let lastGlobalKey = ''
let confirmingGlobalNoAsk = false
let globalError = ''

function renderGlobalSettings() {
  const key = JSON.stringify([globalMode.mode, globalMode.error, confirmingGlobalNoAsk, globalError])
  if (key === lastGlobalKey) return
  lastGlobalKey = key
  const again = () => {
    lastGlobalKey = ''
    renderGlobalSettings()
  }
  const set = async (mode) => {
    try {
      globalMode = { mode: (await rpc('settings.update', { permission_mode: mode })).permission_mode, at: Date.now(), error: '' }
      globalError = ''
      confirmingGlobalNoAsk = false
      lastPermKey = ''
      if (view) render()
    } catch (err) {
      globalError = 'No pude cambiar el modo: ' + err.message
    }
    again()
  }
  const shown = confirmingGlobalNoAsk ? 'no_ask' : globalMode.mode
  const radios = Object.entries(PERM_TEXT).map(([m, [title]]) => {
    const input = h('input', { type: 'radio', name: 'default-permission-mode', value: m, checked: shown === m })
    input.addEventListener('change', (e) => {
      if (!e.isTrusted) return
      globalError = ''
      confirmingGlobalNoAsk = m === 'no_ask'
      if (confirmingGlobalNoAsk) return again()
      set(m)
    })
    return h('label', { class: 'check', 'data-default-perm': m }, input, h('span', {}, h('b', {}, title)))
  })
  $('#global-settings').replaceChildren(...kids(
    h('p', { class: 'small' }, 'Modo de permisos de los chats que no eligen otro:'),
    ...radios,
    confirmingGlobalNoAsk && h('div', { class: 'card', name: 'default-no-ask-confirm' },
      h('p', { class: 'small' }, PERM_RISK),
      h('div', { class: 'row grow' },
        btn('confirm-default-no-ask', 'Entiendo el riesgo, activarlo', () => set('no_ask'), 'primary'),
        btn('cancel-default-no-ask', 'Cancelar', () => { confirmingGlobalNoAsk = false; again() }))),
    (globalError || globalMode.error) && h('p', { class: 'err small', name: 'global-error' }, globalError || globalMode.error),
    h('div', { class: 'row' }, btn('import-chat', 'Importar un chat…', () => { startImport(); setView('chat') }, 'link'))))
}

// ---- Dibujo -------------------------------------------------------------------

function render() {
  const v = view
  if (!v) return
  const [text, cls] = PAGE_TEXT[v.page.state] ?? [v.page.state, '']
  const badge = $('#page-badge')
  badge.textContent = v.page.label && v.page.state === 'ready' ? `${v.page.label} listo` : text
  badge.className = 'badge ' + cls
  Object.assign(body.dataset, { page: v.page.state, variant: v.page.variant, phase: v.active?.phase ?? 'idle', chatId: v.chatId })
  if (v.active) Object.assign(body.dataset, { runState: v.active.state, runId: v.active.runId })
  else {
    delete body.dataset.runState
    delete body.dataset.runId
  }
  if (v.error) setOffline(v.error)
  else if (body.dataset.connected === 'yes') setOffline('')
  renderChatHead()
  renderExport()
  renderChat()
  renderStatus()
  renderSend()
  renderPermissions()
  renderComposer()
  renderAttachments()
  renderChatFiles()
  renderRules()
  renderGlobalSettings()
  if (history.chatId !== v.chatId) refreshHistory()
  else renderHistory()
}

$('#chat-import').append(importBox)
setInterval(() => showing === 'history' && refreshHistory(), 5_000)
setView('chat')
connect()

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
const { t, tn } = AHI18n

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

const PAGE_TEXT = () => ({
  ready: [t('page_ready'), 'ok'],
  streaming: [t('page_streaming'), ''],
  logged_out: [t('page_logged_out'), 'bad'],
  limit: [t('page_limit'), 'bad'],
  error: [t('page_error'), 'bad'],
  too_long: [t('page_too_long'), 'bad'],
  not_ready: [t('page_not_ready'), 'bad'],
  ui_unrecognized: [t('page_ui_unrecognized'), 'bad'],
})
const PROVIDER_LABEL = { chatgpt: 'ChatGPT', gemini: 'Gemini', deepseek: 'DeepSeek' }
const providerLabel = (id) => {
  const [kind, name] = String(id).split(':')
  return kind === 'assisted' ? PROVIDER_LABEL[name] ?? name : id
}
const RUN_STATE = () => ({
  created: t('run_created'), running: t('run_running'), awaiting_approval: t('run_awaiting_approval'),
  awaiting_reply: t('run_awaiting_reply'), paused: t('run_paused'), indeterminate: t('run_indeterminate'),
  completed: t('run_completed'), cancelled: t('run_cancelled'), failed: t('run_failed'),
})
const when = (ms) => AHI18n.date(ms)
const short = (s, n) => (s.length > n ? s.slice(0, n) + '…' : s)
// "Etiqueta: " (en francés lleva espacio antes de los dos puntos).
const colon = (label) => t('label_colon', { label })
// Un aviso visible no pasa de 30 palabras (TASK-063, DESIGN.md 5): lo demás
// va plegado detrás de "Ver detalle".
const moreDetail = (...lines) => h('details', { class: 'more', name: 'more' },
  h('summary', {}, t('status_detail')), ...lines.filter(Boolean).map((x) => typeof x === 'string' ? h('p', { class: 'small' }, x) : x))
const baseName = (path) => String(path ?? '').split(/[\\/]/).filter(Boolean).pop() ?? path

// Una acción en una línea: herramienta, destino y resultado.
function actionLine(a) {
  let result
  if (a.state === 'awaiting_approval') result = t('act_awaiting')
  else if (a.state === 'approved') result = t('act_approved')
  else if (a.state === 'started') result = t('act_started')
  else if (a.state !== 'done') result = RUN_STATE()[a.state] ?? a.state
  // Aprobada junto con otra del paso que falló antes (TASK-053): no se hizo.
  else if (a.status === 'error' && a.error?.startsWith('Not run: ')) result = t('act_not_run')
  else if (a.tool === 'apply_patch') result = { ok: a.auto_approved ? t('act_patch_auto') : t('act_patch_ok'), denied: t('act_denied'), error: t('act_failed') }[a.status] ?? a.status
  else if (a.tool === 'run_command') result = commandResult(a)
  else if (a.effect) result = { ok: a.auto_approved ? t('act_effect_auto') : t('act_effect_ok'), denied: t('act_denied'), error: t('act_failed') }[a.status] ?? a.status
  else result = { ok: t('act_done'), denied: t('act_not_allowed'), error: t('act_failed') }[a.status] ?? a.status
  const stats = a.proposal ? ` (+${a.proposal.added} −${a.proposal.removed})` : ''
  const why = a.status === 'denied' && a.reason ? ' ' + t('act_reason', { reason: short(a.reason, 120) }) : ''
  return `${a.tool}${a.target ? ' ' + a.target : ''}${stats}: ${result}${why}`
}

function commandResult(a) {
  if (a.status === 'denied') return t('act_denied')
  if (a.status !== 'ok') return t('act_failed')
  const c = a.command
  // Un permiso del usuario (regla de confianza, TASK-053) lo aprobó.
  const ran = c?.rule ? t('cmd_ran_rule', { rule: short(c.rule, 60) + (c.rule_match === 'prefix' ? ' …' : '') })
    : a.auto_approved ? t('cmd_ran_auto') : t('cmd_ran')
  if (c?.timed_out) return t('cmd_timed_out')
  // En segundo plano (TASK-054): el resultado dice si ya terminó.
  if (c?.background) return c.exit_code != null ? t('cmd_bg_exited', { ran, code: String(c.exit_code) }) : t('cmd_bg', { ran })
  return c?.exit_code != null && c.exit_code !== 0 ? t('cmd_exited', { ran, code: String(c.exit_code) }) : ran
}

// ---- Pasos en lenguaje llano (TASK-064) -------------------------------------
// Cada acción se cuenta en una frase ("Leyó 3 archivos", "Quiere crear
// informe.docx"); la herramienta, sus argumentos y el resultado técnico
// quedan plegados en el paso. Con "Mostrar detalle técnico" (Ajustes →
// Vista) los pasos se ven como antes. Una herramienta sin entrada en la
// tabla muestra su nombre.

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
const STEP_TEXT = () => ({
  list_dir: (a) => listPath(a) ? [t('step_list_dir', { path: a.target }), t('do_list_dir', { path: a.target })] : [t('step_list_root'), t('do_list_root')],
  find_files: (a) => [t('step_find', { pattern: a.query || a.target }), t('do_find', { pattern: a.query || a.target })],
  read_file: (a) => [t('step_read_single', { name: baseName(a.target) }), t('do_read_single', { name: baseName(a.target) })],
  read_files: (a) => readCount(a) === 1
    ? [t('step_read_single', { name: baseName(a.target) }), t('do_read_single', { name: baseName(a.target) })]
    : [t('step_read_n', { count: readCount(a) }), t('do_read_n', { count: readCount(a) })],
  search_files: (a) => [t('step_search', { query: a.query || a.target }), t('do_search', { query: a.query || a.target })],
  apply_patch: (a) => {
    const p = a.proposal
    const n = p?.files?.length || a.count
    if (n > 1) return [t('step_change_n', { count: n }), t('do_change_n', { count: n })]
    const name = baseName(p?.path ?? a.target)
    return p?.create ? [t('step_create', { name }), t('do_create', { name })] : [t('step_change', { name }), t('do_change', { name })]
  },
  delete_path: (a) => [t('step_delete', { name: baseName(a.effect?.path ?? a.target) }), t('do_delete', { name: baseName(a.effect?.path ?? a.target) })],
  move_path: (a) => {
    const name = baseName(a.effect?.path ?? a.target)
    const to = a.effect?.to ?? ''
    return [t('step_move', { name, to }), t('do_move', { name, to })]
  },
  run_command: (a) => [commandStep(a), t('do_cmd')],
  process_read: () => [t('step_proc_read'), t('do_proc_read')],
  process_stop: () => [t('step_proc_stop'), t('do_proc_stop')],
  http_request: (a) => {
    const site = siteOf(a.effect?.url ?? a.target)
    if (a.effect?.save_as) {
      const name = baseName(a.effect.save_as)
      return [t('step_http_save', { name, site }), t('do_http_save', { name, site })]
    }
    return [t('step_http', { site }), t('do_http', { site })]
  },
  mcp_list: () => [t('step_mcp_list'), t('do_mcp_list')],
  mcp_call: (a) => [t('step_mcp_call', { server: serverOf(a) }), t('do_mcp_call', { server: serverOf(a) })],
  mcp_read: (a) => [t('step_mcp_read', { server: serverOf(a) }), t('do_mcp_read', { server: serverOf(a) })],
  mcp_search: (a) => [t('step_mcp_search', { query: a.query || a.target }), t('do_mcp_search', { query: a.query || a.target })],
  mcp_propose: (a) => {
    const name = a.effect?.connector?.title || a.effect?.connector?.name || a.target
    return [t('step_mcp_propose', { name }), t('do_mcp_propose', { name })]
  },
  chat_history: () => [t('step_history'), t('do_history')],
  project_history: () => [t('step_history'), t('do_history')],
  read_more: () => [t('step_read_more'), t('do_read_more')],
  read_output: () => [t('step_read_more'), t('do_read_more')],
  read_command_output: () => [t('step_read_more'), t('do_read_more')],
  help: () => [t('step_help'), t('do_help')],
})

// Cómo terminó un comando, en palabras.
function commandStep(a) {
  const c = a.command
  if (c?.background) return c.exit_code != null ? t('step_cmd_bg_exit', { code: String(c.exit_code) }) : t('step_cmd_bg')
  if (c?.timed_out) return t('step_cmd_timeout')
  if (c?.exit_code != null && c.exit_code !== 0) return t('step_cmd_code', { code: String(c.exit_code) })
  return t('step_cmd_ok')
}

// La frase de una acción según su estado.
function plainStep(a) {
  const f = STEP_TEXT()[a.tool]
  const [done, what] = f ? f(a) : [t('step_tool', { tool: a.tool }), t('do_tool', { tool: a.tool })]
  if (a.state === 'awaiting_approval') return t('step_wants', { what })
  if (a.state === 'approved') return t('step_approved', { what })
  if (a.state === 'started') return t('step_doing', { what })
  if (a.state !== 'done') return t('step_unsure', { what })
  if (a.status === 'error' && a.error?.startsWith('Not run: ')) return t('step_not_run', { what })
  if (a.status === 'denied') {
    const why = a.reason ? ' ' + t('act_reason', { reason: short(a.reason, 120) }) : ''
    return t('step_rejected', { what }) + why
  }
  if (a.status === 'error') return t('step_failed', { what })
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

// Archivos que un comando dice que va a escribir (TASK-064): tras ">", "-o",
// "--output", o en un .save("…")/open("…", "w") de un script en línea.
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
    return kids(h('p', { name: 'what' }, t('ask_s_cmd', { dir: c.shown_dir && c.shown_dir !== '.' ? c.shown_dir : baseName(c.dir) })),
      outs.length && h('p', { class: 'small', name: 'will-create' }, t('ask_s_cmd_out', { names: outs.join(', ') })))
  }
  if (e) {
    const text = { delete: () => t('ask_s_delete', { name: baseName(e.path) }), move: () => t('ask_s_move', { name: baseName(e.path), to: e.to }),
      http: () => e.save_as ? t('ask_s_http_save', { name: baseName(e.save_as), site: siteOf(e.url) }) : t('ask_s_http', { site: siteOf(e.url) }), mcp: () => t('ask_s_mcp', { server: e.server }) }[e.kind]
    return text ? h('p', { name: 'what' }, text()) : null
  }
  if (!p) return null
  if (p.files?.length) return h('p', { name: 'what' }, t('ask_s_files', { count: p.files.length }))
  if (p.create) return h('p', { name: 'what' }, t('ask_s_create', { name: baseName(p.path), lines: t('count_lines', { count: p.added }) }))
  return h('p', { name: 'what' }, t('ask_s_change', { name: baseName(p.path), added: t('count_lines_added', { count: p.added }), removed: t('count_lines_removed', { count: p.removed }) }))
}

// ---- Conexión con la pestaña ------------------------------------------------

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

// ---- Línea de estado (docs/DESIGN.md, 2.4) ------------------------------------
// Una sola línea bajo las vistas con el estado de mayor prioridad y "Ver
// detalle", que despliega todos con su texto completo. Cada parte del panel
// deja su estado en statusItems[clave] (o null) y llama a renderStatusLine.
// Prioridad: orden de STATUS_ORDER.

const STATUS_ORDER = ['offline', 'version', 'send-rejected', 'no-ask-warning', 'auto-warning', 'page-state']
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
  const key = JSON.stringify([items.map(([k, x]) => [k, x.tone, x.short, x.detail.map((n) => n.textContent).join('\n')]), AHI18n.lang])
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
    h('span', { class: 'status-more' }, (items.length > 1 ? t('status_more', { n: items.length - 1 }) + ' · ' : '') + t('status_detail')))
  summary.addEventListener('click', (e) => e.isTrusted && (statusLineOpen = !el.open))
  el.replaceChildren(summary, h('div', { class: 'status-detail' },
    items.map(([k, x]) => h('div', { class: 'status-item', name: k, 'data-tone': x.tone }, ...x.detail))))
  el.open = statusLineOpen
}

function connect() {
  if (!tabId) {
    body.dataset.connected = 'no-tab'
    setOffline(t('offline_no_tab'))
    for (const el of document.querySelectorAll('nav, section#chat-head, footer, #turn')) el.classList.add('hidden')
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
      cb(t('tab_lost'))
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
      setOffline(closed ? t('tab_closed') : t('tab_waiting'))
    }, 1500)
    setTimeout(connect, 700)
  })
}

// Orden al script de contenido. Devuelve el error (texto) o null.
function cmd(name, args = {}) {
  if (!port) return Promise.resolve(t('tab_not_connected'))
  const id = ++nextCmd
  return new Promise((resolve) => {
    acks.set(id, resolve)
    try {
      port.postMessage({ type: 'cmd', id, name, ...args })
    } catch {
      acks.delete(id)
      resolve(t('tab_not_connected'))
    }
  })
}

async function rpc(method, params) {
  const r = await chrome.runtime.sendMessage({ type: 'rpc', method, params })
  if (!r) throw new Error('no answer from the extension')
  if (r.error) throw Object.assign(new Error(r.error.message), { code: r.error.code, reason: r.error.reason, params: r.error.params })
  return r.result
}

// Un error del motor, para la persona: por su motivo si el panel lo conoce
// (ADR-0048); si no, el mensaje del motor (en inglés).
function errText(err) {
  const p = err?.params ?? {}
  switch (err?.reason) {
    case 'import_too_large': return t('err_import_too_large', p)
    case 'import_too_large_content': return t('err_import_too_large_content')
    case 'import_empty': return t('err_import_empty')
    case 'import_newer': return t('err_import_newer')
    case 'import_damaged': return t('err_import_damaged')
    case 'import_not_chat': return t('err_import_not_chat')
    case 'import_memory_too_long': return t('err_import_memory_too_long', p)
    case 'open_not_in_task': return t('err_open_not_in_task')
    case 'open_missing': return t('err_open_missing')
    case 'open_link': return t('err_open_link')
    case 'open_failed': return t('err_open_failed')
  }
  if (err?.reason?.startsWith('attach_')) return attachErrorText(err.reason.slice(7), p)
  return err?.message ?? String(err)
}

// Un archivo que no se puede adjuntar (chats.check_files y runs.start).
function attachErrorText(code, p) {
  switch (code) {
    case 'bad_path': return t('attach_err_bad_path')
    case 'no_folder': return t('attach_err_no_folder', p)
    case 'gone': return t('attach_err_gone', p)
    case 'unreadable': return t('attach_err_unreadable', p)
    case 'symlink': return t('attach_err_symlink', p)
    case 'is_dir': return t('attach_err_is_dir', p)
    case 'not_regular': return t('attach_err_not_regular', p)
    case 'private': return t('attach_err_private', p)
    case 'bad_name': return t('attach_err_bad_name', p)
  }
  return null
}

// ---- Chat: nombre, recientes y ajustes (TASK-070, ADR-0043) ------------------

let chatError = ''
let renaming = false
let showRecent = false
const memoryBox = h('details', { class: 'memory', name: 'memory' }, h('summary', {}), h('div', { name: 'memory-sections' }))

// Memoria por secciones (TASK-058): cada una con la fecha de su último
// cambio. Una sección sin fecha propia no cambió desde que la memoria se
// guarda por secciones: vale la del último cambio de la memoria.
const MEMORY_SECTION = () => ({ Other: t('mem_notes'), Goal: t('mem_goal'), State: t('mem_state'), Decisions: t('mem_decisions'), 'Next steps': t('mem_next') })
let memoryShown = null
function renderMemory(c) {
  const secs = c?.memory_sections?.length ? c.memory_sections : (c?.memory?.trim() ? [{ name: 'Other', text: c.memory }] : [])
  const key = JSON.stringify([secs, c?.memory_updated_at])
  if (key === memoryShown) return
  memoryShown = key
  memoryBox.querySelector('summary').textContent = secs.length ? t('mem_title') : t('mem_title_empty')
  const box = memoryBox.querySelector('[name=memory-sections]')
  if (!secs.length) {
    box.replaceChildren(h('p', { class: 'muted small' }, t('mem_empty')))
    return
  }
  box.replaceChildren(...secs.map((x) => {
    const at = x.updated_at || c.memory_updated_at
    return h('section', { class: 'memory-section', name: 'memory-section', 'data-section': x.name },
      h('div', { class: 'row memory-head' },
        h('strong', {}, MEMORY_SECTION()[x.name] ?? x.name),
        at && h('span', { class: 'muted small', name: 'memory-updated' }, t('mem_changed', { when: when(at) }))),
      h('pre', { name: 'memory-text' }, x.text))
  }))
}
let lastHeadKey = ''

async function runCmd(name, args, onError) {
  const err = await cmd(name, args)
  onError(err ?? '')
  return !err
}

// La carpeta en una línea, para gente común: "su carpeta, Agent Helper/…".
function folderText(c) {
  if (!c) return t('folder_new')
  if (c.workdir_is_home) return t('folder_home', { path: c.workdir })
  if (!c.workdir) return t('folder_planned', { path: c.workdir_planned })
  return c.workdir
}

// Carpeta abreviada para la cabecera: las dos últimas partes de la ruta
// (nunca la ruta entera; esa está en el detalle y en el title).
function shortFolder(c) {
  if (!c) return t('folder_short_new')
  if (c.workdir_is_home) return '~'
  const path = c.workdir || c.workdir_planned || ''
  return path.split(/[\\/]/).filter(Boolean).slice(-2).join('/') || path
}

// Cabecera de una línea (docs/DESIGN.md, 2.2): un control con el nombre del
// chat y su carpeta que abre el detalle (nombre, carpeta, memoria,
// exportar) por encima de la conversación, y dos botones de icono: chats
// recientes y chat nuevo.
const chatDetail = h('details', { id: 'chat-settings', class: 'chat-settings' })
chatDetail.addEventListener('toggle', () => {
  if (chatDetail.open && showRecent) {
    showRecent = false
    lastHeadKey = ''
    render()
  }
})
function closeOverlays() {
  let changed = false
  if (chatDetail.open) chatDetail.open = false
  if (showRecent) {
    showRecent = false
    changed = true
  }
  if (renaming) {
    renaming = false
    changed = true
  }
  if (changed) {
    lastHeadKey = ''
    render()
  }
}
document.addEventListener('keydown', (e) => e.isTrusted && e.key === 'Escape' && closeOverlays())
document.addEventListener('click', (e) => {
  if (!e.isTrusted || !e.target.isConnected) return
  if (e.target.closest('#chat-head')) return
  if (chatDetail.open || showRecent) closeOverlays()
})

function iconBtn(name, label, icon, fn, cls) {
  const b = btn(name, '', fn, 'icon' + (cls ? ' ' + cls : ''))
  b.setAttribute('aria-label', label)
  b.title = label
  b.append(AHIcons.icon(icon))
  return b
}

function renderChatHead() {
  const v = view
  const c = v.chat
  const key = JSON.stringify([v.chatId, c && [c.title, c.workdir, c.workdir_is_home, c.workdir_planned, c.workdir_own], v.recent, v.locked, v.picking, v.typePath, renaming, showRecent, chatError, AHI18n.lang])
  if (key === lastHeadKey) return renderMemory(c)
  lastHeadKey = key
  const setErr = (e) => {
    chatError = e
    lastHeadKey = ''
    render()
  }
  const box = $('#chat-head')
  const kept = new Map()
  for (const e of box.querySelectorAll('input[name]:not([type=checkbox])')) if (e.value) kept.set(e.name, e.value)

  let nameRow
  if (renaming && c) {
    const input = h('input', { name: 'chat-title-input', value: c.title, maxlength: '200', 'aria-label': t('chat_rename') })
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
      if (e.key === 'Escape') {
        e.stopPropagation()
        renaming = false
        lastHeadKey = ''
        render()
      }
    })
    setTimeout(() => input.focus(), 0)
    nameRow = h('div', { class: 'row title-edit' }, h('div', {}, input), btn('save-title', t('btn_save'), save, 'primary'),
      btn('cancel-title', t('btn_cancel'), () => { renaming = false; lastHeadKey = ''; render() }, 'link'))
  } else if (c) {
    nameRow = h('div', { class: 'row' }, btn('rename-chat', t('chat_rename'), () => { renaming = true; lastHeadKey = ''; render() }, 'link'))
  }

  const folder = h('div', { class: 'folder', name: 'folder' },
    h('h3', {}, t('folder_label')),
    h('span', { class: 'path', name: 'workdir', title: c?.workdir || c?.workdir_planned || '' }, folderText(c)),
    h('span', { class: 'row' },
      btn('pick', v.picking ? t('folder_picking') : t('folder_pick'), async (e) => {
        // Desactivado hasta que el diálogo se cierre (el ack llega entonces).
        e.target.disabled = true
        e.target.textContent = t('folder_picking')
        await runCmd('pickFolder', {}, setErr)
        lastHeadKey = ''
        render()
      }),
      btn('type-path', v.typePath ? t('btn_hide') : t('folder_type'), () => runCmd('typePath', { value: !v.typePath }, setErr), 'link'),
      c && !c.workdir_own && btn('own-folder', t('folder_own'), () => runCmd('ownFolder', {}, setErr), 'link')))
  if (v.picking || v.locked) folder.querySelector('[name=pick]').disabled = true
  let pathRow = null
  if (v.typePath) {
    const path = h('input', { name: 'path', placeholder: t('folder_path_placeholder'), 'aria-label': t('folder_path_placeholder') })
    pathRow = h('div', { class: 'row' }, h('div', { style: 'flex:1' }, path),
      btn('set-path', t('btn_use'), () => runCmd('setFolder', { path: path.value }, setErr)))
  }
  const err = chatError && h('p', { class: 'err small', name: 'chat-error' }, chatError)
  const folderShown = shortFolder(c)
  chatDetail.replaceChildren(...kids(
    h('summary', { name: 'chat-control', title: t('chat_settings') },
      h('span', { class: 'chat-title', name: 'chat-title', title: c?.title ?? '' }, c ? c.title : t('chat_new')),
      h('span', { class: 'folder-short', name: 'folder-short', title: c?.workdir || c?.workdir_planned || '' }, folderShown),
      AHIcons.icon('chevron')),
    h('div', { class: 'chat-settings-body', name: 'chat-detail' }, ...kids(nameRow, folder, pathRow,
      h('p', { class: 'muted small' }, t('folder_note')),
      c && memoryBox, c && exportBox, !showRecent && err))))
  if (err && !showRecent) chatDetail.open = true

  let pop = null
  if (showRecent) {
    const others = v.recent.filter((x) => !x.current)
    pop = h('div', { class: 'pop', name: 'recent-pop' }, h('h3', {}, t('recent_show')), others.length
      ? h('ul', { class: 'recent', name: 'recent' }, others.map((x) => h('li', { 'data-chat-id': x.id },
        h('button', { type: 'button', name: 'open-chat', class: 'recent-item', disabled: v.locked, title: v.locked ? t('recent_locked') : t('recent_open'),
          onclick: trusted(async () => {
            if (await runCmd('openChat', { chatId: x.id }, setErr)) {
              showRecent = false
              lastHeadKey = ''
              render()
            }
          }) },
        h('span', { class: 'recent-title' }, x.title),
        h('span', { class: 'muted small' }, [x.label, when(x.at), x.busy ? t('recent_busy') : ''].filter(Boolean).join(' · '))))))
      : h('p', { class: 'muted small', name: 'no-recent' }, t('recent_none')), err)
  }
  const recent = iconBtn('recent-toggle', showRecent ? t('recent_hide') : t('recent_show'), 'list', () => {
    showRecent = !showRecent
    if (showRecent) chatDetail.open = false
    lastHeadKey = ''
    render()
  })
  recent.setAttribute('aria-expanded', String(showRecent))
  const newChat = iconBtn('new-chat', t('chat_new'), 'plus', () => runCmd('newChat', {}, setErr))
  if (!c || v.locked) newChat.disabled = true
  box.replaceChildren(...kids(chatDetail, recent, newChat, pop))
  for (const e of box.querySelectorAll('input[name]')) if (kept.has(e.name)) e.value = kept.get(e.name)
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
  const run = btn('export-chat', exporting.phase === 'working' ? t('export_working') : t('export_btn'), () => exportChat(id), exporting.phase === 'done' ? 'link' : '')
  run.disabled = exporting.phase === 'working'
  exportBox.replaceChildren(...kids(
    h('h3', {}, t('export_title')),
    h('p', { class: 'muted small' }, t('export_desc')),
    h('p', { class: 'small caution' }, t('export_caution')),
    h('div', { class: 'row' }, run),
    exporting.phase === 'done' && h('p', { class: 'small', name: 'export-done' },
      t('export_done', { file: exporting.file, size: bytes(exporting.size), tasks: t('count_tasks', { count: exporting.runs }) }) +
      (exporting.skipped ? ' ' + t('export_skipped', { count: exporting.skipped }) : '')),
    exporting.phase === 'error' && h('p', { class: 'err small', name: 'export-error' }, t('export_failed', { error: errText(exporting.err) }))))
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
    exporting = { phase: 'done', file: ex.file_name, size: ex.size, runs: ex.runs, skipped: ex.skipped }
  } catch (err) {
    exporting = { phase: 'error', err }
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
    if (file.size > 64 * 1024 * 1024) throw new Error(t('import_too_big'))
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
    importing = { phase: 'preview', preview: p, transferId: res.transfer_id, folder: '', name: taken.has(p.name) ? t('import_copy_name', { name: p.name }) : p.name }
  } catch (err) {
    importing = { phase: 'choose', error: errText(err) }
  }
  renderImport()
}

function renderImport() {
  const im = importing
  importBox.dataset.phase = im?.phase ?? 'idle'
  if (!im) return importBox.replaceChildren()
  const cancel = btn('cancel-import', t('btn_cancel'), () => { importing = null; renderImport() }, 'link')
  const err = im.error && h('p', { class: 'err small', name: 'import-error' }, im.error)
  if (im.phase === 'choose' || im.phase === 'reading') {
    const file = h('input', { type: 'file', name: 'import-file', accept: '.zip,application/zip', disabled: im.phase === 'reading' })
    file.addEventListener('change', () => readImport(file.files?.[0]))
    return importBox.replaceChildren(h('div', { class: 'card' },
      h('h2', {}, t('import_title')),
      h('p', { class: 'muted small' }, t('import_choose')),
      file, im.phase === 'reading' && h('p', { class: 'muted small' }, t('import_reading')), err, h('div', { class: 'row' }, cancel)))
  }
  const p = im.preview
  const name = h('input', { name: 'import-name', value: im.name })
  name.addEventListener('input', () => { im.name = name.value })
  const go = btn('do-import', im.phase === 'working' ? t('import_working') : t('import_btn'), () => doImport(), 'primary')
  go.disabled = im.phase === 'working'
  const pick = btn('import-pick', t('import_pick'), async (e) => {
    e.target.disabled = true
    e.target.textContent = t('folder_picking')
    try {
      const r = await rpc('host.pick_folder', { prompt: t('import_pick_prompt') })
      if (r.path) im.folder = r.path
      im.error = ''
    } catch (err) {
      im.error = err.code === 'unsupported' ? t('import_pick_unsupported') : t('pick_failed', { error: errText(err) })
    }
    renderImport()
  }, 'link')
  importBox.replaceChildren(h('div', { class: 'card', name: 'import-preview' },
    h('h2', {}, t('import_title')),
    h('p', { class: 'small', name: 'import-summary' }, [t('import_summary', { name: p.name, tasks: t('count_tasks', { count: p.runs }) }),
      p.chats > 1 && t('import_in_chats', { count: p.chats }),
      p.exported_at && t('import_exported', { when: when(p.exported_at) })].filter(Boolean).join(', ') + '.'),
    p.memory?.trim()
      ? h('details', { class: 'memory' }, h('summary', {}, t('import_memory')), h('pre', { name: 'import-memory' }, p.memory))
      : h('p', { class: 'muted small' }, t('import_no_memory')),
    h('p', { class: 'small caution' }, t('import_caution')),
    h('label', { class: 'muted small' }, t('import_name')), name,
    h('div', { class: 'folder' }, h('span', { class: 'muted small' }, t('folder_label')),
      h('span', { class: 'path', name: 'import-folder' }, im.folder || t('import_folder_new')), h('span', { class: 'row' }, pick,
        im.folder && btn('import-own', t('import_own'), () => { im.folder = ''; renderImport() }, 'link'))),
    h('p', { class: 'muted small' }, t('import_note')),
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
    im.error = t('import_failed', { error: errText(err) })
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

// Un tamaño legible, con los números del idioma elegido.
const decimal = (x) => new Intl.NumberFormat(AHI18n.locale, { minimumFractionDigits: 1, maximumFractionDigits: 1 }).format(x)
function bytes(n) {
  if (n < 1024) return t('count_bytes', { count: n })
  if (n < 1024 * 1024) return t('size_kb', { n: decimal(n / 1024) })
  return t('size_mb', { n: decimal(n / 1024 / 1024) })
}

// Lo que hay dentro de una carpeta que se borra o se mueve.
function folderContents(e) {
  if (e.entry_kind !== 'dir') return null
  if (!e.files && !e.dirs) return h('p', { class: 'muted small' }, t('folder_empty'))
  const list = e.entries.join('\n') + (e.more ? '\n' + t('entries_more', { count: e.more }) : '')
  return kids(
    h('p', { class: 'muted small' }, t('folder_contains', { files: t('count_files', { count: e.files }), dirs: t('count_folders', { count: e.dirs }), size: bytes(e.bytes) })),
    h('pre', { class: 'wrap', name: 'entries' }, list))
}

// Tarjeta de delete_path, move_path o http_request (ADR-0021): qué va a pasar
// exactamente, antes de aprobar.
function effectBody(e, a) {
  if (e.kind === 'delete') {
    return kids(
      h('p', { class: 'muted small' }, { dir: t('effect_delete_dir'), symlink: t('effect_delete_symlink'), other: t('effect_delete_special') }[e.entry_kind] ?? t('effect_delete_file')),
      h('pre', { class: 'wrap', name: 'target' }, e.path + (e.entry_kind === 'dir' ? '/' : '')),
      folderContents(e),
      e.entry_kind === 'file' && h('p', { class: 'muted small' }, bytes(e.bytes)),
      e.entry_kind === 'symlink' && h('p', { class: 'muted small' }, t('effect_symlink_note', { link: e.link })),
      h('p', { class: 'small caution', name: 'caution' }, t('effect_delete_caution')))
  }
  if (e.kind === 'move') {
    return kids(
      h('p', { class: 'muted small' }, { dir: t('effect_move_dir'), symlink: t('effect_move_symlink'), other: t('effect_move_special') }[e.entry_kind] ?? t('effect_move_file')),
      h('pre', { class: 'wrap', name: 'target' }, `${e.path}\n→ ${e.to}`),
      folderContents(e))
  }
  if (e.kind === 'connector') return connectorBody(a, e.connector)
  if (e.kind === 'mcp' && e.resource) {
    // Leer un recurso del conector (mcp_read, TASK-056).
    return kids(
      h('p', { class: 'muted small' }, t('effect_mcp_read', { server: e.server })),
      h('pre', { class: 'wrap', name: 'resource' }, e.resource + (e.resource_name ? `\n${e.resource_name}` : '') + (e.resource_mime_type ? ` (${e.resource_mime_type})` : '')),
      h('p', { class: 'small caution', name: 'caution' }, t('effect_mcp_read_caution')))
  }
  if (e.kind === 'mcp') {
    return kids(
      h('p', { class: 'muted small' }, t('effect_mcp', { server: e.server })),
      h('pre', { class: 'wrap', name: 'tool' }, e.tool + (e.tool_title ? ` (${e.tool_title})` : '')),
      e.tool_description && h('p', { class: 'muted small', name: 'tool-description' }, short(e.tool_description, 400)),
      h('p', { class: 'muted small' }, t('effect_mcp_args')),
      h('pre', { class: 'wrap', name: 'arguments' }, e.arguments || '{}'),
      e.arguments_truncated && h('p', { class: 'muted small' }, t('effect_mcp_args_cut')),
      e.read_only && h('p', { class: 'muted small', name: 'hint' }, t('effect_mcp_read_only')),
      e.destructive && h('p', { class: 'small caution', name: 'hint' }, t('effect_mcp_destructive')),
      h('p', { class: 'small caution', name: 'caution' }, t('effect_mcp_caution')))
  }
  return kids(
    h('p', { class: 'muted small' }, t('effect_http')),
    h('pre', { class: 'wrap', name: 'request' }, `${e.method} ${e.url}`),
    !!e.headers?.length && h('pre', { class: 'wrap', name: 'headers' }, e.headers.map((x) => `${x.name}: ${x.value}`).join('\n')),
    e.body && h('pre', { class: 'wrap', name: 'body' }, e.body),
    e.body_truncated && h('p', { class: 'muted small' }, t('effect_http_body_cut')),
    e.save_as && h('p', { class: 'muted small' }, t('effect_http_save')),
    e.save_as && h('pre', { class: 'wrap', name: 'save-as' }, e.save_as),
    e.save_replaces && h('p', { class: 'small caution', name: 'save-replaces' }, t('effect_http_save_replaces')),
    e.save_task && h('p', { class: 'muted small', name: 'save-task' }, t('effect_http_save_task')),
    h('p', { class: 'small caution', name: 'caution' }, t('effect_http_caution')))
}

const EFFECT_TITLE = () => ({ delete: t('effect_title_delete'), move: t('effect_title_move'), http: t('effect_title_http'), mcp: t('effect_title_mcp'), connector: t('effect_title_connector') })
const EFFECT_BADGE = () => ({ delete: t('effect_badge_delete'), move: t('effect_badge_move'), http: t('effect_badge_http'), mcp: 'MCP', connector: t('effect_badge_connector') })
const effectYes = (e) => ({
  delete: () => t('effect_yes_delete', { name: baseName(e.path) }),
  move: () => t('effect_yes_move', { name: baseName(e.path) }),
  http: () => e.save_as ? t('effect_yes_http_save', { name: baseName(e.save_as) }) : t('effect_yes_http'),
  mcp: () => e.resource ? t('effect_yes_mcp_read') : t('effect_yes_mcp'),
  connector: () => t('effect_yes_connector'),
})[e.kind]?.() ?? t('btn_continue')
const effectHeading = (e) => (e.kind === 'mcp' && e.resource ? t('effect_title_mcp_read') : EFFECT_TITLE()[e.kind]) + (e.kind === 'http' ? '' : e.kind === 'mcp' ? `: ${e.server}` : e.kind === 'connector' ? `: ${e.connector.title || e.connector.name}` : ' ' + e.path)

// ---- Conectores que propone la IA (TASK-055, ADR-0041) -----------------------
// La tarjeta dice qué servicio es, quién lo publica, si está revisado, qué
// datos ve y qué se ejecuta. Lo que pide el conector (claves) se escribe aquí
// y va directo al motor, que lo guarda en el llavero: ni la página del chat ni
// la IA lo ven. Al aprobar, el motor lo guarda, abre el inicio de sesión si
// el servicio lo pide (el panel abre la pestaña) y lo prueba.

const connectorValues = new Map() // actionId → {nombre: valor} (sobrevive al redibujo)
const authOpened = new Set() // acciones cuya página de inicio de sesión ya se abrió

const CONNECTOR_SOURCE = () => ({
  catalog: t('conn_src_catalog'),
  registry: t('conn_src_registry'),
  url: t('conn_src_url'),
  command: t('conn_src_command'),
})

const safeLink = (u) => (/^https:\/\//.test(u ?? '') ? u : null)

function connectorBody(a, c) {
  const values = connectorValues.get(a.id) ?? {}
  const line = (label, value, name) => value && h('p', { class: 'small', name }, h('b', {}, colon(label)), value)
  const link = (label, url, text) => {
    const u = safeLink(url)
    return u && h('p', { class: 'small' }, h('b', {}, colon(label)), h('a', { href: u, target: '_blank', rel: 'noopener noreferrer' }, text || u))
  }
  const run = c.kind === 'local' ? [c.command, ...(c.args ?? [])].map((x) => (/[\s"']/.test(x) ? JSON.stringify(x) : x)).join(' ') : ''
  const fields = (c.needs ?? []).map((n) => {
    const input = h('input', { name: 'need', 'data-name': n.name, type: n.secret ? 'password' : 'text', autocomplete: 'off', value: values[n.name] ?? '',
      placeholder: n.required ? t('conn_required') : t('conn_optional') })
    input.addEventListener('input', () => connectorValues.set(a.id, { ...(connectorValues.get(a.id) ?? {}), [n.name]: input.value }))
    return h('label', { class: 'need small' }, h('span', {}, n.header ? t('conn_header', { name: n.name }) : n.name), n.hint && h('span', { class: 'muted' }, ' · ' + n.hint), input)
  })
  return kids(
    h('p', { class: 'muted small' }, t('conn_intro')),
    c.purpose && h('p', { class: 'small', name: 'purpose' }, h('b', {}, colon(t('conn_purpose'))), c.purpose),
    line(t('conn_service'), c.title || c.name, 'service'),
    line(t('conn_publisher'), c.publisher, 'publisher'),
    h('p', { class: 'small', name: 'reviewed', 'data-reviewed': String(!!c.reviewed) }, h('b', {}, colon(t('conn_reviewed'))), CONNECTOR_SOURCE()[c.source] ?? t('conn_src_no')),
    c.summary && h('p', { class: 'muted small', name: 'summary' }, short(c.summary, 300)),
    line(t('conn_sees'), c.sees || (c.kind === 'local' ? t('conn_sees_local') : t('conn_sees_remote')), 'sees'),
    c.kind === 'remote'
      ? kids(h('p', { class: 'muted small' }, t('conn_url')), h('pre', { class: 'wrap', name: 'url' }, c.url),
        c.login && h('p', { class: 'small', name: 'login' }, t('conn_login')))
      : kids(h('p', { class: 'muted small' }, t('conn_runs_here')), h('pre', { class: 'wrap', name: 'command' }, run),
        c.package && link(t('conn_package'), c.package_url, c.package),
        c.env && Object.keys(c.env).length > 0 && h('pre', { class: 'wrap', name: 'env' }, Object.entries(c.env).map(([k, v]) => `${k}=${v}`).join('\n'))),
    link(t('more_info'), c.docs),
    fields.length > 0 && kids(h('p', { class: 'small' }, t('conn_keyring')), h('div', { class: 'needs', name: 'needs' }, fields)),
    h('p', { class: 'small caution', name: 'caution' }, c.kind === 'local'
      ? t('conn_caution_local')
      : c.reviewed ? t('conn_caution_reviewed') : t('conn_caution_unreviewed')))
}

// Aprobar un conector: con los valores escritos, directo al motor (no pasa
// por la página del chat).
async function approveConnector(run, a) {
  const c = a.effect.connector
  const values = {}
  for (const [k, v] of Object.entries(connectorValues.get(a.id) ?? {})) if (v.trim()) values[k] = v
  const missing = (c.needs ?? []).filter((n) => n.required && !values[n.name]).map((n) => n.name)
  if (missing.length) return t('conn_missing', { names: missing.join(', ') })
  try {
    await rpc('runs.approve_connector', { run_id: run.id, action_id: a.id, values })
    connectorValues.delete(a.id)
    return null
  } catch (err) {
    return t('conn_approve_failed', { error: errText(err) })
  }
}

// Un conector aprobado que se está conectando: si el servicio pide iniciar
// sesión, el panel abre su página una vez y ofrece abrirla otra vez.
// Progreso de una llamada a un conector que tarda (TASK-056): lo que dice el
// servidor y, si sabe el total, una barra.
function progressLine(a) {
  const p = a.progress
  const who = a.effect?.server ? `${a.effect.server}${a.effect.tool ? ' · ' + a.effect.tool : ''}` : a.tool
  const count = p.total > 0 ? t('progress_of', { n: p.progress, total: p.total }) : AHI18n.num(p.progress)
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
    h('h2', {}, t('connecting', { name: c.title || c.name })),
    url
      ? kids(
        h('p', { class: 'small', name: 'signin' }, t('connecting_signin', { server: c.auth_server || t('the_service') })),
        h('div', { class: 'row' }, btn('open-signin', t('connecting_reopen'), () => chrome.tabs.create({ url, active: true }), 'link')))
      : h('p', { class: 'muted small' }, t('connecting_testing')))
}

// Motivos de rechazo en edición, por acción (TASK-051): sobreviven a que el
// panel vuelva a dibujar la tarjeta.
const rejecting = new Map()

// Lo que muestra una acción que espera aprobación: título, insignia y
// cuerpo. Lo usan la tarjeta de una acción y la del paso entero.
function approvalParts(a) {
  const parts = approvalPartsRaw(a)
  // Primero qué va a pasar, en una frase (TASK-064); después el cambio o el comando.
  return { ...parts, body: kids(approvalWhat(a), parts.body) }
}

function approvalPartsRaw(a) {
  const p = a.proposal
  const c = a.command
  const e = a.effect
  if (e) return { kind: e.kind, title: effectHeading(e), badge: EFFECT_BADGE()[e.kind], yes: effectYes(e), body: effectBody(e, a) }
  if (c) {
    return {
      kind: 'command', title: t('cmd_title'), badge: t('cmd_badge'), yes: t('cmd_yes'),
      body: kids(
        h('p', { class: 'muted small' }, t('cmd_intro')),
        h('pre', { class: 'wrap', name: 'folder' }, c.dir),
        h('pre', { class: 'wrap', name: 'command' }, c.command),
        c.background && h('p', { class: 'small', name: 'background' }, t('cmd_background')),
        h('p', { class: 'small caution', name: 'caution' }, t('cmd_caution'))),
    }
  }
  const stats = `+${p.added} −${p.removed}`
  if (p.files?.length) {
    // Parche de varios archivos (TASK-053): una revisión, todo o nada.
    return {
      kind: 'patch', title: t('patch_files_title', { count: p.files.length }), badge: stats, yes: t('patch_yes_all', { n: p.files.length }),
      body: kids(
        h('p', { class: 'muted small' }, t('patch_files_intro')),
        p.files.map((f, i) => h('details', { class: 'file', name: 'file', 'data-path': f.path, open: i === 0 },
          h('summary', {}, (f.create ? t('patch_create', { path: f.path }) : t('patch_change', { path: f.path })) + ` (+${f.added} −${f.removed})`),
          h('pre', { name: 'diff' }, diffLines(f.diff)),
          f.diff_truncated && h('p', { class: 'muted small' }, t('patch_cut'))))),
    }
  }
  return {
    kind: 'patch', title: p.create ? t('patch_create', { path: p.path }) : t('patch_change', { path: p.path }), badge: stats, yes: p.create ? t('patch_yes_create', { name: baseName(p.path) }) : t('patch_yes_change', { name: baseName(p.path) }),
    body: kids(
      h('p', { class: 'muted small' }, t('patch_intro')),
      h('pre', { name: 'diff' }, diffLines(p.diff)),
      p.diff_truncated && h('p', { class: 'muted small' }, t('patch_cut'))),
  }
}

// Permitir un comando sin volver a preguntar (TASK-053): el comando exacto o
// su programa y subcomando, en esa carpeta, hasta terminar la tarea o
// siempre en el chat. El motor arma la regla a partir del comando.
const TRUST_WHY = () => ({
  sudo: t('trust_why_sudo'),
  shell: t('trust_why_shell'),
  redirect: t('trust_why_redirect'),
  guard: t('trust_why_guard'),
})
const trustChoice = new Map() // actionId → opción elegida (sobrevive al redibujo)

function trustPicker(a, c) {
  if (!c.trust_exact) {
    return c.trust_why ? h('p', { class: 'muted small', name: 'trust-why' }, t('trust_cannot', { why: TRUST_WHY()[c.trust_why] ?? c.trust_why })) : null
  }
  const opts = [
    ['', t('trust_ask')],
    ['exact:run', t('trust_exact_run')],
    ['exact:chat', t('trust_exact_chat')],
  ]
  if (c.trust_prefix) {
    opts.push(['prefix:run', t('trust_prefix_run', { prefix: c.trust_prefix })],
      ['prefix:chat', t('trust_prefix_chat', { prefix: c.trust_prefix })])
  }
  const sel = h('select', { name: 'trust' }, opts.map(([v, label]) => h('option', { value: v, selected: (trustChoice.get(a.id) ?? '') === v }, label)))
  sel.addEventListener('change', () => trustChoice.set(a.id, sel.value))
  return h('div', { class: 'trust' }, sel,
    h('p', { class: 'muted small' }, t('trust_note')))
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
    status.textContent = yes ? (c ? t('status_running') : a.effect?.kind === 'connector' ? t('status_connecting') : a.effect ? t('status_doing') : t('status_applying')) : t('status_rejecting')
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
  const reason = h('input', { name: 'reason', maxlength: '500', placeholder: t('reject_reason'), value: draft ?? '' })
  reason.addEventListener('input', () => rejecting.set(a.id, reason.value))
  reason.addEventListener('keydown', (ev) => {
    if (ev.key === 'Enter' && ev.isTrusted) {
      ev.preventDefault()
      decide(false)()
    }
  })
  const reasonRow = h('div', { class: draft == null ? 'row hidden' : 'row', name: 'reason-row' }, reason)
  const deny = btn('deny', draft == null ? t('btn_reject') : t('btn_reject_confirm'), () => {
    if (!rejecting.has(a.id)) {
      rejecting.set(a.id, '')
      reasonRow.classList.remove('hidden')
      deny.textContent = t('btn_reject_confirm')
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
    status.textContent = t('status_approving')
    const err = await cmd('decideAll', { runId: run.id, actionIds: acts.map((a) => a.id) })
    if (err) {
      status.textContent = err
      for (const b of card.querySelectorAll('button')) b.disabled = false
    }
  }
  const card = h('div', { class: 'card', name: 'batch', 'data-count': acts.length },
    h('h2', {}, t('batch_title', { count: acts.length })),
    h('p', { class: 'muted small' }, t('batch_note')),
    h('ol', { class: 'batch', name: 'batch-items' }, acts.map((a) => {
      const x = approvalParts(a)
      return h('li', { 'data-action-id': a.id, 'data-kind': x.kind },
        h('details', {}, h('summary', {}, `${x.title} · ${x.badge}`), x.body))
    })),
    h('div', { class: 'row grow' },
      btn('approve-all', t('batch_approve_all', { n: acts.length }), approveAll, 'primary'),
      btn('review-each', t('batch_review'), () => {
        reviewing.add(run.id)
        lastTurnKey = ''
        renderTurn()
      })),
    status)
  return card
}

function guardNotice(sources) {
  return h('div', { class: 'warn', name: 'guard' },
    h('p', { class: 'small' }, h('b', {}, t('guard_title')), ' · ',
      ...tn('guard_text',
        { sources: h('span', { name: 'guard-sources' }, sources.join(', ')) })),
    moreDetail(t('guard_text_detail')))
}

// Una acción que quedó a medias (el motor se cortó mientras corría): el
// usuario dice si llegó a hacerse. El motor no la repite sola.
const EFFECT_ASK = () => ({ delete: t('ask_delete'), move: t('ask_move'), http: t('ask_http'), mcp: t('ask_mcp'), connector: t('ask_connector') })

function resolveCard(run, a) {
  const c = a.command
  const p = a.proposal
  const e = a.effect
  const status = h('p', { class: 'muted small', name: 'status' })
  const answer = (yes) => async () => {
    for (const b of card.querySelectorAll('button')) b.disabled = true
    status.textContent = t('status_saving')
    const err = await cmd('resolve', { runId: run.id, actionId: a.id, applied: yes })
    if (err) {
      status.textContent = err
      for (const b of card.querySelectorAll('button')) b.disabled = false
    }
  }
  const card = h('div', { class: 'card', name: 'resolve', 'data-action-id': a.id },
    h('h2', {}, c ? t('ask_command') : e ? EFFECT_ASK()[e.kind] : t('ask_patch')),
    h('p', { class: 'muted small' }, t('resolve_note')),
    c ? kids(h('p', { class: 'muted small' }, t('resolve_folder')), h('pre', { class: 'wrap', name: 'folder' }, c.dir), h('pre', { class: 'wrap', name: 'command' }, c.command))
      : h('pre', { class: 'wrap', name: 'target' }, p ? (p.create ? t('patch_create', { path: p.path }) : t('patch_change', { path: p.path })) : e ? `${EFFECT_TITLE()[e.kind]} ${a.target}` : `${a.tool} ${a.target}`),
    h('p', { class: 'small' }, c ? t('resolve_check_command')
      : e?.kind === 'http' ? t('resolve_check_http') : e?.kind === 'mcp' ? t('resolve_check_mcp', { server: e.server })
        : e ? t('resolve_check_effect') : t('resolve_check_patch')),
    h('div', { class: 'row grow' }, btn('resolved-yes', t('resolve_yes'), answer(true), 'primary'), btn('resolved-no', t('resolve_no'), answer(false))),
    h('p', { class: 'muted small' }, t('resolve_unsure')),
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
  return h('div', { class: 'card', name: 'memory-proposal', 'data-run-id': run.id },
    h('h2', {}, t('memprop_title')),
    h('p', { class: 'muted small', name: 'proposal-reason' }, run.memory_proposal_reason === 'decisions'
      ? t('memprop_decisions')
      : t('memprop_changed')),
    h('pre', { name: 'proposal' }, run.memory_proposal),
    h('div', { class: 'row grow' }, btn('accept-memory', t('memprop_use'), act('acceptMemory'), 'primary'), btn('dismiss-memory', t('memprop_dismiss'), act('dismissMemory'))),
    status)
}

// Motivo de un traspaso a una conversación nueva (TASK-022, ADR-0023).
const HANDOFF_WHY = () => ({
  budget: t('handoff_why_budget'),
  provider: t('handoff_why_provider'),
  user: t('handoff_why_user'),
})
const handoffLine = (x) =>
  h('li', { class: 'handoff', name: 'handoff', 'data-step': x.step, 'data-reason': x.reason, 'data-notes': x.notes_bytes > 0 ? 'yes' : 'no', 'data-provider': x.provider ?? '' },
    x.reason === 'switch'
      // Otro sitio (TASK-040).
      ? (x.provider
        ? (x.from_provider
          ? t('handoff_switch_from', { site: providerLabel(x.provider), from: providerLabel(x.from_provider) })
          : t('handoff_switch', { site: providerLabel(x.provider) }))
        : t('handoff_new'))
      : x.notes_bytes > 0
        ? t('handoff_notes', { why: HANDOFF_WHY()[x.reason] ?? x.reason })
        : t('handoff_reason', { why: HANDOFF_WHY()[x.reason] ?? x.reason }))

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
      h('span', {}, t('step_n', { n: i + 1 })),
      h('ul', {}, acts.map(stepItem)))]),
    ...handoffs.map((x) => [x.step + 0.5, handoffLine(x)]),
  ].sort((a, b) => a[0] - b[0]).map((x) => x[1])
  // Plegada salvo que la persona la abra: en curso, el resumen dice qué
  // pasa ahora (TASK-064). Con el detalle técnico, abierta en curso como antes.
  const open = openSteps.has(run.id) ? openSteps.get(run.id) : isActive && techDetail
  const last = run.actions.at(-1)
  const head = isActive && last && !techDetail ? plainStep(last)
    : steps.length ? t('steps_summary', { steps: t('count_steps', { count: steps.length }), actions: t('count_actions', { count: run.actions.length }) })
      : t('steps_title')
  const d = h('details', { class: 'steps', name: 'steps', open },
    h('summary', { name: 'steps-summary' }, head + (run.step_count > 0 ? ' · ' + t('steps_messages', { count: run.step_count }) : '')),
    items.length ? h('ol', {}, items) : h('p', { class: 'muted small' }, t('steps_none')))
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
  renderTurn()
  const key = JSON.stringify([v.chatId, v.conversation, v.runs, v.active && [v.active.runId, v.active.phase, v.active.message, v.active.canCancel], undoVersion, filesVersion, techDetail, AHI18n.lang, !v.runs.length && folderKindOf(v)])
  if (key === lastChatKey) return
  lastChatKey = key
  const box = $('#chat')
  const scroller = $('#view-chat')
  const atBottom = scroller.scrollTop + scroller.clientHeight >= scroller.scrollHeight - 40
  if (!v.runs.length) {
    // Ejemplos según lo que hay en la carpeta del chat (TASK-061); no en una
    // conversación que la persona ya empezó a mano (ADR-0044).
    const kind = v.conversation ? null : folderKindOf(v)
    box.replaceChildren(...kids(h('p', { class: 'empty', name: 'empty' },
      v.conversation ? t('chat_empty_conversation')
        : v.chat?.runs === 0 && v.chatId ? t('chat_empty_new')
        : t('chat_empty')),
    kind && h('div', { class: 'examples', name: 'examples', 'data-kind': kind },
      h('p', { class: 'muted small' }, t('examples_title')),
      ...EXAMPLES()[kind].map((text) => btn('example', text, () => {
        message.value = text
        message.focus()
      })))))
    return
  }
  // "Archivos de esta tarea" solo en las últimas tareas: cada una pide su
  // lista al motor (TASK-064).
  const recent = new Set(v.runs.slice(-5).map((r) => r.id))
  box.replaceChildren(...v.runs.map((r) => {
    const isActive = v.active?.runId === r.id
    let end = null
    if (r.final_text) end = h('div', { class: 'bubble final md', name: 'final' }, renderMarkdown(r.final_text))
    // La persona siguió escribiendo en el chat a mano (ADR-0044).
    else if (r.state === 'cancelled' && r.reason === 'user_took_over')
      end = h('p', { class: 'state', name: 'end', 'data-reason': r.reason }, t('run_took_over'))
    else if (r.state === 'cancelled') end = h('p', { class: 'state', name: 'end' }, t('run_cancelled_msg'))
    else if (r.state === 'failed') end = h('p', { class: 'state bad', name: 'end' }, r.reason ? t('run_failed_reason', { reason: r.reason }) : t('run_failed_msg'))
    // data-messages: respuestas del chat que usó la tarea (TASK-040).
    return h('div', { class: 'cycle', 'data-run-id': r.id, 'data-state': r.state, 'data-messages': r.step_count },
      h('div', { class: 'bubble user', name: 'goal' }, r.goal,
        r.attachments?.length ? h('div', { class: 'chips', name: 'goal-attachments' }, r.attachments.map((a) => h('span', { class: 'chip', title: a }, a.split('/').pop()))) : null),
      stepsBlock(r, isActive),
      isActive && r.actions.filter((a) => a.state === 'started' && a.effect?.connector?.phase).map(connectingCard),
      isActive && r.actions.filter((a) => a.state === 'started' && a.progress).map(progressLine),
      processesCard(r),
      isActive && liveLine(v.active),
      end,
      r.memory_saved && h('p', { class: 'state', name: 'memory-saved' }, t('memory_saved')),
      !isActive && recent.has(r.id) && filesBlock(r),
      !isActive && undoBlock(r))
  }))
  if (atBottom) scroller.scrollTop = scroller.scrollHeight
}

// Línea "trabajando" de la tarea en curso, con "Cancelar la tarea" (está
// también cuando no hay nada pendiente; docs/DESIGN.md, 2.5).
function liveLine(a) {
  const cancel = a.canCancel && btn('cancel', t('btn_cancel_task'), async (e) => {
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
// Todo lo que espera una decisión de la persona, en un solo lugar sobre el
// cuadro de texto: aviso de datos del sitio (#turn-notice), aprobaciones,
// "¿Se ejecutó?" y memoria propuesta (#approvals), y el envío al chat y
// seguir en otra conversación (#status, renderStatus).

let lastTurnKey = ''
function renderTurn() {
  const v = view
  const r = v.runs.find((x) => x.id === v.active?.runId)
  const waiting = r ? r.actions.filter((a) => a.state === 'awaiting_approval' && (a.proposal || a.command || a.effect)) : []
  const unknown = r ? r.actions.filter((a) => a.state === 'indeterminate') : []
  const proposals = v.runs.filter((x) => x.memory_proposal)
  const key = JSON.stringify([r?.id, waiting, unknown, proposals.map((x) => [x.id, x.memory_proposal, x.memory_proposal_reason]), r && reviewing.has(r.id), techDetail, AHI18n.lang])
  if (key !== lastTurnKey) {
    lastTurnKey = key
    $('#approvals').replaceChildren(...kids(
      r && approvals(r, waiting),
      r && unknown.map((a) => resolveCard(r, a)),
      proposals.map((x) => memoryCard(x))))
  }
  turnHead()
}

// Cabecera de la cola y si se ve: solo con algo que decidir.
function turnHead() {
  if (showing !== 'chat') return $('#turn').classList.add('hidden')
  const n = $('#approvals').children.length + $('#turn-notice').children.length + ($('#status').querySelector('[name=turn-card]') ? 1 : 0)
  const any = n > 0 || !!$('#status [name=run-error], #status [name=turn-row]') || !!$('#status [name=cmd-error]')?.textContent
  $('#turn').classList.toggle('hidden', !any)
  $('[name=turn-head]').textContent = n > 1 ? t('turn_title_n', { n }) : n === 1 ? t('turn_title') : ''
}

// ---- Procesos en segundo plano (TASK-054) -------------------------------------
// Los que la IA dejó en marcha con run_command: comando, desde cuándo y
// "Detener". El panel habla directo con el motor, como al deshacer.

const stopping = new Map() // processId → error ('' mientras se detiene)
const clock = (ms) => AHI18n.time(ms)

function processesCard(r) {
  // Una tarea terminada ya no tiene procesos: el motor los mata al terminar
  // (aunque la última consulta aún los diera en marcha).
  if (['completed', 'failed', 'cancelled'].includes(r.state)) return null
  const live = (r.processes ?? []).filter((p) => p.running)
  if (!live.length) return null
  return h('div', { class: 'card procs', name: 'processes' },
    h('h2', {}, t('procs_title')),
    h('ul', {}, live.map((p) => {
      const err = stopping.get(p.id)
      return h('li', { 'data-process-id': p.id },
        h('pre', { class: 'wrap', name: 'process-command' }, p.command),
        h('div', { class: 'row' },
          h('span', { class: 'muted small grow' }, t('procs_since', { time: clock(p.started_at) }) + (p.shown_dir && p.shown_dir !== '.' ? t('procs_in', { dir: p.shown_dir }) : '')),
          btn('stop-process', err === '' ? t('procs_stopping') : t('btn_stop'), () => stopProcess(r.id, p.id))),
        err && h('p', { class: 'small bad', name: 'stop-error' }, err))
    })),
    h('p', { class: 'muted small' }, t('procs_note')))
}

async function stopProcess(runId, processId) {
  if (stopping.get(processId) === '') return
  stopping.set(processId, '')
  lastChatKey = ''
  renderChat()
  try {
    await rpc('runs.stop_process', { run_id: runId, process_id: processId })
  } catch (err) {
    stopping.set(processId, t('procs_stop_failed', { error: errText(err) }))
    lastChatKey = ''
    renderChat()
  }
}

// ---- Archivos de esta tarea (TASK-064) -----------------------------------------
// Al terminar, lo que la tarea creó o cambió, con "Abrir" y "Mostrar en la
// carpeta". El motor dice qué archivos son (runs.files) y el host solo abre
// esos (host.open_path), tras un clic real en el panel.

const taskFiles = new Map() // runId → {phase: 'loading'|'done'|'error', files, partial, error}
const openErrors = new Map() // ruta → error al abrir
let filesVersion = 0
const filesChanged = () => {
  filesVersion++
  lastChatKey = ''
  renderChat()
}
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
    openErrors.set(f.abs, err.code === 'unsupported' ? t('err_open_unsupported') : errText(err))
  }
  filesChanged()
}

const FILE_OP = () => ({ created: t('file_op_created'), changed: t('file_op_changed'), moved: t('file_op_moved'), command: t('file_op_command') })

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
    return h('div', { class: 'card files', name: 'task-files' }, h('h2', {}, t('task_files_title')),
      h('p', { class: 'err small', name: 'files-error' }, t('files_failed', { error: st.error })),
      h('div', { class: 'row' }, btn('files-retry', t('btn_retry'), () => { taskFiles.delete(r.id); filesChanged() }, 'link')))
  }
  const shown = st.files.filter((f) => f.op !== 'deleted')
  if (!shown.length) return null
  return h('div', { class: 'card files', name: 'task-files', 'data-run-id': r.id },
    h('h2', {}, t('task_files_title')),
    h('ul', { name: 'files-list' }, shown.map((f) => {
      const name = baseName(f.path)
      const dir = f.path.includes('/') ? f.path.slice(0, f.path.lastIndexOf('/')) : ''
      const err = openErrors.get(f.abs)
      return h('li', { name: 'task-file', 'data-path': f.abs, 'data-op': f.op },
        h('p', {}, h('b', { name: 'file-name' }, name), ' ', h('span', { class: 'muted small' }, FILE_OP()[f.op] ?? f.op)),
        dir && h('p', { class: 'muted small', name: 'file-dir' }, t('file_in', { dir })),
        f.exists
          ? h('div', { class: 'row' },
            btn('open-file', t('file_open', { name }), () => openTaskFile(r.id, f, false), 'link'),
            btn('reveal-file', t('file_reveal'), () => openTaskFile(r.id, f, true), 'link'))
          : h('p', { class: 'muted small', name: 'file-gone' }, t('file_gone')),
        err && h('p', { class: 'err small', name: 'open-error' }, err))
    })),
    st.partial && h('p', { class: 'muted small', name: 'files-partial' }, t('files_partial')))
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
  const dir = it.kind === 'dir'
  switch (it.op) {
    case 'patch': return t('undo_patch', { path: it.path })
    case 'create': return t('undo_create', { path: it.path })
    case 'delete': return dir ? t('undo_delete_dir', { path: it.path }) : t('undo_delete', { path: it.path })
    case 'move': return dir ? t('undo_move_dir', { to: it.to, path: it.path }) : t('undo_move', { to: it.to, path: it.path })
  }
  return it.path
}
const UNDO_REASON = () => ({
  changed: t('undo_r_changed'),
  missing: t('undo_r_missing'),
  occupied: t('undo_r_occupied'),
  no_copy: t('undo_r_no_copy'),
  too_large: t('undo_r_too_large'),
  special: t('undo_r_special'),
})
function undoNote(it) {
  const why = UNDO_REASON()[it.reason] ?? it.reason
  if (it.state === 'conflict') return why
  if (it.state === 'lost') return it.in_trash ? t('undo_lost_trash', { why }) : t('undo_lost', { why })
  if (it.state === 'done') return t('undo_done')
  if (it.state === 'failed') return t('undo_failed', { error: it.error })
  if (it.state === 'skipped') return t('undo_skipped')
  return ''
}

function undoBlock(r) {
  if (!['completed', 'failed', 'cancelled'].includes(r.state)) return null
  if (r.undone_at) {
    const u = r.undo
    const detail = u ? ' (' + t('undo_reverted', { count: u.undone }) + (u.lost ? ', ' + t('undo_no_copy', { n: u.lost }) : '') + ')' : ''
    return h('p', { class: 'state', name: 'undone' }, t('undo_undone', { detail }))
  }
  if (!changedFiles(r)) return null
  const st = undoState.get(r.id)
  const load = async () => {
    setUndo(r.id, { phase: 'loading' })
    try {
      setUndo(r.id, { phase: 'preview', preview: await rpc('runs.undo_preview', { run_id: r.id }) })
    } catch (err) {
      setUndo(r.id, { phase: 'error', error: t('undo_review_failed', { error: errText(err) }) })
    }
  }
  if (!st) return h('div', { class: 'row' }, btn('undo', t('undo_btn'), load, 'link'))
  if (st.phase === 'loading') return h('p', { class: 'muted small', name: 'undo-loading' }, t('undo_loading'))
  if (st.phase === 'error' && !st.preview) {
    return h('div', { class: 'card', name: 'undo-card' }, h('p', { class: 'err small', name: 'undo-error' }, st.error),
      h('div', { class: 'row grow' }, btn('undo-retry', t('btn_retry'), load), btn('undo-close', t('btn_close'), () => setUndo(r.id, null))))
  }
  const pre = st.preview
  const items = st.result?.items ?? pre.items
  const go = (force) => async () => {
    setUndo(r.id, { ...st, phase: 'working', error: '' })
    try {
      const res = await rpc('runs.undo', { run_id: r.id, force })
      // Si quedó completo, la vista del chat ya trae undone_at.
      setUndo(r.id, res.complete ? null : { phase: 'error', preview: pre, result: res, error: t('undo_partial') })
    } catch (err) {
      if (err.code === 'conflict') {
        try {
          return setUndo(r.id, { phase: 'preview', preview: await rpc('runs.undo_preview', { run_id: r.id }), error: t('undo_changed_meanwhile') })
        } catch {}
      }
      setUndo(r.id, { ...st, phase: 'error', error: errText(err) })
    }
  }
  const blocked = { running: t('undo_blocked_running'), undone: t('undo_blocked_undone'), nothing: t('undo_blocked_nothing') }[pre.blocked]
  const working = st.phase === 'working'
  return h('div', { class: 'card', name: 'undo-card', 'data-conflicts': pre.conflicts },
    h('h2', {}, t('undo_btn')),
    !!items.length && h('ul', { class: 'small', name: 'undo-items' }, items.map((it) =>
      h('li', { 'data-op': it.op, 'data-state': it.state, class: it.state === 'conflict' || it.state === 'failed' ? 'caution' : it.state === 'lost' || it.state === 'done' ? 'muted' : '' },
        undoText(it), undoNote(it) && ` — ${undoNote(it)}`))),
    blocked && h('p', { class: 'muted small', name: 'undo-blocked' }, blocked),
    pre.commands > 0 && h('p', { class: 'small caution', name: 'undo-commands' },
      t('undo_commands', { count: pre.commands })),
    pre.external > 0 && h('p', { class: 'small caution', name: 'undo-external' },
      t('undo_external', { what: t('count_external', { count: pre.external }) })),
    pre.can_undo && pre.conflicts > 0 && h('p', { class: 'small caution', name: 'undo-conflicts' },
      t('undo_conflicts', { count: pre.conflicts })),
    st.error && h('p', { class: 'err small', name: 'undo-error' }, st.error),
    !working && h('div', { class: 'row grow' },
      pre.can_undo && !st.result && (pre.conflicts > 0
        ? btn('undo-force', t('undo_force'), go(true), 'primary')
        : btn('undo-confirm', t('undo_confirm'), go(false), 'primary')),
      st.result && btn('undo-retry', t('undo_recheck'), load),
      btn('undo-close', t('btn_close'), () => setUndo(r.id, null))),
    working && h('p', { class: 'muted small', name: 'undo-working' }, t('undo_working')))
}

// ---- Estado y compositor ------------------------------------------------------

let lastStatusKey = ''
let pendingOpen = false // el usuario abrió el texto del mensaje
const secondsLeft = (at) => String(Math.max(1, Math.ceil((at - Date.now()) / 1000)))

function renderStatus() {
  const a = view.active
  const key = JSON.stringify(a && [a.runId, a.phase, a.step, a.error, a.canInsert, a.canResume, a.canApproveSend, a.canStop, a.canContinue, a.sendAt, a.pendingChars, a.pending.length, a.newConversation, a.notesRequest, a.canNewConversation, a.switchTo, AHI18n.lang])
  if (key === lastStatusKey) return
  lastStatusKey = key
  const box = $('#status')
  if (!a) return box.replaceChildren()
  const report = (e) => {
    if (e) box.querySelector('[name=cmd-error]').textContent = e
    turnHead()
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
        ? t('pending_notes', { step: a.step + 1, chars: a.pendingChars })
        : a.newConversation ? t('pending_new_conv', { step: a.step + 1, chars: a.pendingChars })
          : t('pending', { step: a.step + 1, chars: a.pendingChars })),
      h('pre', { name: 'pending-text' }, a.pending + (a.pendingChars > a.pending.length ? '\n…' : '')))
    pending.querySelector('summary').addEventListener('click', (e) => e.isTrusted && (pendingOpen = !pending.open))
  }
  const primary = kids(
    a.canApproveSend && once('approve-send', t('btn_send_chat', { site: view.send?.label || t('the_ai') }), 'approveSend', { runId: a.runId, step: a.step }, 'primary'),
    a.canContinue && once('continue-send', t('btn_continue'), 'continueSend', {}, 'primary'),
    a.canInsert && btn('insert', t('btn_insert'), async () => report(await cmd('insert')), 'primary'),
    a.canResume && btn('resume', t('btn_retry'), async () => report(await cmd('resume')), 'primary'))
  const secondary = kids(
    a.canStop && once('stop-send', t('btn_stop'), 'stopSend', {}),
    a.canNewConversation && once('new-conversation', t('btn_new_conv'), 'newConversation', { runId: a.runId }))
  const buttons = [...primary, ...secondary]
  // Seguir la tarea en otro chat (TASK-040): abre una pestaña de ese sitio.
  const sw = a.switchTo?.length > 0 && h('div', { class: 'row', name: 'switch-sites' },
    h('span', { class: 'muted small' }, a.phase === 'limit' ? t('switch_limit') : t('switch_or')),
    ...a.switchTo.map((x) => {
      const b = once('switch-site', t('switch_to', { site: x.label }), 'switchSite', { runId: a.runId, site: x.site })
      b.dataset.site = x.site
      return b
    }))
  // Solo es "te toca" si hay algo que decidir; un botón secundario suelto
  // (Detener, Seguir en una conversación nueva) va como fila simple.
  const decide = pending || primary.length || sw || a.phase === 'countdown' || a.phase === 'send_stopped'
  const content = kids(
    pending,
    a.phase === 'countdown' && h('p', { class: 'small', name: 'countdown-row' }, ...tn('countdown', { s: h('b', { name: 'countdown' }, secondsLeft(a.sendAt)) })),
    a.phase === 'send_stopped' && h('p', { class: 'small', name: 'stopped' }, t('send_stopped')),
    buttons.length > 0 && h('div', { class: 'row' }, ...buttons),
    sw)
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

// ---- Modo de envío (TASK-021, ADR-0016) -------------------------------------------

const MODE_TEXT = () => ({
  manual: [t('mode_manual'), t('mode_manual_desc')],
  approve: [t('mode_approve'), t('mode_approve_desc')],
  auto: [t('mode_auto'), t('mode_auto_desc')],
})
const riskText = (label) =>
  t('auto_risk', { site: label })
// Aviso de datos que se acepta una vez por sitio antes de la primera tarea
// (TASK-039, ADR-0029; DeepSeek desde TASK-024, ADR-0010). También está en
// Ayuda.
const DATA_SITES = ['chatgpt', 'gemini', 'deepseek']
const SITE_DATA = () => ({
  chatgpt: {
    company: 'OpenAI',
    use: t('data_chatgpt_use'),
    off: t('data_chatgpt_off'),
  },
  gemini: {
    company: 'Google',
    use: t('data_gemini_use'),
    off: t('data_gemini_off'),
  },
  deepseek: {
    company: 'DeepSeek',
    use: t('data_deepseek_use'),
    off: t('data_deepseek_off'),
  },
})
const dataNotice = (site) => {
  const d = SITE_DATA()[site]
  return d && {
    short: t('data_short', { company: d.company }),
    detail: [t('data_sent_detail', { company: d.company, use: d.use }), d.off],
  }
}
let confirmingAuto = false
let sendSettingsError = ''
let lastSendKey = ''

function renderSend() {
  const s = view.send
  const key = JSON.stringify([s, confirmingAuto, sendSettingsError])
  if (key === lastSendKey) return
  lastSendKey = key
  const notice = $('#turn-notice')
  $('#send-settings').classList.toggle('hidden', !s)
  if (!s) {
    setStatusItem('auto-warning', null)
    setStatusItem('send-rejected', null)
    notice.replaceChildren()
    return turnHead()
  }
  const again = () => {
    lastSendKey = ''
    render()
  }
  const setErr = (e) => {
    sendSettingsError = e
    again()
  }
  // El aviso de datos espera una decisión: va en la cola "te toca". El
  // automático y el rechazo del sitio son estados: van en la línea de estado.
  notice.replaceChildren(...kids(
    s.notice && DATA_SITES.includes(s.notice) && h('div', { class: 'card', name: 'site-notice', 'data-site': s.notice },
      h('h2', {}, t('notice_before', { site: s.label })),
      h('p', { class: 'small', name: 'data-short' }, dataNotice(s.notice).short),
      moreDetail(...dataNotice(s.notice).detail),
      h('div', { class: 'row' }, btn('ack-notice', t('notice_ack', { site: s.label }), () => runCmd('ackNotice', { acknowledged: true }, setErr), 'primary')))))
  turnHead()
  setStatusItem('auto-warning', s.effective === 'auto' ? { tone: 'warn', short: t('auto_active'), detail: [h('p', {}, riskText(s.label))] } : null)
  setStatusItem('send-rejected', s.rejected ? { tone: 'warn', short: t('status_send_rejected'), detail: [
    h('p', {}, t('send_rejected', { reason: s.rejected, mode: MODE_TEXT()[s.mode][0] })),
    h('div', { class: 'row' }, btn('retry-send', t('send_retry'), () => runCmd('retrySend', {}, setErr), 'link'))] } : null)
  $('[name=send-summary]').textContent = (s.rejected
    ? t('send_summary_rejected', { mode: MODE_TEXT()[s.mode][0] })
    : s.effective === 'manual' ? t('send_summary', { mode: MODE_TEXT()[s.effective][0] })
      : t('send_summary_interval', { mode: MODE_TEXT()[s.effective][0], s: s.interval }))
    + (s.paid ? ' · ' + t('send_summary_paid') : '')
  const shown = confirmingAuto ? 'auto' : s.mode
  const radios = Object.entries(MODE_TEXT()).map(([mode, [title, desc]]) => {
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
      h('span', {}, h('b', {}, title),
        h('span', { class: 'desc' }, desc),
        mode === 'auto' && h('span', { class: 'desc risk' }, t('mode_auto_risk')),
        off && h('span', { class: 'desc' }, t('mode_unavailable'))))
  })
  const confirm = confirmingAuto && h('div', { class: 'card', name: 'auto-confirm' },
    h('h2', {}, t('auto_confirm_title')),
    h('p', { class: 'small' }, riskText(s.label)),
    h('div', { class: 'row grow' },
      btn('confirm-auto', t('btn_enable_auto'), async () => {
        if (await runCmd('setSendMode', { mode: 'auto', acknowledged: true }, setErr)) {
          confirmingAuto = false
          again()
        }
      }, 'primary'),
      btn('cancel-auto', t('btn_cancel'), () => {
        confirmingAuto = false
        again()
      })))
  const interval = h('input', { type: 'number', name: 'interval', min: 3, max: 600, step: 1, value: s.interval })
  const intervalRow = h('div', { class: 'row' },
    h('span', { class: 'small' }, t('interval_wait')), interval, h('span', { class: 'small' }, t('interval_unit')),
    btn('set-interval', t('btn_save'), () => runCmd('setInterval', { seconds: Number(interval.value) }, setErr), 'link'))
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
      h('span', {}, h('b', {}, t('paid_label', { site: s.label })), h('span', { class: 'desc' }, t('paid_desc'))))
  }
  $('#send-settings-body').replaceChildren(...kids(...radios, confirm,
    h('p', { class: 'muted small' }, t('send_interval_note')),
    intervalRow, paidRow, sendSettingsError && h('p', { class: 'err small', name: 'send-settings-error' }, sendSettingsError)))
}

// ---- Modo de permisos (TASK-027, ADR-0021) ------------------------------------
// Cada chat sigue el modo de siempre (ajuste global, en Ayuda) o el suyo
// (ADR-0043). Lo aplica el motor; el envío (arriba) es del sitio.

const PERM_TEXT = () => ({
  ask: [t('perm_ask'), t('perm_ask_desc')],
  accept_edits: [t('perm_accept_edits'), t('perm_accept_edits_desc')],
  no_ask: [t('perm_no_ask'), t('perm_no_ask_desc')],
})
// Regla de contenido externo (ADR-0029), igual en todos los modos.
const guardRule = () => t('guard_rule')
const permRisk = () => t('perm_risk')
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
  const again = () => {
    lastPermKey = ''
    render()
  }
  const setErr = (e) => {
    permError = e
    again()
  }
  // El aviso se ve siempre mientras "Sin preguntar" está activo.
  setStatusItem('no-ask-warning', mode === 'no_ask' ? { tone: 'warn', short: t('noask_active'), detail: [h('p', {}, t('noask_active_desc'))] } : null)
  $('[name=perm-summary]').textContent = t('perm_summary', { mode: PERM_TEXT()[mode]?.[0] ?? mode })
  const shown = confirmingNoAsk ? 'no_ask' : own
  const choices = [['', [t('perm_default', { mode: PERM_TEXT()[globalMode.mode || 'ask']?.[0] ?? globalMode.mode }), t('perm_default_desc')]], ...Object.entries(PERM_TEXT())]
  const radios = choices.map(([m, [title, desc]]) => {
    const input = h('input', { type: 'radio', name: 'permission-mode', value: m, checked: shown === m })
    input.addEventListener('change', (e) => {
      if (!e.isTrusted) return
      permError = ''
      confirmingNoAsk = m === 'no_ask'
      if (confirmingNoAsk) return again()
      runCmd('setPermissionMode', { mode: m }, setErr)
    })
    return h('label', { class: 'check', 'data-perm': m || 'default' }, input, h('span', {}, h('b', {}, title),
      h('span', { class: 'desc' }, desc),
      m === 'no_ask' && h('span', { class: 'desc risk' }, t('perm_no_ask_risk'))))
  })
  const confirm = confirmingNoAsk && h('div', { class: 'card', name: 'no-ask-confirm' },
    h('h2', {}, t('noask_confirm_title')),
    h('p', { class: 'small' }, permRisk()),
    moreDetail(t('perm_risk_detail')),
    h('div', { class: 'row grow' },
      btn('confirm-no-ask', t('btn_enable_no_ask'), async () => {
        if (await runCmd('setPermissionMode', { mode: 'no_ask', acknowledged: true }, setErr)) {
          confirmingNoAsk = false
          again()
        }
      }, 'primary'),
      btn('cancel-no-ask', t('btn_cancel'), () => {
        confirmingNoAsk = false
        again()
      })))
  $('#perm-settings-body').replaceChildren(...kids(...radios, confirm,
    h('p', { class: 'muted small' }, t('perm_note')),
    h('p', { class: 'muted small', name: 'guard-rule' }, guardRule()),
    moreDetail(t('guard_rule_detail')),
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
attachBtn.append(AHIcons.icon('attach'))
$('[name=send]').append(AHIcons.icon('send'))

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
  const label = attachBusy ? t('attach_picking') : t('attach_btn')
  attachBtn.setAttribute('aria-label', label)
  attachBtn.title = label + ' ' + t('attach_title')
  $('#attachments').replaceChildren(...attached.map((a, i) => h('span', { class: 'chip', name: 'attachment', 'data-path': a.path, title: a.path },
    h('span', {}, a.name), h('span', { class: 'muted' }, ` · ${bytes(a.size)}`),
    !a.in_folder && h('span', { class: 'muted', title: t('attach_outside_title') }, ' · ' + t('attach_outside')),
    h('button', { type: 'button', name: 'remove-attachment', title: t('btn_remove'), 'aria-label': t('btn_remove'), onclick: trusted(() => setAttached(attached.filter((_, j) => j !== i))) }, AHIcons.icon('close')))))
}

async function pickAttachments() {
  const id = view?.chatId ?? ''
  if (attachBusy) return
  attachBusy = true
  attachError('')
  renderAttachments()
  try {
    const picked = await rpc('host.pick_files', { prompt: t('attach_prompt') })
    if (picked.cancelled || !picked.paths?.length) return
    const paths = [...new Set([...attached.map((a) => a.path), ...picked.paths])]
    const r = await rpc('chats.check_files', { chat_id: id || undefined, paths: paths.slice(0, MAX_ATTACH) })
    if ((view?.chatId ?? '') !== id) return
    const ok = r.files.filter((f) => !f.error)
    const errors = r.files.filter((f) => f.error).map((f) => attachErrorText(f.error_code, f.error_params ?? {}) ?? f.error)
    if (paths.length > MAX_ATTACH) errors.push(t('attach_max', { n: MAX_ATTACH }))
    // Dos rutas al mismo archivo (una carpeta con enlace) cuentan una vez.
    const seen = new Set()
    attached = ok.filter((f) => !seen.has(f.shown) && seen.add(f.shown))
    attachError(errors.join(' '))
  } catch (err) {
    attachError(err.code === 'unsupported' ? t('attach_unsupported') : err.code === 'busy' ? t('attach_busy') : t('attach_failed', { error: errText(err) }))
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
      Object.assign(chatFiles, { chatId: id, error: errText(err) })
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
    h('h3', {}, t('files_title')),
    h('p', { class: 'muted small' }, t('files_note')),
    h('ul', { class: 'files', name: 'chat-files' }, chatFiles.list.map((a) => h('li', { 'data-id': a.id, title: a.path },
      h('span', {}, a.name), h('span', { class: 'muted small' }, a.missing ? ' · ' + t('files_missing') : ` · ${bytes(a.size)}`), ' ',
      btn('detach', t('btn_remove'), async () => {
        try {
          const r = await rpc('chats.detach', { chat_id: id, attachment_id: a.id })
          Object.assign(chatFiles, { list: r.attachments ?? [], error: '' })
        } catch (err) {
          chatFiles.error = errText(err)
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
      Object.assign(rules, { chatId: pid, list: [], error: err.code === 'unknown_method' ? '' : errText(err) })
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
    h('h3', {}, t('rules_title')),
    h('p', { class: 'muted small' }, t('rules_note')),
    h('ul', { class: 'files', name: 'trust-rules' }, rules.list.map((r) => h('li', { 'data-id': r.id, 'data-match': r.match, title: r.dir },
      h('code', {}, r.command + (r.match === 'prefix' ? ' …' : '')),
      h('span', { class: 'muted small' }, ` · ${t('rules_in', { dir: r.shown_dir === '.' ? t('rules_chat_folder') : r.shown_dir })} · ${r.run_id ? t('rules_until_end') : t('rules_always')}`), ' ',
      btn('remove-rule', t('btn_remove'), async () => {
        try {
          await rpc('permissions.remove_rule', { chat_id: pid, rule_id: r.id })
          rules.list = rules.list.filter((x) => x.id !== r.id)
          rules.error = ''
        } catch (err) {
          rules.error = errText(err)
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
      note.textContent = errText(err)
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
      note.textContent = t('copy_done') + ' ' + done
    } catch {
      out.select()
      note.textContent = t('copy_select') + ' ' + done
    }
  })
  return h('div', {}, h('div', { class: 'row' }, b), out, note)
}
// Ayuda: el idioma, qué se envía a cada proveedor y la regla de contenido
// externo (TASK-039, ADR-0029), el diagnóstico y el informe para soporte.
// Se vuelve a dibujar al cambiar de idioma.
const LANGUAGE_NAMES = { en: 'English', es: 'Español', pt_BR: 'Português (Brasil)', fr: 'Français' }
function renderHelpStatic() {
  const langs = [['auto', t('lang_auto')], ...AHI18n.LANGS.map((code) => [code, LANGUAGE_NAMES[code]])]
  $('#language-box').replaceChildren(...langs.map(([code, label]) => {
    const input = h('input', { type: 'radio', name: 'ui-language', value: code, checked: AHI18n.pref === code })
    input.addEventListener('change', (e) => {
      if (!e.isTrusted) return
      chrome.storage.local.set({ uiLanguage: code })
    })
    return h('label', { class: 'check', 'data-lang': code }, input, h('span', { lang: code === 'auto' ? null : code.replace('_', '-') }, label))
  }))
  $('#help-data').replaceChildren(
    h('h3', {}, t('help_data_title')),
    ...DATA_SITES.map((site) => h('div', { name: 'help-site', 'data-site': site },
      h('p', { class: 'small' }, h('b', {}, PROVIDER_LABEL[site] + ' · '), dataNotice(site).short),
      moreDetail(...dataNotice(site).detail))),
    h('h3', {}, t('help_guard_title')),
    h('p', { class: 'small', name: 'help-guard' }, guardRule()),
    moreDetail(t('guard_rule_detail'), t('help_guard_more')))
  $('#diagnosis-box').replaceChildren(copyBlock('diagnosis', t('diag_copy'), () => new Promise((resolve, reject) => {
    onDiagnosis = (text) => {
      onDiagnosis = null
      resolve(text)
    }
    cmd('diagnose').then((err) => err && reject(new Error(err)))
  }), t('diag_note')))
  $('#firstrun-box').replaceChildren(h('div', { class: 'row' }, btn('fr-reopen', t('fr_reopen'), openFirstRun, 'link')))
  $('#support-box').replaceChildren(
    h('p', { class: 'small' }, h('a', { name: 'help-report', href: AHInstall.ISSUES, target: '_blank', rel: 'noopener noreferrer' }, t('help_report')), ' · ', t('help_report_note')),
    copyBlock('support-report', t('support_copy'), supportReport,
      t('support_note')),
    copyBlock('metrics', t('metrics_copy'), metricsReport,
      t('metrics_note')))
}

// ---- Versiones e informe para soporte (TASK-041, ADR-0030) ---------------------

const EXT_VERSION = chrome.runtime.getManifest().version
let hostInfo = null
let hostInfoError = null

// Compara versiones x.y.z (lo que siga a un guion o un + no cuenta).
const cmpVersion = AHInstall.cmpVersion

// Aviso de versiones: [clave para pruebas, texto]. La instalación (kit o
// register-host.sh) dice qué extensión trae; si la cargada en Chrome es otra,
// hay que recargarla o reinstalar. Sin servidor propio: se compara con lo
// instalado en el equipo.
function versionWarning() {
  if (hostInfoError?.code === 'protocol_mismatch')
    return ['incompatible', t('ver_incompatible')]
  const want = hostInfo?.extension
  if (want && cmpVersion(EXT_VERSION, want) < 0)
    return ['newer-extension', t('ver_newer_extension', { want, ext: EXT_VERSION })]
  if (want && cmpVersion(EXT_VERSION, want) > 0)
    return ['older-engine', t('ver_older_engine', { want, ext: EXT_VERSION })]
  return ['', '']
}

function renderVersions() {
  const [key, text] = versionWarning()
  body.dataset.versionWarning = key
  const art = AHInstall.artifactFor(installPlatform)
  if (!text && installState === 'update_recommended' && art) {
    // Motor más viejo que el recomendado: una línea con el enlace (TASK-081).
    const line = t('install_update_line', { want: AHInstall.RECOMMENDED_ENGINE })
    body.dataset.versionWarning = 'update-recommended'
    setStatusItem('version', { tone: 'warn', short: line, detail: [h('p', {}, line + ' ',
      h('a', { name: 'update-link', href: art.url, target: '_blank', rel: 'noopener noreferrer' }, t('install_update_link')))] })
  } else setStatusItem('version', text ? { tone: 'bad', short: text, detail: [h('p', {}, text)] } : null)
  const i = hostInfo
  const parts = [t('ver_extension', { v: EXT_VERSION })]
  if (i) {
    parts.push(t('ver_engine', { v: i.engine, p: String(i.protocol) }))
    if (i.installed && i.installed !== i.engine) parts.push(t('ver_installed', { v: i.installed }))
  } else if (hostInfoError) parts.push(t('ver_engine_down', { error: hostInfoError.message }))
  $('#versions').textContent = parts.join(' · ') + '.' +
    (i?.update_pending ? ' ' + t('ver_update_pending', { v: i.installed }) : '')
}

async function refreshInfo() {
  try {
    hostInfo = await rpc('host.info')
    hostInfoError = null
  } catch (err) {
    hostInfoError = { code: err.code, reason: err.reason, message: err.message }
  }
  installPlatform ??= await chrome.runtime.getPlatformInfo().catch(() => null)
  installState = AHInstall.classify({ error: hostInfoError, info: hostInfo, platform: installPlatform })
  renderVersions()
  renderInstall()
}

// ---- Asistente de instalación (TASK-081, ADR-0047) ---------------------------
// Si no hay conexión con el motor, o es muy viejo, el asistente ocupa el panel
// con lo que falta, el enlace de descarga de esta plataforma y "Comprobar de
// nuevo"; mientras está abierto, comprueba solo cada pocos segundos. Nunca
// descarga ni ejecuta nada: la persona lo hace.

const INSTALL_POLL_MS = 4000
let installState = ''
let installPlatform = null
let installChecking = false
let installTimer = null
let lastInstallKey = ''

const SYSTEM_NAME = () => ({ windows: t('system_windows'), mac: t('system_mac'), win: t('system_windows'), linux: t('system_linux'), cros: t('system_cros') })
// Textos por caso, con las claves escritas literales (i18n-check.mjs no ve las armadas).
const INSTALL_TEXT = (p) => ({
  not_installed: [t('install_not_installed'), t('install_not_installed_body')],
  forbidden: [t('install_forbidden'), t('install_forbidden_body')],
  host_exited: [t('install_host_exited'), t('install_host_exited_body')],
  engine_down: [t('install_engine_down'), t('install_engine_down_body')],
  incompatible: [t('install_incompatible'), t('install_incompatible_body')],
  update_required: [t('install_update_required'), t('install_update_required_body')],
  unsupported_os: [t('install_unsupported_os'), t('install_unsupported_os_body', p)],
  unsupported_arch: [t('install_unsupported_arch'), t('install_unsupported_arch_body', p)],
})
const INSTALL_STEPS = () => ({
  windows: [t('install_steps_windows'), t('install_steps_windows_detail')],
  mac: [t('install_steps_mac'), t('install_steps_mac_detail')],
})

function renderInstall() {
  const el = $('#view-install')
  if (!AHInstall.BLOCKING.has(installState)) {
    delete body.dataset.install
    delete body.dataset.installState
    el.classList.add('hidden')
    el.replaceChildren()
    lastInstallKey = ''
    clearInterval(installTimer)
    installTimer = null
    return
  }
  body.dataset.install = 'yes'
  body.dataset.installState = installState
  el.classList.remove('hidden')
  installTimer ??= setInterval(refreshInfo, INSTALL_POLL_MS)
  const key = JSON.stringify([installState, installChecking, hostInfoError?.message, AHI18n.lang])
  if (key === lastInstallKey) return
  lastInstallKey = key
  const art = AHInstall.artifactFor(installPlatform)
  const unsupported = installState.startsWith('unsupported')
  const system = SYSTEM_NAME()[installPlatform?.os] ?? t('system_unknown')
  const arch = installPlatform?.arch ?? '?'
  const [title, text] = INSTALL_TEXT({ system, arch })[installState]
  const steps = art && INSTALL_STEPS()[art.system]
  el.replaceChildren(...kids(
    h('h1', { name: 'install-title' }, title),
    h('p', { name: 'install-body' }, text),
    !unsupported && art && h('div', { class: 'row' },
      h('a', { class: 'as-button', name: 'install-download', href: art.url, target: '_blank', rel: 'noopener noreferrer' }, t('install_download', { system: SYSTEM_NAME()[art.system] }))),
    !unsupported && steps && h('p', { class: 'small', name: 'install-steps' }, steps[0]),
    !unsupported && steps && moreDetail(steps[1]),
    !unsupported && h('div', { class: 'row' },
      Object.assign(btn('install-check', installChecking ? t('install_checking') : t('install_check_again'), async () => {
        installChecking = true
        renderInstall()
        await refreshInfo()
        installChecking = false
        renderInstall()
      }), { disabled: installChecking })),
    !unsupported && h('p', { class: 'muted small' }, t('install_auto')),
    hostInfoError?.message && installState !== 'incompatible' && h('p', { class: 'muted small', name: 'install-error' }, t('install_error', { error: hostInfoError.message })),
    h('div', { class: 'row' }, h('a', { name: 'install-report', href: AHInstall.ISSUES, target: '_blank', rel: 'noopener noreferrer' }, t('install_report')))))
}

setInterval(refreshInfo, 5 * 60_000)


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
const yesNo = (b) => (b ? 'yes' : 'no')

// El informe: versiones, sistema, estado del motor, errores recientes de sus
// registros (el motor ya los limpia) y la forma de la página. Nunca el texto
// de las conversaciones, el contenido de los archivos, rutas ni secretos.
// Etiquetas fijas en inglés (ADR-0048): quien da soporte compara informes de
// personas con idiomas distintos.
async function supportReport() {
  const [rep, info, page] = await Promise.all([
    rpc('support.report').catch((err) => ({ error: err.message })),
    rpc('host.info').catch((err) => ({ error: err.message })),
    pageDiagnosis(),
  ])
  const ua = navigator.userAgent
  const chromeVersion = navigator.userAgentData?.brands?.find((b) => b.brand === 'Google Chrome')?.version ?? ua.match(/Chrome\/([\d.]+)/)?.[1] ?? '?'
  const L = [
    'Agent Helper support report',
    `Generated: ${new Date().toISOString()}`,
    'It does not include the text of your conversations, the content of your files, your paths or your keys.',
    '',
    '== Versions ==',
    `Extension: ${EXT_VERSION}${rep.extension ? ` (the installation ships ${rep.extension})` : ''}`,
    `Interface language: ${AHI18n.lang} (${AHI18n.pref})`,
  ]
  if (info.error) L.push(`Host: unavailable (${info.error})`)
  else L.push(`Host: ${info.host}`, `Running engine: ${info.engine} (protocol ${info.protocol})`, `Installed engine: ${info.installed || '?'}`,
    `Update pending: ${yesNo(info.update_pending)}${info.restarted ? ' (the host restarted the engine to update it)' : ''}`)
  L.push('', '== System ==',
    `Browser: Chrome ${chromeVersion}, ${navigator.userAgentData?.platform ?? navigator.platform}, language ${navigator.language}`)
  if (rep.error) L.push('', '== Engine ==', `No answer: ${rep.error}`)
  else {
    L.push(`System: ${rep.os}${rep.os_version ? ' ' + rep.os_version : ''} (${rep.arch}), ${rep.go}`,
      '', '== Engine ==',
      `Running for: ${DURATION(rep.uptime_sec)}`,
      `Database schema: ${rep.schema}`,
      `Chats: ${rep.chats}`,
      `Runs: ${Object.entries(rep.runs).map(([k, n]) => `${k} ${n}`).join(', ') || 'none'}; active now: ${rep.active}`,
      `Restart pending: ${yesNo(rep.restart_pending)}`,
      `License: ${rep.license || '?'}`,
      `Connectors: ${rep.mcp_servers} (${rep.mcp_enabled} on, ${rep.mcp_running} running)`,
      `Keychain: ${rep.keyring}; trash: ${yesNo(rep.trash)}; shell: ${rep.shell || '?'}`,
      `Bundled Python: ${rep.python?.state ?? '?'}${rep.python?.version ? ' ' + rep.python.version : ''}${rep.python?.error ? ` (${rep.python.error})` : ''}`,
      `Bundled Node.js: ${rep.node?.state ?? '?'}${rep.node?.version ? ' ' + rep.node.version : ''}${rep.node?.error ? ` (${rep.node.error})` : ''}`)
  }
  L.push('', '== Page ==')
  if (!port) L.push('No chat tab connected.')
  else {
    const d = body.dataset
    L.push(`State: page ${d.page ?? '?'}, variant ${d.variant || '?'}, phase ${d.phase ?? '?'}, run ${d.runState || 'none'}`)
    L.push(page ?? 'The page did not answer the diagnosis.')
  }
  for (const log of rep.logs ?? []) {
    L.push('', `== Recent errors: ${log.file} ==`)
    if (log.error) L.push(`Could not read: ${log.error}`)
    L.push(...(log.lines.length ? log.lines : ['(none)']))
  }
  // Última red: correos que la página pudiera mostrar en un atributo.
  return L.join('\n').replace(/[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}/g, '<email>') + '\n'
}
// ---- Python incluido (TASK-031, ADR-0031) -------------------------------------

const PYENV_PHASE = () => ({
  python: t('py_phase_python'),
  venv: t('py_phase_venv'),
  packages: t('py_phase_packages'),
  check: t('py_phase_check'),
})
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
  if (!st) text = pyenvError ? t('env_no_answer', { error: pyenvError }) : t('env_checking')
  else if (st.state === 'unavailable') text = t('py_unavailable')
  else if (st.state === 'missing') {
    text = t('py_missing')
    action = t('env_prepare')
  } else if (st.state === 'preparing') {
    text = t('py_preparing', { step: st.step, steps: st.steps, phase: PYENV_PHASE()[st.phase] ?? st.phase })
    if (st.usable) text += ' ' + t('py_usable', { v: st.version })
  } else if (st.state === 'ready') {
    text = t('py_ready', { v: st.version, libs: st.libraries.join(', ') })
    action = t('env_repair')
  } else if (st.state === 'error') {
    text = st.network
      ? t('py_error_network')
      : t('py_error')
    if (st.usable) text += ' ' + t('py_usable', { v: st.version })
    action = t('btn_retry')
    detail = [st.error, st.detail].filter(Boolean).join('\n')
  }
  box.replaceChildren(
    h('p', { class: 'small', name: 'pyenv-text' }, text),
    detail && h('details', { class: 'small' }, h('summary', {}, t('env_detail')), h('pre', { class: 'small', name: 'pyenv-detail' }, detail)),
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

const NODEENV_PHASE = () => ({
  download: t('node_phase_download'),
  extract: t('node_phase_extract'),
  check: t('node_phase_check'),
})
let nodeenv = null
let nodeenvError = ''
let nodeenvTimer = null
const mb = (n) => new Intl.NumberFormat(AHI18n.locale, { minimumFractionDigits: n < 10485760 ? 1 : 0, maximumFractionDigits: n < 10485760 ? 1 : 0 }).format(n / 1048576)

function renderNodeenv() {
  const box = $('#nodeenv-box')
  const st = nodeenv
  body.dataset.nodeenv = st?.state ?? ''
  let text = ''
  let action = ''
  let detail = ''
  if (!st) text = nodeenvError === 'outdated'
    ? t('node_outdated')
    : nodeenvError ? t('env_no_answer', { error: nodeenvError }) : t('env_checking')
  else if (st.state === 'unavailable') text = t('node_unavailable')
  else if (st.state === 'missing') {
    text = t('node_missing')
    action = t('env_prepare')
  } else if (st.state === 'preparing') {
    const size = st.phase === 'download' && st.downloaded
      ? ' ' + (st.total ? t('node_size_of', { done: mb(st.downloaded), total: mb(st.total) }) : t('node_size', { done: mb(st.downloaded) }))
      : ''
    text = t('node_preparing', { step: st.step, steps: st.steps, phase: NODEENV_PHASE()[st.phase] ?? st.phase, size })
    if (st.usable) text += ' ' + t('node_usable', { v: st.version })
  } else if (st.state === 'ready') {
    text = t('node_ready', { v: st.version })
    action = t('env_repair')
  } else if (st.state === 'error') {
    text = st.network
      ? t('node_error_network')
      : t('node_error')
    if (st.usable) text += ' ' + t('node_usable', { v: st.version })
    action = t('btn_retry')
    detail = [st.error, st.detail].filter(Boolean).join('\n')
  }
  box.replaceChildren(
    h('p', { class: 'small', name: 'nodeenv-text' }, text),
    detail && h('details', { class: 'small' }, h('summary', {}, t('env_detail')), h('pre', { class: 'small', name: 'nodeenv-detail' }, detail)),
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



// Métricas por tarea (TASK-048, ADR-0040): las del chat abierto (o de
// todos, sin uno). El motor ya las da sin pedidos, respuestas, nombres ni
// rutas: solo números, sitios, estados y códigos.
async function metricsReport() {
  const chatId = body.dataset.chatId || ''
  const m = await rpc('metrics.get', chatId ? { chat_id: chatId } : {})
  return `${chatId ? 'Open chat' : 'All chats'} · extension ${EXT_VERSION} · ${new Date().toISOString()}\n\n${m.text}`
}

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
  $('#view-settings').classList.toggle('hidden', name !== 'settings')
  $('#chat-import').classList.toggle('hidden', name !== 'chat')
  if (name !== 'chat') $('#turn').classList.add('hidden')
  else if (view) turnHead()
  for (const x of ['chat', 'history', 'mcp', 'settings']) {
    const tab = $(`[name=tab-${x}]`)
    tab.classList.toggle('on', name === x)
    tab.setAttribute('aria-selected', String(name === x))
  }
  if (name === 'history') refreshHistory(true)
  if (name === 'mcp') refreshMCP()
  if (name === 'settings') {
    refreshInfo()
    refreshEnv()
  }
}
$('[name=tab-chat]').addEventListener('click', trusted(() => setView('chat')))
$('[name=tab-history]').addEventListener('click', trusted(() => setView('history')))
$('[name=tab-mcp]').addEventListener('click', trusted(() => setView('mcp')))
$('[name=tab-settings]').addEventListener('click', trusted(() => setView('settings')))

async function refreshHistory(force) {
  const id = view?.chatId ?? ''
  if (!id) history = { chatId: '', runs: [], total: 0, at: Date.now(), error: '' }
  else if (force || id !== history.chatId || Date.now() - history.at > 5_000) {
    try {
      const r = await rpc('chats.history', { chat_id: id, limit: 30 })
      history = { chatId: id, runs: r.runs ?? [], total: r.total ?? 0, at: Date.now(), error: '' }
    } catch (err) {
      const runs = history.chatId === id ? history.runs : []
      history = { chatId: id, runs, total: runs.length, at: Date.now(), error: t('history_failed', { error: errText(err) }) }
    }
  }
  renderHistory()
}

function renderHistory() {
  $('[name=tab-history]').textContent = history.total ? t('tab_history_n', { n: history.total }) : t('tab_history')
  if (showing !== 'history') return
  const id = history.chatId
  const detailKey = [...runDetails].map(([id, v]) => [id, Array.isArray(v) ? v.length : v])
  const key = JSON.stringify([id, history.runs.map((r) => [r.id, r.state, r.changes_applied, r.changes_denied, r.actions, r.undone_at]), history.total, history.error, detailKey])
  if (key === lastHistKey) return
  lastHistKey = key
  const box = $('#view-history')
  if (!id) return box.replaceChildren(h('p', { class: 'muted', name: 'no-runs' }, t('history_empty')))
  const items = history.runs.map((r) => {
    const d = runDetails.get(r.id)
    const toggle = btn('details', d ? t('history_hide_actions') : t('history_show_actions'), async () => {
      if (runDetails.has(r.id)) {
        runDetails.delete(r.id)
        return renderHistory()
      }
      runDetails.set(r.id, 'loading')
      renderHistory()
      try {
        runDetails.set(r.id, ((await rpc('runs.get', { run_id: r.id })).actions ?? []).map((a) => ({ ...a, target: target(a) })))
      } catch (err) {
        runDetails.set(r.id, t('history_actions_failed', { error: errText(err) }))
      }
      renderHistory()
    }, 'link')
    const counts = [t('count_actions', { count: r.actions })]
    if (r.changes_applied) counts.push(t('count_changes_applied', { count: r.changes_applied }))
    if (r.changes_denied) counts.push(t('count_changes_denied', { count: r.changes_denied }))
    let list = null
    if (d === 'loading') list = h('p', { class: 'muted small' }, t('loading'))
    else if (typeof d === 'string') list = h('p', { class: 'err small' }, d)
    else if (d) list = d.length
      ? h('ul', { name: 'actions' }, d.map((a) => h('li', { 'data-tool': a.tool, 'data-status': a.status ?? a.state }, actionLine(a))))
      : h('p', { class: 'muted small' }, t('history_no_actions'))
    return h('li', { class: 'run', 'data-run-id': r.id, 'data-chat-id': r.chat_id, 'data-state': r.state },
      h('div', { class: 'goal', title: r.goal }, short(r.goal, 120)),
      h('div', { class: 'muted small' },
        [providerLabel(r.provider), RUN_STATE()[r.state] ?? r.state, when(r.created_at)].join(' · ')),
      h('div', { class: 'muted small' }, counts.join(' · '), r.with_summary ? ' · ' + t('history_with_summary') : '', r.undone_at ? ' · ' + t('history_undone') : ''),
      toggle, list)
  })
  box.replaceChildren(...kids(
    h('p', { class: 'muted small' }, t('history_note')),
    copyBlock('summary', t('history_copy_summary'), async () => (await rpc('chats.summary', { chat_id: id })).text,
      t('history_copy_summary_note')),
    history.error && h('p', { class: 'err' }, history.error),
    history.runs.length
      ? h('ul', { class: 'runs', name: 'runs' }, items)
      : h('p', { class: 'muted', name: 'no-runs' }, t('history_empty')),
    history.total > history.runs.length && h('p', { class: 'muted small' }, t('history_last', { shown: history.runs.length, total: history.total }))))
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
    mcp = { ...mcp, error: t('mcp_list_failed', { error: errText(err) }), loaded: true }
  }
  renderMCP()
  // Un inicio de sesión que terminó: se prueba el conector.
  for (const s of mcp.servers) {
    if (!mcpConnecting.has(s.id) || s.auth_pending) continue
    mcpConnecting.delete(s.id)
    if (s.auth !== 'connected') continue
    mcpTests.set(s.id, 'loading')
    renderMCP()
    rpc('mcp.test', { id: s.id }).then((res) => mcpTests.set(s.id, res), (err) => mcpTests.set(s.id, { ok: false, error: errText(err), tools: [] })).then(renderMCP)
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
  if (!url) throw new Error(t('mcp_unsafe_login'))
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
    throw new Error(t('mcp_bad_json'))
  }
  let name = ''
  if (v && typeof v === 'object' && v.mcpServers && typeof v.mcpServers === 'object') {
    const entries = Object.entries(v.mcpServers)
    if (entries.length !== 1) throw new Error(t('mcp_many_servers', { n: entries.length }))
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
  if (!v || typeof v.command !== 'string' || !v.command) throw new Error(t('mcp_missing_command'))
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
  f.note = t('catalog_note', { title: e.title, publisher: e.publisher })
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
    mcpCatalog.error = t('catalog_add_failed', { title: e.title, error: errText(err) })
  }
  catalogBusy.delete(e.name)
  await refreshMCP()
}

async function openCatalog() {
  try {
    mcpCatalog = { open: true, ...(await AHCatalog.all(rpc)), error: '' }
  } catch (err) {
    mcpCatalog = { open: true, entries: [], unavailable: [], error: t('catalog_failed', { error: errText(err) }) }
  }
  renderMCP()
}

const NEEDS_TEXT = () => ({
  login: t('needs_login'),
  none: t('needs_none'),
  token: t('needs_token'),
  uv: t('needs_uv'),
  node: t('needs_node'),
})

function catalogCard(e) {
  const have = mcp.servers.some((s) => s.name.toLowerCase() === e.name.toLowerCase())
  const busy = catalogBusy.has(e.name)
  const add = btn('catalog-add', busy ? t('catalog_adding') : e.needs === 'login' ? t('catalog_add_connect') : t('catalog_add'), () => addFromCatalog(e), 'primary')
  if (busy) add.disabled = true
  return h('div', { class: 'card', name: 'catalog-entry', 'data-id': e.name, 'data-kind': e.kind, 'data-added': String(have) },
    h('h2', {}, e.title, h('span', { class: 'badge', name: 'catalog-kind' }, e.kind === 'remote' ? t('catalog_remote') : t('catalog_local'))),
    h('p', { class: 'small' }, e.summary),
    h('p', { class: 'muted small' }, t('catalog_publisher', { name: e.publisher })),
    h('p', { class: 'muted small' }, t('catalog_sees', { sees: e.sees })),
    h('p', { class: 'muted small' }, NEEDS_TEXT()[e.needs] ?? ''),
    e.docs && safeAuthURL(e.docs) && h('p', { class: 'small' }, h('a', { href: safeAuthURL(e.docs), target: '_blank', rel: 'noopener noreferrer' }, t('more_info'))),
    have ? h('p', { class: 'muted small', name: 'catalog-have' }, t('catalog_have')) : h('div', { class: 'row' }, add))
}

// Un servicio muy pedido que aún no se puede conectar (TASK-057): se dice
// por qué en vez de callarlo.
function unavailableCard(u) {
  return h('div', { class: 'card', name: 'catalog-unavailable', 'data-id': u.name },
    h('h2', {}, u.title),
    h('p', { class: 'small' }, u.reason),
    h('p', { class: 'muted small' }, t('catalog_publisher', { name: u.publisher })),
    u.docs && safeAuthURL(u.docs) && h('p', { class: 'small' }, h('a', { href: safeAuthURL(u.docs), target: '_blank', rel: 'noopener noreferrer' }, t('more_info'))))
}

function catalogView() {
  const remotes = mcpCatalog.entries.filter((e) => e.kind === 'remote')
  const locals = mcpCatalog.entries.filter((e) => e.kind !== 'remote')
  return h('div', { name: 'mcp-catalog' },
    h('h2', {}, t('catalog_title')),
    h('p', { class: 'muted small' }, t('catalog_intro')),
    mcpCatalog.error && h('p', { class: 'err small', name: 'catalog-error' }, mcpCatalog.error),
    !!remotes.length && h('h3', {}, t('catalog_remotes')),
    remotes.map(catalogCard),
    !!locals.length && h('h3', {}, t('catalog_locals')),
    locals.map(catalogCard),
    !!mcpCatalog.unavailable.length && h('h3', {}, t('catalog_unavailable')),
    !!mcpCatalog.unavailable.length && h('p', { class: 'muted small' }, t('catalog_unavailable_note')),
    mcpCatalog.unavailable.map(unavailableCard),
    h('div', { class: 'row' }, btn('catalog-close', t('btn_back'), () => { mcpCatalog.open = false; renderMCP() }, 'link')))
}

async function saveMCP(f) {
  const lines = (t) => t.split('\n').map((l) => l.trim()).filter(Boolean)
  const env = {}
  for (const l of lines(f.env)) {
    const i = l.indexOf('=')
    if (i <= 0) throw new Error(t('mcp_bad_env', { line: l }))
    env[l.slice(0, i).trim()] = l.slice(i + 1)
  }
  const secrets = {}
  for (const x of f.secrets) {
    const n = x.name.trim()
    if (!n) continue
    if (x.remove) secrets[n] = null
    else if (x.value !== '') secrets[n] = x.value
    else if (!x.saved) throw new Error(t('mcp_secret_value', { name: n }))
  }
  let params
  if (f.kind === 'remote') {
    const headers = {}
    for (const l of lines(f.headers)) {
      const i = l.indexOf(':')
      if (i <= 0) throw new Error(t('mcp_bad_header', { line: l }))
      headers[l.slice(0, i).trim()] = l.slice(i + 1).trim()
    }
    params = { name: f.name, transport: f.transport, url: f.url.trim(), headers, command: '', secrets }
  } else params = { name: f.name, command: f.command, args: lines(f.args), env, secrets }
  if (f.id) params.id = f.id
  return rpc('mcp.save', params)
}

function mcpStatus(s) {
  if (!s.enabled) return [t('mcp_off'), '']
  if (s.missing_secrets?.length) return [t('mcp_missing_secret', { names: s.missing_secrets.join(', ') }), 'bad']
  if (s.auth_pending) return [t('mcp_signing_in'), '']
  if (s.auth === 'expired') return [t('mcp_expired'), 'bad']
  if (s.auth === 'required') return [t('mcp_login_required'), 'bad']
  if (s.auth === 'connected' && !s.running) return [t('mcp_connected_idle'), 'ok']
  if (s.error) return [t('mcp_error'), 'bad']
  if (s.running) return [s.tools >= 0 ? t('mcp_running_tools', { tools: t('count_tools', { count: s.tools }) }) : t('mcp_running'), 'ok']
  return [t('mcp_ready_idle'), '']
}

function testBlock(res) {
  if (!res) return null
  if (res === 'loading') return h('p', { class: 'muted small', name: 'test-result' }, t('mcp_testing'))
  if (!res.ok && res.auth_required) {
    return h('p', { class: 'small', name: 'test-result', 'data-ok': 'auth' }, t('mcp_test_auth'))
  }
  if (!res.ok) {
    return h('div', { name: 'test-result', 'data-ok': 'no' },
      h('p', { class: 'err small' }, t('mcp_test_failed', { error: res.error })),
      res.stderr && h('details', {}, h('summary', {}, t('mcp_stderr')), h('pre', { class: 'wrap' }, res.stderr)))
  }
  const server = res.server_name ? ` (${res.server_name}${res.server_version ? ' ' + res.server_version : ''})` : ''
  return h('div', { name: 'test-result', 'data-ok': 'yes' },
    h('p', { class: 'small' }, t('mcp_works', { server, tools: t('count_tools', { count: res.tools.length }) })),
    !!res.tools.length && h('ul', { class: 'tools', name: 'tools' }, res.tools.map((x) => h('li', { title: x.description || null }, x.name + (x.read_only ? ' · ' + t('mcp_read_only') : '')))))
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
    s.auth === 'connected' && h('p', { class: 'muted small' }, s.auth_server ? t('mcp_signed_in_at', { server: s.auth_server }) : t('mcp_signed_in')),
    s.auth === 'expired' && h('p', { class: 'small caution' }, t('mcp_session_expired')),
    s.auth_pending && h('p', { class: 'small', name: 'mcp-auth-pending' }, t('mcp_auth_pending')),
    s.auth_error && !s.auth_pending && h('p', { class: 'err small', name: 'mcp-auth-error' }, t('mcp_auth_error', { error: s.auth_error })))
  const card = h('div', { class: 'card', name: 'mcp-server', 'data-id': s.id, 'data-name': s.name, 'data-enabled': String(s.enabled),
    'data-transport': s.transport || 'stdio', 'data-auth': s.auth || '', 'data-auth-pending': String(!!s.auth_pending) },
    h('h2', {}, s.name, h('span', { class: 'badge ' + cls, name: 'mcp-state' }, state)),
    h('p', { class: 'muted small path' }, remote ? s.url : [s.command, ...(s.args ?? [])].join(' ')),
    !!s.secret_names?.length && h('p', { class: 'muted small' }, remote ? t('mcp_secret_headers', { names: s.secret_names.join(', ') }) : t('mcp_secrets', { names: s.secret_names.join(', ') })),
    s.error && s.enabled && !needsLogin && h('details', { name: 'mcp-error' }, h('summary', { class: 'err' }, short(s.error, 160)), s.stderr && h('pre', { class: 'wrap' }, s.stderr)),
    authBlock,
    testBlock(mcpTests.get(s.id)),
    needsLogin && !confirming && h('div', { class: 'row' }, act('connect', s.auth === 'expired' ? t('mcp_login_again') : t('btn_connect'), () => connectMCP(s), 'primary')),
    confirming
      ? h('div', { class: 'row' }, h('span', { class: 'small' }, t('mcp_remove_confirm')),
        act('confirm-remove', t('btn_remove'), async () => {
          mcpConfirmRemove.delete(s.id)
          await rpc('mcp.remove', { id: s.id })
        }, 'link'),
        btn('cancel-remove', t('btn_cancel'), () => { mcpConfirmRemove.delete(s.id); renderMCP() }, 'link'))
      : h('div', { class: 'row' },
        act('test', t('mcp_test'), async () => {
          mcpTests.set(s.id, 'loading')
          renderMCP()
          mcpTests.set(s.id, await rpc('mcp.test', { id: s.id }))
        }, 'link'),
        remote && s.enabled && !needsLogin && s.auth !== 'connected' && act('connect', t('btn_connect'), () => connectMCP(s), 'link'),
        remote && s.auth === 'connected' && act('disconnect', t('mcp_disconnect'), () => rpc('mcp.disconnect', { id: s.id }), 'link'),
        act('toggle', s.enabled ? t('mcp_turn_off') : t('mcp_turn_on'), () => rpc('mcp.save', { ...formParams(s), enabled: !s.enabled }), 'link'),
        btn('edit', t('btn_edit'), () => { mcpForm = formFrom(s); mcpFormError = ''; renderMCP() }, 'link'),
        btn('remove', t('btn_remove'), () => { mcpConfirmRemove.add(s.id); renderMCP() }, 'link')))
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
  const paste = h('textarea', { name: 'mcp-paste', rows: 3, placeholder: t('mcp_paste_placeholder') })
  const remote = f.kind === 'remote'
  const secretRows = f.secrets.map((x, i) => {
    const value = h('input', { name: `mcp-secret-value-${i}`, type: 'password', autocomplete: 'off', placeholder: x.saved ? t('mcp_secret_saved') : t('mcp_secret_value_ph') })
    value.value = x.value
    value.addEventListener('input', () => (x.value = value.value))
    const nameEl = h('input', { name: `mcp-secret-name-${i}`, placeholder: remote ? 'Authorization' : t('mcp_secret_name_ph'), disabled: x.saved })
    nameEl.value = x.name
    nameEl.addEventListener('input', () => (x.name = nameEl.value))
    return h('div', { class: 'row secret', 'data-removed': String(x.remove) },
      h('div', { style: 'flex:1' }, nameEl), h('div', { style: 'flex:2' }, value),
      btn(`mcp-secret-remove-${i}`, x.remove ? t('mcp_keep') : t('btn_remove'), () => {
        if (x.saved) x.remove = !x.remove
        else f.secrets.splice(i, 1)
        renderMCP()
      }, 'link'))
  })
  const saveBtn = btn('mcp-save', f.id ? t('btn_save') : t('catalog_add'), async () => {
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
  const kinds = h('div', { class: 'row', name: 'mcp-kind' }, kindBtn('remote', t('mcp_kind_remote')), kindBtn('local', t('mcp_kind_local')))
  return h('div', { class: 'card', name: 'mcp-form', 'data-kind': f.kind },
    h('h2', {}, f.id ? t('mcp_edit_title') : t('mcp_add_title')),
    !f.id && h('details', { name: 'mcp-paste-box' }, h('summary', {}, t('mcp_paste')),
      paste, btn('mcp-paste-apply', t('mcp_paste_apply'), () => {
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
    field('mcp-name', t('mcp_name'), input('mcp-name', f.name, { placeholder: t('mcp_name_ph') })),
    remote && field('mcp-url', t('mcp_url'), input('mcp-url', f.url, { placeholder: t('mcp_url_ph'), type: 'url' })),
    remote && h('p', { class: 'muted small' }, t('mcp_url_note')),
    remote && field('mcp-headers', t('mcp_headers'), area('mcp-headers', f.headers, '')),
    !remote && field('mcp-command', t('mcp_command'), input('mcp-command', f.command, { placeholder: t('mcp_command_ph') })),
    !remote && field('mcp-args', t('mcp_args'), area('mcp-args', f.args, t('mcp_args_ph'))),
    !remote && field('mcp-env', t('mcp_env'), area('mcp-env', f.env, '')),
    h('div', { class: 'field' }, h('span', {}, remote ? t('mcp_secret_headers_label') : t('mcp_secrets_label')), ...secretRows,
      btn('mcp-secret-add', remote ? t('mcp_add_secret_header') : t('mcp_add_secret'), () => { f.secrets.push({ name: '', value: '', saved: false, remove: false }); renderMCP() }, 'link')),
    !mcp.secretsSupported && h('p', { class: 'small caution' }, t('mcp_no_keyring')),
    mcpFormError && h('p', { class: 'err small', name: 'mcp-form-error' }, mcpFormError),
    h('div', { class: 'row grow' }, saveBtn, btn('mcp-cancel', t('btn_cancel'), () => { mcpForm = null; mcpFormError = ''; renderMCP() })))
}

function renderMCP() {
  if (showing !== 'mcp') return
  const box = $('#view-mcp')
  // No redibujar el formulario mientras se escribe en él.
  const focused = document.activeElement
  const typing = mcpForm && box.contains(focused) && focused.closest('[name=mcp-form]') && /INPUT|TEXTAREA/.test(focused.tagName)
  if (typing) return
  box.replaceChildren(...kids(
    h('p', { class: 'muted small' }, t('mcp_intro')),
    moreDetail(t('mcp_intro_detail')),
    mcp.error && h('p', { class: 'err small' }, mcp.error),
    mcp.loaded && !mcp.servers.length && !mcpForm && h('p', { class: 'muted', name: 'mcp-empty' }, t('mcp_empty')),
    mcpCatalog.open && !mcpForm ? null : mcp.servers.map(serverCard),
    mcpForm ? formCard()
      : mcpCatalog.open ? catalogView()
      : h('div', { class: 'row' },
        btn('mcp-catalog-open', t('catalog_title'), openCatalog, 'primary'),
        btn('mcp-add', t('mcp_add_manual'), () => { mcpForm = blankForm(); mcpFormError = ''; renderMCP() }))))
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
      globalError = t('global_mode_failed', { error: errText(err) })
    }
    again()
  }
  const shown = confirmingGlobalNoAsk ? 'no_ask' : globalMode.mode
  const radios = Object.entries(PERM_TEXT()).map(([m, [title]]) => {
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
    h('p', { class: 'small' }, t('global_mode_label')),
    ...radios,
    confirmingGlobalNoAsk && h('div', { class: 'card', name: 'default-no-ask-confirm' },
      h('p', { class: 'small' }, permRisk()),
    moreDetail(t('perm_risk_detail')),
      h('div', { class: 'row grow' },
        btn('confirm-default-no-ask', t('btn_enable_no_ask'), () => set('no_ask'), 'primary'),
        btn('cancel-default-no-ask', t('btn_cancel'), () => { confirmingGlobalNoAsk = false; again() }))),
    (globalError || globalMode.error) && h('p', { class: 'err small', name: 'global-error' }, globalError || globalMode.error)))
  $('#import-box').replaceChildren(h('div', { class: 'row' }, btn('import-chat', t('import_chat_btn'), () => { startImport(); setView('chat') })))
}

// Ajustes → Vista (TASK-064): pasos con su detalle técnico a la vista.
function renderViewBox() {
  const input = h('input', { type: 'checkbox', name: 'tech-detail', checked: techDetail })
  // Solo un clic de una persona (el change que sigue a un click() de script
  // también llega como confiable).
  input.addEventListener('click', (e) => {
    if (!e.isTrusted) return e.preventDefault()
    chrome.storage.local.set({ techDetail: input.checked })
  })
  $('#view-box').replaceChildren(h('label', { class: 'check' }, input,
    h('span', {}, h('b', {}, t('tech_detail')), h('span', { class: 'desc' }, t('tech_detail_desc')))))
}

function setTechDetail(on) {
  techDetail = !!on
  body.dataset.techDetail = techDetail ? 'yes' : 'no'
  renderViewBox()
  lastChatKey = lastTurnKey = ''
  if (view) render()
}
chrome.storage.local.get('techDetail').then((x) => setTechDetail(x.techDetail)).catch(() => {})
chrome.storage.onChanged.addListener((changes, area) => {
  if (area === 'local' && changes.techDetail) setTechDetail(changes.techDetail.newValue)
})

// ---- Ejemplos del estado vacío (TASK-061) --------------------------------------
// Tres pedidos que se pueden pulsar (llenan el cuadro, no envían), distintos
// si la carpeta del chat está vacía, tiene documentos o es un proyecto de
// programación (chats.folder_kind). Un chat que aún no existe tendrá su
// carpeta propia, vacía.

const EXAMPLES = () => ({
  empty: [t('ex_empty_1'), t('ex_empty_2'), t('ex_empty_3')],
  documents: [t('ex_docs_1'), t('ex_docs_2'), t('ex_docs_3')],
  code: [t('ex_code_1'), t('ex_code_2'), t('ex_code_3')],
})
const folderKinds = new Map() // `${chatId}|${carpeta}` → tipo | 'loading'

function folderKindOf(v) {
  if (!v.chatId) return 'empty'
  const key = `${v.chatId}|${v.chat?.workdir ?? ''}`
  const known = folderKinds.get(key)
  if (known) return known === 'loading' ? null : known
  folderKinds.set(key, 'loading')
  rpc('chats.folder_kind', { chat_id: v.chatId }).then((r) => r.kind, () => 'empty').then((kind) => {
    folderKinds.set(key, EXAMPLES()[kind] ? kind : 'empty')
    if (view) renderChat()
  })
  return null
}

// ---- Primer uso guiado (TASK-061) ---------------------------------------------
// Una vez por instalación (chrome.storage.local.firstRun), en lugar del panel:
// qué es Agent Helper, el aviso de datos del sitio, el modo de envío (D10: se
// pregunta siempre, con "Aprobar y enviar" marcada y el riesgo del automático
// a la vista) y una tarea de ejemplo en una carpeta de práctica. Se puede
// saltar y volver a ver desde Ajustes → Ayuda.

let firstRun = { open: false, step: 'intro', steps: null, mode: 'approve', error: '', busy: false }
let lastFirstRunKey = ''

function openFirstRun() {
  firstRun = { open: true, step: 'intro', steps: null, mode: view?.send?.mode ?? 'approve', error: '', busy: false }
  closeOverlays()
  setView('chat')
  body.dataset.firstrun = 'yes'
  $('#view-firstrun').classList.remove('hidden')
  lastFirstRunKey = ''
  renderFirstRun()
}

function finishFirstRun(how) {
  chrome.storage.local.set({ firstRun: { doneAt: Date.now(), how } })
  firstRun = { ...firstRun, open: false }
  delete body.dataset.firstrun
  $('#view-firstrun').classList.add('hidden')
  $('#view-firstrun').replaceChildren()
  setView('chat')
  lastChatKey = ''
  if (view) render()
}

// Los pasos se deciden al empezar, con lo que dice la página: el aviso de
// datos solo si el sitio lo pide y aún no se aceptó.
function firstRunNext() {
  const steps = firstRun.steps ?? ['intro', ...kids(view?.send?.notice && 'data', view?.send && 'send', view?.send && 'example')]
  const next = steps[steps.indexOf(firstRun.step) + 1]
  if (!next) return finishFirstRun('done')
  firstRun = { ...firstRun, steps, step: next, error: '', busy: false }
  renderFirstRun()
}

// Una orden al script de contenido desde la guía: deshabilita, y al volver
// sigue o muestra el error.
async function firstRunCmd(name, args, then) {
  firstRun = { ...firstRun, busy: true, error: '' }
  renderFirstRun()
  const err = await cmd(name, args)
  firstRun = { ...firstRun, busy: false, error: err ?? '' }
  if (err) return renderFirstRun()
  then()
}

function renderFirstRun() {
  if (!firstRun.open) return
  const s = view?.send
  const key = JSON.stringify([firstRun, s, !!view, AHI18n.lang])
  if (key === lastFirstRunKey) return
  lastFirstRunKey = key
  body.dataset.firstrunStep = firstRun.step
  const skip = btn('fr-skip', t('fr_skip'), () => finishFirstRun('skipped'))
  const err = firstRun.error && h('p', { class: 'err small', name: 'fr-error' }, firstRun.error)
  const n = firstRun.steps ? firstRun.steps.indexOf(firstRun.step) : 0
  const count = n > 0 && h('p', { class: 'muted small', name: 'fr-count' }, t('fr_step', { n, total: firstRun.steps.length - 1 }))
  const primary = (name, text, fn) => {
    const b = btn(name, text, fn, 'primary')
    b.disabled = firstRun.busy
    return b
  }
  let content
  switch (firstRun.step) {
    case 'intro': {
      const start = primary('fr-start', t('fr_start'), firstRunNext)
      start.disabled = !view
      content = [h('h1', {}, t('fr_intro_title')),
        h('div', { class: 'fr-body' }, h('p', {}, t('fr_intro_1')), h('p', { class: 'muted' }, t('fr_intro_2'))),
        !view && h('p', { class: 'muted small', name: 'fr-wait' }, t('fr_wait_page')),
        h('div', { class: 'row' }, start, skip)]
      break
    }
    case 'data': {
      const d = dataNotice(s?.notice || s?.site)
      content = [h('h1', {}, t('notice_before', { site: s?.label ?? '' })),
        d && h('div', { class: 'fr-body' }, h('p', { name: 'data-short' }, d.short), moreDetail(...d.detail)),
        h('div', { class: 'row' }, primary('fr-ack', t('notice_ack', { site: s?.label ?? '' }), () => firstRunCmd('ackNotice', { acknowledged: true }, firstRunNext)), skip)]
      break
    }
    case 'send': {
      const radios = Object.entries(MODE_TEXT()).map(([mode, [title, desc]]) => {
        const off = mode === 'auto' && !s?.autoAllowed
        const input = h('input', { type: 'radio', name: 'fr-mode', value: mode, checked: firstRun.mode === mode, disabled: off })
        input.addEventListener('change', (e) => {
          if (!e.isTrusted) return
          firstRun = { ...firstRun, mode, error: '' }
          renderFirstRun()
        })
        // El riesgo del automático siempre a la vista (D10); elegido, el
        // aviso entero con el nombre del sitio.
        const chosen = mode === 'auto' && firstRun.mode === 'auto'
        return h('label', { class: 'check', 'data-mode': mode }, input,
          h('span', {}, h('b', {}, title),
            h('span', { class: 'desc' }, desc),
            mode === 'auto' && h('span', { class: 'desc risk', name: chosen ? 'fr-auto-risk' : null }, chosen ? riskText(s?.label ?? '') : t('mode_auto_risk')),
            off && h('span', { class: 'desc' }, t('mode_unavailable'))))
      })
      const auto = firstRun.mode === 'auto'
      content = [h('h1', {}, t('fr_send_title')),
        h('p', {}, t('fr_send_intro')),
        h('div', { class: 'fr-modes' }, ...radios),
        h('p', { class: 'muted small' }, t('fr_send_later')),
        h('div', { class: 'row' },
          primary('fr-send', auto ? t('btn_enable_auto') : t('fr_use_mode', { mode: MODE_TEXT()[firstRun.mode][0] }),
            () => firstRunCmd('setSendMode', { mode: firstRun.mode, acknowledged: auto }, firstRunNext)),
          skip)]
      break
    }
    case 'example':
      content = [h('h1', {}, t('fr_example_title')),
        h('div', { class: 'fr-body' },
          h('p', {}, t('fr_example_text')),
          h('div', { class: 'bubble user', name: 'fr-goal' }, t('firstrun_example_goal')),
          h('p', { class: 'muted small' }, t('fr_example_note'))),
        h('div', { class: 'row' },
          primary('fr-try', t('fr_example_try'), () => firstRunCmd('practice', {}, () => finishFirstRun('example'))),
          btn('fr-finish', t('fr_finish'), () => finishFirstRun('done')))]
      break
  }
  $('#view-firstrun').replaceChildren(...kids(count, ...content, err))
}

// ---- Dibujo -------------------------------------------------------------------

function render() {
  const v = view
  if (!v) return
  // La página del sitio: nada si está lista; si no, a la línea de estado.
  const [text, cls] = PAGE_TEXT()[v.page.state] ?? [v.page.state, '']
  setStatusItem('page-state', v.page.state === 'ready' ? null : { tone: cls === 'bad' ? 'bad' : '', short: text, detail: [h('p', {}, text)] })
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
  if (showing === 'chat') turnHead()
  renderFirstRun()
}

$('#chat-import').append(importBox)
setInterval(() => showing === 'history' && refreshHistory(), 5_000)

// ---- Idioma (ADR-0048) ----------------------------------------------------------
// Textos fijos de panel.html (data-i18n) y de Ayuda. Al cambiar el idioma en
// Ayuda, todo se vuelve a dibujar sin recargar el panel y el motor lo sabe
// (la página de vuelta de un conector va en ese idioma).

function applyLanguage() {
  document.documentElement.lang = AHI18n.locale
  for (const el of document.querySelectorAll('[data-i18n]')) el.textContent = t(el.dataset.i18n)
  for (const el of document.querySelectorAll('[data-i18n-placeholder]')) el.placeholder = t(el.dataset.i18nPlaceholder)
  for (const el of document.querySelectorAll('[data-i18n-label]')) {
    el.setAttribute('aria-label', t(el.dataset.i18nLabel))
    el.title = t(el.dataset.i18nLabel)
  }
  renderHelpStatic()
  rpc('settings.update', { ui_language: AHI18n.lang }).catch(() => {})
}

AHI18n.onChange(() => {
  applyLanguage()
  lastHeadKey = lastChatKey = lastStatusKey = lastSendKey = lastPermKey = lastGlobalKey = lastFilesKey = lastRulesKey = lastHistKey = lastTurnKey = lastStatusLineKey = lastFirstRunKey = ''
  memoryShown = null
  mcpCatalog.open = false
  renderVersions()
  lastInstallKey = ''
  renderInstall()
  renderViewBox()
  renderPyenv()
  renderNodeenv()
  renderExport()
  renderImport()
  renderMCP()
  renderHistory()
  if (view) render()
  body.dataset.lang = AHI18n.lang
})

AHI18n.load().catch(() => {}).then(() => {
  body.dataset.lang = AHI18n.lang
  applyLanguage()
  setView('chat')
  connect()
  // El primer uso, una vez por instalación (TASK-061).
  chrome.storage.local.get('firstRun').then((x) => !x.firstRun && tabId && openFirstRun()).catch(() => {})
  refreshInfo()
  refreshEnv()
})

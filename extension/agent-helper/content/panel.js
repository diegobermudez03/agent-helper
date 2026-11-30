// Interfaz que la extensión añade a la página del chat (TASK-015): un panel
// flotante y tarjetas de aprobación junto a la respuesta que pidió el cambio.
// Todo vive en shadow DOM para no mezclarse con los estilos del sitio.
//
// Los botones solo responden a clics reales (event.isTrusted): un script de la
// página no puede aprobar un cambio ni empezar una tarea por el usuario.
//
// Para pruebas, el estado queda en atributos del host del panel
// (#agent-helper-root): data-page, data-variant, data-phase, data-run-state y
// data-run-id. Las tarjetas son <agent-helper-card data-action-id>.

const STYLES = `
:host{all:initial}
*{box-sizing:border-box;font:13px/1.4 system-ui,-apple-system,sans-serif}
.box{background:var(--bg);color:var(--fg);border:1px solid var(--line);border-radius:10px;box-shadow:0 6px 24px rgba(0,0,0,.18);padding:12px}
:host{--bg:#fff;--fg:#1d1d1f;--muted:#6b6b70;--line:#d6d6db;--accent:#0b6bcb;--ok:#1a7f37;--bad:#b42318;--add:#e6f4ea;--del:#fdecea;--code:#f6f6f8}
@media (prefers-color-scheme: dark){:host{--bg:#1f1f23;--fg:#ececf1;--muted:#a0a0a8;--line:#3a3a42;--accent:#5aa2ff;--ok:#4ac26b;--bad:#ff7b72;--add:#12361f;--del:#3d1714;--code:#16161a}}
h1{font-weight:600;font-size:13px;margin:0;display:flex;justify-content:space-between;align-items:center;gap:8px}
.badge{font-size:11px;padding:1px 6px;border-radius:99px;border:1px solid var(--line);color:var(--muted);white-space:nowrap}
.badge.ok{color:var(--ok);border-color:var(--ok)}.badge.bad{color:var(--bad);border-color:var(--bad)}
p{margin:8px 0}.muted{color:var(--muted)}.err{color:var(--bad)}
label{display:block;margin:8px 0 4px;color:var(--muted);font-size:12px}
select,input,textarea{width:100%;padding:6px;border:1px solid var(--line);border-radius:6px;background:var(--bg);color:var(--fg)}
textarea{min-height:64px;resize:vertical}
.row{display:flex;gap:6px;margin-top:8px}.row>*{flex:1}
button{cursor:pointer;padding:6px 10px;border-radius:6px;border:1px solid var(--line);background:var(--bg);color:var(--fg)}
button.primary{background:var(--accent);border-color:var(--accent);color:#fff}
button:disabled{opacity:.5;cursor:default}
.final{white-space:pre-wrap;background:var(--code);padding:8px;border-radius:6px;max-height:160px;overflow:auto}
pre{margin:8px 0;max-height:280px;overflow:auto;background:var(--code);border-radius:6px;padding:6px;font:12px/1.4 ui-monospace,Menlo,monospace}
pre span{display:block;white-space:pre;font:inherit}.add{background:var(--add)}.del{background:var(--del)}.hunk{color:var(--muted)}
.hidden{display:none}
`

function h(tag, attrs = {}, ...kids) {
  const el = document.createElement(tag)
  for (const [k, v] of Object.entries(attrs)) {
    if (v == null || v === false) continue
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v)
    else if (k === 'class') el.className = v
    else el.setAttribute(k, v === true ? '' : v)
  }
  el.append(...kids.flat().filter((k) => k != null && k !== false))
  return el
}

// Un manejador que solo corre con clics del usuario.
const trusted = (fn) => (e) => {
  if (!e.isTrusted) return
  fn(e)
}

const PAGE_TEXT = {
  ready: ['Chat listo', 'ok'],
  streaming: ['El chat está respondiendo', ''],
  logged_out: ['Inicia sesión en el chat', 'bad'],
  limit: ['El chat llegó a su límite de uso', 'bad'],
  error: ['El chat mostró un error', 'bad'],
  not_ready: ['El cuadro de texto no está disponible', 'bad'],
  ui_unrecognized: ['No reconozco esta página', 'bad'],
}

function createPanel(handlers) {
  const host = document.createElement('agent-helper-root')
  host.id = 'agent-helper-root'
  // Arriba a la derecha: abajo taparía el botón de enviar del chat cuando el
  // cuadro crece con un mensaje largo.
  host.style.cssText = 'position:fixed;right:16px;top:64px;z-index:2147483647;width:320px;max-width:calc(100vw - 32px);max-height:calc(100vh - 200px);overflow:auto;border-radius:10px'
  const root = host.attachShadow({ mode: 'open' })
  root.append(h('style', {}, STYLES))

  const badge = h('span', { class: 'badge' })
  const view = h('div')
  root.append(h('div', { class: 'box' }, h('h1', {}, 'Agent Helper', badge), view))

  const ensureAttached = () => {
    if (!host.isConnected) document.body.append(host)
  }
  ensureAttached()

  let lastKey = ''
  const render = (key, build) => {
    // Solo redibuja si cambió algo visible: así no se pierde lo que el
    // usuario escribe en los campos entre una consulta y otra.
    if (key === lastKey) return
    lastKey = key
    view.replaceChildren(...build().flat().filter((k) => k != null && k !== false && k !== ""))
  }

  // Botón "Copiar diagnóstico": copia la forma de la página (sin texto de
  // los mensajes) y la deja visible por si el portapapeles no está disponible.
  const diagnoseBlock = () => {
    const out = h('textarea', { name: 'diagnosis', class: 'hidden', readonly: true })
    const note = h('p', { class: 'muted hidden', name: 'diagnosis-note' })
    const b = h('button', { name: 'diagnose' }, 'Copiar diagnóstico de la página')
    b.addEventListener('click', trusted(async () => {
      const text = handlers.onDiagnose()
      out.value = text
      out.classList.remove('hidden')
      note.classList.remove('hidden')
      try {
        await navigator.clipboard.writeText(text)
        note.textContent = 'Copiado. No incluye el texto de tus conversaciones.'
      } catch {
        out.select()
        note.textContent = 'Selecciona el texto de arriba y cópialo. No incluye el texto de tus conversaciones.'
      }
    }))
    return h('div', {}, h('div', { class: 'row' }, b), out, note)
  }

  return {
    host,
    ensureAttached,
    setPage(state, variant) {
      host.dataset.page = state
      host.dataset.variant = variant ?? ''
      const [text, cls] = PAGE_TEXT[state] ?? [state, '']
      badge.textContent = text
      badge.className = 'badge ' + cls
    },
    // Sin ejecución: elegir proyecto, escribir la tarea y empezar.
    showIdle({ projects, projectId, canStart, notice, error }) {
      host.dataset.phase = 'idle'
      delete host.dataset.runState
      delete host.dataset.runId
      render(JSON.stringify(['idle', projects.map((p) => p.id), projectId, canStart, notice, error]), () => {
        const select = h('select', { name: 'project' },
          h('option', { value: '' }, projects.length ? 'Elige una carpeta' : 'Aún no hay carpetas'),
          projects.map((p) => h('option', { value: p.id, selected: p.id === projectId, title: p.root }, p.name)))
        const path = h('input', { name: 'path', placeholder: '/ruta/absoluta/de/la/carpeta' })
        const goal = h('textarea', { name: 'goal', placeholder: '¿Qué quieres que haga en la carpeta?' })
        const start = h('button', { class: 'primary', name: 'start', disabled: !canStart },
          'Preparar el primer mensaje')
        start.addEventListener('click', trusted(() => handlers.onStart(select.value, goal.value)))
        const add = h('button', { name: 'add' }, 'Agregar')
        add.addEventListener('click', trusted(() => handlers.onAddProject(path.value)))
        select.addEventListener('change', () => handlers.onSelectProject(select.value))
        return [
          h('label', {}, 'Carpeta del proyecto'), select,
          h('div', { class: 'row' }, path, h('div', { style: 'flex:0' }, add)),
          h('label', {}, 'Tarea'), goal,
          h('div', { class: 'row' }, start),
          notice && h('p', { class: 'muted' }, notice),
          error && h('p', { class: 'err' }, error),
          diagnoseBlock(),
        ]
      })
    },
    // Con ejecución: estado, qué hacer ahora y botones según la fase.
    showRun({ run, phase, message, error, canInsert, canCancel, canResume, finished }) {
      host.dataset.phase = phase
      host.dataset.runState = run.state
      host.dataset.runId = run.id
      render(JSON.stringify(['run', run.id, run.state, phase, message, error, canInsert, canCancel, canResume, finished, run.final_text, run.reason]), () => {
        const btn = (name, text, fn, primary) => {
          const b = h('button', { name, class: primary ? 'primary' : '' }, text)
          b.addEventListener('click', trusted(fn))
          return b
        }
        return [
          h('p', { class: 'muted', title: run.goal }, 'Tarea: ' + (run.goal.length > 90 ? run.goal.slice(0, 90) + '…' : run.goal)),
          h('p', { name: 'message' }, message),
          run.final_text && h('div', { class: 'final', name: 'final' }, run.final_text),
          run.reason && !run.final_text && h('p', { class: 'muted' }, 'Motivo: ' + run.reason),
          error && h('p', { class: 'err' }, error),
          h('div', { class: 'row' },
            canInsert && btn('insert', 'Insertar el mensaje', handlers.onInsert, true),
            canResume && btn('resume', 'Reintentar', handlers.onResume, true),
            canCancel && btn('cancel', 'Cancelar la tarea', handlers.onCancel),
            finished && btn('new', 'Nueva tarea', handlers.onNewTask, true)),
          diagnoseBlock(),
        ]
      })
    },
  }
}

// Tarjeta de aprobación de un parche, colocada justo después del mensaje del
// chat que lo pidió. Devuelve el elemento (o el ya existente).
function placeCard(anchor, action, onDecide) {
  const id = action.id
  let card = document.querySelector(`agent-helper-card[data-action-id="${CSS_escape(id)}"]`)
  if (card) {
    if (anchor && card.previousElementSibling !== anchor) anchor.after(card)
    return card
  }
  card = document.createElement('agent-helper-card')
  card.dataset.actionId = id
  card.style.cssText = 'display:block;margin:12px 0;max-width:720px'
  const root = card.attachShadow({ mode: 'open' })
  const p = action.proposal
  const lines = (p.diff || '').split('\n').map((l) =>
    h('span', { class: l.startsWith('+') && !l.startsWith('+++') ? 'add' : l.startsWith('-') && !l.startsWith('---') ? 'del' : l.startsWith('@@') ? 'hunk' : '' }, l || ' '))
  const status = h('p', { class: 'muted', name: 'status' })
  const approve = h('button', { class: 'primary', name: 'approve' }, 'Aprobar el cambio')
  const deny = h('button', { name: 'deny' }, 'Rechazar')
  const decide = (yes) => trusted(async () => {
    approve.disabled = deny.disabled = true
    status.textContent = yes ? 'Aplicando…' : 'Rechazando…'
    const err = await onDecide(id, yes)
    if (err) {
      status.textContent = err
      approve.disabled = deny.disabled = false
    } else {
      status.textContent = yes ? 'Aprobado.' : 'Rechazado.'
      card.dataset.decided = yes ? 'approved' : 'denied'
    }
  })
  approve.addEventListener('click', decide(true))
  deny.addEventListener('click', decide(false))
  root.append(h('style', {}, STYLES), h('div', { class: 'box' },
    h('h1', {}, (p.create ? 'Crear ' : 'Cambiar ') + p.path, h('span', { class: 'badge' }, `+${p.added} −${p.removed}`)),
    h('p', { class: 'muted' }, 'Agent Helper quiere escribir en tu carpeta. Revisa el cambio:'),
    h('pre', { name: 'diff' }, lines),
    p.diff_truncated && h('p', { class: 'muted' }, 'El cambio es largo; se muestra recortado.'),
    h('div', { class: 'row' }, approve, deny), status))
  if (anchor) anchor.after(card)
  else document.body.append(card)
  return card
}

const CSS_escape = (s) => (self.CSS?.escape ? self.CSS.escape(s) : String(s).replace(/["\\]/g, '\\$&'))

self.AHPanel = { createPanel, placeCard }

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
.small{font-size:12px}
h1 .title{display:flex;gap:8px;align-items:center}h1 .tools{display:flex;gap:2px}
button.link{border:none;background:none;color:var(--accent);padding:2px 4px}
label.check{display:flex;gap:6px;align-items:flex-start;color:var(--fg);font-size:12px}
label.check input{width:auto;margin:2px 0 0}
ul{margin:6px 0;padding:0 0 0 16px}ul.runs{list-style:none;padding:0}
li.run{border-top:1px solid var(--line);padding:8px 0}li.run .goal{font-weight:600}
li.run button.link{padding:2px 0}li.run ul li{font:12px/1.4 ui-monospace,Menlo,monospace;word-break:break-all}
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

// Resumen de una acción para el historial: herramienta, ruta y resultado.
function actionLine(a) {
  let target = ''
  try {
    const args = JSON.parse(a.args)
    target = args.path ?? args.pattern ?? args.query ?? ''
  } catch {}
  if (a.proposal) target = a.proposal.path
  let result
  if (a.state === 'awaiting_approval') result = 'esperando tu aprobación'
  else if (a.state !== 'done') result = RUN_STATE[a.state] ?? a.state
  else if (a.tool === 'apply_patch') result = { ok: 'aprobado y aplicado', denied: 'rechazado', error: 'falló' }[a.status] ?? a.status
  else result = { ok: 'hecho', denied: 'no permitido', error: 'falló' }[a.status] ?? a.status
  const stats = a.proposal ? ` (+${a.proposal.added} −${a.proposal.removed})` : ''
  return `${a.tool}${target ? ' ' + target : ''}${stats}: ${result}`
}

function createPanel(handlers) {
  const host = document.createElement('agent-helper-root')
  host.id = 'agent-helper-root'
  // Arriba a la derecha: abajo taparía el botón de enviar del chat cuando el
  // cuadro crece con un mensaje largo.
  host.style.cssText = 'position:fixed;right:16px;top:64px;z-index:2147483647;width:340px;max-width:calc(100vw - 32px);max-height:calc(100vh - 200px);overflow:auto;border-radius:10px'
  const root = host.attachShadow({ mode: 'open' })
  root.append(h('style', {}, STYLES))

  const badge = h('span', { class: 'badge' })
  const view = h('div', { name: 'view-task' })
  const hist = h('div', { name: 'view-history', class: 'hidden' })
  const histBtn = h('button', { name: 'tab-history', class: 'link' }, 'Historial')
  const minBtn = h('button', { name: 'collapse', class: 'link', title: 'Minimizar' }, '–')
  let showing = 'task'
  let collapsed = false
  const layout = () => {
    host.dataset.view = collapsed ? 'collapsed' : showing
    view.classList.toggle('hidden', collapsed || showing !== 'task')
    hist.classList.toggle('hidden', collapsed || showing !== 'history')
    histBtn.classList.toggle('hidden', collapsed)
    histBtn.textContent = showing === 'history' ? 'Volver a la tarea' : 'Historial'
    minBtn.textContent = collapsed ? '+' : '–'
    minBtn.title = collapsed ? 'Abrir' : 'Minimizar'
  }
  histBtn.addEventListener('click', trusted(() => {
    showing = showing === 'history' ? 'task' : 'history'
    layout()
    handlers.onView?.(showing)
  }))
  minBtn.addEventListener('click', trusted(() => {
    collapsed = !collapsed
    layout()
    handlers.onCollapse?.(collapsed)
  }))
  root.append(h('div', { class: 'box' }, h('h1', {}, h('span', { class: 'title' }, 'Agent Helper', badge), h('span', { class: 'tools' }, histBtn, minBtn)), view, hist))
  layout()

  const ensureAttached = () => {
    if (!host.isConnected) document.body.append(host)
  }
  ensureAttached()

  // Redibuja solo si cambió algo visible, y conserva lo que el usuario
  // escribió en los campos (y las casillas que tocó) entre una vista y otra.
  const renderer = (container) => {
    let lastKey = ''
    return (key, build) => {
      if (key === lastKey) return
      lastKey = key
      const kept = new Map()
      for (const e of container.querySelectorAll('input[name], textarea[name], select[name]')) {
        if (e.type === 'checkbox') {
          if (e.dataset.touched) kept.set(e.name, e.checked)
        } else if (e.value && e.dataset.keep !== 'no') kept.set(e.name, e.value)
      }
      container.replaceChildren(...build().flat().filter((k) => k != null && k !== false && k !== ''))
      for (const e of container.querySelectorAll('input[name], textarea[name]')) {
        if (!kept.has(e.name)) continue
        if (e.type === 'checkbox') {
          e.checked = kept.get(e.name)
          e.dataset.touched = '1'
        } else e.value = kept.get(e.name)
      }
    }
  }
  const render = renderer(view)
  const renderHist = renderer(hist)

  // Texto copiable: lo deja visible por si el portapapeles no está disponible.
  const copyBlock = (name, label, getText, done) => {
    const out = h('textarea', { name, class: 'hidden', readonly: true, 'data-keep': 'no' })
    const note = h('p', { class: 'muted hidden', name: name + '-note' })
    const b = h('button', { name: 'copy-' + name }, label)
    b.addEventListener('click', trusted(async () => {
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
    }))
    return h('div', {}, h('div', { class: 'row' }, b), out, note)
  }
  // Botón "Copiar diagnóstico": la forma de la página, sin texto de los mensajes.
  const diagnoseBlock = () =>
    copyBlock('diagnosis', 'Copiar diagnóstico de la página', async () => handlers.onDiagnose(), 'No incluye el texto de tus conversaciones.')

  // Detalle de acciones abierto en el historial (sobrevive a los redibujos).
  const details = new Map() // runId → acciones | 'loading' | mensaje de error

  return {
    host,
    ensureAttached,
    setCollapsed(v) {
      collapsed = !!v
      layout()
    },
    setPage(state, variant) {
      host.dataset.page = state
      host.dataset.variant = variant ?? ''
      const [text, cls] = PAGE_TEXT[state] ?? [state, '']
      badge.textContent = text
      badge.className = 'badge ' + cls
    },
    // Sin ejecución: elegir proyecto, escribir la tarea y empezar.
    showIdle({ projects, projectId, canStart, notice, error, picking, typePath, earlierTasks, summaryDefault }) {
      host.dataset.phase = 'idle'
      delete host.dataset.runState
      delete host.dataset.runId
      const current = projects.find((p) => p.id === projectId)
      render(JSON.stringify(['idle', projects.map((p) => p.id), projectId, canStart, notice, error, picking, typePath, earlierTasks, summaryDefault]), () => {
        const select = h('select', { name: 'project' },
          h('option', { value: '' }, projects.length ? 'Elige una carpeta' : 'Aún no hay carpetas'),
          projects.map((p) => h('option', { value: p.id, selected: p.id === projectId, title: p.root }, p.name)))
        select.addEventListener('change', () => handlers.onSelectProject(select.value))
        const pick = h('button', { name: 'pick', disabled: picking }, picking ? 'Elige la carpeta en la ventana…' : 'Agregar carpeta…')
        pick.addEventListener('click', trusted(() => handlers.onPickFolder()))
        const typeLink = h('button', { name: 'type-path', class: 'link' }, typePath ? 'Ocultar' : 'Escribir la ruta')
        typeLink.addEventListener('click', trusted(() => handlers.onTypePath(!typePath)))
        let pathRow = null
        if (typePath) {
          const path = h('input', { name: 'path', placeholder: '/ruta/absoluta/de/la/carpeta' })
          const add = h('button', { name: 'add' }, 'Agregar')
          add.addEventListener('click', trusted(() => handlers.onAddProject(path.value)))
          pathRow = h('div', { class: 'row' }, path, h('div', { style: 'flex:0' }, add))
        }
        let summary = null
        if (current && earlierTasks > 0) {
          const box = h('input', { type: 'checkbox', name: 'with-summary', checked: summaryDefault })
          box.addEventListener('change', () => (box.dataset.touched = '1'))
          summary = h('label', { class: 'check' }, box,
            `Contarle a este chat lo hecho antes en esta carpeta (${plural(earlierTasks, 'tarea', 'tareas')})`)
        }
        const goal = h('textarea', { name: 'goal', placeholder: '¿Qué quieres que haga en la carpeta?' })
        const start = h('button', { class: 'primary', name: 'start', disabled: !canStart },
          'Preparar el primer mensaje')
        start.addEventListener('click', trusted(() =>
          handlers.onStart(select.value, goal.value, !!view.querySelector('[name=with-summary]')?.checked)))
        return [
          h('label', {}, 'Carpeta del proyecto'), select,
          current && h('p', { class: 'muted small', name: 'root', title: current.root }, current.root),
          h('div', { class: 'row' }, pick, h('div', { style: 'flex:0' }, typeLink)),
          pathRow,
          h('label', {}, 'Tarea'), goal,
          summary,
          h('div', { class: 'row' }, start),
          notice && h('p', { class: 'muted' }, notice),
          error && h('p', { class: 'err' }, error),
          diagnoseBlock(),
        ]
      })
    },
    // Con ejecución: estado, qué hacer ahora y botones según la fase.
    showRun({ run, project, phase, message, error, canInsert, canCancel, canResume, finished }) {
      host.dataset.phase = phase
      host.dataset.runState = run.state
      host.dataset.runId = run.id
      render(JSON.stringify(['run', run.id, run.state, project?.id, phase, message, error, canInsert, canCancel, canResume, finished, run.final_text, run.reason]), () => {
        const btn = (name, text, fn, primary) => {
          const b = h('button', { name, class: primary ? 'primary' : '' }, text)
          b.addEventListener('click', trusted(fn))
          return b
        }
        const goal = run.goal ?? ''
        return [
          project && h('p', { class: 'muted small', name: 'run-project', title: project.root }, 'Carpeta: ' + project.name),
          h('p', { class: 'muted', title: goal }, 'Tarea: ' + short(goal, 90)),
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
    // Historial del proyecto: tareas de todos los chats y proveedores, de la
    // más nueva a la más vieja, y el resumen para seguir en otro chat.
    showHistory({ project, runs, total, chatId, error }) {
      histBtn.textContent = showing === 'history' ? 'Volver a la tarea' : total ? `Historial (${total})` : 'Historial'
      const detailKey = [...details].map(([id, v]) => [id, Array.isArray(v) ? v.length : v])
      renderHist(JSON.stringify(['hist', project?.id, runs.map((r) => [r.id, r.state, r.changes_applied, r.changes_denied, r.actions]), total, chatId, error, detailKey]), () => {
        if (!project) return [h('p', { class: 'muted' }, 'Elige una carpeta para ver su historial.')]
        const items = runs.map((r) => {
          const d = details.get(r.id)
          const toggle = h('button', { name: 'details', class: 'link' }, d ? 'Ocultar acciones' : 'Ver acciones')
          toggle.addEventListener('click', trusted(async () => {
            if (details.has(r.id)) {
              details.delete(r.id)
              return handlers.onHistoryChanged()
            }
            details.set(r.id, 'loading')
            handlers.onHistoryChanged()
            try {
              details.set(r.id, await handlers.onRunDetails(r.id))
            } catch (err) {
              details.set(r.id, 'No pude leer las acciones: ' + err.message)
            }
            handlers.onHistoryChanged()
          }))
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
              [providerLabel(r.provider), RUN_STATE[r.state] ?? r.state, when(r.created_at), r.chat_id === chatId ? 'este chat' : ''].filter(Boolean).join(' · ')),
            h('div', { class: 'muted small' }, counts.join(' · '), r.with_summary ? ' · empezó con el resumen' : ''),
            toggle, list)
        })
        return [
          h('p', { class: 'muted small', title: project.root }, 'Carpeta: ' + project.name),
          copyBlock('summary', 'Copiar resumen para otro chat', handlers.onSummary,
            'Pégalo al empezar en otro chat para que sepa lo hecho en esta carpeta.'),
          error && h('p', { class: 'err' }, error),
          runs.length
            ? h('ul', { class: 'runs', name: 'runs' }, items)
            : h('p', { class: 'muted', name: 'no-runs' }, 'Aún no hay tareas en esta carpeta.'),
          total > runs.length && h('p', { class: 'muted small' }, `Se muestran las últimas ${runs.length} de ${total}.`),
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

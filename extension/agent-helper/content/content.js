// Controlador de Agent Helper en la página del chat (ADR-0053).
//
// La extensión no es un chat: añade un botón junto al cuadro de texto
// (content/button.js) que decide si el siguiente mensaje se envía bajo el
// protocolo. El ciclo corre en esa misma conversación y el panel lateral
// (sidepanel/) es solo vista: cerrarlo no detiene nada.
//
// Cada ~0,6 s:
//
// 1. Inspecciona la página con el adaptador (content/adapters.js). Si no la
//    reconoce, no escribe nada.
// 2. Si la pestaña tiene una ejecución, la consulta con runs.get y:
//    - awaiting_reply: escribe Run.PendingPrompt en el cuadro del chat y lo
//      envía según el ajuste "envío automático". Cuando la respuesta del
//      chat termina, la entrega con runs.reply {run_id, step, text}.
//    - awaiting_approval: el panel muestra el diff, el comando o la acción.
//    - al terminar (la IA respondió en prosa, sin bloque de llamadas), la
//      suelta y no escribe nada más: esa respuesta ya es para la persona.
// 3. Publica una vista a los paneles conectados y al botón de la página.
//
// Envío con protocolo: con el botón encendido, el siguiente envío de la
// persona (clic en enviar o Enter) se intercepta: la extensión se queda con
// el texto del cuadro, pide runs.start {goal, folder, provider} y escribe en
// el cuadro el primer mensaje del motor (aviso + marca + instrucciones +
// pedido). El botón se apaga: el modo normal es conversar.
//
// Carpeta por conversación: chrome.storage.local.folders guarda la última
// carpeta de cada conversación (clave: sitio + id de conversación). Sin
// registro, la carpeta por defecto de los ajustes del motor.
//
// La persona escribe a mano durante el ciclo: un mensaje del usuario sin la
// marca del protocolo lo detiene (runs.cancel user_took_over). Lo hecho
// queda y se puede deshacer desde el panel.
//
// Si el sitio no deja enviar (límite de uso, conversación llena, error), el
// ciclo se detiene y lo dice en el panel: no se abre nada nuevo.
//
// Sin camuflaje: un clic de DOM y nada más.
//
// Panel ↔ página: el panel abre un puerto 'ah-panel' (chrome.tabs.connect) y
// recibe {type: 'view', view}; manda {type: 'cmd', id, name, ...} y recibe
// {type: 'ack', id, error?} (y {type: 'diagnosis', text} si lo pidió).
;(() => {
  if (window.top !== window || document.getElementById('agent-helper-root')) return

  const { inspectPage, insertText, composerText, messageText, pageSignature, markOf, conversationKey, clickSend, ADAPTERS } = self.AH

  const TICK_MS = 600
  const FINISHED = new Set(['completed', 'cancelled', 'failed'])
  const SEND_CONFIRM_MS = 4000 // tras el clic, cuánto esperar a que el chat lo muestre
  const BUTTON_WAIT_MS = 5000 // cuánto esperar a que aparezca el botón de enviar
  const PREVIEW_CHARS = 20000 // texto del mensaje que se muestra en el panel
  const SETTINGS_MS = 3000 // cada cuánto se vuelven a leer los ajustes del motor
  const send = (msg) => chrome.runtime.sendMessage(msg)

  // Fases en las que el mensaje del paso se muestra en el panel para revisarlo.
  const SHOW_PENDING = new Set(['approve_send', 'countdown', 'send_stopped'])

  const PAGE_WAIT = {
    ui_unrecognized: 'No se reconoce esta página del chat.',
    logged_out: 'Inicia sesión en el chat.',
    limit: 'El chat llegó a su límite de uso.',
    streaming: 'El chat está respondiendo…',
    error: 'El chat mostró un error.',
    not_ready: 'El cuadro de texto no está listo.',
    too_long: 'El chat dice que el mensaje es demasiado largo.',
    conv_full: 'La conversación llegó a su límite.',
  }

  async function rpc(method, params) {
    const r = await send({ type: 'rpc', method, params })
    if (!r) throw Object.assign(new Error('la extensión no respondió'), { code: 'internal' })
    if (r.error) throw Object.assign(new Error(r.error.message), { code: r.error.code })
    return r.result
  }

  // Exclusión mutua entre el ciclo y las órdenes del panel: las dos cambian
  // `tab` tras esperar al motor.
  let chain = Promise.resolve()
  const locked = (fn) => {
    const p = chain.then(fn)
    chain = p.catch(() => {})
    return p
  }

  const button = self.AHButton.createButton({ onToggle: () => locked(toggleArmed) })
  let tabId = null
  let tab = null
  let started = false
  const saveTab = () => send({ type: 'tab:set', value: tab })
  const idleTab = () => ({ conv: tab?.conv, armed: false })

  let detail = null // RunDetail de la ejecución de la pestaña
  let active = null // fase de la ejecución en curso
  let runError = ''
  let folderError = ''
  let settingsError = ''
  let insertRequested = false
  let lastReply = null // {step, text}: la respuesta se entrega cuando deja de cambiar

  // ---- Ajustes del motor y carpeta ------------------------------------------

  let settings = null
  let settingsAt = 0
  async function refreshSettings(force) {
    if (!force && settings && Date.now() - settingsAt < SETTINGS_MS) return
    settingsAt = Date.now()
    try {
      settings = await rpc('settings.get', {})
      settingsError = ''
    } catch (err) {
      settingsError = 'No se pudo leer los ajustes del motor: ' + err.message
    }
  }

  const autoSend = () => !!settings?.auto_send
  const delayMs = () => Math.max(3, Number(settings?.message_delay_seconds) || 5) * 1000

  // Carpetas recordadas por conversación (sitio + conversación del sitio).
  let folders = {}
  let rejected = {} // sitio → por qué no acepta el clic de la extensión
  const convKey = (page) => `${page.site ?? ''}|${conversationKey()}`
  const folderFor = (page) => folders[convKey(page)] || settings?.workdir || ''
  const folderSource = (page) => (folders[convKey(page)] ? 'conversation' : settings?.workdir ? 'default' : '')

  async function setFolder(path) {
    const page = inspectPage()
    folders = { ...folders, [convKey(page)]: path }
    await chrome.storage.local.set({ folders })
    folderError = ''
  }

  async function rejectSite(site, why) {
    rejected = { ...rejected, [site]: why }
    await chrome.storage.local.set({ rejected })
  }

  async function clearRejected(site) {
    const next = { ...rejected }
    delete next[site]
    rejected = next
    await chrome.storage.local.set({ rejected })
  }

  const rejectedText = (site) => ({
    send_not_accepted: 'El sitio no aceptó el envío de la extensión: pulsa enviar tú.',
    no_send_button: 'No se encontró el botón de enviar: pulsa enviar tú.',
  })[rejected[site]] ?? ''

  chrome.storage.onChanged.addListener((changes, area) => {
    if (area !== 'local') return
    if (changes.folders) folders = changes.folders.newValue ?? {}
    if (changes.rejected) rejected = changes.rejected.newValue ?? {}
    if (started) tick()
  })

  // ---- El botón: encender, apagar e interceptar el envío ---------------------

  async function toggleArmed() {
    if (tab?.runId) {
      folderError = 'Hay un ciclo en curso en esta conversación.'
      return
    }
    const page = inspectPage()
    await refreshSettings()
    if (!tab?.armed && !folderFor(page)) {
      folderError = 'Elige una carpeta de trabajo en el panel antes de empezar.'
      publish(page)
      return
    }
    folderError = ''
    tab = { ...(tab ?? {}), conv: conversationKey(), armed: !tab?.armed }
    await saveTab()
    publish(page)
  }

  // El siguiente envío de la persona con el botón encendido: la extensión se
  // queda con el texto y abre el ciclo. Se escucha en captura para llegar
  // antes que el sitio.
  function intercept(e) {
    if (!started || !e.isTrusted || !tab?.armed || tab?.runId || tab?.goal) return false
    const page = inspectPage()
    if (!page.composer) return false
    const text = composerText(page.composer).trim()
    if (!text) return false
    e.preventDefault()
    e.stopPropagation()
    e.stopImmediatePropagation()
    // El cuadro se vacía ya: el mensaje que se envía es el del motor.
    insertText(page.composer, '')
    locked(async () => {
      tab = { ...tab, armed: false, goal: text, conv: conversationKey() }
      await saveTab()
    }).then(() => tick())
    return true
  }

  document.addEventListener('click', (e) => {
    if (!tab?.armed || e.target?.closest?.('agent-helper-root')) return
    const page = inspectPage()
    const b = page.variant?.sendButton?.()
    if (b && (e.target === b || b.contains(e.target))) intercept(e)
  }, true)

  document.addEventListener('keydown', (e) => {
    if (!tab?.armed || e.key !== 'Enter' || e.shiftKey || e.altKey || e.ctrlKey || e.metaKey || e.isComposing) return
    const page = inspectPage()
    if (!page.composer || !(e.target === page.composer || page.composer.contains(e.target))) return
    intercept(e)
  }, true)

  // ---- Empezar el ciclo ------------------------------------------------------

  async function startRun(page) {
    const goal = tab.goal
    const folder = folderFor(page)
    if (!folder) {
      folderError = 'Elige una carpeta de trabajo en el panel.'
      return
    }
    if (!page.adapter) {
      runError = 'No se reconoce este sitio.'
      return
    }
    let run
    try {
      run = await rpc('runs.start', { goal, folder, provider: page.adapter.provider })
    } catch (err) {
      runError = 'No se pudo empezar el ciclo: ' + err.message
      // El texto vuelve al cuadro para que no se pierda.
      if (page.composer && !composerText(page.composer).trim()) insertText(page.composer, goal)
      tab = idleTab()
      await saveTab()
      return
    }
    runError = ''
    folderError = ''
    lastReply = null
    tab = { conv: conversationKey(), armed: false, runId: run.id }
    await saveTab()
  }

  // ---- Ejecución en curso ----------------------------------------------------

  function insert(page, run) {
    insertRequested = false
    if (!insertText(page.composer, run.pending_prompt)) {
      runError = 'No se pudo escribir el mensaje en el cuadro del chat.'
      return false
    }
    runError = ''
    return true
  }

  const lastUserKey = (v) => {
    const users = v.messages('user')
    if (!users.length) return null
    return (v.keyOf?.(users.at(-1))) || '#' + (users.length - 1)
  }

  // Ejecución esperando la respuesta del chat. Devuelve [fase, mensaje, opciones].
  async function awaitingReply(page, run) {
    const step = run.step_count
    if (run.reply_delivered || tab.deliveredStep === step) return ['delivered', 'Leyendo la respuesta…']
    if (!page.variant || page.state === 'not_ready' || page.state === 'logged_out')
      return ['waiting_page', PAGE_WAIT[page.state]]
    const v = page.variant
    if (tab.insertedStep !== step) {
      // El sitio no deja enviar: el ciclo se detiene y lo dice (ADR-0053).
      if (page.state === 'limit' || page.state === 'conv_full') return ['blocked', PAGE_WAIT[page.state], { blocked: true }]
      if (page.state !== 'ready' && page.state !== 'too_long') return ['waiting_page', PAGE_WAIT[page.state]]
      if (composerText(page.composer).trim() && !insertRequested)
        return ['composer_busy', 'Hay texto tuyo en el cuadro: envíalo o bórralo.', { canInsert: true }]
      if (!insert(page, run)) return ['insert_failed', 'No se pudo escribir el mensaje en el cuadro.', { canInsert: true }]
      tab = { ...tab, insertedStep: step, readyAt: Date.now(), baseUserKey: lastUserKey(v), clicked: null }
      lastReply = null
      await saveTab()
      return beforeSend(page, run)
    }
    const users = v.messages('user')
    const sentKey = lastUserKey(v)
    if (!sentKey || sentKey === tab.baseUserKey) {
      if (page.state === 'limit') return ['blocked', PAGE_WAIT.limit, { blocked: true }]
      // Aún no se envió. Si el usuario borró el texto (o recargó la página),
      // ofrecer escribirlo otra vez.
      if (insertRequested && page.state === 'ready' && insert(page, run)) {
        tab = { ...tab, clicked: null }
        await saveTab()
        return beforeSend(page, run)
      }
      if (!composerText(page.composer).trim()) {
        // La extensión acaba de pulsar enviar: el chat puede tardar en mostrarlo.
        if (tab.clicked?.step === step && Date.now() - tab.clicked.at < 3 * SEND_CONFIRM_MS) return ['sending', 'Enviando el mensaje…']
        return ['reinsert', 'El mensaje ya no está en el cuadro.', { canInsert: true }]
      }
      return beforeSend(page, run)
    }
    // El último mensaje del usuario no es el de este paso: la persona siguió
    // escribiendo a mano. Su respuesta no es del protocolo y el ciclo se
    // detiene.
    const lastUser = users.at(-1)
    const mark = markOf(lastUser)
    if (!mark || mark.run !== run.id || mark.step !== step + 1) return ['took_over', 'Seguiste escribiendo en el chat.']
    const replies = v.messages('assistant').filter((a) => lastUser.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING)
    if (!replies.length) {
      if (page.state === 'limit' || page.state === 'conv_full' || page.state === 'error' || page.state === 'too_long')
        return ['blocked', PAGE_WAIT[page.state], { blocked: true }]
      return ['waiting_reply', 'Esperando la respuesta de la IA…']
    }
    if (page.state === 'streaming') return ['reply_streaming', 'La IA está respondiendo…']
    const text = messageText(replies.at(-1))
    if (!text) return ['waiting_reply', 'Esperando la respuesta de la IA…']
    if (lastReply?.step !== step || lastReply.text !== text) {
      lastReply = { step, text }
      return ['reply_streaming', 'La IA está respondiendo…']
    }
    try {
      await rpc('runs.reply', { run_id: run.id, step, text })
    } catch (err) {
      // wrong_state: ya se entregó o la ejecución avanzó; la siguiente
      // consulta lo muestra.
      if (err.code !== 'wrong_state') {
        runError = 'No se pudo entregar la respuesta al motor: ' + err.message
        return ['reply_failed', 'No se pudo entregar la respuesta.']
      }
    }
    tab = { ...tab, deliveredStep: step }
    await saveTab()
    return ['delivered', 'Leyendo la respuesta…']
  }

  // La persona escribió en el chat durante el ciclo: se cancela (lo hecho
  // queda y se puede deshacer) y la pestaña queda libre.
  async function userTookOver(run) {
    try {
      await rpc('runs.cancel', { run_id: run.id, reason: 'user_took_over' })
    } catch (err) {
      if (err.code !== 'wrong_state' && err.code !== 'not_found') {
        active = { runId: run.id, state: run.state, phase: 'engine_error', message: 'Seguiste escribiendo en el chat.', error: err.message, canCancel: true }
        return
      }
    }
    tab = idleTab()
    await saveTab()
    active = null
    runError = ''
    lastReply = null
    await showFinished(run.id)
  }

  // El panel muestra el ciclo que acaba de cancelarse, con su aviso.
  async function showFinished(runId) {
    try {
      detail = await rpc('runs.get', { run_id: runId })
    } catch {
      detail = null
    }
  }

  // El mensaje del paso está en el cuadro y no se ha enviado: según el ajuste
  // de envío, lo envía la extensión (con su cuenta regresiva) o la persona lo
  // aprueba en el panel.
  async function beforeSend(page, run) {
    const step = run.step_count
    const manual = ['prompt_inserted', 'Revisa el mensaje y pulsa enviar en el chat.']
    if (tab.clicked?.step === step) {
      if (Date.now() - tab.clicked.at < SEND_CONFIRM_MS) return ['sending', 'Enviando el mensaje…']
      // Pasó el plazo, el texto sigue en el cuadro y el chat no muestra el
      // mensaje: el sitio no acepta el envío de la extensión. No se insiste
      // (podría duplicar el mensaje).
      await rejectSite(page.site, 'send_not_accepted')
      return manual
    }
    if (rejected[page.site]) return manual
    if (tab.hold) return ['send_stopped', 'Envío detenido.', { canContinue: true }]
    if (!autoSend() && tab.approvedStep !== step)
      return ['approve_send', 'Revisa el mensaje y envíalo al chat.', { canApproveSend: true }]
    // El intervalo empieza cuando el mensaje queda listo. El primer mensaje
    // del ciclo lo acaba de escribir la persona.
    const sendAt = (tab.readyAt ?? 0) + (step === 0 ? 0 : delayMs())
    if (Date.now() < sendAt) return ['countdown', 'Enviando en unos segundos…', { sendAt, canStop: true }]
    if (page.state !== 'ready' && page.state !== 'too_long') return ['waiting_page', PAGE_WAIT[page.state] ?? 'El chat no está listo.']
    const b = page.variant.sendButton?.()
    if (!b || b.disabled) {
      if (Date.now() - sendAt > BUTTON_WAIT_MS) {
        await rejectSite(page.site, 'no_send_button')
        return manual
      }
      return ['sending', 'Enviando el mensaje…']
    }
    // Se guarda antes de pulsar: si la página se recarga a mitad, no se
    // vuelve a pulsar sin comprobar.
    tab = { ...tab, clicked: { step, at: Date.now() } }
    await saveTab()
    clickSend(page.variant)
    return ['sending', 'Enviando el mensaje…']
  }

  function waitingText(actions) {
    const waiting = actions.filter((a) => a.state === 'awaiting_approval')
    if (waiting.some((a) => a.command)) return 'Quiere ejecutar un comando: decide en el panel.'
    if (waiting.some((a) => a.proposal)) return 'Quiere cambiar archivos: decide en el panel.'
    if (waiting.some((a) => a.effect)) return 'Quiere hacer algo en tu equipo: decide en el panel.'
    return 'Esperando tu decisión en el panel.'
  }

  async function withRun(page) {
    let d
    try {
      d = await rpc('runs.get', { run_id: tab.runId })
    } catch (err) {
      if (err.code === 'not_found') {
        tab = idleTab()
        await saveTab()
        active = null
        detail = null
        return
      }
      active = { runId: tab.runId, state: 'unknown', phase: 'engine_error', message: 'No se pudo hablar con el motor.', error: err.message, canCancel: false }
      return
    }
    detail = d
    const run = d.run
    if (FINISHED.has(run.state)) {
      // El ciclo terminó: la respuesta en prosa ya está en el chat y la
      // pestaña queda libre. El botón vuelve a estar apagado.
      tab = idleTab()
      await saveTab()
      active = null
      runError = ''
      return
    }
    let phase, message, opts = {}
    switch (run.state) {
      case 'awaiting_reply':
        ;[phase, message, opts = {}] = await awaitingReply(page, run)
        if (phase === 'took_over') return userTookOver(run)
        break
      case 'awaiting_approval':
        phase = 'approval'
        message = waitingText(d.actions ?? [])
        break
      case 'created':
      case 'running': {
        phase = 'working'
        const mcp = (d.actions ?? []).find((a) => a.state === 'started' && a.effect?.kind === 'mcp')
        message = run.driver_error ? 'El motor se detuvo: ' + run.driver_error
          : mcp ? `Esperando a ${mcp.effect.server}…`
          : 'Trabajando en tu carpeta…'
        opts = { canResume: !!run.driver_error }
        break
      }
      case 'paused':
        phase = 'paused'
        message = 'Ciclo en pausa.'
        opts = { canResume: true }
        break
      case 'indeterminate':
        phase = 'indeterminate'
        message = 'Una acción quedó a medias: dilo en el panel.'
        break
      default:
        phase = 'unknown'
        message = run.state
    }
    active = {
      runId: run.id, state: run.state, step: run.step_count, phase, message, error: runError,
      canInsert: !!opts.canInsert, canResume: !!opts.canResume, canCancel: true,
      canApproveSend: !!opts.canApproveSend, canStop: !!opts.canStop, canContinue: !!opts.canContinue,
      sendAt: opts.sendAt ?? 0, blocked: !!opts.blocked,
      // El mensaje que se va a enviar, para revisarlo en el panel.
      pending: SHOW_PENDING.has(phase) ? (run.pending_prompt ?? '').slice(0, PREVIEW_CHARS) : '',
      pendingChars: SHOW_PENDING.has(phase) ? (run.pending_prompt ?? '').length : 0,
    }
  }

  // ---- Vista para el panel ----------------------------------------------------

  // Una acción como la ve el panel: la herramienta, su destino y lo que
  // hace falta para la tarjeta de aprobación.
  function actionView(a) {
    let args
    try {
      args = JSON.parse(a.args ?? '{}')
    } catch {
      args = {}
    }
    const files = args.files ?? args.paths
    const target = args.path ?? args.file ?? args.dir ?? args.url
      ?? (Array.isArray(files) ? files.join(', ') : files) ?? args.name ?? args.tool ?? ''
    return {
      id: a.id, step: a.step, idx: a.idx, tool: a.tool, state: a.state, status: a.status,
      target: String(target ?? ''), query: String(args.query ?? args.pattern ?? ''),
      count: Array.isArray(files) ? files.length : 0,
      error: a.error, reason: a.reason, auto_approved: a.auto_approved, guard: a.guard,
      proposal: a.proposal, command: a.command, effect: a.effect, progress: a.progress,
    }
  }

  function runView() {
    if (!detail) return null
    const r = detail.run
    return {
      id: r.id, goal: r.goal, state: r.state, reason: r.reason, final_text: r.final_text,
      step_count: r.step_count, workdir: r.workdir, created_at: r.created_at,
      undone_at: r.undone_at, undo: r.undo,
      actions: (detail.actions ?? []).map(actionView),
      processes: detail.processes ?? [],
    }
  }

  function buildView(page) {
    return {
      page: { state: page.state, variant: page.variant?.name ?? '', site: page.site ?? '', label: page.adapter?.label ?? '' },
      armed: !!tab?.armed,
      folder: folderFor(page),
      folderSource: folderSource(page),
      folderError,
      settings: settings ?? null,
      settingsError,
      rejected: rejectedText(page.site),
      run: runView(),
      active,
      error: '',
    }
  }

  const ports = new Set()
  let lastViewKey = ''
  function publish(page) {
    const view = buildView(page)
    const key = JSON.stringify(view)
    if (key !== lastViewKey) {
      lastViewKey = key
      for (const p of ports) {
        try {
          p.postMessage({ type: 'view', view })
        } catch {}
      }
    }
    // El botón de la página: encendido o apagado, y qué pasa ahora.
    button.place(page.composer)
    const title = tab?.armed
      ? 'El siguiente mensaje lo trabaja Agent Helper en tu equipo. Pulsa para apagarlo.'
      : 'Enciéndelo y el siguiente mensaje lo trabaja Agent Helper en tu equipo.'
    const tone = active && ['approval', 'indeterminate', 'approve_send', 'prompt_inserted', 'reinsert', 'composer_busy', 'blocked', 'engine_error'].includes(active.phase) ? 'bad' : ''
    button.set({
      tabId, page: page.state, variant: page.variant?.name, armed: tab?.armed ? 'yes' : 'no',
      phase: active?.phase ?? 'idle', runState: active?.state, runId: active?.runId,
    }, {
      armed: !!tab?.armed,
      folder: baseName(folderFor(page)),
      title,
      message: active?.message ?? (page.state === 'ui_unrecognized' ? PAGE_WAIT.ui_unrecognized : folderError),
      tone,
    })
  }

  const baseName = (p) => String(p ?? '').split(/[\\/]/).filter(Boolean).pop() ?? ''

  // ---- Órdenes del panel -------------------------------------------------------

  async function command(m, port) {
    const page = inspectPage()
    switch (m.name) {
      case 'setArmed':
        if (!!tab?.armed !== !!m.on) await toggleArmed()
        return
      case 'setFolder':
        await setFolder(String(m.path ?? ''))
        return
      case 'refreshSettings':
        await refreshSettings(true)
        return
      case 'clearRejected':
        await clearRejected(page.site)
        return
      case 'insert':
        insertRequested = true
        return
      case 'approveSend':
        if (!tab?.runId) throw new Error('no hay ningún ciclo en curso')
        tab = { ...tab, approvedStep: m.step, hold: false }
        await saveTab()
        return
      case 'stopSend':
        tab = { ...tab, hold: true }
        await saveTab()
        return
      case 'continueSend':
        tab = { ...tab, hold: false, readyAt: Date.now() }
        await saveTab()
        return
      case 'resume':
        await rpc('runs.resume', { run_id: tab?.runId })
        return
      case 'cancel':
        if (!tab?.runId) return
        try {
          await rpc('runs.cancel', { run_id: tab.runId })
        } catch (err) {
          if (err.code !== 'wrong_state' && err.code !== 'not_found') throw err
        }
        {
          const id = tab.runId
          tab = idleTab()
          await saveTab()
          active = null
          await showFinished(id)
        }
        return
      case 'decide':
        await rpc('runs.decide', { run_id: m.runId, action_id: m.actionId, approve: !!m.approve, reason: m.reason ?? '' })
        return
      case 'decideAll':
        await rpc('runs.decide_all', { run_id: m.runId, action_ids: m.actionIds })
        return
      case 'resolve':
        await rpc('runs.resolve', { run_id: m.runId, action_id: m.actionId, applied: !!m.applied })
        return
      case 'diagnosis':
        port.postMessage({ type: 'diagnosis', text: pageSignature() })
        return
      default:
        throw new Error('orden desconocida: ' + m.name)
    }
  }

  chrome.runtime.onConnect.addListener((port) => {
    if (port.name !== 'ah-panel') return
    ports.add(port)
    port.onDisconnect.addListener(() => ports.delete(port))
    port.onMessage.addListener((m) => {
      if (m?.type !== 'cmd') return
      locked(async () => {
        try {
          await command(m, port)
          port.postMessage({ type: 'ack', id: m.id })
        } catch (err) {
          port.postMessage({ type: 'ack', id: m.id, error: String(err?.message ?? err) })
        }
      }).then(() => tick())
    })
    lastViewKey = ''
    if (started) tick()
  })

  // ---- Ciclo --------------------------------------------------------------------

  let timer = null
  let queued = false
  function tick() {
    if (queued) return
    queued = true
    clearTimeout(timer)
    locked(async () => {
      queued = false
      try {
        button.ensureAttached()
        const page = inspectPage()
        await refreshSettings()
        // Otra conversación del sitio: el botón vuelve a estar apagado y la
        // carpeta es la que se recuerda de esa conversación.
        const conv = conversationKey()
        if (tab?.conv !== conv) {
          if (tab?.runId) {
            // La conversación recibió su id al enviar el primer mensaje: la
            // carpeta elegida se recuerda también con la clave nueva.
            const prev = folders[`${page.site ?? ''}|${tab.conv}`]
            if (prev) await setFolder(prev)
            tab = { ...tab, conv }
          } else {
            tab = { conv, armed: false }
            detail = null
          }
          await saveTab()
        }
        if (!tab?.runId && tab?.goal) await startRun(page)
        if (tab?.runId) await withRun(page)
        else {
          // Sin ciclo en curso, el panel sigue mostrando el último que
          // terminó (respuesta, archivos y deshacer) hasta que empiece otro
          // o la pestaña cambie de conversación.
          active = null
          if (!detail || !FINISHED.has(detail.run.state)) detail = null
        }
        publish(page)
      } catch (err) {
        console.warn('agent-helper', err)
      }
    }).finally(() => {
      clearTimeout(timer)
      timer = setTimeout(tick, TICK_MS)
    })
  }

  Promise.all([send({ type: 'hello' }), send({ type: 'tab:get' }), chrome.storage.local.get(['folders', 'rejected'])]).then(([hello, r, local]) => {
    tabId = hello?.tabId ?? null
    tab = r?.value ?? null
    folders = local.folders ?? {}
    rejected = local.rejected ?? {}
    started = true
    tick()
  })
})()

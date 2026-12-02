// Controlador del modo asistido en la página del chat (TASK-015, ADR-0011,
// ADR-0012). Cada ~0,6 s:
//
// 1. Inspecciona la página con el adaptador (adapters.js). Si no la reconoce,
//    no escribe nada.
// 2. Si la pestaña tiene una ejecución, la consulta con runs.get y:
//    - awaiting_reply: escribe Run.PendingPrompt en el cuadro del chat (si
//      está vacío) y espera. Cuando aparece un mensaje nuevo del usuario (lo
//      envió él) y luego la respuesta del chat termina, la entrega con
//      runs.reply {run_id, step: Run.StepCount, text}.
//    - awaiting_approval: pone la tarjeta con el diff junto a la respuesta
//      que pidió el cambio.
//    - el resto: muestra el estado en el panel.
//
// 3. Mantiene el historial del proyecto (projects.history: tareas de todos
//    los chats y proveedores) en la vista "Historial" del panel (TASK-016).
//
// Nunca pulsa enviar ni simula Enter. El estado de la pestaña vive en el
// service worker (sobrevive a recargas): runId, chatId, projectId,
// insertedStep (paso cuyo texto ya se escribió), baseUserKey (último mensaje
// del usuario al escribirlo), deliveredStep y anchorKey (mensaje del
// asistente que se entregó, donde van las tarjetas). Los mensajes se
// identifican por su id (adapter keyOf) y, si la variante no tiene, por su
// posición.
;(() => {
  if (window.top !== window || document.getElementById('agent-helper-root')) return

  const TICK_MS = 600
  const send = (msg) => chrome.runtime.sendMessage(msg)

  async function rpc(method, params) {
    const r = await send({ type: 'rpc', method, params })
    if (!r) throw Object.assign(new Error('no answer from the extension'), { code: 'internal' })
    if (r.error) throw Object.assign(new Error(r.error.message), { code: r.error.code })
    return r.result
  }
  const saveTab = () => send({ type: 'tab:set', value: tab })

  let tab = null
  let projects = []
  let projectId = ''
  let projectsAt = 0
  let idleError = ''
  let runError = ''
  let insertRequested = false
  let lastReply = null // {step, text}: la respuesta se entrega cuando deja de cambiar
  let picking = false // el diálogo de carpetas del sistema está abierto
  let typePath = false // mostrar el campo para escribir la ruta
  let history = { projectId: '', runs: [], total: 0, at: 0, error: '' }
  let lastRunState = ''

  // El proyecto de la pestaña: el de su ejecución, o el elegido en el panel.
  // Elegir otro proyecto suelta el chat del motor de la pestaña (era de otro
  // proyecto); la conversación del proveedor sigue siendo la misma.
  async function selectProject(id) {
    projectId = id
    chrome.storage.local.set({ lastProject: id })
    if (!tab?.runId && tab?.projectId !== id) {
      tab = id ? { projectId: id } : null
      await saveTab()
    }
    history.at = 0
  }

  async function addProject(path) {
    idleError = ''
    try {
      const p = await rpc('projects.add', { root: path.trim() })
      projectsAt = 0
      typePath = false
      await selectProject(p.id)
    } catch (err) {
      idleError = 'No pude agregar la carpeta: ' + err.message
    }
  }

  const panel = createPanel({
    async onSelectProject(id) {
      await selectProject(id)
      tick()
    },
    async onAddProject(path) {
      await addProject(path)
      tick()
    },
    // Diálogo de carpetas del sistema, abierto por el host (host.pick_folder).
    async onPickFolder() {
      idleError = ''
      picking = true
      tick()
      try {
        const r = await rpc('host.pick_folder', { prompt: 'Elige la carpeta en la que Agent Helper puede trabajar' })
        if (r.path) await addProject(r.path)
      } catch (err) {
        if (err.code === 'unsupported') {
          typePath = true
          idleError = 'No puedo abrir el selector de carpetas en este equipo. Escribe la ruta de la carpeta.'
        } else if (err.code === 'busy') idleError = 'Ya hay una ventana abierta para elegir la carpeta.'
        else idleError = 'No pude abrir el selector de carpetas: ' + err.message
      } finally {
        picking = false
      }
      tick()
    },
    onTypePath(v) {
      typePath = v
      tick()
    },
    onView() {
      history.at = 0
      tick()
    },
    onCollapse(v) {
      chrome.storage.local.set({ panelCollapsed: v })
    },
    onHistoryChanged: () => tick(),
    onRunDetails: async (runId) => (await rpc('runs.get', { run_id: runId })).actions ?? [],
    onSummary: async () => (await rpc('projects.summary', { project_id: history.projectId })).text,
    async onStart(id, goal, withSummary) {
      idleError = ''
      goal = goal.trim()
      const page = inspectPage()
      if (!id || !goal) idleError = 'Elige una carpeta y escribe la tarea.'
      else if (page.state !== 'ready') idleError = 'El chat no está listo.'
      if (idleError) return tick()
      try {
        let chatId = tab?.projectId === id ? tab.chatId : null
        const newChat = async () =>
          (await rpc('chats.create', { project_id: id, title: goal.slice(0, 60), provider: page.adapter.provider })).id
        if (!chatId) chatId = await newChat()
        // Protocolo v2: las instrucciones van una vez por conversación. Si la
        // conversación de la página no muestra ninguna marca nuestra (otra
        // conversación, o ChatGPT desmontó los mensajes viejos), se envían
        // completas otra vez: cuesta texto, no mensajes.
        const fresh = !page.variant.messages('user').some((m) => V2_MARK.test(m.textContent))
        let run
        try {
          run = await rpc('runs.start', { chat_id: chatId, goal, with_summary: withSummary, fresh_conversation: fresh })
        } catch (err) {
          if (err.code !== 'chat_busy' && err.code !== 'not_found') throw err
          chatId = await newChat()
          run = await rpc('runs.start', { chat_id: chatId, goal, with_summary: withSummary })
        }
        tab = { runId: run.id, chatId, projectId: id }
        await saveTab()
        history.at = 0
      } catch (err) {
        idleError = 'No pude empezar la tarea: ' + err.message
      }
      tick()
    },
    onDiagnose: () => pageSignature(),
    onInsert() {
      insertRequested = true
      tick()
    },
    async onCancel() {
      try {
        await rpc('runs.cancel', { run_id: tab.runId })
      } catch (err) {
        runError = 'No pude cancelar: ' + err.message
      }
      tick()
    },
    async onResume() {
      try {
        await rpc('runs.resume', { run_id: tab.runId })
      } catch (err) {
        runError = 'No pude reintentar: ' + err.message
      }
      tick()
    },
    async onNewTask() {
      tab = { chatId: tab.chatId, projectId: tab.projectId }
      projectId = tab.projectId ?? projectId
      runError = ''
      await saveTab()
      tick()
    },
  })

  // Marca del protocolo v2 al principio de cada mensaje del motor (ADR-0018).
  const V2_MARK = /^\[agent-helper:2 run=[A-Za-z0-9_]{1,64} step=[1-9]\d{0,5}\]/m

  const PAGE_WAIT = {
    ui_unrecognized: 'No reconozco esta página del chat, así que no escribiré nada en ella.',
    logged_out: 'Inicia sesión en el chat para continuar.',
    limit: 'El chat llegó a su límite de uso. Continúa cuando vuelva a estar disponible.',
    streaming: 'Espera a que el chat termine de responder.',
    error: 'El chat mostró un error. Reinténtalo en el chat.',
    not_ready: 'Abre una conversación del chat para continuar.',
    too_long: 'El chat rechazó el último mensaje por largo.',
    too_long_stuck: 'El chat rechaza el mensaje por largo y no se puede partir más. Cancela la tarea y pídela en partes más pequeñas.',
  }

  async function refreshProjects() {
    if (Date.now() - projectsAt <= 10_000) return
    try {
      projects = (await rpc('projects.list', {})).projects ?? []
      projectsAt = Date.now()
      if (!projectId) projectId = (await chrome.storage.local.get('lastProject')).lastProject ?? ''
      if (!projects.some((p) => p.id === projectId)) projectId = ''
      if (idleError.startsWith('No pude hablar')) idleError = ''
    } catch (err) {
      idleError = 'No pude hablar con el motor de Agent Helper: ' + err.message
    }
  }

  // Historial del proyecto de la pestaña, cada ~5 s o al cambiar algo.
  async function refreshHistory() {
    const id = tab?.runId ? tab.projectId : projectId
    if (!id) history = { projectId: '', runs: [], total: 0, at: Date.now(), error: '' }
    else if (id !== history.projectId || Date.now() - history.at > 5_000) {
      try {
        const r = await rpc('projects.history', { project_id: id, limit: 30 })
        history = { projectId: id, runs: r.runs ?? [], total: r.total ?? 0, at: Date.now(), error: '' }
      } catch (err) {
        const runs = history.projectId === id ? history.runs : []
        history = { projectId: id, runs, total: runs.length, at: Date.now(), error: 'No pude leer el historial: ' + err.message }
      }
    }
    panel.showHistory({
      project: projects.find((p) => p.id === history.projectId) ?? null,
      runs: history.runs,
      total: history.total,
      chatId: tab?.chatId ?? '',
      error: history.error,
    })
  }

  async function idle(page) {
    const earlier = history.projectId === projectId ? history.total : 0
    panel.showIdle({
      projects,
      projectId,
      canStart: page.state === 'ready',
      notice: page.state === 'ready' ? '' : PAGE_WAIT[page.state],
      error: idleError,
      picking,
      typePath,
      earlierTasks: earlier,
      // Si este chat ya trabajó en la carpeta, ya lo sabe.
      summaryDefault: earlier > 0 && !(tab?.chatId && tab.projectId === projectId),
    })
  }

  function insert(page, run) {
    insertRequested = false
    if (!insertText(page.composer, run.pending_prompt)) {
      runError = 'No pude escribir en el cuadro del chat. Pulsa "Insertar el mensaje" para reintentar.'
      return false
    }
    runError = ''
    return true
  }

  const keyAt = (v, nodes, i) => (i >= 0 && nodes[i] && v.keyOf?.(nodes[i])) || '#' + i
  const lastUserKey = (v) => {
    const users = v.messages('user')
    return users.length ? keyAt(v, users, users.length - 1) : null
  }

  // Ejecución esperando la respuesta del chat. Devuelve [fase, mensaje, opciones].
  async function awaitingReply(page, run) {
    const step = run.step_count
    if (run.reply_delivered || tab.deliveredStep === step) return ['delivered', 'Leyendo la respuesta del chat…']
    if (!page.variant || page.state === 'not_ready' || page.state === 'logged_out' || page.state === 'limit')
      return ['waiting_page', PAGE_WAIT[page.state]]
    const v = page.variant
    if (tab.insertedStep !== step) {
      // too_long: el aviso del mensaje rechazado sigue en la página, pero el
      // cuadro sirve para el mensaje rehecho.
      if (page.state !== 'ready' && page.state !== 'too_long') return ['waiting_page', PAGE_WAIT[page.state]]
      if (composerText(page.composer).trim() && !insertRequested)
        return ['composer_busy', 'El cuadro del chat tiene texto. Pulsa "Insertar el mensaje" para reemplazarlo.', { canInsert: true }]
      if (!insert(page, run)) return ['insert_failed', 'No se escribió el mensaje.', { canInsert: true }]
      tab = { ...tab, insertedStep: step, baseUserKey: lastUserKey(v) }
      lastReply = null
      await saveTab()
      return ['prompt_inserted', 'Revisa el mensaje en el cuadro del chat y pulsa enviar.']
    }
    const users = v.messages('user')
    const sentKey = lastUserKey(v)
    if (!sentKey || sentKey === tab.baseUserKey) {
      // Aún no lo envía. Si borró el texto (o recargó la página), ofrecer
      // escribirlo otra vez.
      if (insertRequested && page.state === 'ready' && insert(page, run))
        return ['prompt_inserted', 'Revisa el mensaje en el cuadro del chat y pulsa enviar.']
      if (!composerText(page.composer).trim())
        return ['reinsert', 'El mensaje ya no está en el cuadro del chat.', { canInsert: true }]
      return ['prompt_inserted', 'Revisa el mensaje en el cuadro del chat y pulsa enviar.']
    }
    // Respuestas: mensajes del asistente después del que envió el usuario.
    const lastUser = users.at(-1)
    const all = v.messages('assistant')
    const replies = all.filter((a) => lastUser.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING)
    if (!replies.length) {
      if (page.state === 'too_long') return messageTooLong(v, run)
      if (page.state === 'error') return ['chat_error', PAGE_WAIT.error]
      return ['waiting_reply', 'Esperando la respuesta del chat…']
    }
    if (page.state === 'streaming') return ['reply_streaming', 'El chat está respondiendo…']
    const text = messageText(replies.at(-1))
    if (!text) return ['waiting_reply', 'Esperando la respuesta del chat…']
    if (lastReply?.step !== step || lastReply.text !== text) {
      lastReply = { step, text }
      return ['reply_streaming', 'El chat está respondiendo…']
    }
    try {
      await rpc('runs.reply', { run_id: run.id, step, text })
    } catch (err) {
      // wrong_state: ya se entregó o la ejecución avanzó; la siguiente
      // consulta lo muestra.
      if (err.code !== 'wrong_state') {
        runError = 'No pude entregar la respuesta: ' + err.message
        return ['reply_failed', 'La respuesta del chat no llegó al motor.']
      }
    }
    tab = { ...tab, deliveredStep: step, anchorKey: keyAt(v, all, all.indexOf(replies.at(-1))) }
    await saveTab()
    return ['delivered', 'Leyendo la respuesta del chat…']
  }

  // El chat rechazó el mensaje por largo (protocolo v2): el motor baja el
  // tope de mensaje y vuelve a armar el texto, con los resultados recortados
  // (la IA lee el resto con read_output). Luego se escribe de nuevo.
  async function messageTooLong(v, run) {
    const step = run.step_count
    if (tab.tooLongStuck === step) return ['chat_error', PAGE_WAIT.too_long_stuck]
    try {
      await rpc('runs.message_too_long', { run_id: run.id, step })
    } catch (err) {
      if (err.code !== 'wrong_state') {
        runError = 'No pude pedir un mensaje más corto: ' + err.message
        return ['reply_failed', 'El chat rechazó el mensaje por largo.']
      }
      tab = { ...tab, tooLongStuck: step }
      await saveTab()
      return ['chat_error', PAGE_WAIT.too_long_stuck]
    }
    tab = { ...tab, insertedStep: null, baseUserKey: lastUserKey(v) }
    await saveTab()
    return ['too_long', 'El chat rechazó el mensaje por largo. Preparo uno más corto…']
  }

  function approvals(page, run, actions) {
    const waiting = actions.filter((a) => a.state === 'awaiting_approval' && a.proposal)
    const v = page.variant
    const msgs = v?.messages('assistant') ?? []
    const anchor = msgs.find((m, i) => keyAt(v, msgs, i) === tab.anchorKey) ?? msgs.at(-1) ?? null
    for (const a of waiting) {
      placeCard(anchor, a, async (actionId, approve) => {
        try {
          await rpc('runs.decide', { run_id: run.id, action_id: actionId, approve })
          setTimeout(tick, 50)
          return null
        } catch (err) {
          return 'No se pudo registrar: ' + err.message
        }
      })
    }
    return waiting.length
  }

  async function withRun(page) {
    let detail
    try {
      detail = await rpc('runs.get', { run_id: tab.runId })
    } catch (err) {
      if (err.code === 'not_found') {
        tab = { chatId: tab.chatId, projectId: tab.projectId }
        await saveTab()
        return idle(page)
      }
      runError = 'No pude hablar con el motor de Agent Helper: ' + err.message
      panel.showRun({ run: { id: tab.runId, state: 'unknown', goal: '' }, phase: 'engine_error', message: '', error: runError })
      return
    }
    const run = detail.run
    let phase, message, opts = {}
    switch (run.state) {
      case 'awaiting_reply':
        ;[phase, message, opts = {}] = await awaitingReply(page, run)
        break
      case 'awaiting_approval': {
        const n = approvals(page, run, detail.actions ?? [])
        phase = 'approval'
        message = n
          ? 'Revisa el cambio propuesto en el chat y apruébalo o recházalo.'
          : 'Esperando una decisión sobre una acción.'
        break
      }
      case 'created':
      case 'running':
        phase = 'working'
        message = run.driver_error ? 'Se detuvo: ' + run.driver_error : 'Trabajando en tu carpeta…'
        opts = { canResume: !!run.driver_error }
        break
      case 'paused':
        phase = 'paused'
        message = 'La tarea está en pausa.'
        opts = { canResume: true }
        break
      case 'indeterminate':
        phase = 'indeterminate'
        message = 'Una acción quedó a medias y hay que revisarla en la consola de Agent Helper.'
        break
      case 'completed':
        phase = 'done'
        message = 'Tarea terminada.'
        break
      case 'cancelled':
        phase = 'cancelled'
        message = 'Tarea cancelada.'
        break
      default:
        phase = 'failed'
        message = 'La tarea falló.'
    }
    const finished = ['completed', 'cancelled', 'failed'].includes(run.state)
    if (finished) runError = ''
    if (run.state !== lastRunState) {
      lastRunState = run.state
      history.at = 0
    }
    panel.showRun({
      run,
      project: projects.find((p) => p.id === tab.projectId) ?? null,
      phase,
      message,
      error: runError,
      canInsert: !!opts.canInsert,
      canResume: !!opts.canResume,
      canCancel: !finished,
      finished,
    })
  }

  let busy = false
  let timer = null
  async function tick() {
    clearTimeout(timer)
    if (busy) {
      timer = setTimeout(tick, 100)
      return
    }
    busy = true
    try {
      panel.ensureAttached()
      const page = inspectPage()
      panel.setPage(page.state, page.variant?.name)
      await refreshProjects()
      if (!tab?.runId) await idle(page)
      else await withRun(page)
      await refreshHistory()
    } catch (err) {
      console.warn('agent-helper', err)
    } finally {
      busy = false
      timer = setTimeout(tick, TICK_MS)
    }
  }

  Promise.all([send({ type: 'tab:get' }), chrome.storage.local.get('panelCollapsed')]).then(([r, prefs]) => {
    tab = r?.value ?? null
    projectId = tab?.projectId ?? ''
    panel.setCollapsed(!!prefs.panelCollapsed)
    tick()
  })
})()

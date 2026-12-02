// Controlador de Agent Helper en la página del chat (TASK-015, TASK-020,
// ADR-0011, ADR-0016, ADR-0018). La interfaz es el panel lateral de Chrome
// (sidepanel/); este script hace el trabajo en la página y vive aunque el
// panel esté cerrado. Cada ~0,6 s:
//
// 1. Inspecciona la página con el adaptador (adapters.js). Si no la reconoce,
//    no escribe nada.
// 2. Sigue la conversación: si la pestaña muestra otra conversación del sitio
//    (pestaña nueva, recarga en otra, navegación), la reconoce por las marcas
//    del protocolo v2 en los mensajes del usuario y adopta su chat del motor;
//    sin marcas, empieza un chat nuevo en el mismo proyecto.
// 3. Si la pestaña tiene una ejecución, la consulta con runs.get y:
//    - awaiting_reply: escribe Run.PendingPrompt en el cuadro del chat (si
//      está vacío) y espera. Cuando aparece un mensaje nuevo del usuario (lo
//      envió él) y luego la respuesta del chat termina, la entrega con
//      runs.reply {run_id, step: Run.StepCount, text}.
//    - awaiting_approval: el panel muestra el diff con aprobar y rechazar.
//    - al terminar, la suelta: el siguiente mensaje abre otro ciclo en el
//      mismo chat.
// 4. Publica una vista (proyecto, chat con sus ciclos y pasos, fase actual)
//    a los paneles conectados y al indicador de la página.
//
// Nunca pulsa enviar ni simula Enter. El estado de la pestaña vive en el
// service worker (sobrevive a recargas): chatId, projectId, conv
// (conversación del sitio), runId (ejecución sin terminar), insertedStep
// (paso cuyo texto ya se escribió), baseUserKey (último mensaje del usuario al
// escribirlo), deliveredStep, tooLongStuck y dismissed (propuestas de memoria
// descartadas). Los mensajes se identifican por su id (adapter keyOf) y, si la
// variante no tiene, por su posición.
//
// Panel ↔ página: el panel abre un puerto 'ah-panel' (chrome.tabs.connect) y
// recibe {type: 'view', view}; manda {type: 'cmd', id, name, ...} y recibe
// {type: 'ack', id, error?} (y {type: 'diagnosis', text} si lo pidió).
;(() => {
  if (window.top !== window || document.getElementById('agent-helper-root')) return

  const TICK_MS = 600
  const CHAT_RUNS = 20 // ciclos del chat que se muestran en el panel
  const FINISHED = new Set(['completed', 'cancelled', 'failed'])
  const send = (msg) => chrome.runtime.sendMessage(msg)

  async function rpc(method, params) {
    const r = await send({ type: 'rpc', method, params })
    if (!r) throw Object.assign(new Error('no answer from the extension'), { code: 'internal' })
    if (r.error) throw Object.assign(new Error(r.error.message), { code: r.error.code })
    return r.result
  }

  const indicator = createIndicator()
  let tabId = null
  let tab = null
  const saveTab = () => send({ type: 'tab:set', value: tab })
  const projectId = () => tab?.projectId ?? ''
  // La pestaña sin ejecución en curso: mismo chat, proyecto y conversación.
  const idleTab = () => ({ chatId: tab?.chatId, projectId: tab?.projectId, conv: tab?.conv, dismissed: tab?.dismissed })

  let projects = []
  let projectsAt = 0
  let project = null // ProjectDetail del proyecto de la pestaña
  let projectAt = 0
  let earlier = { projectId: '', total: 0, at: 0 } // tareas anteriores del proyecto
  let chat = { id: '', runs: [], at: 0 } // runs.list del chat de la pestaña
  const details = new Map() // runId → {updatedAt, run, actions}
  const notFound = new Set() // marcas de ejecuciones que este motor no conoce
  let active = null // fase de la ejecución en curso
  let engineError = ''
  let runError = ''
  let insertRequested = false
  let lastReply = null // {step, text}: la respuesta se entrega cuando deja de cambiar
  let picking = false // el diálogo de carpetas del sistema está abierto
  let typePath = false // mostrar el campo para escribir la ruta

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

  // Exclusión mutua entre el ciclo y las órdenes del panel: las dos cambian
  // `tab` tras esperar al motor.
  let chain = Promise.resolve()
  const locked = (fn) => {
    const p = chain.then(fn)
    chain = p.catch(() => {})
    return p
  }

  // ---- Proyecto y carpeta -------------------------------------------------

  async function selectProject(id) {
    chrome.storage.local.set({ lastProject: id })
    if (tab?.runId) return 'Espera a que termine la tarea en curso para cambiar de proyecto.'
    // El chat del motor es de un proyecto: cambiar de proyecto empieza otro
    // chat. La conversación del proveedor sigue siendo la misma.
    if (projectId() !== id) tab = { projectId: id, conv: tab?.conv }
    project = null
    projectAt = 0
    earlier.at = 0
    await saveTab()
    return null
  }

  async function createProject(name) {
    name = String(name ?? '').trim()
    if (!name) return 'Escribe el nombre del proyecto.'
    const p = await rpc('projects.create', { name })
    projectsAt = 0
    return selectProject(p.id)
  }

  async function setFolder(path) {
    if (!projectId()) return 'Elige un proyecto primero.'
    await rpc('projects.update', { project_id: projectId(), workdir: path })
    typePath = false
    projectsAt = projectAt = 0
    return null
  }

  // Diálogo de carpetas del sistema, abierto por el host (host.pick_folder).
  // Fuera del candado: el usuario puede tardar minutos en elegir.
  async function pickFolder() {
    if (!projectId()) return 'Elige un proyecto primero.'
    picking = true
    tick()
    try {
      const r = await rpc('host.pick_folder', { prompt: 'Elige la carpeta en la que Agent Helper puede trabajar' })
      if (r.path) return await locked(() => setFolder(r.path))
      return null
    } catch (err) {
      if (err.code === 'unsupported') {
        typePath = true
        return 'No puedo abrir el selector de carpetas en este equipo. Escribe la ruta de la carpeta.'
      }
      if (err.code === 'busy') return 'Ya hay una ventana abierta para elegir la carpeta.'
      return 'No pude abrir el selector de carpetas: ' + err.message
    } finally {
      picking = false
    }
  }

  async function refreshProjects() {
    if (Date.now() - projectsAt <= 10_000) return
    try {
      projects = (await rpc('projects.list', {})).projects ?? []
      projectsAt = Date.now()
      if (projectId() && !projects.some((p) => p.id === projectId())) {
        tab = { conv: tab?.conv }
        await saveTab()
      }
      if (!projectId()) {
        const last = (await chrome.storage.local.get('lastProject')).lastProject ?? ''
        if (projects.some((p) => p.id === last)) tab = { ...tab, projectId: last }
      }
      engineError = ''
    } catch (err) {
      engineError = 'No pude hablar con el motor de Agent Helper: ' + err.message
    }
  }

  async function refreshProject() {
    const id = projectId()
    if (!id) {
      project = null
      return
    }
    if (project?.id === id && Date.now() - projectAt <= 5_000) return
    try {
      project = await rpc('projects.get', { project_id: id })
      projectAt = Date.now()
    } catch (err) {
      if (err.code === 'not_found') project = null
    }
    if (earlier.projectId !== id || Date.now() - earlier.at > 10_000) {
      try {
        earlier = { projectId: id, total: (await rpc('projects.history', { project_id: id, limit: 1 })).total ?? 0, at: Date.now() }
      } catch {}
    }
  }

  // ---- Conversación y chat -------------------------------------------------

  const keyAt = (v, nodes, i) => (i >= 0 && nodes[i] && v.keyOf?.(nodes[i])) || '#' + i
  const lastUserKey = (v) => {
    const users = v.messages('user')
    return users.length ? keyAt(v, users, users.length - 1) : null
  }

  // La pestaña muestra otra conversación del sitio: adopta su chat por la
  // última marca, o empieza uno nuevo si no tiene marcas. Una ejecución en
  // curso se queda con la pestaña hasta terminar. Si se empezó un chat nuevo
  // porque la conversación aún no mostraba mensajes (ChatGPT cambia la URL
  // antes de dibujarlos), las marcas que aparezcan después también se
  // adoptan (`adoptable`); tras elegir otro proyecto, no.
  async function followConversation(page) {
    if (!page.variant || page.state === 'not_ready' || page.state === 'logged_out') return
    const conv = conversationKey()
    if (tab?.runId) return
    const v = page.variant
    const marks = pageMarkers(v)
    if (tab?.conv === conv && !(tab.adoptable && !tab.chatId && marks.length)) return
    const last = marks.at(-1)
    if (last && !notFound.has(last.run)) {
      let d = null
      try {
        d = await rpc('runs.get', { run_id: last.run })
      } catch (err) {
        if (err.code !== 'not_found') return // el motor no responde: se reintenta
        notFound.add(last.run)
      }
      if (d) {
        const r = d.run
        tab = { chatId: r.chat_id, projectId: r.project_id, conv, dismissed: tab?.chatId === r.chat_id ? tab.dismissed : undefined }
        if (!FINISHED.has(r.state)) {
          tab.runId = r.id
          // El último mensaje del usuario es el texto de este paso: ya se envió.
          const users = v.messages('user')
          if (r.state === 'awaiting_reply' && last.run === r.id && last.step === r.step_count && last.index === users.length - 1) {
            tab.insertedStep = r.step_count
            tab.baseUserKey = users.length > 1 ? keyAt(v, users, users.length - 2) : null
          }
        }
        chrome.storage.local.set({ lastProject: r.project_id })
        project = null
        chat.at = 0
        await saveTab()
        return
      }
    }
    // Conversación sin marcas (o de otro equipo): chat nuevo, mismo proyecto.
    if (tab?.conv === conv) return
    tab = { projectId: projectId() || undefined, conv, adoptable: true }
    chat.at = 0
    await saveTab()
  }

  // Ciclos del chat de la pestaña, con sus acciones.
  async function refreshChat() {
    const id = tab?.chatId
    if (!id) {
      chat = { id: '', runs: [], at: Date.now() }
      return
    }
    if (chat.id !== id || Date.now() - chat.at > 2_000) {
      try {
        const runs = (await rpc('runs.list', { chat_id: id })).runs ?? []
        chat = { id, runs: runs.slice(-CHAT_RUNS), at: Date.now() }
      } catch (err) {
        if (err.code === 'not_found') {
          tab = { projectId: projectId(), conv: tab?.conv }
          await saveTab()
        }
        return
      }
    }
    let fetched = 0
    for (const r of chat.runs) {
      const d = details.get(r.id)
      if (r.id === tab.runId || (d && d.updatedAt === r.updated_at) || fetched >= 4) continue
      fetched++
      try {
        const x = await rpc('runs.get', { run_id: r.id })
        details.set(r.id, { updatedAt: x.run.updated_at, run: x.run, actions: x.actions ?? [] })
      } catch {}
    }
  }

  // ---- Ejecución en curso -------------------------------------------------

  async function startRun(text, withSummary) {
    text = String(text ?? '').trim()
    if (!text) return 'Escribe un mensaje.'
    if (!projectId()) return 'Elige un proyecto.'
    if (tab?.runId) return 'Espera a que termine la tarea en curso.'
    const page = inspectPage()
    if (page.state !== 'ready') return PAGE_WAIT[page.state] ?? 'El chat no está listo.'
    const pid = projectId()
    const newChat = async () =>
      (await rpc('chats.create', { project_id: pid, title: text.slice(0, 60), provider: page.adapter.provider })).id
    let chatId = tab.chatId || (await newChat())
    // Protocolo v2: las instrucciones van una vez por conversación. Si la
    // conversación de la página no muestra ninguna marca nuestra (otra
    // conversación, o ChatGPT desmontó los mensajes viejos), se envían
    // completas otra vez: cuesta texto, no mensajes.
    const fresh = !pageMarkers(page.variant).length
    let run
    try {
      run = await rpc('runs.start', { chat_id: chatId, goal: text, with_summary: !!withSummary, fresh_conversation: fresh })
    } catch (err) {
      if (err.code !== 'chat_busy' && err.code !== 'not_found') throw err
      chatId = await newChat()
      run = await rpc('runs.start', { chat_id: chatId, goal: text, with_summary: !!withSummary, fresh_conversation: fresh })
    }
    tab = { chatId, projectId: pid, conv: conversationKey(), runId: run.id, dismissed: tab.chatId === chatId ? tab.dismissed : undefined }
    runError = ''
    lastReply = null
    chat.at = 0
    earlier.at = 0
    await saveTab()
    return null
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
    const replies = v.messages('assistant').filter((a) => lastUser.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING)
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
    tab = { ...tab, deliveredStep: step }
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

  async function withRun(page) {
    let detail
    try {
      detail = await rpc('runs.get', { run_id: tab.runId })
    } catch (err) {
      if (err.code === 'not_found') {
        tab = idleTab()
        await saveTab()
        active = null
        return
      }
      active = { runId: tab.runId, state: 'unknown', phase: 'engine_error', message: 'No pude hablar con el motor de Agent Helper.', error: err.message, canCancel: false }
      return
    }
    const run = detail.run
    details.set(run.id, { updatedAt: run.updated_at, run, actions: detail.actions ?? [] })
    if (FINISHED.has(run.state)) {
      // El ciclo terminó: la pestaña queda libre para el siguiente mensaje.
      tab = idleTab()
      await saveTab()
      active = null
      runError = ''
      chat.at = 0
      earlier.at = 0
      projectAt = 0 // la memoria pudo cambiar
      return
    }
    let phase, message, opts = {}
    switch (run.state) {
      case 'awaiting_reply':
        ;[phase, message, opts = {}] = await awaitingReply(page, run)
        break
      case 'awaiting_approval':
        phase = 'approval'
        message = (detail.actions ?? []).some((a) => a.state === 'awaiting_approval' && a.proposal)
          ? 'Revisa el cambio propuesto en el panel y apruébalo o recházalo.'
          : 'Esperando una decisión sobre una acción.'
        break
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
      default:
        phase = 'unknown'
        message = run.state
    }
    active = { runId: run.id, state: run.state, phase, message, error: runError, canInsert: !!opts.canInsert, canResume: !!opts.canResume, canCancel: true }
  }

  // ---- Vista para el panel -------------------------------------------------

  // Destino de una acción para mostrarla: ruta, patrón o archivos.
  function actionTarget(a) {
    if (a.proposal) return a.proposal.path
    try {
      const args = JSON.parse(a.args)
      if (Array.isArray(args.paths)) return args.paths.join(', ')
      return String(args.path ?? args.pattern ?? args.query ?? args.action_id ?? '')
    } catch {
      return ''
    }
  }
  const clip = (s, n) => (s && s.length > n ? s.slice(0, n) + '…' : s ?? '')

  function chatView() {
    const runs = chat.runs.map((r) => details.get(r.id)?.run ?? r)
    // La ejecución en curso aparece aunque runs.list aún no la traiga.
    if (tab?.runId && !runs.some((r) => r.id === tab.runId) && details.has(tab.runId)) runs.push(details.get(tab.runId).run)
    return runs.map((r) => {
      const actions = (details.get(r.id)?.actions ?? []).map((a) => ({
        id: a.id, step: a.step, tool: a.tool, target: clip(actionTarget(a), 160), state: a.state, status: a.status ?? '',
        error: clip(a.error, 300), proposal: a.proposal ?? null,
      }))
      const proposal = r.memory_proposal ?? ''
      return {
        id: r.id, goal: r.goal, state: r.state, reason: r.reason ?? '', final_text: r.final_text ?? '', step_count: r.step_count,
        with_summary: !!r.with_summary, memory_saved: !!r.memory_saved_rev, created_at: r.created_at, actions,
        memory_proposal: proposal && project?.memory !== proposal && !tab?.dismissed?.includes(r.id) ? proposal : '',
      }
    })
  }

  function buildView(page) {
    const pageInfo = { state: page.state, variant: page.variant?.name ?? '', label: page.adapter?.label ?? '' }
    const ready = page.state === 'ready'
    let sendBlocked = ''
    if (!projectId()) sendBlocked = 'Elige o crea un proyecto para empezar.'
    else if (tab?.runId) sendBlocked = 'Hay una tarea en curso en este chat.'
    else if (!ready) sendBlocked = PAGE_WAIT[page.state] ?? 'El chat no está listo.'
    const firstInChat = !tab?.chatId
    const others = earlier.projectId === projectId() ? earlier.total : 0
    return {
      tabId,
      page: pageInfo,
      projects: projects.map((p) => ({ id: p.id, name: p.name, workdir: p.workdir, workdir_is_home: p.workdir_is_home })),
      projectId: projectId(),
      project: project && project.id === projectId()
        ? { id: project.id, name: project.name, workdir: project.workdir, workdir_is_home: project.workdir_is_home, memory: project.memory, memory_rev: project.memory_rev }
        : null,
      locked: !!tab?.runId,
      picking,
      typePath,
      chatId: tab?.chatId ?? '',
      runs: chatView(),
      active,
      canSend: !sendBlocked,
      sendBlocked,
      // Contarle a un chat nuevo lo hecho antes en el proyecto.
      offerSummary: firstInChat && others > 0 ? others : 0,
      error: engineError,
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
    // Indicador en la página: lo que pasa ahora, en una línea.
    let msg, tone
    if (active) {
      msg = active.phase === 'approval' ? 'revisa el cambio en el panel lateral.' : active.message
      tone = ['prompt_inserted', 'reinsert', 'composer_busy', 'approval'].includes(active.phase) ? 'act' : ''
    } else if (page.state === 'ui_unrecognized') {
      msg = 'no reconozco esta página.'
      tone = 'bad'
    } else msg = ''
    indicator.set({
      tabId, page: page.state, variant: page.variant?.name, phase: active?.phase ?? 'idle',
      runState: active?.state, runId: active?.runId,
    }, msg, tone)
  }

  // ---- Órdenes del panel ----------------------------------------------------

  async function command(m, port) {
    switch (m.name) {
      case 'selectProject':
        return selectProject(String(m.projectId ?? ''))
      case 'createProject':
        return createProject(m.projectName)
      case 'setFolder':
        return setFolder(String(m.path ?? '').trim())
      case 'useHome':
        return setFolder('')
      case 'typePath':
        typePath = !!m.value
        return null
      case 'send':
        return startRun(m.text, m.withSummary)
      case 'insert':
        insertRequested = true
        return null
      case 'cancel':
        if (tab?.runId) await rpc('runs.cancel', { run_id: tab.runId })
        return null
      case 'resume':
        if (tab?.runId) await rpc('runs.resume', { run_id: tab.runId })
        return null
      case 'decide':
        if (m.runId !== tab?.runId) return 'Esa tarea ya no espera una decisión.'
        await rpc('runs.decide', { run_id: m.runId, action_id: m.actionId, approve: !!m.approve })
        return null
      case 'acceptMemory': {
        const proposal = details.get(m.runId)?.run.memory_proposal
        if (!proposal) return 'No hay una memoria propuesta en esa tarea.'
        const p = await rpc('projects.get', { project_id: details.get(m.runId).run.project_id })
        await rpc('projects.set_memory', { project_id: p.id, memory: proposal, base_rev: p.memory_rev })
        projectAt = 0
        return null
      }
      case 'dismissMemory':
        tab = { ...tab, dismissed: [...(tab?.dismissed ?? []), String(m.runId)].slice(-50) }
        await saveTab()
        return null
      case 'diagnose':
        port.postMessage({ type: 'diagnosis', text: pageSignature() })
        return null
      default:
        return 'Orden desconocida.'
    }
  }

  chrome.runtime.onConnect.addListener((port) => {
    if (port.name !== 'ah-panel' || port.sender?.id !== chrome.runtime.id || !port.sender?.url?.startsWith(chrome.runtime.getURL('sidepanel/'))) {
      port.disconnect()
      return
    }
    ports.add(port)
    lastViewKey = ''
    port.onDisconnect.addListener(() => ports.delete(port))
    port.onMessage.addListener((m) => {
      if (m?.type !== 'cmd') return
      const run = m.name === 'pickFolder' ? pickFolder() : locked(() => command(m, port))
      run.then((error) => error, (err) => 'No se pudo: ' + err.message).then((error) => {
        try {
          port.postMessage({ type: 'ack', id: m.id, error: error ?? null })
        } catch {}
        tick()
      })
    })
    tick()
  })

  // ---- Ciclo ----------------------------------------------------------------

  let timer = null
  let queued = false
  function tick() {
    if (queued) return
    queued = true
    clearTimeout(timer)
    locked(async () => {
      queued = false
      try {
        indicator.ensureAttached()
        const page = inspectPage()
        await refreshProjects()
        await followConversation(page)
        if (tab?.runId) await withRun(page)
        else active = null
        await refreshChat()
        await refreshProject()
        publish(page)
      } catch (err) {
        console.warn('agent-helper', err)
      }
    }).finally(() => {
      clearTimeout(timer)
      timer = setTimeout(tick, TICK_MS)
    })
  }

  Promise.all([send({ type: 'hello' }), send({ type: 'tab:get' })]).then(([hello, r]) => {
    tabId = hello?.tabId ?? null
    tab = r?.value ?? null
    tick()
  })
})()

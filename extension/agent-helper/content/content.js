// Controlador de Agent Helper en la página del chat (TASK-015, TASK-020,
// ADR-0011, ADR-0016, ADR-0018). La interfaz es el panel lateral de Chrome
// (sidepanel/); este script hace el trabajo en la página y vive aunque el
// panel esté cerrado. Cada ~0,6 s:
//
// 1. Inspecciona la página con el adaptador (adapters.js). Si no la reconoce,
//    no escribe nada.
// 2. Sigue la conversación: si la pestaña muestra otra conversación del sitio
//    (pestaña nueva, recarga en otra, navegación), la reconoce por las marcas
//    del protocolo en los mensajes del usuario y adopta su chat del motor;
//    sin marcas, la pestaña queda sin chat y el primer mensaje crea uno
//    (ADR-0043: solo chats, sin proyectos).
// 3. Si la pestaña tiene una ejecución, la consulta con runs.get y:
//    - awaiting_reply: escribe Run.PendingPrompt en el cuadro del chat (si
//      está vacío) y espera. Cuando aparece un mensaje nuevo del usuario (lo
//      envió él) y luego la respuesta del chat termina, la entrega con
//      runs.reply {run_id, step: Run.StepCount, text}.
//    - awaiting_approval: el panel muestra el diff o el comando (con su
//      carpeta) para aprobar o rechazar.
//    - al terminar, la suelta: el siguiente mensaje abre otro ciclo en el
//      mismo chat.
// 4. Publica una vista (chat con sus ciclos y pasos, chats recientes, fase
//    actual) a los paneles conectados y al indicador de la página.
//
// Chats recientes (TASK-070): la extensión recuerda la dirección de la
// última conversación con marcas de cada chat (chatUrls en
// chrome.storage.local). Abrir un chat desde el panel lleva a esa
// conversación, o a una nueva del sitio si no hay; ahí el siguiente mensaje
// sigue el chat con todo lo de un primer ciclo y el resumen de sus tareas.
//
// Varias conversaciones por chat (TASK-022, ADR-0023): si la ejecución dice
// new_conversation, su texto pendiente es un traspaso y va a una conversación
// nueva del sitio: la extensión la abre (navega a newConversationTarget) y lo
// escribe ahí. Si el chat avisa que la conversación llegó a su límite
// (conv_full), o el usuario lo pide en el panel, se lo pide al motor con
// runs.new_conversation. Para el usuario sigue siendo el mismo chat.
//
// Modos de envío por sitio (TASK-021, ADR-0016, ADR-0020), guardados en
// chrome.storage.local (sendPrefs[site] = {mode, interval, rejected, paid}):
//   manual   el usuario pulsa enviar en el chat (fase prompt_inserted).
//   approve  por defecto: el panel muestra el mensaje y "Enviar al chat"
//            (approve_send); al aprobar, la extensión pulsa enviar.
//   auto     la extensión pulsa enviar sola (solo AUTO_SITES), con aviso.
// Entre que el mensaje queda listo y el envío pasan al menos `interval`
// segundos (cuenta regresiva, fase countdown), salvo el primer mensaje del
// ciclo, que el usuario acaba de escribir en el panel. "Detener" retiene el
// envío (send_stopped) sin tocar la ejecución, que sigue en awaiting_reply.
// Si tras el clic el mensaje no aparece en el chat y sigue en el cuadro, el
// sitio rechazó el envío de la extensión: queda en modo manual (rejected)
// hasta que el usuario pida volver a probar. Sin camuflaje: un clic de DOM y
// nada más.
//
// Seguir en otro sitio (TASK-040, ADR-0034): cuando el chat llega a su límite
// de uso (o el texto del paso no llegó al chat), el panel ofrece "Seguir en
// Gemini/ChatGPT/DeepSeek". La extensión pide al motor un traspaso para ese
// sitio (runs.new_conversation {reason: switch, provider}) y abre una pestaña
// suya con el estado ya puesto (tab:open): la ejecución pasa a esa pestaña,
// que abre su conversación como cualquier traspaso y envía según el modo de
// envío de su sitio. Esta pestaña la suelta (movedTo). Un ciclo empezado
// desde un sitio distinto del del chat también cambia de sitio
// (runs.start {provider}).
//
// Sin cupos supuestos (ADR-0042): la extensión nunca limita ni avisa por un
// número de mensajes que crea que admite un sitio. Solo reacciona a lo que
// la página muestra: si no deja enviar (aviso de límite de uso o de
// conversación llena), el texto pasa a una conversación nueva del mismo
// sitio; si la nueva tampoco deja, se lo dice al usuario, que puede esperar
// o seguir en otro chat.
//
// Plan de pago por sitio (TASK-034, ADR-0026): sendPrefs[site].paid (solo
// PAID_SITES) va en runs.start como paid_plan; el motor deja crecer más la
// conversación antes de pasar a otra. Antes de un traspaso por tamaño, el
// motor pide a la IA notas en la conversación que se cierra
// (Run.notes_request): es un mensaje más del ciclo, en la misma conversación,
// y se envía como cualquier otro.
//
// El estado de la pestaña vive en el service worker (sobrevive a recargas):
// chatId, conv (conversación del sitio), keep (el chat se abrió desde el
// panel: se queda aunque la conversación nueva aún no tenga marcas), runId (ejecución sin
// terminar), insertedStep (paso cuyo texto ya se escribió), readyAt (cuándo),
// baseUserKey (último mensaje del usuario al escribirlo), approvedStep (paso
// aprobado para enviar), hold (envío detenido), clicked ({step, at}: la
// extensión pulsó enviar), deliveredStep, tooLongStuck, handoff ({runId,
// step, key, from, tries, at}: la conversación nueva que se abrió para un
// traspaso) y dismissed
// (propuestas de memoria descartadas). Los mensajes se identifican por su id
// (adapter keyOf) y, si la variante no tiene, por su posición.
//
// Panel ↔ página: el panel abre un puerto 'ah-panel' (chrome.tabs.connect) y
// recibe {type: 'view', view}; manda {type: 'cmd', id, name, ...} y recibe
// {type: 'ack', id, error?} (y {type: 'diagnosis', text} si lo pidió).
;(() => {
  if (window.top !== window || document.getElementById('agent-helper-root')) return
  const { t } = self.AHI18n

  const TICK_MS = 600
  const CHAT_RUNS = 20 // ciclos del chat que se muestran en el panel
  const FINISHED = new Set(['completed', 'cancelled', 'failed'])
  const send = (msg) => chrome.runtime.sendMessage(msg)

  // ---- Modos de envío ---------------------------------------------------------

  const MODES = ['manual', 'approve', 'auto']
  const INTERVAL = { def: 5, min: 3, max: 600 } // segundos entre mensajes
  const SEND_CONFIRM_MS = 4000 // tras el clic, cuánto esperar a que el chat lo muestre
  const BUTTON_WAIT_MS = 5000 // cuánto esperar a que aparezca el botón de enviar
  const SHOW_PENDING = new Set(['approve_send', 'countdown', 'send_stopped'])
  // Fases en las que el usuario puede pedir seguir en una conversación nueva:
  // el texto del paso no llegó al chat, o el chat dio error.
  const NEW_CONV_PHASES = new Set(['approve_send', 'prompt_inserted', 'countdown', 'send_stopped', 'composer_busy', 'reinsert', 'insert_failed', 'chat_error'])
  // Fases en las que se ofrece seguir la tarea en otro sitio (TASK-040): el
  // chat llegó a su límite o dio error, no se pudo escribir el mensaje o
  // abrir la conversación nueva, la tarea ya iba a otro sitio que no se abrió
  // o espera el aviso de datos de este. No en cada envío: sería ruido.
  const SWITCH_PHASES = new Set(['limit', 'chat_error', 'insert_failed', 'handoff_failed', 'switch_elsewhere', 'site_notice'])
  const OPEN_WAIT_MS = 8000 // tras navegar, cuánto esperar a que cargue la conversación nueva
  const OPEN_TRIES = 3
  const PREVIEW_CHARS = 20000 // texto del mensaje que se muestra en el panel
  // Aviso de datos que se acepta una vez por sitio antes de la primera tarea
  // (sendPrefs[site].noticeAckAt): lo que lee el agente se envía al
  // proveedor, que puede usarlo para entrenar (TASK-039, ADR-0029); en
  // DeepSeek, además, los datos van a China, bajo ley china (TASK-024,
  // ADR-0010).
  const SITE_NOTICE = new Set(['chatgpt', 'gemini', 'deepseek'])
  const noticePending = (site) => SITE_NOTICE.has(site) && !sendPrefs[site]?.noticeAckAt
  let sendPrefs = {}
  let started = false // el estado de la pestaña ya se leyó

  // Preferencias efectivas de un sitio. `effective` es el modo que se aplica:
  // manual si el sitio rechazó el envío de la extensión.
  function prefsFor(site) {
    const p = (site && sendPrefs[site]) || {}
    let mode = MODES.includes(p.mode) ? p.mode : 'approve'
    if (mode === 'auto' && !AUTO_SITES.has(site)) mode = 'approve'
    const n = Math.round(Number(p.interval))
    const interval = Number.isFinite(n) && p.interval != null ? Math.min(INTERVAL.max, Math.max(INTERVAL.min, n)) : INTERVAL.def
    const rejected = mode !== 'manual' && p.rejected ? p.rejected : null
    const paid = PAID_SITES.has(site) && p.paid === true
    return { mode, interval, rejected, effective: rejected ? 'manual' : mode, paid }
  }

  async function updatePrefs(site, patch) {
    const all = (await chrome.storage.local.get('sendPrefs')).sendPrefs ?? {}
    all[site] = { ...all[site], ...patch }
    await chrome.storage.local.set({ sendPrefs: all })
    sendPrefs = all
  }

  chrome.storage.onChanged.addListener((changes, area) => {
    if (area !== 'local') return
    if (!changes.sendPrefs) return
    sendPrefs = changes.sendPrefs.newValue ?? {}
    if (started) tick()
  })

  // La IA respondió dos veces seguidas sin seguir el protocolo, la primera
  // corrección ya con las instrucciones completas (TASK-050).
  const protocolLost = (run) => run.state === 'awaiting_reply' && !run.new_conversation && (run.format_errors_in_row ?? 0) >= 2
  // Otros sitios donde seguir una tarea.
  const otherSites = (site) => Object.entries(ADAPTERS).filter(([s]) => s !== site).map(([s, a]) => ({ site: s, label: a.label }))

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
  // La pestaña sin ejecución en curso: mismo chat y conversación.
  const idleTab = () => ({ chatId: tab?.chatId, conv: tab?.conv, dismissed: tab?.dismissed })

  let recent = [] // chats.list: los chats recientes
  let recentAt = 0
  let chatInfo = null // ChatDetail del chat de la pestaña
  let chatInfoAt = 0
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

  const tookOver = () => t('took_over')
  // Motivo por el que el sitio no acepta el envío de la extensión (se guarda como código).
  const rejectedText = (r, page) => !r ? ''
    : r.why === 'send_not_accepted' ? t('rejected_send_not_accepted', { site: page.adapter?.label ?? page.site })
    : r.why === 'no_send_button' ? t('rejected_no_send_button', { site: page.adapter?.label ?? page.site })
    : r.reason ?? ''
  const PAGE_WAIT = () => ({
    ui_unrecognized: t('wait_ui_unrecognized'),
    logged_out: t('wait_logged_out'),
    limit: t('wait_limit'),
    streaming: t('wait_streaming'),
    error: t('wait_error'),
    not_ready: t('wait_not_ready'),
    too_long: t('wait_too_long'),
    too_long_stuck: t('wait_too_long_stuck'),
    conv_full: t('wait_conv_full'),
  })

  // Exclusión mutua entre el ciclo y las órdenes del panel: las dos cambian
  // `tab` tras esperar al motor.
  let chain = Promise.resolve()
  const locked = (fn) => {
    const p = chain.then(fn)
    chain = p.catch(() => {})
    return p
  }

  // ---- Chat y carpeta -----------------------------------------------------

  const KEEP_MS = 30_000 // cuánto se queda el chat abierto desde el panel sin marcas
  const RECENT = 20 // chats en "Chats recientes"
  const MAX_URLS = 300 // direcciones de conversaciones recordadas

  // El chat de la pestaña, creado si aún no hay (ADR-0043): sin nombre hasta
  // el primer mensaje. Solo para darle carpeta o modo antes de escribir.
  async function ensureChat() {
    if (tab?.chatId) return tab.chatId
    const page = inspectPage()
    if (!page.adapter) throw new Error('this page is not from a known chat')
    const c = await rpc('chats.create', { provider: page.adapter.provider })
    tab = { ...tab, chatId: c.id, conv: tab?.conv ?? conversationKey() }
    chatInfo = c
    chatInfoAt = Date.now()
    recentAt = 0
    await saveTab()
    return c.id
  }

  // path vacío: vuelve a la carpeta propia del chat.
  async function setFolder(path) {
    if (!path && !tab?.chatId) return null
    const id = await ensureChat()
    chatInfo = await rpc('chats.update', { chat_id: id, workdir: path })
    chatInfoAt = Date.now()
    typePath = false
    return null
  }

  const TRUST_MATCH = new Set(['exact', 'prefix'])
  const TRUST_SCOPE = new Set(['run', 'chat'])

  // Modo de permisos del chat (TASK-027, ADR-0021, ADR-0043): vacío = el
  // global. Lo guarda el motor; "Sin preguntar" exige confirmar el aviso.
  const PERMISSION_MODES = new Set(['', 'ask', 'accept_edits', 'no_ask'])
  async function setPermissionMode(mode, acknowledged) {
    if (!PERMISSION_MODES.has(mode)) return t('err_perm_mode_unknown')
    if (mode === 'no_ask' && !acknowledged) return t('err_confirm_no_ask')
    const id = await ensureChat()
    chatInfo = await rpc('chats.update', { chat_id: id, permission_mode: mode })
    chatInfoAt = Date.now()
    return null
  }

  async function renameChat(title) {
    title = String(title ?? '').trim()
    if (!title) return t('err_write_name')
    if (!tab?.chatId) return t('err_chat_not_yet')
    chatInfo = await rpc('chats.rename', { chat_id: tab.chatId, title: title.slice(0, 200) })
    chatInfoAt = Date.now()
    recentAt = 0
    return null
  }

  // Diálogo de carpetas del sistema, abierto por el host (host.pick_folder).
  // Fuera del candado: el usuario puede tardar minutos en elegir.
  async function pickFolder() {
    picking = true
    tick()
    try {
      const r = await rpc('host.pick_folder', { prompt: t('pick_folder_prompt') })
      if (r.path) return await locked(() => setFolder(r.path))
      return null
    } catch (err) {
      if (err.code === 'unsupported') {
        typePath = true
        return t('err_picker_unsupported')
      }
      if (err.code === 'busy') return t('err_picker_busy')
      return t('err_picker_failed', { error: err.message })
    } finally {
      picking = false
    }
  }

  async function refreshRecent() {
    if (Date.now() - recentAt <= 10_000) return
    try {
      recent = (await rpc('chats.list', { limit: RECENT + 5 })).chats ?? []
      recentAt = Date.now()
      engineError = ''
    } catch (err) {
      engineError = t('err_engine_unreachable_detail', { error: err.message })
    }
  }

  async function refreshChatInfo() {
    const id = tab?.chatId
    if (!id) {
      chatInfo = null
      return
    }
    if (chatInfo?.id === id && Date.now() - chatInfoAt <= 5_000) return
    try {
      chatInfo = await rpc('chats.get', { chat_id: id })
      chatInfoAt = Date.now()
    } catch (err) {
      if (err.code === 'not_found') {
        chatInfo = null
        tab = { conv: tab?.conv }
        await saveTab()
      }
    }
  }

  const siteOfProvider = (provider) => Object.entries(ADAPTERS).find(([, a]) => a.provider === provider)?.[0] ?? ''

  // Recuerda la dirección de la conversación del chat de la pestaña cuando
  // muestra marcas nuestras: es la que abre "Chats recientes".
  let lastUrl = ''
  async function rememberUrl(page) {
    if (!tab?.chatId || !page.variant || !page.site || !pageMarkers(page.variant).length) return
    const key = tab.chatId + ' ' + location.href
    if (key === lastUrl) return
    lastUrl = key
    const all = (await chrome.storage.local.get('chatUrls')).chatUrls ?? {}
    all[tab.chatId] = { url: location.href, key: conversationKey(), site: page.site, at: Date.now() }
    const ids = Object.keys(all)
    if (ids.length > MAX_URLS) for (const id of ids.sort((x, y) => all[x].at - all[y].at).slice(0, ids.length - MAX_URLS)) delete all[id]
    await chrome.storage.local.set({ chatUrls: all })
  }

  // Abre un chat de "Chats recientes" (TASK-070): su última conversación con
  // marcas o, si no hay, una nueva de su sitio. Otro sitio va en otra pestaña.
  async function openChat(id) {
    if (tab?.runId) return t('err_wait_task')
    let c = recent.find((x) => x.id === id)
    if (!c) {
      try {
        c = await rpc('chats.get', { chat_id: id })
      } catch (err) {
        return err.code === 'not_found' ? t('err_chat_gone') : t('err_open_chat', { error: err.message })
      }
    }
    const here = inspectPage().site
    const site = siteOfProvider(c.provider) || here
    const saved = ((await chrome.storage.local.get('chatUrls')).chatUrls ?? {})[id]
    const target = saved?.site === site ? { url: saved.url, key: saved.key } : site === here ? newConversationTarget() : siteTarget(site)
    if (!target) return t('err_cannot_open_chat')
    const value = { chatId: id, conv: target.key, keep: { chatId: id, until: Date.now() + KEEP_MS } }
    if (site !== here) {
      const r = await send({ type: 'tab:open', url: new URL(target.url, location.href).href, value })
      if (!r || r.error) return t('err_open_chat', { error: r?.error?.message ?? t('no_answer') })
      return null
    }
    tab = value
    chatInfo = null
    chat.at = 0
    await saveTab()
    if (target.key !== conversationKey()) location.assign(target.url)
    return null
  }

  // "Chat nuevo": una conversación nueva del sitio, sin chat hasta escribir.
  async function newChat() {
    if (tab?.runId) return t('err_wait_task')
    const target = newConversationTarget()
    tab = { conv: target.key }
    chatInfo = null
    chat.at = 0
    await saveTab()
    location.assign(target.url)
    return null
  }

  // ---- Primer uso: la tarea de ejemplo (TASK-061) ----------------------------

  // El motor crea el chat de práctica con su carpeta y unos archivos de
  // ejemplo en el idioma de la interfaz, y la tarea empieza en ese chat. Si
  // la conversación de la página ya tiene mensajes, la tarea va a una
  // conversación nueva del sitio: la pestaña navega y la empieza al llegar
  // (`autostart`).
  async function startPractice() {
    if (tab?.runId) return t('err_wait_task')
    const page = inspectPage()
    if (!page.adapter || !page.variant) return t('err_unknown_site')
    if (noticePending(page.site)) return t('blocked_notice', { site: page.adapter.label })
    const empty = !page.variant.messages('user').length && !page.variant.messages('assistant').length
    if (empty && page.state !== 'ready') return PAGE_WAIT()[page.state] ?? t('wait_not_ready_generic')
    const c = await rpc('chats.practice', { provider: page.adapter.provider, language: self.AHI18n.lang })
    recentAt = 0
    chatInfo = c
    chatInfoAt = Date.now()
    chat.at = 0
    const goal = t('firstrun_example_goal')
    if (empty) {
      tab = { chatId: c.id, conv: conversationKey() }
      return startRun(goal, [], '')
    }
    const target = newConversationTarget()
    const until = Date.now() + KEEP_MS
    tab = { chatId: c.id, conv: target.key, keep: { chatId: c.id, until }, autostart: { goal, until } }
    await saveTab()
    location.assign(target.url)
    return null
  }

  // La tarea de ejemplo que espera a la conversación nueva.
  async function autostart(page) {
    const a = tab.autostart
    if (Date.now() > a.until) {
      tab = { ...tab, autostart: undefined }
      await saveTab()
      return
    }
    if (conversationKey() !== tab.conv || page.state !== 'ready') return
    tab = { ...tab, autostart: undefined }
    const err = await startRun(a.goal, [], '')
    if (err) {
      runError = err
      await saveTab()
    }
  }

  // ---- Conversación y chat -------------------------------------------------

  const keyAt = (v, nodes, i) => (i >= 0 && nodes[i] && v.keyOf?.(nodes[i])) || '#' + i
  const lastUserKey = (v) => {
    const users = v.messages('user')
    return users.length ? keyAt(v, users, users.length - 1) : null
  }

  // La pestaña muestra otra conversación del sitio: adopta su chat por la
  // última marca, o queda sin chat si no tiene marcas (el primer mensaje
  // crea uno). Una ejecución en curso se queda con la pestaña hasta terminar.
  // Si la conversación aún no mostraba mensajes (ChatGPT cambia la URL antes
  // de dibujarlos), las marcas que aparezcan después también se adoptan
  // (`adoptable`). Un chat abierto desde el panel (`keep`) se queda aunque la
  // conversación no tenga marcas.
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
        tab = { chatId: r.chat_id, conv, dismissed: tab?.chatId === r.chat_id ? tab.dismissed : undefined }
        if (!FINISHED.has(r.state)) {
          tab.runId = r.id
          // El último mensaje del usuario es el texto de este paso: ya se envió.
          const users = v.messages('user')
          // La marca lleva step_count + 1.
          if (r.state === 'awaiting_reply' && last.run === r.id && last.step === r.step_count + 1 && last.index === users.length - 1) {
            tab.insertedStep = r.step_count
            tab.baseUserKey = users.length > 1 ? keyAt(v, users, users.length - 2) : null
          }
        }
        chatInfo = null
        chat.at = 0
        await saveTab()
        return
      }
    }
    // Conversación sin marcas (o de otro equipo): sin chat hasta el primer
    // mensaje, salvo el que se abrió desde el panel.
    if (tab?.conv === conv) return
    if (tab?.keep && Date.now() < tab.keep.until) {
      tab = { chatId: tab.keep.chatId, conv, keep: tab.keep, autostart: tab.autostart }
      await saveTab()
      return
    }
    tab = { conv, adoptable: true }
    chatInfo = null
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
          tab = { conv: tab?.conv }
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
        details.set(r.id, { updatedAt: x.run.updated_at, run: x.run, actions: x.actions ?? [], handoffs: x.handoffs ?? [], processes: x.processes ?? [] })
      } catch {}
    }
  }

  // ---- Ejecución en curso -------------------------------------------------

  // site: empezar la tarea en otro chat web. El motor la empieza para ese
  // sitio y una pestaña suya se queda con ella, como al seguir en otro chat
  // (TASK-040). Sin chat, el motor crea uno con este mensaje (ADR-0043).
  async function startRun(text, attachments, site) {
    text = String(text ?? '').trim()
    if (!text) return t('err_write_message')
    if (tab?.runId) return t('err_wait_task')
    const page = inspectPage()
    if (noticePending(page.site)) return t('blocked_notice', { site: page.adapter.label })
    // conv_full: el ciclo empieza y pasa enseguida a una conversación nueva.
    if (page.state !== 'ready' && page.state !== 'conv_full') return PAGE_WAIT()[page.state] ?? t('wait_not_ready_generic')
    let chatId = tab?.chatId ?? ''
    // Las instrucciones van una vez por conversación. Si la conversación de
    // la página no muestra ninguna marca nuestra (otra conversación, o
    // ChatGPT desmontó los mensajes viejos), se envían completas otra vez:
    // cuesta texto, no mensajes.
    const fresh = !pageMarkers(page.variant).length
    // Un chat con tareas en una conversación sin marcas (se abrió desde
    // "Chats recientes"): el primer mensaje lleva el resumen de lo hecho.
    const withSummary = fresh && !!chatId && (chat.id === chatId ? chat.runs.length > 0 : false)
    // provider: si la tarea anterior siguió en otro sitio, el motor pasa el
    // chat a este en una conversación nueva (TASK-040).
    const target = site && site !== page.site ? siteTarget(site) : null
    if (site && site !== page.site && (!ADAPTERS[site] || !target)) return t('err_pick_other_chat')
    const runSite = target ? site : page.site
    const params = { goal: text, with_summary: !!withSummary, fresh_conversation: fresh || !!target, paid_plan: prefsFor(runSite).paid, provider: ADAPTERS[runSite].provider }
    // Chats híbridos (ADR-0044): lo que la persona escribió a mano desde el
    // último mensaje nuestro. En la conversación de antes, el motor reenvía
    // las instrucciones; si el chat es nuevo, queda de origen site.
    const outside = target ? 0 : outsideMessages(page.variant)
    if (outside > 0) params.outside_messages = outside
    // Archivos elegidos en el panel (ADR-0033): el service worker solo deja
    // pasar rutas que el usuario eligió en el diálogo del sistema.
    if (Array.isArray(attachments) && attachments.length) params.attachments = attachments.map(String)
    let run
    try {
      run = await rpc('runs.start', chatId ? { chat_id: chatId, ...params } : params)
    } catch (err) {
      // La prueba gratuita terminó y no hay licencia (TASK-076, ADR-0046).
      if (err.code === 'license_required') return t('err_license_required')
      // El chat ya no existe o tiene una tarea en otra pestaña: chat nuevo.
      if (!chatId || (err.code !== 'chat_busy' && err.code !== 'not_found')) throw err
      run = await rpc('runs.start', { ...params, with_summary: false })
    }
    chatId = run.chat_id
    recentAt = 0
    if (target) {
      tab = { ...tab, chatId }
      return openSiteTab(run, site, target)
    }
    // El primer mensaje (step_count 0; la marca lleva step_count + 1) lleva
    // lo que el usuario acaba de escribir en el panel: pulsar Enviar ahí ya es
    // aprobarlo.
    tab = { chatId, conv: conversationKey(), runId: run.id, approvedStep: 0, dismissed: tab?.chatId === chatId ? tab.dismissed : undefined }
    runError = ''
    lastReply = null
    chat.at = 0
    chatInfoAt = 0
    await saveTab()
    return null
  }

  function insert(page, run) {
    insertRequested = false
    if (!insertText(page.composer, run.pending_prompt)) {
      runError = t('err_insert_failed')
      return false
    }
    runError = ''
    return true
  }

  // Ejecución esperando la respuesta del chat. Devuelve [fase, mensaje, opciones].
  async function awaitingReply(page, run) {
    const step = run.step_count
    if (run.reply_delivered || tab.deliveredStep === step) return ['delivered', t('phase_reading_reply')]
    // El texto va a otro sitio (TASK-040) y esta pestaña aún lo tiene: la
    // pestaña de ese sitio no se abrió.
    if (run.handoff_provider && run.handoff_provider !== page.adapter?.provider) {
      const to = Object.values(ADAPTERS).find((a) => a.provider === run.handoff_provider)?.label ?? run.handoff_provider
      return ['switch_elsewhere', t('phase_switch_elsewhere', { site: to })]
    }
    if (!page.variant || page.state === 'not_ready' || page.state === 'logged_out')
      return ['waiting_page', PAGE_WAIT()[page.state]]
    // Límite de uso (TASK-040, ADR-0042): la página no deja enviar. El texto
    // va a una conversación nueva del sitio; si ahí tampoco deja, se avisa.
    // Una respuesta que ya llegó se lee (el aviso suele aparecer justo
    // después).
    if (page.state === 'limit' && tab.insertedStep !== step) return limitReached(page, run)
    // La tarea llegó de otro sitio y el aviso de datos de este aún no se
    // aceptó: no se escribe nada hasta aceptarlo.
    if (tab.insertedStep !== step && noticePending(page.site)) return ['site_notice', t('phase_site_notice', { site: page.adapter.label })]
    const v = page.variant
    if (tab.insertedStep !== step) {
      if (run.new_conversation) {
        const opening = await openConversation(page, run)
        if (opening) return opening
      } else if (page.state === 'conv_full') return requestNewConversation(run, 'provider')
      // too_long: el aviso del mensaje rechazado sigue en la página, pero el
      // cuadro sirve para el mensaje rehecho.
      if (page.state !== 'ready' && page.state !== 'too_long') return ['waiting_page', PAGE_WAIT()[page.state]]
      if (composerText(page.composer).trim() && !insertRequested)
        return ['composer_busy', t('phase_composer_busy'), { canInsert: true }]
      if (!insert(page, run)) return ['insert_failed', t('phase_insert_failed'), { canInsert: true }]
      tab = { ...tab, insertedStep: step, readyAt: Date.now(), baseUserKey: lastUserKey(v), clicked: null }
      lastReply = null
      await saveTab()
      return beforeSend(page, run)
    }
    const users = v.messages('user')
    const sentKey = lastUserKey(v)
    if (!sentKey || sentKey === tab.baseUserKey) {
      if (page.state === 'limit') return limitReached(page, run)
      // Aún no se envió. Si el usuario borró el texto (o recargó la página),
      // ofrecer escribirlo otra vez.
      if (insertRequested && page.state === 'ready' && insert(page, run)) {
        tab = { ...tab, clicked: null }
        await saveTab()
        return beforeSend(page, run)
      }
      if (!composerText(page.composer).trim()) {
        // La extensión acaba de pulsar enviar: el chat puede tardar en mostrarlo.
        if (tab.clicked?.step === step && Date.now() - tab.clicked.at < 3 * SEND_CONFIRM_MS) return ['sending', t('phase_sending')]
        return ['reinsert', t('phase_reinsert'), { canInsert: true }]
      }
      return beforeSend(page, run)
    }
    // Respuestas: mensajes del asistente después del que envió el usuario.
    const lastUser = users.at(-1)
    // El último mensaje del usuario no es el de este paso: la persona siguió
    // escribiendo a mano. Su respuesta no es del protocolo y la tarea se
    // detiene (ADR-0044).
    const mark = markOf(lastUser)
    if (!mark || mark.run !== run.id || mark.step !== step + 1) return ['took_over', tookOver()]
    const replies = v.messages('assistant').filter((a) => lastUser.compareDocumentPosition(a) & Node.DOCUMENT_POSITION_FOLLOWING)
    if (!replies.length) {
      if (page.state === 'limit') return limitReached(page, run)
      if (page.state === 'too_long') return messageTooLong(v, run)
      if (page.state === 'conv_full') {
        if (!run.new_conversation) return requestNewConversation(run, 'provider')
        return ['chat_error', t('phase_new_conv_full')]
      }
      if (page.state === 'error') return ['chat_error', PAGE_WAIT().error]
      return ['waiting_reply', t('phase_waiting_reply')]
    }
    if (page.state === 'streaming') return ['reply_streaming', t('phase_streaming')]
    const text = messageText(replies.at(-1))
    if (!text) return ['waiting_reply', t('phase_waiting_reply')]
    if (lastReply?.step !== step || lastReply.text !== text) {
      lastReply = { step, text }
      return ['reply_streaming', t('phase_streaming')]
    }
    try {
      await rpc('runs.reply', { run_id: run.id, step, text })
    } catch (err) {
      // wrong_state: ya se entregó o la ejecución avanzó; la siguiente
      // consulta lo muestra.
      if (err.code !== 'wrong_state') {
        runError = t('err_deliver_reply', { error: err.message })
        return ['reply_failed', t('phase_reply_failed')]
      }
    }
    tab = { ...tab, deliveredStep: step }
    await saveTab()
    return ['delivered', t('phase_reading_reply')]
  }

  // La persona escribió en el chat durante la tarea (ADR-0044): la tarea se
  // cancela (lo hecho queda y se puede deshacer) y la pestaña queda libre.
  // El panel lo dice con el motivo de la tarea (user_took_over).
  async function userTookOver(run) {
    try {
      await rpc('runs.cancel', { run_id: run.id, reason: 'user_took_over' })
    } catch (err) {
      // Ya terminó (wrong_state): da igual. Si el motor no responde, se
      // reintenta en la consulta siguiente.
      if (err.code !== 'wrong_state' && err.code !== 'not_found') {
        active = { runId: run.id, state: run.state, phase: 'engine_error', message: tookOver(), error: err.message, canCancel: true }
        return
      }
    }
    tab = idleTab()
    await saveTab()
    active = null
    runError = ''
    lastReply = null
    chat.at = 0
    details.delete(run.id)
    recentAt = 0
  }

  // El mensaje del paso está en el cuadro y no se ha enviado: según el modo
  // del sitio, espera al usuario, pide aprobarlo, cuenta o pulsa enviar.
  async function beforeSend(page, run) {
    const step = run.step_count
    const p = prefsFor(page.site)
    const manual = ['prompt_inserted', t('phase_prompt_inserted')]
    if (tab.clicked?.step === step) {
      if (Date.now() - tab.clicked.at < SEND_CONFIRM_MS) return ['sending', t('phase_sending')]
      // Pasó el plazo, el texto sigue en el cuadro y el chat no muestra el
      // mensaje: el sitio no acepta el envío de la extensión. No se insiste
      // (podría duplicar el mensaje): el sitio pasa a modo manual.
      if (p.effective !== 'manual') await rejectSite(page, 'send_not_accepted')
      return manual
    }
    if (p.effective === 'manual')
      return protocolLost(run) ? ['prompt_inserted', t('phase_protocol_lost_manual')] : manual
    if (tab.hold) return ['send_stopped', t('phase_send_stopped'), { canContinue: true }]
    // La IA dejó de seguir el protocolo dos veces seguidas (TASK-050): la
    // corrección no se envía sola; el usuario elige entre enviarla, una
    // conversación nueva u otro chat.
    if (protocolLost(run) && tab.approvedStep !== step)
      return ['approve_send', t('phase_protocol_lost_approve'), { canApproveSend: true }]
    if (p.mode === 'approve' && tab.approvedStep !== step)
      return ['approve_send', t('phase_approve_send'), { canApproveSend: true }]
    // El intervalo empieza cuando el mensaje queda listo (se suma al
    // procesamiento). El primer mensaje del ciclo lo escribió el usuario.
    const sendAt = (tab.readyAt ?? 0) + (step === 0 ? 0 : p.interval * 1000)
    if (Date.now() < sendAt) return ['countdown', t('phase_countdown'), { sendAt, canStop: true }]
    if (page.state !== 'ready' && page.state !== 'too_long') return ['waiting_page', PAGE_WAIT()[page.state] ?? t('wait_not_ready_generic')]
    const button = page.variant.sendButton?.()
    if (!button || button.disabled) {
      if (Date.now() - sendAt > BUTTON_WAIT_MS) {
        await rejectSite(page, 'no_send_button')
        return manual
      }
      return ['sending', t('phase_sending')]
    }
    // Se guarda antes de pulsar: si la página se recarga a mitad, no se
    // vuelve a pulsar sin comprobar.
    tab = { ...tab, clicked: { step, at: Date.now() } }
    await saveTab()
    clickSend(page.variant)
    return ['sending', t('phase_sending')]
  }

  // El texto pendiente es un traspaso: va a una conversación nueva del sitio.
  // Devuelve null si la pestaña ya la muestra (vacía, la que se abrió para
  // este paso) o la fase mientras se abre. Navegar no es enviar: se hace en
  // todos los modos.
  async function openConversation(page, run) {
    const step = run.step_count
    const here = conversationKey()
    const h = tab.handoff?.runId === run.id && tab.handoff.step === step ? tab.handoff : null
    if (h && here === h.key) {
      if (!page.variant.messages('user').length) {
        // La conversación abierta para el traspaso es ya la del chat de la
        // pestaña: si la tarea sigue en otro sitio antes de enviar nada
        // aquí, la pestaña no la toma por una conversación ajena.
        if (tab.conv !== here) {
          tab = { ...tab, conv: here }
          await saveTab()
        }
        return null
      }
      // La conversación "nueva" ya tiene mensajes: no es la que se abrió.
    } else if (h && Date.now() - h.at < OPEN_WAIT_MS) return ['new_conversation', t('phase_opening_conv')]
    if ((h?.tries ?? 0) >= OPEN_TRIES) {
      // No se pudo abrir sola: vale una conversación vacía que abra el usuario.
      if (here !== h.from && page.state === 'ready' && !page.variant.messages('user').length) {
        tab = { ...tab, handoff: { ...h, key: here } }
        await saveTab()
        return null
      }
      return ['handoff_failed', t('phase_handoff_failed')]
    }
    if (page.state === 'streaming') return ['waiting_page', PAGE_WAIT().streaming]
    const target = newConversationTarget()
    tab = { ...tab, handoff: { runId: run.id, step, key: target.key, from: here, tries: (h?.tries ?? 0) + 1, at: Date.now() }, clicked: null }
    await saveTab()
    location.assign(target.url)
    return ['new_conversation', t('phase_opening_conv')]
  }

  // La página no deja enviar (aviso de límite de uso, ADR-0042): primero una
  // conversación nueva del mismo sitio; si ya se está en ella (el traspaso
  // sigue pendiente hasta que el sitio responda) y tampoco deja, se avisa al
  // usuario, que puede esperar o seguir en otro chat.
  async function limitReached(page, run) {
    if (!run.new_conversation) return requestNewConversation(run, 'provider')
    const opening = await openConversation(page, run)
    if (opening) return opening
    return ['limit', PAGE_WAIT().limit]
  }

  // Pide al motor que el texto del paso vaya a una conversación nueva (el
  // chat avisó del límite o lo pidió el usuario). El texto rehecho es otro:
  // en "aprobar y enviar" se aprueba otra vez, salvo el primer mensaje del
  // ciclo, que escribió el usuario.
  async function requestNewConversation(run, reason) {
    const step = run.step_count
    try {
      await rpc('runs.new_conversation', { run_id: run.id, step, reason })
    } catch (err) {
      if (err.code !== 'wrong_state') {
        runError = t('err_request_new_conv', { error: err.message })
        return ['reply_failed', t('phase_new_conv_failed')]
      }
      return ['chat_error', t('phase_conv_stuck')]
    }
    tab = { ...tab, insertedStep: null, approvedStep: step === 0 ? 0 : null, clicked: null, handoff: null, hold: false }
    await saveTab()
    return ['new_conversation', t('phase_preparing_handoff')]
  }

  // Sigue la tarea en otro sitio (TASK-040): el motor arma un traspaso para
  // ese sitio y la extensión abre una pestaña suya que se queda con la
  // ejecución. Esta pestaña la suelta.
  async function switchSite(run, site) {
    const a = ADAPTERS[site]
    const target = siteTarget(site)
    if (!a || !target || site === inspectPage().site) return t('err_pick_other_chat')
    const step = run.step_count
    // Si el sitio ya era el destino (la pestaña no se abrió), basta abrirla.
    if (run.handoff_provider !== a.provider || !run.new_conversation) {
      try {
        await rpc('runs.new_conversation', { run_id: run.id, step, reason: 'switch', provider: a.provider, paid_plan: prefsFor(site).paid })
      } catch (err) {
        if (err.code === 'wrong_state') return t('err_not_waiting_message')
        throw err
      }
    }
    return openSiteTab(run, site, target)
  }

  // Abre una pestaña del sitio que se queda con la ejecución (TASK-040) y
  // suelta esta.
  async function openSiteTab(run, site, target) {
    const a = ADAPTERS[site]
    const step = run.step_count
    // Estado de la pestaña nueva: la ejecución, con la conversación que se
    // abre para el traspaso. El primer mensaje del ciclo lo escribió el
    // usuario; el traspaso de un paso posterior se aprueba en "aprobar y
    // enviar", como cualquier mensaje.
    const value = {
      chatId: tab.chatId, conv: target.key, runId: run.id,
      approvedStep: step === 0 ? 0 : null, handoff: { runId: run.id, step, key: target.key, from: null, tries: 1, at: Date.now() },
    }
    const r = await send({ type: 'tab:open', url: target.url, value })
    if (!r || r.error) {
      runError = t('err_open_site', { site: a.label, error: r?.error?.message ?? t('no_answer') })
      return runError
    }
    tab = { ...idleTab(), movedTo: { runId: run.id, site, label: a.label } }
    active = null
    runError = ''
    await saveTab()
    return null
  }

  async function rejectSite(page, why) {
    await updatePrefs(page.site, { rejected: { at: Date.now(), why } })
  }

  // El chat rechazó el mensaje por largo (protocolo v2): el motor baja el
  // tope de mensaje y vuelve a armar el texto, con los resultados recortados
  // (la IA lee el resto con read_more). Luego se escribe de nuevo.
  async function messageTooLong(v, run) {
    const step = run.step_count
    if (tab.tooLongStuck === step) return ['chat_error', PAGE_WAIT().too_long_stuck]
    try {
      await rpc('runs.message_too_long', { run_id: run.id, step })
    } catch (err) {
      if (err.code !== 'wrong_state') {
        runError = t('err_request_shorter', { error: err.message })
        return ['reply_failed', t('phase_rejected_long')]
      }
      tab = { ...tab, tooLongStuck: step }
      await saveTab()
      return ['chat_error', PAGE_WAIT().too_long_stuck]
    }
    // El mensaje rehecho es otro texto: en "aprobar y enviar" se aprueba otra vez.
    tab = { ...tab, insertedStep: null, baseUserKey: lastUserKey(v), approvedStep: null, clicked: null }
    await saveTab()
    return ['too_long', t('phase_too_long')]
  }

  // Una llamada a un conector en curso (TASK-056). El progreso que mande el
  // servidor lo muestra el panel en su tarjeta.
  function connectorBusy(actions) {
    const a = actions.find((x) => x.state === 'started' && x.effect?.kind === 'mcp')
    return a ? t('phase_connector_busy', { server: a.effect.server }) : ''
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
      active = { runId: tab.runId, state: 'unknown', phase: 'engine_error', message: t('err_engine_unreachable'), error: err.message, canCancel: false }
      return
    }
    const run = detail.run
    details.set(run.id, { updatedAt: run.updated_at, run, actions: detail.actions ?? [], handoffs: detail.handoffs ?? [], processes: detail.processes ?? [] })
    if (FINISHED.has(run.state)) {
      // El ciclo terminó: la pestaña queda libre para el siguiente mensaje.
      tab = idleTab()
      await saveTab()
      active = null
      runError = ''
      chat.at = 0
      chatInfoAt = 0 // la memoria y el nombre pudieron cambiar
      recentAt = 0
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
        {
          const waiting = (detail.actions ?? []).filter((a) => a.state === 'awaiting_approval')
          message = waiting.some((a) => a.command)
            ? t('phase_approve_command')
            : waiting.some((a) => a.proposal)
              ? t('phase_approve_patch')
              : waiting.some((a) => a.effect?.kind === 'connector')
                ? t('phase_approve_connector')
              : waiting.some((a) => a.effect?.kind === 'mcp')
                ? t('phase_approve_mcp')
                : waiting.some((a) => a.effect)
                ? t('phase_approve_action')
                : t('phase_waiting_decision')
        }
        break
      case 'created':
      case 'running':
        phase = 'working'
        {
          // Un conector aprobado espera a que el usuario inicie sesión (TASK-055).
          const signin = (detail.actions ?? []).find((a) => a.state === 'started' && a.effect?.connector?.phase === 'signin')
          message = run.driver_error ? t('phase_stopped', { error: run.driver_error })
            : signin ? (signin.effect.connector.auth_server ? t('phase_signin', { server: signin.effect.connector.auth_server }) : t('phase_signin_service'))
            : connectorBusy(detail.actions ?? []) || t('phase_working')
        }
        opts = { canResume: !!run.driver_error }
        break
      case 'paused':
        phase = 'paused'
        message = t('phase_paused')
        opts = { canResume: true }
        break
      case 'indeterminate':
        phase = 'indeterminate'
        message = t('phase_indeterminate')
        break
      default:
        phase = 'unknown'
        message = run.state
    }
    active = {
      runId: run.id, state: run.state, step: run.step_count, phase, message, error: runError,
      canInsert: !!opts.canInsert, canResume: !!opts.canResume, canCancel: true,
      canApproveSend: !!opts.canApproveSend, canStop: !!opts.canStop, canContinue: !!opts.canContinue, sendAt: opts.sendAt ?? 0,
      // El texto es un traspaso a una conversación nueva; o se puede pedir.
      newConversation: !!run.new_conversation,
      // El texto pide a la IA notas antes de pasar a otra conversación.
      notesRequest: !!run.notes_request,
      canNewConversation: run.state === 'awaiting_reply' && !run.new_conversation && !run.reply_delivered && NEW_CONV_PHASES.has(phase) && opts.canNewConversation !== false,
      // Otros sitios donde seguir la tarea (TASK-040), también cuando la IA
      // perdió el protocolo (TASK-050).
      switchTo: run.state === 'awaiting_reply' && !run.reply_delivered && (SWITCH_PHASES.has(phase) || (protocolLost(run) && NEW_CONV_PHASES.has(phase))) ? otherSites(page.site) : [],
      protocolLost: protocolLost(run),
      // El mensaje que se va a enviar, para revisarlo en el panel.
      pending: SHOW_PENDING.has(phase) ? clip(run.pending_prompt ?? '', PREVIEW_CHARS) : '',
      pendingChars: SHOW_PENDING.has(phase) ? (run.pending_prompt ?? '').length : 0,
    }
  }

  // ---- Vista para el panel -------------------------------------------------

  // Destino de una acción para mostrarla: ruta, patrón, archivos o comando.
  function actionTarget(a) {
    if (a.proposal) return a.proposal.path
    if (a.command) return a.command.command
    if (a.effect) return effectTarget(a.effect)
    try {
      const args = JSON.parse(a.args)
      if (Array.isArray(args.files)) return args.files.map((f) => f?.path).filter(Boolean).join(', ')
      if (Array.isArray(args.paths)) return args.paths.join(', ')
      return String(args.path ?? args.pattern ?? args.query ?? args.id ?? args.action_id ?? args.output_id ?? args.process_id ?? [args.server, args.tool].filter(Boolean).join('/'))
    } catch {
      return ''
    }
  }
  // Lo que el panel necesita para contar la acción en palabras (TASK-064):
  // cuántos archivos y qué se buscó.
  function actionBrief(a) {
    try {
      const args = JSON.parse(a.args)
      const list = Array.isArray(args.files) ? args.files : Array.isArray(args.paths) ? args.paths : null
      const query = args.query ?? args.pattern
      return { count: list ? list.length : 0, query: typeof query === 'string' ? clip(query, 80) : '' }
    } catch {
      return { count: 0, query: '' }
    }
  }
  const clip = (s, n) => (s && s.length > n ? s.slice(0, n) + '…' : s ?? '')
  // delete_path, move_path, http_request (ADR-0021) y mcp_call (ADR-0022).
  // Y el conector que propone la IA (mcp_propose, TASK-055).
  const effectTarget = (e) => (e.kind === 'move' ? `${e.path} → ${e.to}` : e.kind === 'http' ? `${e.method} ${e.url}`
    : e.kind === 'mcp' ? (e.resource ? `${e.server} ${e.resource}` : `${e.server}/${e.tool}`)
    : e.kind === 'connector' ? e.connector?.name ?? '' : e.path)

  function chatView() {
    const runs = chat.runs.map((r) => details.get(r.id)?.run ?? r)
    // La ejecución en curso aparece aunque runs.list aún no la traiga.
    if (tab?.runId && !runs.some((r) => r.id === tab.runId) && details.has(tab.runId)) runs.push(details.get(tab.runId).run)
    return runs.map((r) => {
      const actions = (details.get(r.id)?.actions ?? []).map((a) => ({
        id: a.id, step: a.step, tool: a.tool, target: clip(actionTarget(a), 160), ...actionBrief(a), state: a.state, status: a.status ?? '',
        error: clip(a.error, 300), proposal: a.proposal ?? null, command: a.command ?? null, effect: a.effect ?? null,
        auto_approved: !!a.auto_approved, external: clip(a.external, 200), guard: (a.guard ?? []).map((g) => clip(g, 200)), reason: clip(a.reason, 200),
        // Progreso de una llamada a un conector en curso (TASK-056).
        progress: a.state === 'started' && a.progress ? { progress: a.progress.progress, total: a.progress.total ?? 0, message: clip(a.progress.message, 200) } : null,
      }))
      const proposal = r.memory_proposal ?? ''
      return {
        id: r.id, goal: r.goal, attachments: r.attachments ?? [], state: r.state, reason: r.reason ?? '', final_text: r.final_text ?? '', step_count: r.step_count,
        with_summary: !!r.with_summary, memory_saved: !!r.memory_saved_rev, created_at: r.created_at, actions,
        handoffs: (details.get(r.id)?.handoffs ?? []).map((x) => ({ step: x.step, conversation: x.conversation, reason: x.reason, notes_bytes: x.notes_bytes ?? 0, provider: x.provider ?? '', from_provider: x.from_provider ?? '' })),
        memory_proposal: proposal && chatInfo?.memory !== proposal && !tab?.dismissed?.includes(r.id) ? proposal : '',
        memory_proposal_reason: r.memory_proposal_reason ?? '',
        undone_at: r.undone_at ?? 0, undo: r.undo ?? null,
        // Procesos en segundo plano (TASK-054): mueren al terminar la tarea.
        processes: (details.get(r.id)?.processes ?? []).map((x) => ({ id: x.id, command: clip(x.command, 300), shown_dir: x.shown_dir ?? '',
          started_at: x.started_at, running: !!x.running, exit_code: x.exit_code ?? null, stopped_by: x.stopped_by ?? '' })),
      }
    })
  }

  function buildView(page) {
    const pageInfo = { state: page.state, variant: page.variant?.name ?? '', label: page.adapter?.label ?? '' }
    const ready = page.state === 'ready'
    // La tarea que siguió en otro sitio, mientras no termine (TASK-040).
    const movedRun = tab?.movedTo && details.get(tab.movedTo.runId)?.run
    const moved = tab?.movedTo && !(movedRun && FINISHED.has(movedRun.state)) ? tab.movedTo.label : ''
    let sendBlocked = ''
    if (tab?.runId) sendBlocked = t('blocked_task_running')
    else if (moved) sendBlocked = t('blocked_moved', { site: moved })
    else if (noticePending(page.site)) sendBlocked = t('blocked_notice', { site: page.adapter?.label ?? page.site })
    // Con el aviso de límite se puede empezar igual: la tarea prueba en una
    // conversación nueva y avisa si tampoco deja (ADR-0042).
    else if (!ready && page.state !== 'conv_full' && page.state !== 'limit') sendBlocked = PAGE_WAIT()[page.state] ?? t('wait_not_ready_generic')
    const c = chatInfo && chatInfo.id === tab?.chatId ? chatInfo : null
    return {
      tabId,
      page: pageInfo,
      chatId: tab?.chatId ?? '',
      // La conversación ya tiene mensajes (ADR-0044): el chat tiene su
      // contexto aunque aún no haya tareas.
      conversation: !!page.variant && page.variant.messages('user').length > 0,
      // El chat de la pestaña (null: aún no existe; lo crea el primer mensaje).
      chat: c
        ? {
          id: c.id, title: c.title, title_source: c.title_source, workdir: c.workdir ?? '', workdir_is_home: !!c.workdir_is_home,
          workdir_planned: c.workdir_planned ?? '', workdir_own: !!c.workdir_own,
          memory: c.memory, memory_rev: c.memory_rev, memory_sections: c.memory_sections ?? [], memory_updated_at: c.memory_updated_at ?? 0,
          permission_mode: c.permission_mode ?? '', effective_permission_mode: c.effective_permission_mode || 'ask', runs: chat.id === c.id ? chat.runs.length : 0,
        }
        : null,
      // Chats recientes: los que tienen tareas, y el de la pestaña.
      recent: recent.filter((x) => x.runs > 0 || x.id === tab?.chatId).slice(0, RECENT).map((x) => ({
        id: x.id, title: x.title, site: siteOfProvider(x.provider), label: providerName(x.provider), at: x.last_activity, current: x.id === tab?.chatId, busy: !!x.active_run_id,
      })),
      locked: !!tab?.runId,
      picking,
      typePath,
      runs: chatView(),
      active,
      canSend: !sendBlocked,
      sendBlocked,
      moved,
      send: sendView(page),
      error: engineError,
    }
  }

  const providerName = (provider) => ADAPTERS[siteOfProvider(provider)]?.label ?? String(provider ?? '')

  function sendView(page) {
    if (!page.site) return null
    const p = prefsFor(page.site)
    return {
      site: page.site, label: page.adapter?.label ?? page.site, mode: p.mode, effective: p.effective, interval: p.interval,
      autoAllowed: AUTO_SITES.has(page.site), rejected: rejectedText(p.rejected, page),
      paid: p.paid, paidAllowed: PAID_SITES.has(page.site),
      notice: noticePending(page.site) ? page.site : '',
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
      if (active.phase === 'approval') msg = t('ind_approval')
      else if (active.phase === 'indeterminate') msg = t('ind_indeterminate')
      else if (active.phase === 'approve_send') msg = t('ind_approve_send')
      else if (active.phase === 'countdown') msg = t('ind_countdown', { s: Math.max(1, Math.ceil((active.sendAt - Date.now()) / 1000)) })
      else msg = active.message
      tone = ['prompt_inserted', 'reinsert', 'composer_busy', 'approval', 'approve_send', 'send_stopped', 'indeterminate', 'handoff_failed', 'limit', 'site_notice', 'switch_elsewhere'].includes(active.phase) ? 'act' : ''
    } else if (page.state === 'ui_unrecognized') {
      msg = t('ind_unrecognized')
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
      case 'setFolder': {
        const path = String(m.path ?? '').trim()
        if (!path) return t('err_write_path')
        return setFolder(path)
      }
      case 'ownFolder':
        return setFolder('')
      case 'renameChat':
        return renameChat(m.title)
      case 'openChat':
        return openChat(String(m.chatId ?? ''))
      case 'newChat':
        return newChat()
      case 'practice':
        return startPractice()
      case 'typePath':
        typePath = !!m.value
        return null
      case 'send':
        return startRun(m.text, m.attachments, m.site ? String(m.site) : '')
      case 'insert':
        insertRequested = true
        return null
      case 'approveSend': {
        // Solo el mensaje que el panel mostró: el del paso que sigue escrito.
        if (!tab?.runId || m.runId !== tab.runId || Number(m.step) !== tab.insertedStep || tab.deliveredStep === tab.insertedStep)
          return t('err_message_not_waiting')
        tab = { ...tab, approvedStep: tab.insertedStep, hold: false }
        await saveTab()
        return null
      }
      case 'stopSend':
        // En "aprobar y enviar" vuelve a pedir la aprobación; en automático
        // retiene el envío hasta "Seguir". La ejecución no cambia.
        if (!tab?.runId) return null
        tab = prefsFor(inspectPage().site).mode === 'approve' ? { ...tab, approvedStep: null } : { ...tab, hold: true }
        await saveTab()
        return null
      case 'continueSend':
        if (!tab?.runId) return null
        tab = { ...tab, hold: false, readyAt: Date.now() }
        await saveTab()
        return null
      case 'setSendMode': {
        const site = inspectPage().site
        if (!site) return t('err_unknown_site')
        const mode = String(m.mode ?? '')
        if (!MODES.includes(mode)) return t('err_mode_unknown')
        if (mode === 'auto' && !AUTO_SITES.has(site)) return t('err_auto_unavailable')
        if (mode === 'auto' && m.acknowledged !== true) return t('err_confirm_auto')
        // Elegir un modo es pedir que se use: también vuelve a probar el envío
        // en un sitio que lo había rechazado.
        await updatePrefs(site, { mode, rejected: null, ...(mode === 'auto' ? { autoAcknowledgedAt: Date.now() } : {}) })
        if (tab?.runId) {
          tab = { ...tab, clicked: null, readyAt: Date.now() }
          await saveTab()
        }
        return null
      }
      case 'setInterval': {
        const site = inspectPage().site
        const n = Number(m.seconds)
        if (!site) return t('err_unknown_site')
        if (!Number.isInteger(n) || n < INTERVAL.min || n > INTERVAL.max) return t('err_interval_range', { min: INTERVAL.min, max: INTERVAL.max })
        await updatePrefs(site, { interval: n })
        return null
      }
      case 'setPaidPlan': {
        // Vale desde el siguiente ciclo: el motor fija el tope al empezarlo.
        const site = inspectPage().site
        if (!PAID_SITES.has(site)) return t('err_no_paid_plan')
        await updatePrefs(site, { paid: m.paid === true })
        return null
      }
      case 'ackNotice': {
        const site = inspectPage().site
        if (!SITE_NOTICE.has(site)) return null
        if (m.acknowledged !== true) return t('err_confirm_notice')
        await updatePrefs(site, { noticeAckAt: Date.now() })
        return null
      }
      case 'retrySend': {
        // Volver a probar el envío por la extensión en un sitio que lo rechazó.
        const site = inspectPage().site
        if (!site) return null
        await updatePrefs(site, { rejected: null })
        if (tab?.runId) {
          tab = { ...tab, clicked: null, readyAt: Date.now() }
          await saveTab()
        }
        return null
      }
      case 'newConversation': {
        // El usuario pide seguir en una conversación nueva (p. ej. el chat
        // pasó a un modelo más pequeño o va lento).
        const run = details.get(tab?.runId)?.run
        if (!run || m.runId !== run.id || !active?.canNewConversation) return t('err_cannot_new_conv')
        await requestNewConversation(run, 'user')
        return null
      }
      case 'switchSite': {
        const run = details.get(tab?.runId)?.run
        if (!run || m.runId !== run.id || !active?.switchTo?.some((x) => x.site === m.site)) return t('err_cannot_switch')
        return switchSite(run, String(m.site))
      }
      case 'cancel':
        if (tab?.runId) await rpc('runs.cancel', { run_id: tab.runId })
        return null
      case 'resume':
        if (tab?.runId) await rpc('runs.resume', { run_id: tab.runId })
        return null
      case 'decide': {
        if (m.runId !== tab?.runId) return t('err_not_waiting_decision')
        // trust: permitir el comando sin volver a preguntar (TASK-053). El
        // motor arma la regla con el comando de la acción.
        const trust = m.approve && m.trust && TRUST_MATCH.has(m.trust.match) && TRUST_SCOPE.has(m.trust.scope) ? { match: m.trust.match, scope: m.trust.scope } : undefined
        await rpc('runs.decide', { run_id: m.runId, action_id: m.actionId, approve: !!m.approve, reason: m.approve ? '' : String(m.reason ?? '').slice(0, 500), trust })
        return null
      }
      case 'decideAll': {
        // "Aprobar todo" del paso (TASK-053).
        if (m.runId !== tab?.runId) return t('err_not_waiting_decision')
        const ids = Array.isArray(m.actionIds) ? m.actionIds.filter((x) => typeof x === 'string').slice(0, 200) : []
        if (!ids.length) return t('err_nothing_to_approve')
        await rpc('runs.decide_all', { run_id: m.runId, action_ids: ids })
        return null
      }
      case 'resolve':
        if (m.runId !== tab?.runId) return t('err_not_waiting_answer')
        await rpc('runs.resolve', { run_id: m.runId, action_id: m.actionId, applied: !!m.applied })
        return null
      case 'setPermissionMode':
        return setPermissionMode(String(m.mode ?? ''), !!m.acknowledged)
      case 'acceptMemory': {
        const proposal = details.get(m.runId)?.run.memory_proposal
        if (!proposal) return t('err_no_memory_proposal')
        const c = await rpc('chats.get', { chat_id: details.get(m.runId).run.chat_id })
        await rpc('chats.set_memory', { chat_id: c.id, memory: proposal, base_rev: c.memory_rev })
        chatInfoAt = 0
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
        return t('err_unknown_command')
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
      run.then((error) => error, (err) => t('err_failed', { error: err.message })).then((error) => {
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
        await refreshRecent()
        await followConversation(page)
        if (!tab?.runId && tab?.autostart) await autostart(page)
        if (tab?.runId) await withRun(page)
        else active = null
        await refreshChat()
        await refreshChatInfo()
        await rememberUrl(page)
        publish(page)
      } catch (err) {
        console.warn('agent-helper', err)
      }
    }).finally(() => {
      clearTimeout(timer)
      timer = setTimeout(tick, TICK_MS)
    })
  }

  // Al cambiar el idioma se vuelven a escribir los textos del indicador y del panel.
  self.AHI18n.onChange(() => {
    lastViewKey = ''
    indicator.setTitle(t('indicator_title'))
    if (started) tick()
  })

  Promise.all([send({ type: 'hello' }), send({ type: 'tab:get' }), chrome.storage.local.get(['sendPrefs']), self.AHI18n.load().catch(() => {})]).then(([hello, r, prefs]) => {
    indicator.setTitle(t('indicator_title'))
    tabId = hello?.tabId ?? null
    tab = r?.value ?? null
    sendPrefs = prefs.sendPrefs ?? {}
    started = true
    tick()
  })
})()

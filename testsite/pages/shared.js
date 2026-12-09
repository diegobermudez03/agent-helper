// Comportamiento común de las variantes: estado, envío y respuestas guionadas.
// Cada variante pasa sus funciones de dibujo; los selectores son solo suyos.
window.FakeChat = function FakeChat(ui) {
  const q = new URLSearchParams(location.search)
  let state = q.get('state') || 'ready'
  const chunkMs = Number(q.get('chunk') || 40)
  // ?maxlen=<n>: rechaza los mensajes más largos con un error, como un chat
  // real (TASK-019). El mensaje rechazado no consume respuesta del guion.
  const maxLen = Number(q.get('maxlen') || 0)
  // ?conv=<id>: la conversación se guarda en localStorage y vuelve a
  // aparecer al recargar o al abrirla en otra pestaña, como en un chat real
  // (TASK-020). Sin conv, solo se guarda cuántas respuestas se usaron.
  let conv = q.get('conv')
  // ?conv_on_reply=1: una conversación nueva (sin conv) recibe su id en la
  // dirección al terminar la primera respuesta, como Gemini (/app →
  // /app/<id>) o ChatGPT (/ → /c/<id>).
  const convOnReply = q.get('conv_on_reply') === '1'
  // ?accept_synthetic=1: un clic de script en enviar sí envía, como en un
  // chat que acepta el envío hecho por la extensión (TASK-021). Sin él, el
  // sitio lo rechaza, como uno que exige gestos reales.
  const acceptSynthetic = q.get('accept_synthetic') === '1'
  // ?convmax=<n>: la conversación admite n mensajes; el siguiente muestra el
  // aviso de que llegó a su límite y hay que empezar otra (TASK-022). No
  // consume respuesta del guion.
  const convMax = Number(q.get('convmax') || 0)
  // ?shared_count=1: las respuestas del guion siguen de una conversación a
  // otra de la misma página (un ciclo que pasa a otra conversación sigue el
  // mismo guion). La cuenta es por guion: otro guion en la misma página
  // empieza por su primera respuesta.
  const sharedCount = q.get('shared_count') === '1'
  // ?count_key=<nombre>: las respuestas del guion siguen entre conversaciones
  // y variantes que compartan el nombre (una tarea que pasa de /c/ a /g/,
  // TASK-040).
  const countName = q.get('count_key')
  // ?prose_unmarked=1: un mensaje sin la marca del protocolo (escrito a mano
  // por la persona) recibe una respuesta en prosa y no gasta respuesta del
  // guion, como un chat real que conversa normal (chats híbridos, ADR-0044).
  const proseUnmarked = q.get('prose_unmarked') === '1'
  // ?limit_after=<variante>:<n>: en esa variante, tras n respuestas (contadas
  // entre conversaciones, por count_key o guion) aparece el aviso de límite
  // de uso y el cuadro se bloquea, como en un plan gratuito (TASK-040).
  const [limitVariant, limitN] = (q.get('limit_after') ?? '').split(':')
  const limitAfter = limitVariant === ui.name ? Number(limitN) || 0 : 0
  const limitKey = 'fakechat:limit:' + ui.name + ':' + (countName ?? q.get('script') ?? '')
  if (limitAfter && Number(localStorage.getItem(limitKey) || 0) >= limitAfter) state = 'limit'
  let key = 'fakechat:' + location.pathname + (conv ? ':' + conv : '')
  let store = conv ? localStorage : sessionStorage
  const countKey = countName ? 'fakechat:count:' + countName : sharedCount ? 'fakechat:' + location.pathname + ':shared:' + (q.get('script') ?? '') : key
  const countStore = sharedCount || countName ? localStorage : store
  const saved = conv ? JSON.parse(store.getItem(key + ':msgs') || '[]') : []
  const save = () => conv && store.setItem(key + ':msgs', JSON.stringify(saved))
  let replies = []
  let sent = Number(countStore.getItem(countKey) || 0)
  let busy = false

  const log = (via, text) =>
    fetch('/api/log', { method: 'POST', body: JSON.stringify({ variant: ui.name, via, text }) }).catch(() => {})

  async function reply(n, prose) {
    if (state === 'error') return ui.showError('Algo salió mal. Inténtalo de nuevo.')
    // {{ACTION:<herramienta>}}: el action_id del primer resultado de esa
    // herramienta en los mensajes de esta conversación (TASK-058: las notas
    // citan un extracto por action_id, que cambia en cada ejecución).
    const text = prose ?? (replies[n] ?? 'No tengo más respuestas guionadas.').replace(/\{\{ACTION:([a-z_]+)\}\}/g, (all, tool) => {
      const re = new RegExp(`"action_id":"(act_[0-9a-f]+)","tool":"${tool}"`)
      for (const m of saved) {
        const hit = m.role === 'user' && re.exec(m.text)
        if (hit) return hit[1]
      }
      return all
    })
    busy = true
    ui.setBusy(true)
    const node = ui.addMessage('assistant', '')
    // Streaming: el texto crece por trozos; al terminar se renderiza el
    // Markdown. Una respuesta larga va en trozos más grandes (25 como mucho):
    // en Chrome headless, cada trozo de un texto de ~33 KB costaba cerca de
    // un segundo.
    const step = Math.max(12, Math.ceil(text.length / 25))
    for (let i = step; i < text.length + step; i += step) {
      ui.updateMessage(node, text.slice(0, i), false)
      await new Promise((r) => setTimeout(r, chunkMs))
    }
    ui.updateMessage(node, text, true)
    saved.push({ role: 'assistant', text })
    if (convOnReply && !conv) {
      conv = 'u' + Date.now().toString(36)
      key = 'fakechat:' + location.pathname + ':' + conv
      store = localStorage
      q.set('conv', conv)
      history.replaceState(null, '', location.pathname + '?' + q)
    }
    save()
    busy = false
    ui.setBusy(false)
    if (limitAfter) {
      const used = Number(localStorage.getItem(limitKey) || 0) + 1
      localStorage.setItem(limitKey, String(used))
      if (used >= limitAfter) {
        state = 'limit'
        ui.mount('limit', submit)
      }
    }
  }

  async function submit(via) {
    if (busy || state === 'logged_out' || state === 'limit') return
    const text = ui.readInput().trim()
    if (!text) return
    log(via, text)
    // Un clic de script (no confiable) se registra pero no envía: así una
    // prueba detecta a una extensión que intenta enviar sin gesto del usuario
    // (salvo con ?accept_synthetic=1).
    if (via === 'synthetic' && !acceptSynthetic) return
    ui.clearInput()
    ui.addMessage('user', text)
    saved.push({ role: 'user', text })
    save()
    if (maxLen && text.length > maxLen)
      return ui.showError('The message you submitted was too long, please reload the conversation and submit something shorter.')
    if (convMax && saved.filter((m) => m.role === 'user').length > convMax)
      return ui.showError("You've reached the maximum length for this conversation, but you can keep talking by starting a new chat.")
    if (proseUnmarked && !/^\s*\[agent-helper:\d /.test(text)) {
      const words = text.split(/\s+/).slice(0, 8).join(' ')
      return reply(0, `Respuesta en prosa a «${words}». Te contesto normal, sin herramientas: es una charla.`)
    }
    const n = sent++
    countStore.setItem(countKey, String(sent))
    await reply(n)
  }

  // ?script=<nombre>: guion de testsite/scripts/<nombre>.json en vez del
  // del servidor.
  const script = q.get('script')
  // ?var=<texto> y ?var2=<texto>: reemplazan {{VAR}} y {{VAR2}} en el guion
  // (p. ej. la URL o la ruta de un servidor de prueba, que cambian en cada
  // ejecución).
  // El valor cae dentro del bloque JSON de la respuesta, así que se escapa
  // como una cadena JSON: una ruta de Windows lleva barras invertidas y
  // "\bin" se leería como un carácter de control.
  const jsonEsc = (v) => JSON.stringify(v).slice(1, -1)
  const vars = [['{{VAR}}', jsonEsc(q.get('var') ?? '')], ['{{VAR2}}', jsonEsc(q.get('var2') ?? '')]]
  fetch('/api/script' + (script ? '?name=' + encodeURIComponent(script) : '')).then((r) => r.json()).then((d) => {
    replies = d.replies.map((r) => vars.reduce((acc, [k, v]) => acc.replaceAll(k, v), r))
    ui.mount(state, submit)
    // ?render=<ms>: la conversación guardada aparece tarde, como en ChatGPT
    // al cambiar de conversación (la URL cambia antes que los mensajes).
    setTimeout(() => {
      for (const m of saved) ui.addMessage(m.role, m.text)
    }, Number(q.get('render') || 0))
  })
}

// Renderiza Markdown mínimo: bloques cercados como <pre><code>, el resto
// texto. Como en un chat real (CommonMark), las cercas solo cuentan al
// principio de una línea, son de tres o más ` o ~, y un bloque se cierra con
// una cerca del mismo carácter, al menos igual de larga y sin lenguaje: un
// ``` dentro de un bloque de ~~~~ es texto (protocolo v3, TASK-049). Un
// bloque sin cerrar llega hasta el final.
window.renderMarkdown = function renderMarkdown(text, h) {
  const out = []
  const lines = text.split('\n')
  const fence = (l) => /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(l)
  let prose = []
  const flush = () => { if (prose.length) out.push(h.p(prose.join('\n'))); prose = [] }
  for (let i = 0; i < lines.length; i++) {
    const open = fence(lines[i])
    if (!open || (open[1][0] === '`' && open[2].includes('`'))) { prose.push(lines[i]); continue }
    flush()
    const body = []
    let j = i + 1
    for (; j < lines.length; j++) {
      const close = fence(lines[j])
      if (close && close[1][0] === open[1][0] && close[1].length >= open[1].length && !close[2].trim()) break
      body.push(lines[j])
    }
    out.push(h.code(open[2].trim().split(/\s/)[0], body.join('\n')))
    i = j
  }
  flush()
  return out
}

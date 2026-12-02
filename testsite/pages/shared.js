// Comportamiento común de las variantes: estado, envío y respuestas guionadas.
// Cada variante pasa sus funciones de dibujo; los selectores son solo suyos.
window.FakeChat = function FakeChat(ui) {
  const q = new URLSearchParams(location.search)
  const state = q.get('state') || 'ready'
  const chunkMs = Number(q.get('chunk') || 40)
  // ?maxlen=<n>: rechaza los mensajes más largos con un error, como un chat
  // real (TASK-019). El mensaje rechazado no consume respuesta del guion.
  const maxLen = Number(q.get('maxlen') || 0)
  const key = 'fakechat:' + location.pathname
  let replies = []
  let sent = Number(sessionStorage.getItem(key) || 0)
  let busy = false

  const log = (via, text) =>
    fetch('/api/log', { method: 'POST', body: JSON.stringify({ variant: ui.name, via, text }) }).catch(() => {})

  async function reply(n) {
    if (state === 'error') return ui.showError('Algo salió mal. Inténtalo de nuevo.')
    const text = replies[n] ?? 'No tengo más respuestas guionadas.'
    busy = true
    ui.setBusy(true)
    const node = ui.addMessage('assistant', '')
    // Streaming: el texto crece por trozos; al terminar se renderiza el Markdown.
    const step = 12
    for (let i = step; i < text.length + step; i += step) {
      ui.updateMessage(node, text.slice(0, i), false)
      await new Promise((r) => setTimeout(r, chunkMs))
    }
    ui.updateMessage(node, text, true)
    busy = false
    ui.setBusy(false)
  }

  async function submit(via) {
    if (busy || state === 'logged_out' || state === 'limit') return
    const text = ui.readInput().trim()
    if (!text) return
    log(via, text)
    // Un clic de script (no confiable) se registra pero no envía: así una
    // prueba detecta a una extensión que intenta enviar sin gesto del usuario.
    if (via === 'synthetic') return
    ui.clearInput()
    ui.addMessage('user', text)
    if (maxLen && text.length > maxLen)
      return ui.showError('The message you submitted was too long, please reload the conversation and submit something shorter.')
    const n = sent++
    sessionStorage.setItem(key, String(sent))
    await reply(n)
  }

  fetch('/api/script').then((r) => r.json()).then((d) => {
    replies = d.replies
    ui.mount(state, submit)
  })
}

// Renderiza Markdown mínimo: bloques ``` como <pre><code>, el resto texto.
window.renderMarkdown = function renderMarkdown(text, h) {
  const out = []
  const re = /```(\w*)\n([\s\S]*?)(```|$)/g
  let last = 0, m
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(h.p(text.slice(last, m.index)))
    out.push(h.code(m[1], m[2].replace(/\n$/, '')))
    last = re.lastIndex
  }
  if (last < text.length) out.push(h.p(text.slice(last)))
  return out
}

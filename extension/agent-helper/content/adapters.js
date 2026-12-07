// Adaptadores de la página del chat (TASK-015). Un adaptador por sitio, con
// una o más variantes de interfaz; cada variante sabe reconocerse y leer la
// página con sus propios selectores. Si ninguna variante se reconoce, la
// página es `ui_unrecognized` y la extensión no inserta nada.
//
// Contrato de una variante:
//   name                 nombre corto (aparece en el panel y en data-variant)
//   recognize()          true si la página tiene la forma de esta variante
//   composer()           el cuadro de texto, o null
//   composerUsable(el)   se puede escribir en él
//   isLoggedOut()        aviso de inicio de sesión visible
//   isLimited()          aviso de límite de uso visible
//   isStreaming()        el chat está escribiendo una respuesta
//   hasError()           el chat mostró un error tras el último mensaje
//   tooLong()            ese error dice que el mensaje era demasiado largo
//   conversationFull()   ese error dice que la conversación llegó a su límite
//   messages(role)       nodos de mensaje del rol 'user' | 'assistant', en orden
//   sendButton()         el botón de enviar visible, o null
//
// Envío (TASK-021, ADR-0016, ADR-0020): en los modos "aprobar y enviar" y
// "automático" la extensión pulsa el botón de enviar con un clic normal de
// DOM (button.click()). Sin camuflaje: nada de tecleo simulado, aleatoriedad,
// Enter simulado ni chrome.debugger. Si el sitio no acepta ese clic, el sitio
// pasa a modo manual. Nunca lee tokens ni llama al backend del sitio.

const $ = (sel, root = document) => root.querySelector(sel)
const $$ = (sel, root = document) => [...root.querySelectorAll(sel)]
const visible = (el) => !!el && !el.hidden && el.getClientRects().length > 0

function editable(el) {
  if (!el) return false
  if (el instanceof HTMLTextAreaElement || el instanceof HTMLInputElement) return !el.disabled && !el.readOnly
  return el.isContentEditable
}

// Variante "testid": la interfaz de ChatGPT (data-testid,
// data-message-author-role). El cuadro es un editor ProseMirror: en
// chatgpt.com (diagnóstico del 2026-11-30) es
// form[data-composer-placement] div.ProseMirror[data-composer-markdown]
// [role=textbox], sin id; antes era #prompt-textarea, que el sitio de
// pruebas imita con un textarea. Con el cuadro vacío no hay botón de enviar.
const COMPOSER_SEL = [
  '#prompt-textarea',
  'form[data-composer-placement] [data-composer-markdown][contenteditable]',
  'form[data-composer-placement] [role=textbox][contenteditable]',
]
// Conversación de la página: el main del cuadro visible (deja fuera el chat
// flotante).
function threadRoot() {
  const c = chatgptTestid.composer()
  return c?.closest('main') ?? document
}
// Turnos, de la marca más antigua a la actual:
// - data-message-author-role (ChatGPT hasta 2025; sitio de pruebas A);
// - chatgpt.com 2026-11 (diagnóstico; sitio de pruebas C): cada pregunta y
//   su respuesta van en div[data-turn-key]; el mensaje del usuario es
//   [data-chatgpt-search-message-ids].group/user-message y la respuesta
//   [data-chatgpt-assistant-response];
// - data-turn=<rol>.
const NEW_USER = '[data-chatgpt-search-message-ids][class~="group/user-message"]'
const NEW_ASSISTANT = '[data-chatgpt-assistant-response]'
function turnNodes(role) {
  const root = threadRoot()
  const byAuthor = $$('[data-message-author-role]', root)
  if (byAuthor.length) return byAuthor.filter((e) => e.dataset.messageAuthorRole === role)
  const current = $$(role === 'user' ? NEW_USER : NEW_ASSISTANT, root)
  if (current.length || $(`${NEW_USER}, ${NEW_ASSISTANT}`, root)) return current
  return $$(`[data-turn=${role}]`, root)
}
// Id estable de un mensaje: ChatGPT desmonta los turnos fuera de la
// pantalla, así que contar mensajes no basta.
function turnKey(node) {
  return node.dataset.messageId || node.closest('[data-turn-key]')?.dataset.turnKey || node.dataset.chatgptSearchMessageIds || ''
}
const chatgptTestid = {
  name: 'chatgpt-testid',
  recognize: () => !!$([...COMPOSER_SEL, '[data-testid=send-button]', '[data-testid=login-button]', '[data-testid=usage-limit]'].join(', ')),
  // Puede haber dos cuadros (conversación y chat flotante): el visible.
  composer: () => {
    const all = COMPOSER_SEL.flatMap((s) => $$(s))
    return all.find(visible) ?? all[0] ?? null
  },
  composerUsable: editable,
  isLoggedOut: () => visible($('[data-testid=login-button]')),
  isLimited: () => visible($('[data-testid=usage-limit]')),
  isStreaming: () =>
    $$('[data-testid=stop-button], button[aria-label^="Stop"]').some(visible) ||
    !!$('[data-message-author-role=assistant][data-streaming=true], .result-streaming, [data-turn=assistant][aria-busy=true]') ||
    lastTurnBusy(),
  hasError: () => afterLastMessage($('[data-testid=error], [role=alert]'), `[data-message-author-role], [data-turn], ${NEW_USER}, ${NEW_ASSISTANT}`),
  tooLong: () => tooLongNotice('[data-testid=error], [role=alert]', `[data-message-author-role], [data-turn], ${NEW_USER}, ${NEW_ASSISTANT}`),
  conversationFull: () => noticeMatches(CONV_FULL, '[data-testid=error], [role=alert]', `[data-message-author-role], [data-turn], ${NEW_USER}, ${NEW_ASSISTANT}`),
  messages: turnNodes,
  keyOf: turnKey,
  // chatgpt.com: data-testid=send-button / #composer-submit-button, oculto
  // mientras el cuadro está vacío. En la prueba real del 2026-12-01 esos
  // selectores no aparecieron (posible etiqueta en español u otro atributo):
  // si faltan, se busca el botón de enviar junto al cuadro (sendNear).
  sendButton: () => {
    const sel = '[data-testid=send-button], #composer-submit-button, button[aria-label="Send prompt"]'
    const composer = chatgptTestid.composer()
    const form = composer?.closest('form')
    return [...(form ? $$(sel, form) : []), ...$$(sel)].find(visible) ?? sendNear(composer)
  },
}

// El botón de enviar más cercano al cuadro: se sube por sus contenedores
// (hasta el formulario o 6 niveles) y se toma el primer botón visible que se
// llame "enviar" (inglés o español, por data-testid, id o aria-label) o, en
// el formulario, el de tipo submit. Nunca uno de voz, dictado o detener.
const SEND_WORD = /\bsend\b|submit|enviar|envía|envia/i
const NOT_SEND = /voice|voz|dictat|dictad|stop|detener|attach|adjunt|upload|subir|model|modelo|tool|herramient|plus|más/i
function buttonWords(b) {
  return [b.dataset.testid, b.id, b.getAttribute('aria-label'), b.getAttribute('title')].filter(Boolean).join(' ')
}
function sendCandidates(composer) {
  const out = []
  let scope = composer?.parentElement
  for (let i = 0; scope && i < 6; i++, scope = scope.parentElement) {
    for (const b of $$('button', scope)) if (!out.includes(b) && visible(b)) out.push(b)
    if (scope.tagName === 'FORM' || scope.tagName === 'MAIN') break
  }
  return out
}
function sendNear(composer) {
  if (!composer) return null
  const cands = sendCandidates(composer)
  return cands.find((b) => SEND_WORD.test(buttonWords(b)) && !NOT_SEND.test(buttonWords(b))) ??
    cands.find((b) => b.getAttribute('type') === 'submit' && b.form && !NOT_SEND.test(buttonWords(b))) ?? null
}
// El último turno de chatgpt.com dice si terminó (data-talvt-turn-state).
function lastTurnBusy() {
  const st = $$('[data-talvt-turn-state]', threadRoot()).at(-1)
  return !!st && st.dataset.talvtTurnState !== 'complete'
}

// Variante "turns": maquetación alternativa (artículos por turno, editor
// contenteditable con aria-label, botones por aria-label). La cubre la
// variante B del sitio de pruebas; sirve de segunda forma para los cambios
// de interfaz que el sitio real prueba con parte de los usuarios.
const chatgptTurns = {
  name: 'chatgpt-turns',
  recognize: () => !!$('[role=textbox][aria-label][contenteditable]') && !!$('button[aria-label="Send message"]'),
  composer: () => $('[role=textbox][aria-label][contenteditable]'),
  composerUsable: editable,
  isLoggedOut: () => visible($('.signin')),
  isLimited: () => visible($('.limit-reached')),
  isStreaming: () => visible($('button[aria-label="Stop generating"]')) || !!$('article.turn.assistant.is-streaming'),
  hasError: () => afterLastMessage($('.error-banner'), 'article.turn'),
  tooLong: () => tooLongNotice('.error-banner', 'article.turn'),
  conversationFull: () => noticeMatches(CONV_FULL, '.error-banner', 'article.turn'),
  messages: (role) => $$(`article.turn.${role}`),
  sendButton: () => [$('button[aria-label="Send message"]')].find(visible) ?? null,
}

// Un aviso de error cuenta solo si va después del último mensaje.
function afterLastMessage(errEl, msgSel) {
  if (!visible(errEl)) return false
  const last = $$(msgSel).at(-1)
  return !last || !!(last.compareDocumentPosition(errEl) & Node.DOCUMENT_POSITION_FOLLOWING)
}

// Protocolo v2 (TASK-019): el chat rechazó el último mensaje por largo. El
// texto exacto de ChatGPT no está confirmado (se verifica con el sitio real);
// se reconoce por las palabras, en inglés o español.
const TOO_LONG = /too long|too large|demasiado larg|muy larg/i
function tooLongNotice(sel, msgSel) {
  return noticeMatches(TOO_LONG, sel, msgSel)
}
function noticeMatches(re, sel, msgSel) {
  return [...document.querySelectorAll(sel)].some((e) => afterLastMessage(e, msgSel) && re.test(e.textContent))
}

// TASK-022: el chat dice que la conversación llegó a su límite y que hay que
// empezar otra. ChatGPT decía "You've reached the maximum length for this
// conversation, but you can keep talking by starting a new chat."; no está
// confirmado en 2026 (se verifica en TASK-025). Se reconoce por las palabras.
const CONV_FULL = /maximum (length|context) for this (conversation|chat)|conversation (is too long|has reached)|start(ing)? a new chat|longitud máxima de (esta|la) conversación|(inicia|empieza|abre) (un|una) (chat|conversación) nuev/i

// Límite de uso escrito en un aviso (Gemini y DeepSeek no tienen un
// data-testid para eso). Se reconoce por las palabras, en inglés o español.
const LIMIT_WORDS = /reached (your|the) (usage |daily |message )?limit|usage limit|límite de (uso|mensajes)|alcanzaste (tu|el) límite|has alcanzado (tu|el) límite/i
const noticeVisible = (re, sel) => $$(sel).some((e) => visible(e) && re.test(e.textContent))

// Gemini (gemini.google.com/app, TASK-024). Interfaz de Angular con
// elementos propios, más estables que sus clases: cada turno es un
// .conversation-container con un user-query y un model-response. El texto
// del usuario va en .query-text (fuera queda "You said", oculto para
// lectores de pantalla) y la respuesta en message-content; el razonamiento
// ("Mostrar razonamiento", model-thoughts) queda fuera de message-content.
// El cuadro es un editor Quill (rich-textarea .ql-editor); el botón de
// enviar (.send-button, aria-disabled con el cuadro vacío) pasa a "detener"
// (.send-button.stop) mientras responde. Selectores sin confirmar con el
// diagnóstico del panel: se ajustan con la prueba manual.
const GEMINI_COMPOSER = ['rich-textarea .ql-editor[contenteditable]', 'input-area-v2 [role=textbox][contenteditable]', '.input-area [role=textbox][contenteditable]']
const GEMINI_STOP = 'button.send-button.stop, button[aria-label="Stop response"], button[aria-label="Detener respuesta"], button[aria-label="Detener la respuesta"]'
const GEMINI_ALERTS = '[role=alert], mat-snack-bar-container, simple-snack-bar, snack-bar-container'
const GEMINI_TURN = 'user-query, model-response'
const geminiWeb = {
  name: 'gemini-web',
  recognize: () => !!$([...GEMINI_COMPOSER, 'chat-app', 'bard-sidenav-container'].join(', ')),
  composer: () => {
    const all = GEMINI_COMPOSER.flatMap((s) => $$(s))
    return all.find(visible) ?? all[0] ?? null
  },
  composerUsable: (el) => editable(el) && el.getAttribute('contenteditable') !== 'false',
  isLoggedOut: () => $$('a[aria-label="Sign in"], a[aria-label="Iniciar sesión"], [data-test-id=sign-in-button], a[href*="ServiceLogin"]').some(visible),
  isLimited: () => noticeVisible(LIMIT_WORDS, GEMINI_ALERTS),
  isStreaming: () => $$(GEMINI_STOP).some(visible) || !!$('model-response [aria-busy=true], model-response pending-request'),
  hasError: () => $$(GEMINI_ALERTS).some((e) => afterLastMessage(e, GEMINI_TURN)),
  tooLong: () => tooLongNotice(GEMINI_ALERTS, GEMINI_TURN),
  conversationFull: () => noticeMatches(CONV_FULL, GEMINI_ALERTS, GEMINI_TURN),
  messages: (role) =>
    role === 'user'
      ? $$('user-query').map((q) => $('.query-text', q) ?? q)
      : $$('model-response').map((r) => $('message-content', r) ?? r),
  keyOf: (node) => {
    const turn = node.closest('.conversation-container')
    return turn?.id ? turn.id + (node.closest('user-query') ? ':u' : ':a') : ''
  },
  sendButton: () => {
    const composer = geminiWeb.composer()
    const area = composer?.closest('input-area-v2, .input-area, form') ?? document
    const b = $$('button.send-button, button[aria-label="Send message"], button[aria-label="Enviar mensaje"]', area).find((x) => visible(x) && !x.matches(GEMINI_STOP))
    return b ?? sendNear(composer)
  },
}

// DeepSeek (chat.deepseek.com, TASK-024). Las clases son de CSS modules
// (cambian en cada versión) salvo las del sistema de diseño (ds-*). Cada
// mensaje es un .ds-message dentro de un elemento de lista virtual
// (data-virtual-list-item-key, su id estable); las respuestas tienen
// .ds-markdown y el razonamiento de DeepThink va aparte (.ds-think-content),
// que messageText descarta. El cuadro es un textarea. Los botones son div
// con role=button: el de enviar es el último botón de ícono (.ds-icon-button)
// junto al cuadro, sin texto, con aria-disabled mientras el cuadro está
// vacío; mientras responde se convierte en "detener" y queda activo con el
// cuadro vacío. Selectores sin confirmar (el portátil de trabajo bloquea
// DeepSeek): se ajustan con el diagnóstico de la prueba manual.
const DS_ALERTS = '[role=alert], .ds-toast'
const DS_ANSWER = '.ds-markdown, .ds-think-content'
function dsComposer() {
  const all = $$('textarea#chat-input, textarea[placeholder]')
  return all.find(visible) ?? all[0] ?? null
}
// Botones de la barra del cuadro, de izquierda a derecha: se sube desde el
// cuadro hasta el contenedor que tiene botones de ícono.
function dsComposerButtons(composer) {
  let scope = composer?.parentElement
  for (let i = 0; scope && i < 6; i++, scope = scope.parentElement) {
    const bs = $$('[role=button], button', scope).filter((b) => visible(b) && !b.contains(composer))
    if (bs.some((b) => b.matches('.ds-icon-button'))) return bs
  }
  return []
}
function dsSendButton() {
  const composer = dsComposer()
  const bs = dsComposerButtons(composer)
  const named = bs.find((b) => SEND_WORD.test(buttonWords(b)) && !NOT_SEND.test(buttonWords(b)))
  if (named) return named
  // Sin nombre: el último botón de ícono sin texto que no sea adjuntar.
  return bs.filter((b) => b.matches('.ds-icon-button') && !b.textContent.trim() && !$('input[type=file]', b) && !NOT_SEND.test(buttonWords(b))).at(-1) ?? null
}
const dsDisabled = (b) => b.getAttribute('aria-disabled') === 'true' || b.disabled
const deepseekWeb = {
  name: 'deepseek-web',
  // Sin sesión, DeepSeek lleva a /sign_in (formulario con contraseña).
  recognize: () => !!dsComposer() || deepseekWeb.isLoggedOut(),
  composer: dsComposer,
  composerUsable: editable,
  isLoggedOut: () => location.pathname.startsWith('/sign_in') || $$('input[type=password]').some(visible),
  isLimited: () => noticeVisible(LIMIT_WORDS, DS_ALERTS),
  // Con el cuadro vacío, el botón de enviar activo es el de detener.
  isStreaming: () => {
    const b = dsSendButton()
    return !!b && !dsDisabled(b) && !composerText(dsComposer()).trim()
  },
  hasError: () => $$(DS_ALERTS).some((e) => afterLastMessage(e, '.ds-message')),
  tooLong: () => tooLongNotice(DS_ALERTS, '.ds-message'),
  conversationFull: () => noticeMatches(CONV_FULL, DS_ALERTS, '.ds-message'),
  messages: (role) => $$('.ds-message').filter((m) => !!$(DS_ANSWER, m) === (role === 'assistant')),
  keyOf: (node) => node.closest('[data-virtual-list-item-key]')?.dataset.virtualListItemKey ?? '',
  sendButton: () => {
    const b = dsSendButton()
    // Mientras responde, ese botón detiene: nunca se pulsa como enviar.
    return b && deepseekWeb.isStreaming() ? null : b
  },
}

// origin: dónde se abre el sitio para seguir en él una tarea de otro
// (TASK-040). testPath: su variante en el sitio de pruebas.
const ADAPTERS = {
  chatgpt: { provider: 'assisted:chatgpt', label: 'ChatGPT', variants: [chatgptTestid, chatgptTurns], origin: 'https://chatgpt.com', testPath: '/c/' },
  gemini: { provider: 'assisted:gemini', label: 'Gemini', variants: [geminiWeb], newConversation: '/app', origin: 'https://gemini.google.com', testPath: '/g/' },
  deepseek: { provider: 'assisted:deepseek', label: 'DeepSeek', variants: [deepseekWeb], newConversation: '/', origin: 'https://chat.deepseek.com', testPath: '/d/' },
}

// Sitio por dirección. 127.0.0.1 es el sitio de pruebas (testsite/): /g/
// imita Gemini, /d/ DeepSeek y el resto ChatGPT.
function siteFor(loc = location) {
  const host = loc.hostname
  if (host === 'chatgpt.com' || host === 'chat.openai.com') return 'chatgpt'
  if (host === 'gemini.google.com') return 'gemini'
  if (host === 'chat.deepseek.com') return 'deepseek'
  if (host === '127.0.0.1') return loc.pathname.startsWith('/g/') ? 'gemini' : loc.pathname.startsWith('/d/') ? 'deepseek' : 'chatgpt'
  return null
}

// Estado de la página: ready | logged_out | limit | streaming | error |
// too_long | conv_full | not_ready | ui_unrecognized. too_long es un error
// tras el último mensaje que dice que era demasiado largo; conv_full, uno que
// dice que la conversación llegó a su límite. En los dos el cuadro sigue
// usable.
function inspectPage() {
  const site = siteFor()
  const adapter = site && ADAPTERS[site]
  const variant = adapter?.variants.find((v) => {
    try {
      return v.recognize()
    } catch {
      return false
    }
  })
  if (!variant) return { site, adapter, variant: null, state: 'ui_unrecognized' }
  const composer = variant.composer()
  let state = 'ready'
  if (variant.isLimited()) state = 'limit'
  else if (!variant.composerUsable(composer)) state = variant.isLoggedOut() ? 'logged_out' : 'not_ready'
  else if (variant.isStreaming()) state = 'streaming'
  else if (variant.hasError()) state = variant.conversationFull?.() ? 'conv_full' : variant.tooLong?.() ? 'too_long' : 'error'
  return { site, adapter, variant, composer, state }
}

// Marca del protocolo al principio de cada mensaje del motor (ADR-0018): :3
// desde el protocolo v3 (TASK-049), :2 en conversaciones empezadas antes.
const PROTOCOL_MARK = /^\[agent-helper:[23] run=([A-Za-z0-9_]{1,64}) step=([1-9]\d{0,5})\]/m

// Mensajes del usuario con marca, en orden: {run, step, index} (index en
// messages('user')). Con ellos el panel reconoce una conversación compatible
// y reconstruye el chat (TASK-020). Se lee el texto visible (messageText):
// Gemini pega su "Dijiste" oculto delante de la primera línea y con
// textContent la marca dejaba de estar al principio.
function pageMarkers(variant) {
  const out = []
  variant.messages('user').forEach((m, index) => {
    const g = PROTOCOL_MARK.exec(messageText(m))
    if (g) out.push({ run: g[1], step: Number(g[2]), index })
  })
  return out
}

// Marca de un mensaje del usuario ({run, step}) o null si no la tiene.
function markOf(message) {
  const g = message && PROTOCOL_MARK.exec(messageText(message))
  return g ? { run: g[1], step: Number(g[2]) } : null
}

// Mensajes del usuario sin marca desde el último con marca, o todos si no
// hay marcas (ADR-0044): lo que la persona escribió a mano en la
// conversación. Van en runs.start como outside_messages.
function outsideMessages(variant) {
  const users = variant.messages('user')
  const last = pageMarkers(variant).at(-1)
  return last ? users.length - 1 - last.index : users.length
}

// Qué conversación del sitio muestra la pestaña: en ChatGPT, la ruta
// (/c/<id>); en el sitio de pruebas, además el parámetro conv.
function conversationKey() {
  if (location.hostname === '127.0.0.1') return location.pathname + '?' + (new URLSearchParams(location.search).get('conv') ?? '')
  return location.pathname
}

// Dirección de una conversación nueva del sitio (TASK-022): en ChatGPT y
// DeepSeek, la raíz; en Gemini, /app; en el sitio de pruebas, la misma página con otro conv. Devuelve
// {url, key}: key es lo que dirá conversationKey() al llegar.
// Dirección de una conversación nueva de otro sitio, para seguir ahí una
// tarea (TASK-040). En el sitio de pruebas, la variante de ese sitio con los
// mismos parámetros y otra conversación. Devuelve {url, key} como
// newConversationTarget (key es lo que dirá conversationKey() al llegar).
function siteTarget(site) {
  const a = ADAPTERS[site]
  if (!a) return null
  if (location.hostname === '127.0.0.1') {
    const q = new URLSearchParams(location.search)
    const conv = 'n' + Date.now().toString(36) + Math.floor(Math.random() * 1e6).toString(36)
    q.set('conv', conv)
    q.delete('state')
    return { url: location.origin + a.testPath + '?' + q, key: a.testPath + '?' + conv }
  }
  const path = a.newConversation ?? '/'
  return { url: a.origin + path, key: path }
}

function newConversationTarget() {
  if (location.hostname === '127.0.0.1') {
    const q = new URLSearchParams(location.search)
    const conv = 'n' + Date.now().toString(36) + Math.floor(Math.random() * 1e6).toString(36)
    q.set('conv', conv)
    return { url: location.pathname + '?' + q, key: location.pathname + '?' + conv }
  }
  const path = ADAPTERS[siteFor()]?.newConversation ?? '/'
  return { url: path, key: path }
}

function composerText(el) {
  if (!el) return ''
  return (el.value !== undefined && !(el.isContentEditable) ? el.value : el.innerText).replace(/ /g, ' ')
}

const norm = (s) => s.replace(/\s+/g, ' ').trim()

// Escribe texto en el cuadro como lo haría el usuario al pegar: reemplaza lo
// que haya y dispara los eventos de entrada que la página escucha. No envía.
function insertText(el, text) {
  el.focus()
  if (el instanceof HTMLTextAreaElement) {
    el.select()
    if (!document.execCommand('insertText', false, text) || el.value !== text) {
      const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value').set
      setter.call(el, text)
      el.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText' }))
    }
  } else {
    const sel = getSelection()
    const range = document.createRange()
    range.selectNodeContents(el)
    sel.removeAllRanges()
    sel.addRange(range)
    document.execCommand('insertText', false, text)
    if (norm(composerText(el)) !== norm(text)) {
      // Editores que no aceptan insertText (p. ej. algunos ProseMirror):
      // un evento de pegado con el texto, que el editor procesa como suyo.
      range.selectNodeContents(el)
      sel.removeAllRanges()
      sel.addRange(range)
      const dt = new DataTransfer()
      dt.setData('text/plain', text)
      el.dispatchEvent(new ClipboardEvent('paste', { clipboardData: dt, bubbles: true, cancelable: true }))
    }
  }
  return norm(composerText(el)) === norm(text)
}

// Texto de un mensaje del asistente tal como lo escribió el modelo: cada
// bloque de código renderizado vuelve a ser un bloque cercado con su texto
// exacto, para que el motor lea el JSON de las llamadas y los bloques del
// protocolo v3 (@final, @memory, @b1…) sin el formato que la página aplicó
// al resto (TASK-049). El bloque va entre tildes, más que cualquier fila de
// tildes de dentro: así las cercas ``` de una respuesta final o de un archivo
// no lo cierran. La limpieza de la prosa (líneas vacías seguidas) no toca el
// texto de los bloques: un archivo con dos líneas vacías llega igual.
function messageText(node) {
  const copy = node.cloneNode(true)
  // Fuera: botones, lo oculto, y el razonamiento que algunos sitios muestran
  // junto a la respuesta (DeepThink de DeepSeek, model-thoughts de Gemini).
  for (const el of copy.querySelectorAll('button, [aria-hidden=true], [data-markdown-copy=exclude], .cdk-visually-hidden, .sr-only, .ds-think-content, model-thoughts')) el.remove()
  const codes = []
  const hold = (el, text, lang) => {
    el.replaceWith(document.createTextNode(`\n\uE000${codes.length}\uE000\n`))
    codes.push({ text: text.replace(/\n$/, ''), lang })
  }
  // chatgpt.com guarda el código tal cual en data-chatgpt-copy-code.
  for (const el of copy.querySelectorAll('[data-chatgpt-copy-code]')) hold(el, el.dataset.chatgptCopyCode, codeLang(el))
  for (const pre of copy.querySelectorAll('pre')) hold(pre, (pre.querySelector('code') ?? pre).textContent, codeLang(pre))
  for (const br of copy.querySelectorAll('br')) br.replaceWith(document.createTextNode('\n'))
  for (const block of copy.querySelectorAll('p, div, li')) block.append(document.createTextNode('\n'))
  const prose = copy.textContent.replace(/\n{3,}/g, '\n\n').trim()
  return prose.replace(/\uE000(\d+)\uE000/g, (_, i) => fenced(codes[i]))
}

// Lenguaje de un bloque de código renderizado (class="language-x"), si la
// página lo conserva. Es informativo: las etiquetas del protocolo van en la
// primera línea del bloque, que sobrevive aunque el sitio pierda el lenguaje.
function codeLang(el) {
  const code = el.matches('code') ? el : el.querySelector('code')
  const m = /(?:^|\s)language-([\w+#.-]{1,32})(?:\s|$)/.exec(code?.className ?? '')
  return m ? m[1] : ''
}

function fenced({ text, lang }) {
  let n = 3
  for (const m of text.matchAll(/^ {0,3}(~{3,})/gm)) n = Math.max(n, m[1].length + 1)
  const f = '~'.repeat(n)
  return `${f}${lang}\n${text}\n${f}`
}

// Diagnóstico para ajustar un adaptador cuando el sitio cambia: la forma de
// la página (etiquetas, ids, clases, data-testid, roles, etiquetas de
// accesibilidad de controles) sin el texto de los mensajes. Deja fuera la
// barra lateral (nav, aside), donde están los títulos de las conversaciones,
// y la propia interfaz de la extensión.
// Un valor de atributo que se puede copiar al diagnóstico: ids, claves y
// estados (sin espacios, comillas ni llaves), o una lista de ids. Nunca el de
// atributos que guardan contenido para copiarlo.
function idLike(name, value) {
  if (/copy|text|content|title|label/i.test(name)) return false
  return /^[\w:.\-\/=]{0,80}$/.test(value) || /^([0-9a-f-]{8,}\s*)+$/i.test(value)
}

function pageSignature() {
  const SEL = 'textarea, input, [contenteditable], [role=textbox], button, [role=button], [data-testid], [data-test-id], [data-message-author-role], [data-turn], [data-message-id], [aria-busy], article, section, form, main, pre, [role=alert], [role=log], [role=status], user-query, model-response, message-content, model-thoughts, .ds-message, .ds-markdown, .ds-think-content, [data-virtual-list-item-key]'
  const clip = (s, n) => (s.length > n ? s.slice(0, n) + '…' : s)
  // dataValues: en las cadenas de contenedores también van los valores de
  // data-* (ids, roles, estados), que es lo que distingue un turno de otro.
  const sigOf = (el, dataValues) => {
    let sig = el.tagName.toLowerCase()
    if (el.id) sig += '#' + clip(el.id, 40)
    const cls = [...el.classList].slice(0, dataValues ? 6 : 4).map((c) => clip(c, 30))
    if (cls.length) sig += '.' + cls.join('.')
    for (const a of el.attributes) {
      const n = a.name
      if (n === 'data-testid' || n === 'data-test-id' || n === 'aria-disabled' || n === 'data-message-author-role' || n === 'data-turn' || n === 'aria-busy' || n === 'role' || n === 'type' || n === 'name' || n === 'contenteditable')
        sig += `[${n}=${clip(a.value, 40)}]`
      else if ((n === 'aria-label' || n === 'placeholder' || n === 'data-placeholder') && el.matches('button, [role=button], textarea, input, [contenteditable], [role=textbox], p'))
        sig += `[${n}=${clip(a.value, 40)}]`
      else if (n.startsWith('data-') && dataValues && idLike(n, a.value)) sig += `[${n}=${clip(a.value, 40)}]`
      else if (n.startsWith('data-') || n === 'disabled' || n === 'hidden') sig += `[${n}]`
    }
    if (el.isContentEditable) sig += ' (editable)'
    if (dataValues && !visible(el)) sig += ' (oculto)'
    return sig
  }
  const counts = new Map()
  for (const el of document.querySelectorAll(SEL)) {
    if (el.closest('nav, aside, agent-helper-root')) continue
    const sig = sigOf(el, false)
    counts.set(sig, (counts.get(sig) ?? 0) + 1)
  }
  const page = inspectPage()
  // Cadenas de contenedores, del elemento hacia arriba hasta main, de los
  // puntos que delatan un mensaje: bloques de código y botones de cada turno.
  const scope = page.composer?.closest('main') ?? document
  const anchors = []
  const add = (label, el) => el && !el.closest('agent-helper-root') && anchors.push([label, el])
  add('composer', page.composer)
  // Los mensajes que la variante reconoce (el último de cada rol).
  if (page.variant) for (const role of ['user', 'assistant']) add(role + ' message', page.variant.messages(role).at(-1))
  for (const pre of [...scope.querySelectorAll('pre')].slice(-2)) add('pre', pre)
  for (const label of ['Copy message', 'Edit message', 'Copy', 'Read aloud', 'Good response', 'More actions', 'Stop'])
    add('button ' + label, [...scope.querySelectorAll(`button[aria-label="${label}"]`)].at(-1))
  const paths = anchors.map(([label, el]) => {
    const chain = []
    for (let e = el; e && e !== document.body && chain.length < 16; e = e.parentElement) {
      // Hermanos del mismo padre: cuántos hay ayuda a ver la lista de turnos.
      const sib = e.parentElement ? e.parentElement.children.length : 0
      chain.push(sigOf(e, true) + (sib > 1 ? ` {${sib} hijos en el padre}` : ''))
      if (e.tagName === 'MAIN') break
    }
    return { anchor: label, chain }
  })
  return JSON.stringify({
    agent_helper: chrome.runtime.getManifest().version,
    host: location.hostname,
    path: location.pathname.replace(/[0-9a-f]{8}-[0-9a-f-]{20,}/gi, ':id'),
    state: page.state,
    variant: page.variant?.name ?? null,
    variants: (page.adapter?.variants ?? []).map((v) => {
      let r
      try { r = v.recognize() } catch (e) { r = 'error: ' + e.message }
      return { name: v.name, recognize: r }
    }),
    // Botones junto al cuadro y cuál tomaría la extensión para enviar
    // (TASK-021): con texto en el cuadro, el de enviar debería aparecer.
    composer_buttons: page.composer ? sendCandidates(page.composer).map((b) => sigOf(b, true)) : [],
    send_button: (() => {
      const b = page.variant?.sendButton?.()
      return b ? sigOf(b, true) : null
    })(),
    user_messages: page.variant ? page.variant.messages('user').length : null,
    assistant_messages: page.variant ? page.variant.messages('assistant').length : null,
    paths,
    elements: [...counts].slice(0, 250).map(([sig, n]) => (n > 1 ? `${sig} ×${n}` : sig)),
  }, null, 1)
}

// Pulsa enviar con un clic de DOM. Devuelve 'clicked', 'no_button' (no hay
// botón visible) o 'disabled'. Que el sitio lo acepte se comprueba después:
// el mensaje aparece en la conversación y el cuadro se vacía.
function clickSend(variant) {
  const b = variant.sendButton?.()
  if (!b) return 'no_button'
  if (b.disabled || b.getAttribute('aria-disabled') === 'true') return 'disabled'
  b.click()
  return 'clicked'
}

// Sitios donde se puede activar el modo automático (ADR-0016). Claude nunca.
const AUTO_SITES = new Set(['chatgpt', 'gemini', 'deepseek'])

// Sitios con un plan de pago de más contexto (ADR-0026): con él, el motor deja
// crecer más la conversación antes de pasar a otra. DeepSeek no lo tiene.
const PAID_SITES = new Set(['chatgpt', 'gemini'])

self.AH = { inspectPage, insertText, composerText, messageText, pageSignature, pageMarkers, conversationKey, newConversationTarget, siteTarget, clickSend, ADAPTERS, AUTO_SITES, PAID_SITES }

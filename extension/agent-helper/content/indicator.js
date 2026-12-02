// Indicador mínimo en la página del chat (TASK-020). La interfaz de Agent
// Helper es el panel lateral de Chrome (sidepanel/); en la página solo queda
// una etiqueta pequeña con lo que pasa ahora, para quien mira el chat del
// proveedor ("Revisa el mensaje y pulsa enviar", "Esperando tu aprobación en
// el panel"…). No tiene botones: nada en la página puede aprobar ni empezar
// una tarea.
//
// Para pruebas, el estado queda en atributos del host (#agent-helper-root):
// data-tab-id, data-page, data-variant, data-phase, data-run-state y
// data-run-id.

function createIndicator() {
  const host = document.createElement('agent-helper-root')
  host.id = 'agent-helper-root'
  // Arriba a la derecha: abajo taparía el botón de enviar del chat.
  host.style.cssText = 'position:fixed;right:16px;top:64px;z-index:2147483647;max-width:min(320px,calc(100vw - 32px));pointer-events:auto'
  const root = host.attachShadow({ mode: 'open' })
  const style = document.createElement('style')
  style.textContent = `
:host{all:initial}
.pill{display:flex;gap:8px;align-items:center;font:12px/1.35 system-ui,-apple-system,sans-serif;padding:6px 10px;border-radius:99px;
  background:var(--bg);color:var(--fg);border:1px solid var(--line);box-shadow:0 2px 10px rgba(0,0,0,.12);cursor:default}
:host{--bg:#fff;--fg:#1d1d1f;--line:#d6d6db;--dot:#8a8a92;--act:#0b6bcb;--bad:#b42318}
@media (prefers-color-scheme: dark){:host{--bg:#1f1f23;--fg:#ececf1;--line:#3a3a42;--dot:#7a7a82;--act:#5aa2ff;--bad:#ff7b72}}
.dot{width:8px;height:8px;border-radius:50%;background:var(--dot);flex:none}
.pill[data-tone=act] .dot{background:var(--act)}.pill[data-tone=bad] .dot{background:var(--bad)}
b{font-weight:600}.text{overflow:hidden;text-overflow:ellipsis;white-space:nowrap}
.pill.small .text{display:none}`
  const dot = document.createElement('span')
  dot.className = 'dot'
  const text = document.createElement('span')
  text.className = 'text'
  const pill = document.createElement('div')
  pill.className = 'pill'
  pill.title = 'Agent Helper: ábrelo con el ícono de la extensión en la barra de Chrome.'
  pill.append(dot, text)
  root.append(style, pill)
  // Un clic encoge o abre la etiqueta (no hace nada más).
  pill.addEventListener('click', (e) => e.isTrusted && pill.classList.toggle('small'))

  return {
    ensureAttached() {
      if (!host.isConnected) document.body.append(host)
    },
    set(attrs, message, tone) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v == null || v === '') delete host.dataset[k]
        else host.dataset[k] = String(v)
      }
      const label = 'Agent Helper' + (message ? ': ' : '')
      if (text.dataset.msg !== label + message) {
        text.dataset.msg = label + message
        text.replaceChildren(Object.assign(document.createElement('b'), { textContent: label }), message)
      }
      pill.dataset.tone = tone ?? ''
    },
  }
}

self.AHIndicator = { createIndicator }

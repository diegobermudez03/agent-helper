// El botón de Agent Helper junto al cuadro de texto del chat (ADR-0053).
//
// Es lo único que la extensión pone en la página: un interruptor que decide
// si el siguiente mensaje se envía bajo el protocolo, con una línea de
// estado al lado mientras el ciclo corre. Vive en un shadow DOM propio, en un
// elemento fijo anclado sobre el cuadro de texto (adapters.composer()), para
// no pelear con el DOM del sitio.
//
// No aprueba nada ni empieza nada por su cuenta: encender el botón y enviar
// son dos gestos de la persona, y el botón solo responde a clics reales.
//
// Para pruebas, el estado queda en atributos del host (#agent-helper-root):
// data-tab-id, data-page, data-variant, data-armed, data-phase, data-run-state
// y data-run-id.

function createButton({ onToggle }) {
  const host = document.createElement('agent-helper-root')
  host.id = 'agent-helper-root'
  host.style.cssText = 'position:fixed;left:0;top:0;z-index:2147483647;max-width:min(420px,calc(100vw - 32px));pointer-events:auto;display:none'
  const root = host.attachShadow({ mode: 'open' })
  const style = document.createElement('style')
  // Mismos colores que el panel (docs/DESIGN.md, 3.2 y 9).
  style.textContent = `
:host{all:initial;--bg:#ffffff;--fg:#1c1b19;--muted:#5c5a54;--line:#e2e1dd;--accent:#0f6b66;--on-accent:#ffffff;--bad:#b42318}
@media (prefers-color-scheme: dark){:host{--bg:#1a1a19;--fg:#ecebe7;--muted:#a9a7a0;--line:#353430;--accent:#5cc4b8;--on-accent:#0c1514;--bad:#ff8a80}}
.bar{display:flex;gap:8px;align-items:center;font:12px/16px system-ui,-apple-system,"Segoe UI",Roboto,sans-serif}
button{font:inherit;display:flex;gap:6px;align-items:center;cursor:pointer;padding:5px 10px;border-radius:99px;
  border:1px solid var(--line);background:var(--bg);color:var(--fg);box-shadow:0 2px 10px rgba(0,0,0,.12);white-space:nowrap}
button:hover{border-color:var(--accent)}
button[aria-pressed=true]{background:var(--accent);border-color:var(--accent);color:var(--on-accent);font-weight:600}
.dot{width:8px;height:8px;border-radius:50%;background:var(--muted);flex:none}
button[aria-pressed=true] .dot{background:var(--on-accent)}
.where{opacity:.85;overflow:hidden;text-overflow:ellipsis;max-width:180px}
.status{color:var(--fg);background:var(--bg);border:1px solid var(--line);border-radius:99px;padding:5px 10px;
  box-shadow:0 2px 10px rgba(0,0,0,.12);overflow:hidden;text-overflow:ellipsis;white-space:nowrap;max-width:230px}
.status[data-tone=bad]{color:var(--bad)}
.status:empty{display:none}`
  const dot = document.createElement('span')
  dot.className = 'dot'
  const label = document.createElement('span')
  label.textContent = 'Agent Helper'
  const where = document.createElement('span')
  where.className = 'where'
  const toggle = document.createElement('button')
  toggle.type = 'button'
  toggle.setAttribute('part', 'toggle')
  toggle.setAttribute('name', 'arm')
  toggle.append(dot, label, where)
  const status = document.createElement('span')
  status.className = 'status'
  const bar = document.createElement('div')
  bar.className = 'bar'
  bar.append(toggle, status)
  root.append(style, bar)
  toggle.addEventListener('click', (e) => {
    if (!e.isTrusted) return
    e.preventDefault()
    e.stopPropagation()
    onToggle()
  })

  let lastKey = ''

  return {
    // El elemento del botón, para que el controlador no lo tome por un clic
    // en la página.
    host,
    ensureAttached() {
      if (!host.isConnected) document.body.append(host)
    },
    // Lo coloca sobre el cuadro de texto. Sin cuadro, no se ve.
    place(composer) {
      if (!composer) {
        host.style.display = 'none'
        return
      }
      const r = composer.getBoundingClientRect()
      if (!r.width && !r.height) {
        host.style.display = 'none'
        return
      }
      host.style.display = 'block'
      host.style.left = Math.max(8, Math.round(r.left)) + 'px'
      host.style.top = Math.max(8, Math.round(r.top - 38)) + 'px'
    },
    set(attrs, { armed, folder, title, message, tone }) {
      for (const [k, v] of Object.entries(attrs)) {
        if (v == null || v === '') delete host.dataset[k]
        else host.dataset[k] = String(v)
      }
      const key = JSON.stringify([armed, folder, title, message, tone])
      if (key === lastKey) return
      lastKey = key
      toggle.setAttribute('aria-pressed', armed ? 'true' : 'false')
      toggle.title = title
      toggle.setAttribute('aria-label', title)
      label.textContent = armed ? 'Agent Helper activado' : 'Agent Helper'
      where.textContent = armed && folder ? '· ' + folder : ''
      status.textContent = message ?? ''
      status.dataset.tone = tone ?? ''
    },
  }
}

self.AHButton = { createButton }

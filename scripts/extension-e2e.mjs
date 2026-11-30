// Prueba de punta a punta de la extensión Agent Helper (TASK-015) en Chrome
// real headless, contra el sitio que imita un chat (TASK-014), sin tocar el
// perfil, el motor ni la base del usuario:
//
//   node scripts/extension-e2e.mjs
//
// 1. Perfil de Chrome, binarios, motor y carpetas de proyecto en /tmp; el host
//    se registra en ese perfil para el id fijo de la extensión.
// 2. Carga extension/agent-helper con Extensions.loadUnpacked (CDP).
// 3. Por cada variante (a, b, c): elige la carpeta y escribe la tarea en el panel,
//    y "el usuario" (clics reales con Input.dispatchMouseEvent) pulsa enviar
//    en cada mensaje que la extensión deja en el cuadro. El guion del sitio
//    pide read_file, luego apply_patch (aprobado en la tarjeta) y luego final.
//    Comprueba que nada se envía sin un clic y que el archivo se escribe solo
//    tras aprobar.
// 4. Interfaz desconocida (/x/): ui_unrecognized y ni una letra insertada,
//    también con una ejecución esperando texto en esa pestaña.
// 5. Estados sin sesión y límite: la extensión no inserta.
import { spawn, execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const chromeBin = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const extDir = join(root, 'extension/agent-helper')
const expectedId = 'hnpdfckddgpkleccllneojefccdpmefn'
const port = 18000 + Math.floor(Math.random() * 1000)
const site = `http://127.0.0.1:${port}`

const base = mkdtempSync('/tmp/exte2e')
const profile = join(base, 'profile')
const engineDir = join(base, 'engine')

execFileSync(join(root, 'scripts/register-host.sh'),
  ['--profile', profile, '--engine-dir', engineDir, '--bin-dir', join(base, 'bin'), '--extension-id', expectedId], { stdio: 'inherit' })

const server = spawn('node', [join(root, 'testsite/server.mjs'), '--port', String(port)], { stdio: 'ignore' })
const chrome = spawn(chromeBin, [
  '--headless=new', '--no-first-run', '--no-default-browser-check', `--user-data-dir=${profile}`,
  '--window-size=1280,900', '--remote-debugging-pipe', '--enable-unsafe-extension-debugging', 'about:blank',
], { stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] })

let buf = '', nextId = 0
const pending = new Map()
chrome.stdio[4].on('data', (d) => {
  buf += d
  for (let i; (i = buf.indexOf('\0')) >= 0; buf = buf.slice(i + 1)) {
    const msg = JSON.parse(buf.slice(0, i))
    if (msg.id && pending.has(msg.id)) { pending.get(msg.id)(msg); pending.delete(msg.id) }
  }
})
const cdp = (method, params = {}, sessionId) => new Promise((ok, fail) => {
  const id = ++nextId
  pending.set(id, (m) => (m.error ? fail(new Error(`${method}: ${m.error.message}`)) : ok(m.result)))
  chrome.stdio[3].write(JSON.stringify({ id, method, params, sessionId }) + '\0')
})
const sleep = (ms) => new Promise((ok) => setTimeout(ok, ms))
let failed = false
const check = (cond, what) => { console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`); if (!cond) failed = true }
const J = JSON.stringify

// Expresiones de página para el panel y las tarjetas (shadow DOM abierto).
const PANEL = `document.getElementById('agent-helper-root')`
const inPanel = (sel) => `${PANEL}?.shadowRoot?.querySelector(${J(sel)})`
const attr = (name) => `${PANEL}?.dataset.${name}`
const inCard = (sel) => `document.querySelector('agent-helper-card:not([data-decided])')?.shadowRoot?.querySelector(${J(sel)})`

async function open(path) {
  const { targetId } = await cdp('Target.createTarget', { url: 'about:blank' })
  const { sessionId } = await cdp('Target.attachToTarget', { targetId, flatten: true })
  await cdp('Page.enable', {}, sessionId)
  const page = {
    ev: async (expression) => {
      const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, sessionId)
      if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? 'evaluate failed')
      return r.result.value
    },
    // Clic de una persona (isTrusted = true) en el centro del elemento.
    click: async (expr) => {
      const p = await page.ev(`(() => { const e = ${expr}; if (!e) return null; e.scrollIntoView({ block: 'center' }); const r = e.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2] })()`)
      if (!p) throw new Error('nothing to click: ' + expr)
      for (const type of ['mousePressed', 'mouseReleased'])
        await cdp('Input.dispatchMouseEvent', { type, x: p[0], y: p[1], button: 'left', clickCount: 1 }, sessionId)
    },
    until: async (expr, ms = 15000) => {
      for (let t = 0; t < ms; t += 100) { if (await page.ev(expr).catch(() => false)) return true; await sleep(100) }
      return false
    },
    goto: async (p) => {
      await cdp('Page.navigate', { url: site + p }, sessionId)
      await page.until(`document.readyState === 'complete'`)
    },
    close: () => cdp('Target.closeTarget', { targetId }),
  }
  await page.goto(path)
  return page
}
const logOf = async () => (await fetch(site + '/api/log')).json()
const setField = (name, value) =>
  `(() => { const e = ${inPanel(`[name=${name}]`)}; e.value = ${J(value)}; e.dispatchEvent(new Event('input', { bubbles: true })); e.dispatchEvent(new Event('change', { bubbles: true })) })()`

const V = {
  a: { input: '#prompt-textarea', send: '[data-testid=send-button]', variant: 'chatgpt-testid' },
  b: { input: '[role=textbox][aria-label]', send: 'button[aria-label="Send message"]', variant: 'chatgpt-turns' },
  c: { input: 'form[data-composer-placement=thread] [contenteditable]', send: '[data-testid=send-button]', variant: 'chatgpt-testid', reply: '[data-chatgpt-assistant-response]' },
}
const composer = (v) => `(() => { const e = document.querySelector(${J(v.input)}); return e.value !== undefined ? e.value : e.innerText })()`

function project(name) {
  const dir = join(base, name)
  mkdirSync(dir)
  writeFileSync(join(dir, 'README.md'), '# Proyecto de prueba\n')
  return dir
}

// Espera a que la extensión deje un mensaje en el cuadro y comprueba que no
// se envió nada solo; luego lo envía con un clic real.
async function userSends(p, v, label, sentBefore) {
  check(await p.until(`${attr('phase')} === 'prompt_inserted'`), `${label}: el mensaje queda en el cuadro`)
  const text = await p.ev(composer(v))
  await sleep(1500)
  check((await logOf()).length === sentBefore, `${label}: nada se envía sin el clic del usuario`)
  await p.click(`document.querySelector(${J(v.send)})`)
  check(await p.until(`${attr('phase')} !== 'prompt_inserted'`), `${label}: el clic envía y la extensión espera la respuesta`)
  return text
}

try {
  for (let i = 0; i < 50; i++) { try { await fetch(site + '/api/log'); break } catch { await sleep(100) } }
  const { id } = await cdp('Extensions.loadUnpacked', { path: extDir })
  check(id === expectedId, `extension loaded with fixed id ${id}`)

  for (const [name, v] of Object.entries(V)) {
    await fetch(site + '/api/reset', { method: 'POST' })
    const dir = project('proj-' + name)
    const p = await open(`/${name}/?chunk=20`)
    check(await p.until(`${attr('page')} === 'ready' && ${attr('variant')} === ${J(v.variant)} && !!${inPanel('[name=path]')}`), `${name}: página reconocida (${v.variant}) y lista`)

    // Carpeta y tarea desde el panel.
    await p.ev(setField('path', dir))
    await p.click(inPanel('[name=add]'))
    check(await p.until(`${inPanel('[name=project]')}?.selectedOptions[0]?.title.endsWith(${J(dir)})`), `${name}: carpeta agregada y elegida`)
    await p.ev(setField('goal', 'Crea notes.txt con un saludo'))
    await p.click(inPanel('[name=start]'))

    if (name === 'a') {
      // Recargar antes de enviar: la ejecución sigue en la pestaña y ofrece
      // volver a escribir el mensaje.
      check(await p.until(`${attr('phase')} === 'prompt_inserted'`), 'a: primer mensaje escrito antes de recargar')
      await p.goto(`/${name}/?chunk=20`)
      check(await p.until(`${attr('phase')} === 'reinsert' && ${attr('runState')} === 'awaiting_reply'`), 'a: tras recargar, la ejecución sigue y ofrece reinsertar')
      await p.click(inPanel('[name=insert]'))
    }
    const first = await userSends(p, v, `${name} paso 1`, 0)
    check(first.includes('```json') && first.includes('Crea notes.txt con un saludo'), `${name}: el primer mensaje trae el contrato y la tarea`)
    const second = await userSends(p, v, `${name} paso 2`, 1)
    check(second.includes('Proyecto de prueba'), `${name}: el segundo mensaje trae el resultado de read_file`)

    // apply_patch → tarjeta junto a la respuesta que lo pidió.
    check(await p.until(`${attr('phase')} === 'approval' && !!${inCard('[name=approve]')}`), `${name}: tarjeta de aprobación visible`)
    const card = await p.ev(`(() => { const c = document.querySelector('agent-helper-card'); return { diff: c.shadowRoot.querySelector('[name=diff]').textContent, afterReply: c.previousElementSibling?.matches(${J(v.reply ?? (name === 'a' ? '[data-message-author-role=assistant]' : 'article.turn.assistant'))}) } })()`)
    check(card.diff.includes('+hola') && card.afterReply, `${name}: la tarjeta muestra el diff y va después de la respuesta del chat`)
    await p.ev(`${inCard('[name=approve]')}.click()`)
    await sleep(1500)
    check(!existsSync(join(dir, 'notes.txt')) && (await p.ev(`${attr('phase')}`)) === 'approval', `${name}: un clic de script de la página no aprueba; nada se escribe antes de aprobar`)
    await p.click(inCard('[name=approve]'))

    const third = await userSends(p, v, `${name} paso 3`, 2)
    check(third.includes('notes.txt'), `${name}: el tercer mensaje trae el resultado del parche`)
    check(await p.until(`${attr('phase')} === 'done' && ${attr('runState')} === 'completed'`), `${name}: la tarea termina`)
    check((await p.ev(`${inPanel('[name=final]')}?.textContent`)) === 'Listo: creé notes.txt con el saludo.', `${name}: el panel muestra la respuesta final`)
    check(!/undefined|null/.test(await p.ev(`[...${PANEL}.shadowRoot.querySelectorAll('div.box *')].map((e) => e.childNodes.length ? [...e.childNodes].filter((n) => n.nodeType === 3).map((n) => n.textContent).join('') : '').join(' ')`)), `${name}: el panel no muestra "undefined" ni "null"`)
    check(existsSync(join(dir, 'notes.txt')) && readFileSync(join(dir, 'notes.txt'), 'utf8') === 'hola\n', `${name}: notes.txt escrito tras aprobar`)
    const log = await logOf()
    check(log.length === 3 && log.every((e) => e.via === 'click'), `${name}: tres envíos, todos con clic real (${log.map((e) => e.via).join(',')})`)
    // Nueva tarea y diagnóstico: la forma de la página, sin el texto de la conversación.
    await p.click(inPanel('[name=new]'))
    check(await p.until(`${attr('phase')} === 'idle' && !!${inPanel('[name=diagnose]')}`), `${name}: "Nueva tarea" vuelve al panel inicial`)
    await p.click(inPanel('[name=diagnose]'))
    await p.until(`!!${inPanel('[name=diagnosis]')}?.value`)
    const diag = await p.ev(`${inPanel('[name=diagnosis]')}.value`)
    const d = JSON.parse(diag)
    check(d.variant === v.variant && d.elements.length > 0, `${name}: el diagnóstico describe la página (${d.elements.length} formas)`)
    check(!/Listo|hola|Proyecto de prueba|notes\.txt|Crea notes/.test(diag), `${name}: el diagnóstico no lleva texto de la conversación`)
    await p.close()
  }

  // Interfaz desconocida.
  await fetch(site + '/api/reset', { method: 'POST' })
  const px = await open('/x/')
  check(await px.until(`${attr('page')} === 'ui_unrecognized'`), 'x: ui_unrecognized')
  check(await px.until(`${inPanel('[name=start]')}?.disabled === true`), 'x: no deja empezar una tarea')
  await px.click(inPanel('[name=diagnose]'))
  await px.until(`!!${inPanel('[name=diagnosis]')}?.value`)
  const dx = JSON.parse(await px.ev(`${inPanel('[name=diagnosis]')}.value`))
  check(dx.state === 'ui_unrecognized' && dx.variants.every((x) => x.recognize === false), 'x: el diagnóstico dice qué variantes se probaron y que ninguna coincide')
  await px.close()

  // Una ejecución esperando texto en una pestaña que pasa a una interfaz
  // desconocida: no se inserta nada; al cancelar queda cancelada.
  const dir = project('proj-x')
  const pt = await open('/a/?chunk=20')
  await pt.until(`${attr('page')} === 'ready'`)
  await pt.ev(setField('path', dir))
  await pt.click(inPanel('[name=add]'))
  await pt.until(`${inPanel('[name=project]')}?.selectedOptions[0]?.title.endsWith(${J(dir)})`)
  // Antes de empezar, la pestaña pasa a /x/ tras escribir la tarea: se empieza
  // en /a/ con el cuadro ocupado para que no se inserte, y luego se navega.
  await pt.ev(`(() => { const e = document.querySelector('#prompt-textarea'); e.value = 'texto mío'; e.dispatchEvent(new Event('input', { bubbles: true })) })()`)
  await pt.ev(setField('goal', 'Tarea en interfaz desconocida'))
  await pt.click(inPanel('[name=start]'))
  check(await pt.until(`${attr('phase')} === 'composer_busy'`), 'a: con texto del usuario en el cuadro no lo reemplaza sin pedirlo')
  check((await pt.ev(composer(V.a))) === 'texto mío', 'a: el texto del usuario sigue intacto')
  await pt.goto('/x/')
  check(await pt.until(`${attr('page')} === 'ui_unrecognized' && ${attr('phase')} === 'waiting_page' && ${attr('runState')} === 'awaiting_reply'`), 'x: con una ejecución esperando texto, espera sin insertar')
  check(await pt.ev(`!document.querySelector('textarea, [contenteditable=true]') && !document.body.innerText.includes('json')`), 'x: la página no tiene ni una letra del mensaje')
  await pt.click(inPanel('[name=cancel]'))
  check(await pt.until(`${attr('runState')} === 'cancelled'`), 'x: cancelar la tarea desde el panel')
  await pt.close()

  // Sin sesión y límite: la extensión los reconoce y no inserta.
  for (const [state, want] of [['logged_out', 'logged_out'], ['limit', 'limit']]) {
    const ps = await open(`/a/?state=${state}`)
    check(await ps.until(`${attr('page')} === ${J(want)} && ${inPanel('[name=start]')}?.disabled === true`), `a: estado ${state} reconocido, sin empezar`)
    await ps.close()
  }
  check((await logOf()).length === 0, 'ningún envío fuera de los clics del usuario')
} catch (err) {
  console.error(err)
  failed = true
} finally {
  chrome.kill()
  server.kill()
  try { execFileSync('pkill', ['-TERM', '-f', `agentd serve --dir ${engineDir}`]) } catch {}
  await sleep(500)
  rmSync(base, { recursive: true, force: true })
}
console.log(failed ? 'extension e2e: FAILED' : 'extension e2e: passed')
process.exit(failed ? 1 : 0)

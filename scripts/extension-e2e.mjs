// Prueba de punta a punta de la extensión Agent Helper (TASK-015) en Chrome
// real headless, contra el sitio que imita un chat (TASK-014), sin tocar el
// perfil, el motor ni la base del usuario:
//
//   node scripts/extension-e2e.mjs
//   E2E_SHOTS=<carpeta> node scripts/extension-e2e.mjs   # además guarda capturas del panel
//
// 1. Perfil de Chrome, binarios, motor y carpetas de proyecto en /tmp; el host
//    se registra en ese perfil para el id fijo de la extensión.
// 2. Carga extension/agent-helper con Extensions.loadUnpacked (CDP).
// 3. Por cada variante (a, b, c): elige la carpeta con el diálogo (el host usa
//    un selector simulado, --picker) y escribe la tarea en el panel,
//    y "el usuario" (clics reales con Input.dispatchMouseEvent) pulsa enviar
//    en cada mensaje que la extensión deja en el cuadro. El guion del sitio
//    pide read_file, luego apply_patch (aprobado en la tarjeta) y luego final.
//    Comprueba que nada se envía sin un clic y que el archivo se escribe solo
//    tras aprobar.
// 4. Interfaz desconocida (/x/): ui_unrecognized y ni una letra insertada,
//    también con una ejecución esperando texto en esa pestaña.
// 5. Estados sin sesión y límite: la extensión no inserta.
// 6. Mismo proyecto desde dos chats (TASK-016): el historial junta las dos
//    tareas, la segunda empieza con el resumen de la primera y el resumen se
//    puede copiar.
import { spawn, execFileSync } from 'node:child_process'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync, existsSync, readFileSync, chmodSync } from 'node:fs'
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
// Selector de carpetas simulado: devuelve la ruta de next-pick y la borra; sin
// ese archivo, el usuario cancela.
const nextPick = join(base, 'next-pick')
const picker = join(base, 'pick.sh')
writeFileSync(picker, `#!/bin/sh\n[ -f '${nextPick}' ] || exit 1\ncat '${nextPick}'\nrm -f '${nextPick}'\n`)
chmodSync(picker, 0o755)

execFileSync(join(root, 'scripts/register-host.sh'),
  ['--profile', profile, '--engine-dir', engineDir, '--bin-dir', join(base, 'bin'), '--extension-id', expectedId, '--picker', picker], { stdio: 'inherit' })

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
    // Captura de la pestaña si se pidió E2E_SHOTS (revisión visual del panel).
    shot: async (name) => {
      if (!process.env.E2E_SHOTS) return
      mkdirSync(process.env.E2E_SHOTS, { recursive: true })
      const { data } = await cdp('Page.captureScreenshot', { format: 'png' }, sessionId)
      writeFileSync(join(process.env.E2E_SHOTS, name + '.png'), Buffer.from(data, 'base64'))
    },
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

// Elige la carpeta con el diálogo (simulado) desde el panel.
async function pickFolder(p, dir, label) {
  writeFileSync(nextPick, dir)
  await p.click(inPanel('[name=pick]'))
  check(await p.until(`${inPanel('[name=project]')}?.selectedOptions[0]?.title.endsWith(${J(dir)})`), `${label}: carpeta elegida con el diálogo`)
}

// Recorre una tarea completa con el guion del sitio: tres envíos del usuario
// y la aprobación del parche. Devuelve el primer mensaje.
async function completeTask(p, v, label) {
  const first = await userSends(p, v, `${label} paso 1`, 0)
  await userSends(p, v, `${label} paso 2`, 1)
  check(await p.until(`${attr('phase')} === 'approval' && !!${inCard('[name=approve]')}`), `${label}: tarjeta de aprobación`)
  await p.click(inCard('[name=approve]'))
  await userSends(p, v, `${label} paso 3`, 2)
  check(await p.until(`${attr('phase')} === 'done' && ${attr('runState')} === 'completed'`), `${label}: la tarea termina`)
  return first
}

try {
  for (let i = 0; i < 50; i++) { try { await fetch(site + '/api/log'); break } catch { await sleep(100) } }
  const { id } = await cdp('Extensions.loadUnpacked', { path: extDir })
  check(id === expectedId, `extension loaded with fixed id ${id}`)

  for (const [name, v] of Object.entries(V)) {
    await fetch(site + '/api/reset', { method: 'POST' })
    const dir = project('proj-' + name)
    const p = await open(`/${name}/?chunk=20`)
    check(await p.until(`${attr('page')} === 'ready' && ${attr('variant')} === ${J(v.variant)} && !!${inPanel('[name=pick]')}`), `${name}: página reconocida (${v.variant}) y lista`)

    // Carpeta (con el diálogo) y tarea desde el panel.
    await p.ev(setField('goal', 'Crea notes.txt con un saludo'))
    if (name === 'a') {
      // Cerrar el diálogo sin elegir no cambia nada ni muestra un error.
      await p.click(inPanel('[name=pick]'))
      check(await p.until(`${inPanel('[name=pick]')}?.disabled === true`), 'a: el botón espera mientras el diálogo está abierto')
      check(await p.until(`${inPanel('[name=pick]')}?.disabled === false`) && !(await p.ev(`!!${inPanel('.err')}`)) &&
        (await p.ev(`${inPanel('[name=project]')}.value`)) === '', 'a: cancelar el diálogo no agrega carpeta ni muestra error')
    }
    await pickFolder(p, dir, name)
    check((await p.ev(`${inPanel('[name=goal]')}.value`)) === 'Crea notes.txt con un saludo', `${name}: la tarea escrita sigue en el campo tras elegir la carpeta`)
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
    check(await p.until(`${attr('phase')} === 'idle' && !!${inPanel('[name=copy-diagnosis]')}`), `${name}: "Nueva tarea" vuelve al panel inicial`)
    await p.click(inPanel('[name=copy-diagnosis]'))
    await p.until(`!!${inPanel('[name=diagnosis]')}?.value`)
    const diag = await p.ev(`${inPanel('[name=diagnosis]')}.value`)
    const d = JSON.parse(diag)
    check(d.variant === v.variant && d.elements.length > 0, `${name}: el diagnóstico describe la página (${d.elements.length} formas)`)
    check(!/Listo|hola|Proyecto de prueba|notes\.txt|Crea notes/.test(diag), `${name}: el diagnóstico no lleva texto de la conversación`)
    await p.close()
  }

  // Mensaje demasiado largo (TASK-019): el sitio rechaza mensajes de más de
  // 9000 caracteres; el resultado de read_file (~14 KB) no cabe. La extensión
  // lo detecta, el motor rehace el mensaje recortado y se envía otra vez.
  {
    await fetch(site + '/api/reset', { method: 'POST' })
    const v = V.a
    const dir = project('proj-long')
    writeFileSync(join(dir, 'README.md'), '# Proyecto de prueba\n' + 'Una línea larga de relleno para que el resultado no quepa en un mensaje.\n'.repeat(190))
    const p = await open('/a/?chunk=5&maxlen=9000')
    check(await p.until(`${attr('page')} === 'ready' && !!${inPanel('[name=pick]')}`), 'largo: página lista')
    await p.ev(setField('goal', 'Crea notes.txt con un saludo'))
    await pickFolder(p, dir, 'largo')
    await p.click(inPanel('[name=start]'))
    await userSends(p, v, 'largo paso 1', 0)
    const long = await userSends(p, v, 'largo paso 2', 1)
    check(long.length > 9000, `largo: el mensaje con el resultado entero (${long.length}) supera el tope del sitio`)
    check(await p.until(`${attr('page')} === 'too_long' || ${attr('phase')} === 'prompt_inserted'`), 'largo: la extensión ve el rechazo por largo')
    const short = await userSends(p, v, 'largo paso 2 rehecho', 2)
    check(short.length <= 9000 && short.includes('[cut to fit the chat') && short.includes('read_output'), `largo: el mensaje rehecho (${short.length}) cabe y dice cómo leer el resto`)
    check(await p.until(`${attr('phase')} === 'approval' && !!${inCard('[name=approve]')}`), 'largo: la tarea sigue tras el rechazo (tarjeta de aprobación)')
    await p.click(inCard('[name=approve]'))
    await userSends(p, v, 'largo paso 3', 3)
    check(await p.until(`${attr('phase')} === 'done' && ${attr('runState')} === 'completed'`), 'largo: la tarea termina')

    // Segunda tarea en la misma conversación: la página ya tiene las marcas
    // del protocolo, así que el ciclo empieza con el recordatorio y no repite
    // las instrucciones (ADR-0018).
    await p.click(inPanel('[name=new]'))
    check(await p.until(`${attr('phase')} === 'idle'`), 'largo: nueva tarea en la misma conversación')
    await p.ev(setField('goal', 'Ahora una segunda cosa'))
    await p.click(inPanel('[name=start]'))
    check(await p.until(`${attr('phase')} === 'prompt_inserted'`), 'largo: segundo ciclo escrito en el cuadro')
    const again = await p.ev(composer(v))
    check(/^\[agent-helper:2 run=run_[0-9a-f]+ step=1\]/.test(again) && again.includes('New cycle in this conversation') && !again.includes('Tools (args'),
      `largo: el segundo ciclo lleva la marca y solo el recordatorio (${again.length} caracteres)`)
    await p.click(inPanel('[name=cancel]'))
    check(await p.until(`${attr('runState')} === 'cancelled'`), 'largo: el segundo ciclo se cancela')
    await p.close()
  }

  // Interfaz desconocida.
  await fetch(site + '/api/reset', { method: 'POST' })
  const px = await open('/x/')
  check(await px.until(`${attr('page')} === 'ui_unrecognized'`), 'x: ui_unrecognized')
  check(await px.until(`${inPanel('[name=start]')}?.disabled === true`), 'x: no deja empezar una tarea')
  await px.click(inPanel('[name=copy-diagnosis]'))
  await px.until(`!!${inPanel('[name=diagnosis]')}?.value`)
  const dx = JSON.parse(await px.ev(`${inPanel('[name=diagnosis]')}.value`))
  check(dx.state === 'ui_unrecognized' && dx.variants.every((x) => x.recognize === false), 'x: el diagnóstico dice qué variantes se probaron y que ninguna coincide')
  await px.close()

  // Una ejecución esperando texto en una pestaña que pasa a una interfaz
  // desconocida: no se inserta nada; al cancelar queda cancelada.
  const dir = project('proj-x')
  const pt = await open('/a/?chunk=20')
  await pt.until(`${attr('page')} === 'ready'`)
  // Sin diálogo: escribir la ruta sigue disponible.
  await pt.click(inPanel('[name=type-path]'))
  await pt.until(`!!${inPanel('[name=path]')}`)
  await pt.ev(setField('path', dir))
  await pt.click(inPanel('[name=add]'))
  check(await pt.until(`${inPanel('[name=project]')}?.selectedOptions[0]?.title.endsWith(${J(dir)})`), 'a: carpeta agregada escribiendo la ruta')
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

  // Mismo proyecto desde dos chats (TASK-016).
  await fetch(site + '/api/reset', { method: 'POST' })
  const shared = project('proj-shared')
  const t1 = await open('/a/?chunk=20')
  await t1.until(`${attr('page')} === 'ready' && !!${inPanel('[name=pick]')}`)
  await pickFolder(t1, shared, 'chat 1')
  await t1.ev(setField('goal', 'Crea notes.txt con un saludo'))
  check(!(await t1.ev(`!!${inPanel('[name=with-summary]')}`)), 'chat 1: sin tareas anteriores no ofrece el resumen')
  await t1.click(inPanel('[name=start]'))
  await completeTask(t1, V.a, 'chat 1')
  await t1.click(inPanel('[name=tab-history]'))
  check(await t1.until(`${PANEL}.dataset.view === 'history' && ${inPanel('li.run')}?.dataset.state === 'completed'`), 'chat 1: el historial muestra la tarea terminada')
  check(/1 cambio aprobado/.test(await t1.ev(`${inPanel('li.run')}.textContent`)), 'chat 1: el historial cuenta el cambio aprobado')

  rmSync(join(shared, 'notes.txt'))
  await fetch(site + '/api/reset', { method: 'POST' })
  const t2 = await open('/b/?chunk=20')
  await t2.until(`${attr('page')} === 'ready' && !!${inPanel('[name=project]')}?.options.length`)
  await t2.until(`[...${inPanel('[name=project]')}.options].some((o) => o.title.endsWith(${J(shared)}))`)
  await t2.ev(`(() => { const s = ${inPanel('[name=project]')}; s.value = [...s.options].find((o) => o.title.endsWith(${J(shared)})).value; s.dispatchEvent(new Event('change')) })()`)
  check(await t2.until(`${inPanel('[name=with-summary]')}?.checked === true`), 'chat 2: ofrece contarle lo hecho antes, marcado por defecto')
  await t2.shot('1-chat2-idle-con-resumen')
  await t2.click(inPanel('[name=tab-history]'))
  check(await t2.until(`${inPanel('li.run [title]')}?.title === 'Crea notes.txt con un saludo'`), 'chat 2: el historial muestra la tarea del chat 1')
  check(!/este chat/.test(await t2.ev(`${inPanel('li.run')}.textContent`)), 'chat 2: la tarea del chat 1 no figura como de este chat')
  await t2.click(inPanel('[name=tab-history]'))
  await t2.ev(setField('goal', 'Agrega otra vez notes.txt'))
  await t2.click(inPanel('[name=start]'))
  const first2 = await completeTask(t2, V.b, 'chat 2')
  check(first2.includes('Agrega otra vez notes.txt') && first2.includes('Context from earlier work') && first2.includes('Task: Crea notes.txt con un saludo'),
    'chat 2: el primer mensaje trae la tarea y el resumen de lo hecho en el chat 1')
  check(readFileSync(join(shared, 'notes.txt'), 'utf8') === 'hola\n', 'chat 2: notes.txt escrito otra vez tras aprobar')

  // El chat 1 ve las dos tareas, cada una con su chat.
  check(await t1.until(`${inPanel('[name=runs]')}?.children.length === 2`, 10000), 'chat 1: el historial se actualiza con la tarea del chat 2')
  const runs = await t1.ev(`[...${inPanel('[name=runs]')}.children].map((li) => ({ chat: li.dataset.chatId, text: li.textContent }))`)
  check(runs[0].text.includes('Agrega otra vez') && runs[0].text.includes('empezó con el resumen') && !runs[0].text.includes('este chat') &&
    runs[1].text.includes('este chat') && runs[0].chat !== runs[1].chat, 'chat 1: la más nueva primero, cada una con su chat')
  await t1.click(`${inPanel('[name=runs]')}.children[1].querySelector('[name=details]')`)
  check(await t1.until(`${inPanel('[name=runs]')}.children[1].querySelectorAll('[name=actions] li').length === 2`), 'chat 1: "Ver acciones" lista las acciones de la tarea')
  await t1.shot('2-chat1-historial')
  const acts = await t1.ev(`[...${inPanel('[name=runs]')}.children[1].querySelectorAll('[name=actions] li')].map((li) => li.textContent)`)
  check(acts[0].startsWith('read_file README.md') && acts[1].includes('apply_patch notes.txt') && acts[1].includes('aprobado y aplicado'), `chat 1: acciones ${J(acts)}`)
  await t1.click(inPanel('[name=copy-summary]'))
  check(await t1.until(`${inPanel('[name=summary]')}?.value.includes('Agrega otra vez notes.txt')`), 'chat 1: "Copiar resumen" da el resumen con las dos tareas')

  // Minimizar el panel se recuerda al recargar.
  await t1.shot('3-chat1-resumen-copiado')
  await t1.click(inPanel('[name=collapse]'))
  check(await t1.until(`${PANEL}.dataset.view === 'collapsed'`), 'el panel se minimiza')
  await t1.shot('4-minimizado')
  await t1.goto('/a/?chunk=20')
  check(await t1.until(`${PANEL}?.dataset.view === 'collapsed' && ${attr('phase')} === 'done'`), 'sigue minimizado tras recargar, con la tarea de la pestaña')
  await t1.click(inPanel('[name=collapse]'))
  check(await t1.until(`${PANEL}.dataset.view === 'task'`), 'el panel se vuelve a abrir')
  await t1.close()
  await t2.close()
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

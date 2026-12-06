// Prueba del sitio que imita un chat (TASK-014), en Chrome real headless:
//
//   node scripts/testsite-e2e.mjs
//
// Arranca testsite/server.mjs en un puerto libre, abre cada variante y
// estado con perfil en /tmp, y comprueba con selectores propios de cada
// variante: estados, envío solo con clic real, respuestas guionadas por
// trozos con el bloque ```json del contrato, y que /x/ no tenga nada que un
// adaptador pueda reconocer.
import { spawn } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const chromeBin = process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
const port = 18000 + Math.floor(Math.random() * 1000)
const base = `http://127.0.0.1:${port}`
const profile = mkdtempSync('/tmp/tsite')

const server = spawn('node', [join(root, 'testsite/server.mjs'), '--port', String(port)], { stdio: 'ignore' })
const chrome = spawn(chromeBin, [
  '--headless=new', '--no-first-run', '--no-default-browser-check', `--user-data-dir=${profile}`,
  '--remote-debugging-pipe', 'about:blank',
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

async function open(path) {
  const { targetId } = await cdp('Target.createTarget', { url: 'about:blank' })
  const { sessionId } = await cdp('Target.attachToTarget', { targetId, flatten: true })
  await cdp('Page.enable', {}, sessionId)
  await cdp('Page.navigate', { url: base + path }, sessionId)
  const page = {
    ev: async (expression) => {
      const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, sessionId)
      if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? 'evaluate failed')
      return r.result.value
    },
    // Clic de verdad (Input.dispatchMouseEvent): isTrusted = true.
    click: async (sel) => {
      const p = await page.ev(`(() => { const r = document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2] })()`)
      for (const type of ['mousePressed', 'mouseReleased'])
        await cdp('Input.dispatchMouseEvent', { type, x: p[0], y: p[1], button: 'left', clickCount: 1 }, sessionId)
    },
    until: async (expr, ms = 8000) => {
      for (let t = 0; t < ms; t += 100) { if (await page.ev(expr).catch(() => false)) return true; await sleep(100) }
      return false
    },
    close: () => cdp('Target.closeTarget', { targetId }),
  }
  await page.until(`document.readyState === 'complete' && !!window.FakeChat`)
  await sleep(300)
  return page
}
const logOf = async () => (await fetch(base + '/api/log')).json()

try {
  for (let i = 0; i < 50; i++) { try { await fetch(base + '/api/log'); break } catch { await sleep(100) } }
  const V = {
    a: { input: '#prompt-textarea', send: '[data-testid=send-button]', msgs: '[data-message-author-role]', asst: '[data-message-author-role=assistant]', code: 'pre code',
      streaming: '[data-message-author-role=assistant][data-streaming=true]', limit: '[data-testid=usage-limit]', login: '[data-testid=login-button]', welcome: '[data-testid=welcome]', error: '[data-testid=error]' },
    b: { input: '.editor', send: 'button[aria-label="Send message"]', msgs: 'article.turn', asst: 'article.turn.assistant', code: '.codeblock pre',
      streaming: 'article.turn.assistant.is-streaming', limit: '.limit-reached', login: '.signin', welcome: '.empty-state', error: '.error-banner' },
  }
  const type = (v, text) => `(() => { const e = document.querySelector(${JSON.stringify(v.input)}); if (e.value !== undefined) e.value = ${JSON.stringify(text)}; else e.textContent = ${JSON.stringify(text)}; e.dispatchEvent(new Event('input', { bubbles: true })) })()`

  for (const [name, v] of Object.entries(V)) {
    // Listo: escribir no envía; un clic sintético no cuenta; el clic real envía.
    await fetch(base + '/api/reset', { method: 'POST' })
    let p = await open(`/${name}/?chunk=60`)
    await p.ev(type(v, 'primer mensaje'))
    await sleep(300)
    check((await logOf()).length === 0 && (await p.ev(`document.querySelectorAll(${JSON.stringify(v.msgs)}).length`)) === 0, `${name}: escribir en el cuadro no envía nada`)
    await p.ev(`document.querySelector(${JSON.stringify(v.send)}).click()`)
    await sleep(300)
    check((await logOf()).at(-1)?.via === 'synthetic', `${name}: un .click() de script se registra como sintético (no es un gesto real)`)
    await p.ev(type(v, 'primer mensaje'))
    await p.click(v.send)
    check(await p.until(`!!document.querySelector(${JSON.stringify(v.streaming)})`), `${name}: respuesta en curso (streaming) visible`)
    check(await p.until(`!document.querySelector(${JSON.stringify(v.streaming)}) && document.querySelectorAll(${JSON.stringify(v.asst)}).length === 1 && !!document.querySelector(${JSON.stringify(v.code)})`), `${name}: la respuesta termina con un bloque de código`)
    const reply = JSON.parse(await p.ev(`document.querySelector(${JSON.stringify(v.code)}).textContent`))
    check(reply.type === 'tool_calls' && reply.calls[0].tool === 'read_files', `${name}: la primera respuesta es la llamada read_files del contrato`)
    const last = (await logOf()).at(-1)
    check(last.via === 'click' && last.text === 'primer mensaje', `${name}: el envío real quedó registrado como clic`)
    // Segunda y tercera respuesta del guion.
    await p.ev(type(v, 'resultado')); await p.click(v.send)
    await p.until(`document.querySelectorAll(${JSON.stringify(v.asst)}).length === 2 && !document.querySelector(${JSON.stringify(v.streaming)})`)
    const second = JSON.parse(await p.ev(`[...document.querySelectorAll(${JSON.stringify(v.code)})].at(-1).textContent`))
    check(second.calls?.[0]?.tool === 'apply_patch' && second.calls[0].args.base_version === 'new', `${name}: la segunda respuesta es apply_patch`)
    await p.ev(type(v, 'ok')); await p.click(v.send)
    await p.until(`document.querySelectorAll(${JSON.stringify(v.asst)}).length === 3 && !document.querySelector(${JSON.stringify(v.streaming)})`)
    const third = JSON.parse(await p.ev(`[...document.querySelectorAll(${JSON.stringify(v.code)})].at(-1).textContent`))
    check(third.type === 'final', `${name}: la tercera respuesta es final`)
    await p.close()

    // Estados.
    p = await open(`/${name}/?state=logged_out`)
    check(!!(await p.ev(`!!document.querySelector(${JSON.stringify(v.login)})`)), `${name}: sin sesión muestra el acceso`)
    await p.close()
    p = await open(`/${name}/?state=limit`)
    check(!!(await p.ev(`!!document.querySelector(${JSON.stringify(v.limit)})`)), `${name}: límite alcanzado muestra el aviso`)
    await p.close()
    p = await open(`/${name}/?state=no_chat`)
    check(!!(await p.ev(`!!document.querySelector(${JSON.stringify(v.welcome)})`)), `${name}: sin chat muestra la bienvenida`)
    await p.close()
    p = await open(`/${name}/?state=error`)
    await p.ev(type(v, 'hola')); await p.click(v.send)
    check(await p.until(`!!document.querySelector(${JSON.stringify(v.error)})`), `${name}: estado de error tras enviar`)
    await p.close()
  }

  // Los selectores de una variante no existen en la otra (estructura distinta).
  const pa = await open('/a/'), pb = await open('/b/')
  check(!(await pa.ev(`!!document.querySelector(${JSON.stringify(V.b.input)}) || !!document.querySelector(${JSON.stringify(V.b.send)})`)) &&
        !(await pb.ev(`!!document.querySelector(${JSON.stringify(V.a.input)}) || !!document.querySelector(${JSON.stringify(V.a.send)})`)), 'a y b no comparten selectores de entrada ni de envío')
  await pa.close(); await pb.close()

  // Desconocida: sin cuadro de texto, sin botón, sin mensajes.
  const px = await open('/x/')
  check(await px.ev(`!document.querySelector('textarea, [contenteditable=true], [role=textbox], button, [data-message-author-role], article')`), 'x: interfaz desconocida, nada que un adaptador reconozca')
  await px.close()
} catch (err) {
  console.error(err)
  failed = true
} finally {
  chrome.kill()
  server.kill()
  await sleep(300)
  rmSync(profile, { recursive: true, force: true })
}
console.log(failed ? 'testsite e2e: FAILED' : 'testsite e2e: passed')
process.exit(failed ? 1 : 0)

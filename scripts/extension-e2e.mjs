// Prueba de punta a punta de la extensión Agent Helper (ADR-0053, TASK-092)
// en Chrome real headless, contra el sitio que imita un chat, sin tocar el
// perfil, el motor ni la base del usuario:
//
//   node scripts/extension-e2e.mjs
//   E2E_ONLY=<escenario> node scripts/extension-e2e.mjs   # uno solo: basico, permisos, comandos,
//                                                         # codigo, interrupcion, mcp o ajustes
//   E2E_SHOTS=<carpeta> node scripts/extension-e2e.mjs  # además guarda capturas del panel
//   E2E_CONSOLE=1 node scripts/extension-e2e.mjs      # imprime la consola de las pestañas
//
// Cada escenario usa un guion del sitio (testsite/scripts/<nombre>.json) y
// su propia conversación y carpeta de trabajo.
//
// 1. Perfil de Chrome, binarios, motor, carpeta personal falsa (AGENTD_HOME)
//    y carpetas de prueba; el host se registra en ese perfil para el id fijo
//    de la extensión.
// 2. Carga extension/agent-helper con Extensions.loadUnpacked (CDP).
// 3. El panel lateral (sidepanel/panel.html?tab=<id>) se abre como pestaña:
//    Chrome headless no muestra paneles laterales.
// 4. basico: con el botón apagado, enviar un mensaje no abre ningún ciclo.
//    Encendido con un clic real, el envío se intercepta: el mensaje que llega
//    al chat lleva el aviso, la marca y las instrucciones. El ciclo avanza,
//    el parche se aprueba en el panel con un clic real, la respuesta en prosa
//    lo cierra y el botón queda apagado.
// 5. permisos: aprobar, rechazar con motivo (la IA lo recibe), aprobar un paso
//    entero y el modo "Sin preguntar" (ninguna tarjeta).
//    comandos: PowerShell, código de salida, tiempo agotado, procesos en
//    segundo plano y su parada (uno desde el panel, el otro al cerrar la
//    tarea).
//    codigo: recorrer, buscar, leer y parchear un repositorio de prueba, y
//    comprobar los archivos byte a byte.
//    interrupcion: la persona escribe a mano a mitad del ciclo (se detiene) y
//    el sitio deja de aceptar mensajes (se detiene con su aviso).
//    mcp: un servidor MCP local configurado a mano, con su aprobación.
// 6. ajustes: los cuatro ajustes del motor (carpeta, envío automático,
//    permisos y segundos entre mensajes) cambian el comportamiento y viven en
//    la base del motor, así que un panel nuevo los vuelve a leer; la carpeta
//    elegida en una conversación vuelve sola al volver a ella.
import { spawn, execFileSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { mkdirSync, rmSync, writeFileSync, existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  chromeBin, killStaleTestEngines, registerHost, stopEngine, testBase, untilMs,
  sqlite, writeFakeOpener, writeFakePicker,
} from './e2e-platform.mjs'

const root = resolve(fileURLToPath(new URL('..', import.meta.url)))
const extDir = join(root, 'extension/agent-helper')
const expectedId = 'hnpdfckddgpkleccllneojefccdpmefn'
const port = 18000 + Math.floor(Math.random() * 1000)
const site = `http://127.0.0.1:${port}`
const panelURL = (tabId) => `chrome-extension://${expectedId}/sidepanel/panel.html` + (tabId ? `?tab=${tabId}` : '')

killStaleTestEngines()
const base = testBase('exte2e')
const profile = join(base, 'profile')
const engineDir = join(base, 'engine')
// Selector de carpetas y abridor simulados: el primero devuelve la ruta de
// next-pick y la borra; el segundo anota cada pedido en opened.log en vez de
// abrir un programa. Nunca se abre un diálogo ni un archivo real.
const nextPick = join(base, 'next-pick')
const picker = writeFakePicker(base, nextPick)
const openedLog = join(base, 'opened.log')
const opener = writeFakeOpener(base, openedLog)
// Carpeta personal falsa del motor: la temporal del usuario cuelga de
// AppData, que el motor rechaza como carpeta de trabajo.
const fakeHome = join(base, 'home')
mkdirSync(fakeHome)

const unregister = registerHost({ profile, engineDir, binDir: join(base, 'bin'), picker, opener, extensionIds: [expectedId] })

const server = spawn('node', [join(root, 'testsite/server.mjs'), '--port', String(port)], { stdio: 'ignore' })
const chrome = spawn(chromeBin(), [
  '--headless=new', '--no-first-run', '--no-default-browser-check', `--user-data-dir=${profile}`,
  '--window-size=1280,900', '--remote-debugging-pipe', '--enable-unsafe-extension-debugging',
  // Sin esto, Chrome congela los temporizadores de las pestañas de fondo y el
  // ciclo (que mueve el script de contenido de la pestaña del chat) se para.
  '--disable-background-timer-throttling', '--disable-backgrounding-occluded-windows',
  '--disable-renderer-backgrounding', 'about:blank',
], { env: { ...process.env, AGENTD_HOME: fakeHome }, stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] })

let buf = '', nextId = 0
const pending = new Map()
chrome.stdio[4].on('data', (d) => {
  buf += d
  for (let i; (i = buf.indexOf('\0')) >= 0; buf = buf.slice(i + 1)) {
    const msg = JSON.parse(buf.slice(0, i))
    if (process.env.E2E_CONSOLE && msg.method === 'Runtime.consoleAPICalled')
      console.log('console:', msg.params.args.map((a) => a.value ?? a.description).join(' '))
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
const check = (cond, what) => { console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`); if (!cond) failed = true; return cond }
const J = JSON.stringify
const only = process.env.E2E_ONLY ?? ''

// En la página del chat: el botón de Agent Helper (shadow DOM abierto).
const ROOT = `document.getElementById('agent-helper-root')`
const attr = (name) => `${ROOT}?.dataset.${name}`
const ARM = `${ROOT}.shadowRoot.querySelector('[name=arm]')`
// En el panel: documento normal.
const Q = (sel) => `document.querySelector(${J(sel)})`
const ds = (name) => `document.body.dataset.${name}`

async function open(url, { width, newWindow } = {}) {
  const { targetId } = await cdp('Target.createTarget', { url: 'about:blank', newWindow: !!newWindow })
  const { sessionId } = await cdp('Target.attachToTarget', { targetId, flatten: true })
  await cdp('Page.enable', {}, sessionId)
  if (width) await cdp('Emulation.setDeviceMetricsOverride', { width, height: 900, deviceScaleFactor: 1, mobile: false }, sessionId)
  const page = {
    session: sessionId,
    ev: async (expression) => {
      const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, sessionId)
      if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? 'evaluate failed')
      return r.result.value
    },
    // Clic de una persona (isTrusted = true) en el centro del elemento. En el
    // panel, si está en otra vista o dentro de un desplegable cerrado,
    // primero pulsa la pestaña o el desplegable, como haría una persona.
    click: async (expr) => {
      for (let i = 0; i < 4; i++) {
        const prep = await page.ev(`(() => { const e = ${expr}; if (!e) return null
          const mark = (x) => { for (const y of document.querySelectorAll('[data-e2e-open]')) y.removeAttribute('data-e2e-open'); x.setAttribute('data-e2e-open', '') }
          const view = e.closest?.('main[data-view]') ?? (e.closest?.('#turn') && document.querySelector('#view-run'))
          if (view?.classList.contains('hidden')) { mark(document.querySelector('[name=tab-' + view.dataset.view + ']')); return 'view' }
          let closed = null
          const own = e.matches?.('summary') ? e.parentElement : null
          for (let d = e.closest?.('details'); d; d = d.parentElement?.closest('details')) if (!d.open && d !== own) closed = d
          if (closed) { mark(closed.querySelector(':scope > summary')); return 'details' }
          return null })()`)
        if (!prep) break
        await page.click(`document.querySelector('[data-e2e-open]')`)
        await sleep(250)
      }
      const p = await page.ev(`(() => { const e = ${expr}; if (!e) return null; e.scrollIntoView({ block: 'center' }); const r = e.getBoundingClientRect(); return r.width ? [r.x + r.width / 2, r.y + r.height / 2] : null })()`)
      if (!p) throw new Error('nothing to click: ' + expr)
      for (const type of ['mousePressed', 'mouseReleased'])
        await cdp('Input.dispatchMouseEvent', { type, x: p[0], y: p[1], button: 'left', clickCount: 1 }, sessionId)
    },
    // Escribe en un campo como la persona: los eventos del teclado son
    // confiables y disparan los manejadores del panel (isTrusted).
    type: async (expr, text) => {
      await page.click(expr)
      await page.ev(`${expr}.select?.()`)
      await cdp('Input.insertText', { text }, sessionId)
      for (const type of ['keyDown', 'keyUp'])
        await cdp('Input.dispatchKeyEvent', { type, key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9 }, sessionId)
    },
    until: async (expr, ms = untilMs) => {
      for (let t = 0; t < ms; t += 100) { if (await page.ev(expr).catch(() => false)) return true; await sleep(100) }
      return false
    },
    goto: async (u) => {
      await cdp('Page.navigate', { url: u.startsWith('/') ? site + u : u }, sessionId)
      await page.until(`document.readyState === 'complete'`)
    },
    close: () => cdp('Target.closeTarget', { targetId }),
    shot: async (name, view = 'run') => {
      if (!process.env.E2E_SHOTS) return
      mkdirSync(process.env.E2E_SHOTS, { recursive: true })
      if (await page.ev(`!!document.querySelector('[name=tab-${view}]') && document.body.dataset.view !== ${J(view)}`)) {
        await page.click(`document.querySelector('[name=tab-${view}]')`)
        await sleep(150)
      }
      const { data } = await cdp('Page.captureScreenshot', { format: 'png' }, sessionId)
      writeFileSync(join(process.env.E2E_SHOTS, name + '.png'), Buffer.from(data, 'base64'))
    },
  }
  await page.goto(url)
  return page
}

// Pestaña del chat: espera a que la extensión la reconozca y devuelve su id.
async function openChat(path, label, want = 'ready') {
  const p = await open(path)
  if (process.env.E2E_CONSOLE) await cdp('Runtime.enable', {}, p.session)
  check(await p.until(`${attr('page')} === ${J(want)} && !!${attr('tabId')}`), `${label}: la extensión reconoce la página (${want})`)
  p.tabId = Number(await p.ev(attr('tabId')))
  return p
}

async function openPanel(tabId, label, opts = {}) {
  const q = await open(panelURL(tabId), { width: 400, ...opts })
  check(await q.until(`${ds('connected')} === 'yes' && !!${ds('page')}`), `${label}: el panel se conecta con su pestaña`)
  return q
}


const logOf = async () => (await fetch(site + '/api/log')).json()


// Espera a que el chat haya recibido n mensajes, preguntándoselo al sitio
// desde Node: una pestaña oculta de Chrome puede tardar en atender su fetch.
const waitLog = async (n, ms = 60000) => {
  for (let t = 0; t < ms; t += 200) {
    if ((await logOf()).length >= n) return true
    await sleep(200)
  }
  return false
}

const V = { input: '#prompt-textarea', send: '[data-testid=send-button]', variant: 'chatgpt-testid' }
const composer = `(() => { const e = document.querySelector(${J(V.input)}); return e.value !== undefined ? e.value : e.innerText })()`
// Escribe en el cuadro del chat como lo haría la persona.
const typeIn = (text) => `(() => { const e = document.querySelector(${J(V.input)}); e.focus(); e.value = ${J(text)}; e.dispatchEvent(new Event('input', { bubbles: true })) })()`

function folder(name) {
  const dir = join(base, name)
  mkdirSync(dir)
  writeFileSync(join(dir, 'README.md'), '# Proyecto de prueba\n')
  return dir
}

// Elige la carpeta de la conversación desde el panel, con el diálogo
// simulado del host.
async function pickFolder(q, dir, label, which = 'pick-conv-folder') {
  writeFileSync(nextPick, dir)
  await q.click(Q(`[name=${which}]`))
  return check(await q.until(`${Q('[name=conv-folder]')}?.textContent === ${J(dir)} || ${Q('[name=default-folder]')}?.textContent === ${J(dir)}`),
    `${label}: carpeta elegida con el diálogo del sistema`)
}

// Evalúa en el service worker de la extensión (se asigna al cargarla).
let swEval
const chatURL = (conv, script, extra = '') => `/a/?chunk=20&conv=${conv}&accept_synthetic=1&script=${script}${extra}`
const alive = (pid) => { try { process.kill(Number(pid), 0); return true } catch { return false } }
const waitFile = async (file, ms = 20000) => {
  for (let t = 0; t < ms; t += 200) { if (existsSync(file)) return readFileSync(file, 'utf8').trim(); await sleep(200) }
  return ''
}
const waitDead = async (pid, ms = 15000) => {
  for (let t = 0; t < ms; t += 200) { if (!alive(pid)) return true; await sleep(200) }
  return false
}

// Un escenario: pestaña del chat con su guion y panel abiertos, carpeta de
// trabajo elegida y los ajustes del motor fijados (envío automático y la
// pausa mínima entre mensajes, para que la batería no espere de más).
async function begin(name, { conv = name, script, mode = 'ask', dir, extra = '', delay = 3 }) {
  await fetch(site + '/api/reset', { method: 'POST' })
  await swEval(`self.agentHelper.rpc('settings.update', ${J({ permission_mode: mode, auto_send: true, message_delay_seconds: delay })})`)
  const p = await openChat(chatURL(conv, script, extra), name)
  const q = await openPanel(p.tabId, name)
  await pickFolder(q, dir, name)
  return { p, q }
}

// Enciende el botón con un clic real, escribe el pedido y lo envía.
async function launch(p, q, name, text) {
  await p.click(ARM)
  check(await p.until(`${attr('armed')} === 'yes'`), `${name}: un clic real enciende el botón`)
  await p.ev(typeIn(text))
  await p.click(`document.querySelector(${J(V.send)})`)
  check(await p.until(`!!${attr('runId')}`), `${name}: el envío abre un ciclo`)
}

// Recorre el ciclo hasta su final. Cada tarjeta que espera a la persona se
// resuelve con lo que diga decide(tarjeta): 'approve', 'approve-all' o
// {reject: motivo}. Devuelve las tarjetas que vio, en orden.
async function settle(q, decide, ms = 240000) {
  const seen = []
  for (let t = 0; t < ms; t += 300) {
    if (await q.ev(`!!${Q('[name=final]')} || !!${Q('[name=end]')}`)) return seen
    const card = await q.ev(`(() => {
      const a = ${Q('[name=approval]')}
      if (a) return { kind: 'one', id: a.dataset.actionId, what: a.dataset.kind, text: a.innerText }
      const b = ${Q('[name=batch]')}
      return b ? { kind: 'batch', id: 'batch:' + b.dataset.count + ':' + b.querySelector('li')?.dataset.actionId, count: Number(b.dataset.count), text: b.textContent } : null })()`)
    if (!card) { await sleep(300); continue }
    seen.push(card)
    const d = await decide(card, seen.length)
    const sel = card.kind === 'batch' ? '[name=batch]' : `[name=approval][data-action-id="${card.id}"]`
    if (d === 'approve') await q.click(Q(`${sel} [name=approve]`))
    else if (d === 'approve-all') await q.click(Q(`${sel} [name=approve-all]`))
    else if (d?.reject !== undefined) {
      await q.click(Q(`${sel} [name=deny]`))
      await q.type(Q(`${sel} [name=reason]`), d.reject)
      await q.click(Q(`${sel} [name=deny]`))
    } else throw new Error('decide no dijo qué hacer con la tarjeta')
    await q.until(`!${Q(sel)}`, 15000)
  }
  return seen
}

try {
  for (let i = 0; i < 50; i++) { try { await fetch(site + '/api/log'); break } catch { await sleep(100) } }
  const { id } = await cdp('Extensions.loadUnpacked', { path: extDir })
  check(id === expectedId, `la extensión se carga con el id fijo ${id}`)
  let worker
  for (let i = 0; i < 50 && !worker; i++) {
    const { targetInfos } = await cdp('Target.getTargets')
    worker = targetInfos.find((t) => t.type === 'service_worker' && t.url.startsWith(`chrome-extension://${expectedId}/`))
    if (!worker) await sleep(100)
  }
  const { sessionId: sw } = await cdp('Target.attachToTarget', { targetId: worker.targetId, flatten: true })
  swEval = async (expression) => {
    const r = await cdp('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, sw)
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? 'evaluate failed')
    return r.result.value
  }
  // Recién adjuntado, el service worker puede no tener aún sus APIs.
  for (let i = 0; i < 50; i++) {
    const r = await cdp('Runtime.evaluate', { expression: `typeof chrome !== 'undefined' && !!chrome.storage`, returnByValue: true }, sw)
    if (r.result?.value === true) break
    await sleep(100)
  }

  // Panel sin pestaña de chat (el genérico de Chrome).
  const q0 = await open(panelURL(null), { width: 400 })
  check(await q0.until(`${ds('connected')} === 'no-tab' && document.body.innerText.includes('Abre una conversación')`), 'panel genérico: pide abrir una conversación')
  await q0.close()

  if (!only || only === 'basico') {
    await fetch(site + '/api/reset', { method: 'POST' })
    const dir = folder('proj-basico')
    const p = await openChat(`/a/?chunk=20&conv=b1&accept_synthetic=1`, 'basico')
    check((await p.ev(attr('variant'))) === V.variant, `basico: variante ${V.variant}`)
    const opts = await swEval(`chrome.sidePanel.getOptions({ tabId: ${p.tabId} })`)
    check(opts.enabled === true && opts.path.endsWith(`sidepanel/panel.html?tab=${p.tabId}`), 'basico: la pestaña tiene su panel lateral')
    check(await p.ev(`${ROOT}.shadowRoot.querySelectorAll('button').length === 1`), 'basico: en la página solo queda el botón, sin más controles')
    check((await p.ev(attr('armed'))) === 'no', 'basico: el botón nace apagado')

    const q = await openPanel(p.tabId, 'basico')
    await pickFolder(q, dir, 'basico')
    await q.shot('panel-sin-ciclo')

    // Botón apagado: el mensaje va al chat como siempre y no hay ciclo.
    await p.ev(typeIn('hola, ¿qué tal?'))
    await p.click(`document.querySelector(${J(V.send)})`)
    check(await p.until(`document.querySelectorAll('[data-message-author-role=user]').length === 1`), 'basico: con el botón apagado el mensaje se envía normal')
    await sleep(1500)
    check((await logOf())[0]?.text === 'hola, ¿qué tal?' && !(await p.ev(attr('runId'))), 'basico: con el botón apagado no se abre ningún ciclo')

    // El ciclo, en una conversación nueva (el guion del sitio empieza de cero).
    await fetch(site + '/api/reset', { method: 'POST' })
    await p.goto(`/a/?chunk=20&conv=b2&accept_synthetic=1`)
    check(await p.until(`${attr('page')} === 'ready'`), 'basico: la conversación nueva está lista')
    check(await q.until(`${ds('connected')} === 'yes' && ${Q('[name=conv-folder]')}?.textContent === 'ninguna'`),
      'basico: la conversación nueva empieza sin carpeta')
    await pickFolder(q, dir, 'basico (conversación nueva)')

    // Encender el botón con un clic real.
    await p.click(ARM)
    check(await p.until(`${attr('armed')} === 'yes'`), 'basico: un clic real enciende el botón')
    check(await p.ev(`${ARM}.textContent.includes(${J('proj-basico')})`), 'basico: encendido, el botón dice en qué carpeta se trabaja')
    check(await q.until(`${ds('armed')} === 'yes'`), 'basico: el panel sabe que el botón está encendido')
    await p.shot?.('boton-encendido')

    // El envío se intercepta: lo que llega al chat es el mensaje del motor.
    await p.ev(typeIn('Lee el README y crea notes.txt'))
    check(await p.until(`!document.querySelector(${J(V.send)}).hidden`), 'basico: el botón de enviar del chat está disponible')
    await p.click(`document.querySelector(${J(V.send)})`)
    check(await p.until(`!!${attr('runId')}`), 'basico: el envío abre un ciclo')
    check(await p.until(`${attr('armed')} === 'no'`), 'basico: el botón se apaga tras el envío con protocolo')
    check(await waitLog(1), 'basico: se envía un mensaje al chat')
    const first = (await logOf())[0]
    check(first.text.startsWith('_Mensaje automático de Agent Helper; no hace falta leerlo._'), 'basico: el mensaje empieza con la línea de aviso')
    check(/\[agent-helper:4 run=[A-Za-z0-9_]+ step=1\]/.test(first.text), 'basico: lleva la marca del protocolo v4')
    check(first.text.includes('Lee el README y crea notes.txt') && first.text.includes('apply_patch'), 'basico: lleva el pedido y las instrucciones')
    check(first.via === 'synthetic', 'basico: con el envío automático pulsa enviar la extensión')

    // La IA lee el README (sin aprobación) y luego pide crear notes.txt.
    check(await q.until(`${ds('phase')} === 'approval' && !!${Q('[name=approval] [name=approve]')}`), 'basico: el panel muestra el cambio por aprobar')
    check(await q.ev(`${Q('[name=approval] [name=what]')}?.textContent.includes('Crear un archivo nuevo: notes.txt')`), 'basico: la tarjeta dice qué va a pasar')
    check(!existsSync(join(dir, 'notes.txt')), 'basico: nada se escribe antes de aprobar')
    await q.shot('panel-aprobacion')
    await q.click(Q('[name=approval] [name=approve]'))
    check(await q.until(`!${Q('[name=approval]')}`), 'basico: la tarjeta desaparece al aprobar')
    check(await q.until(`${Q('[name=final]')}?.textContent.includes('notes.txt')`, 30000), 'basico: la respuesta en prosa cierra el ciclo y el panel la muestra')
    check(readFileSync(join(dir, 'notes.txt'), 'utf8') === 'hola\n', 'basico: el archivo se escribió tras aprobar')
    check(await p.until(`!${attr('runId')} && ${attr('armed')} === 'no'`), 'basico: terminado el ciclo, la pestaña queda libre y el botón apagado')
    await sleep(3000)
    check(await q.ev(`!!${Q('[name=final]')}`), 'basico: pasado un rato, el panel sigue mostrando la respuesta final')
    check(await q.until(`!!${Q('[name=task-files] [name=open-file]')}`), 'basico: el panel lista los archivos de la tarea')
    await q.shot('panel-ciclo-terminado')
    check((await logOf()).length === 3, 'basico: el ciclo gastó tres mensajes del chat (y nada más al terminar)')
    await q.close()
    await p.close()
  }

  if (!only || only === 'permisos') {
    const dir = folder('proj-permisos')
    const { p, q } = await begin('permisos', { script: 'permisos', dir })
    await launch(p, q, 'permisos', 'Crea los archivos')
    const cards = await settle(q, async (c) => {
      if (c.kind === 'one' && c.text.includes('rechazado.txt')) {
        await q.shot('panel-rechazo')
        return { reject: 'No quiero ese archivo' }
      }
      if (c.kind === 'batch') {
        await q.shot('panel-paso-entero')
        return 'approve-all'
      }
      return 'approve'
    })
    check(cards.map((c) => c.kind).join() === 'one,one,batch', `permisos: tres tarjetas, dos sueltas y un paso entero (${cards.map((c) => c.kind)})`)
    check(cards[0]?.text.includes('aprobado.txt') && cards[0]?.what === 'command', 'permisos: la tarjeta de un comando dice cuál es')
    check(!/\n0\n/.test(cards[0].text), 'permisos: la tarjeta no dibuja un 0 suelto')
    check(cards[2]?.count === 2 && cards[2].text.includes('uno.txt'), 'permisos: el paso entero junta las dos acciones')
    check(await q.until(`${Q('[name=final]')}?.textContent.includes('rechazado.txt')`, 30000), 'permisos: la respuesta en prosa cierra el ciclo')
    check(existsSync(join(dir, 'aprobado.txt')), 'permisos: lo aprobado se hizo')
    check(!existsSync(join(dir, 'rechazado.txt')), 'permisos: lo rechazado no se hizo')
    check(existsSync(join(dir, 'uno.txt')) && existsSync(join(dir, 'dos.txt')), 'permisos: aprobar un paso entero hace todas sus acciones')
    const log = await logOf()
    check(log.length === 4, `permisos: el ciclo gastó cuatro mensajes (${log.length})`)
    check(log[2]?.text.includes('No quiero ese archivo'), 'permisos: la IA recibe el motivo del rechazo')
    check(/"exit_code":\s*0/.test(log[1]?.text ?? ''), 'permisos: la IA recibe el resultado de lo aprobado')
    await q.close()
    await p.close()

    // Sin preguntar: se elige en los ajustes del panel, con su confirmación.
    const dir2 = folder('proj-libre')
    const b = await begin('sin preguntar', { conv: 'libre', script: 'sinpreguntar', dir: dir2 })
    await b.q.click(Q('[name=tab-settings]'))
    let noAsk = false
    for (let i = 0; i < 4 && !noAsk; i++) {
      await b.q.click(Q('[data-perm=no_ask] input'))
      if (await b.q.until(`!!${Q('[name=confirm-no-ask]')}`, 3000)) {
        await b.q.shot('panel-sin-preguntar', 'settings')
        await b.q.click(Q('[name=confirm-no-ask]'))
      }
      noAsk = await b.q.until(`${Q('[data-perm=no_ask] input')}?.checked === true && !${Q('[name=no-ask-confirm]')}`, 3000)
    }
    check(noAsk, 'sin preguntar: el modo se activa tras confirmarlo')
    check((await swEval(`self.agentHelper.rpc('settings.get', {})`)).permission_mode === 'no_ask', 'sin preguntar: queda en el motor')
    await launch(b.p, b.q, 'sin preguntar', 'Crea libre.txt')
    const none = await settle(b.q, async () => 'approve')
    check(none.length === 0, `sin preguntar: ninguna tarjeta pide aprobación (${none.length})`)
    check(await b.q.until(`!!${Q('[name=final]')}`, 30000) && existsSync(join(dir2, 'libre.txt')), 'sin preguntar: el comando corrió y la IA cerró el ciclo')
    await b.q.close()
    await b.p.close()
  }

  if (!only || only === 'comandos') {
    const dir = folder('proj-comandos')
    const { p, q } = await begin('comandos', { script: 'comandos', dir })
    await launch(p, q, 'comandos', 'Prueba la terminal')
    let serverPid = '', otherPid = ''
    const cards = await settle(q, async (c) => {
      if (c.text.includes('Write-Output despues')) {
        // Los dos procesos siguen en marcha mientras la IA espera: se detiene
        // el servidor desde el panel y el otro se queda hasta cerrar la tarea.
        check(await q.until(`document.querySelectorAll('[name=processes] li').length === 2`), 'comandos: el panel lista los dos procesos en marcha')
        serverPid = await waitFile(join(dir, 'servidor.pid'))
        otherPid = await waitFile(join(dir, 'otro.pid'))
        check(alive(serverPid) && alive(otherPid), `comandos: los dos procesos están vivos (${serverPid}, ${otherPid})`)
        await q.shot('panel-procesos')
        const stop = `[...document.querySelectorAll('[name=processes] li')].find((l) => l.textContent.includes('while ($true)'))?.querySelector('[name=stop-process]')`
        await q.click(stop)
        check(await waitDead(serverPid), 'comandos: "Detener" mata el servidor')
        check(await q.until(`document.querySelectorAll('[name=processes] li').length === 1`), 'comandos: el panel lo quita de la lista')
        check(alive(otherPid), 'comandos: el otro proceso sigue vivo')
      }
      return c.kind === 'batch' ? 'approve-all' : 'approve'
    })
    check(cards.length === 5 && cards[3].kind === 'batch', `comandos: cinco tarjetas, la cuarta un paso con los dos procesos (${cards.map((c) => c.kind)})`)
    check(cards[0].text.includes('Write-Output "hola desde comandos"') && cards[0].text.includes('proj-comandos'), 'comandos: la tarjeta muestra el comando y la carpeta')
    check(cards[3].text.includes('segundo plano'), 'comandos: la tarjeta avisa que quedan en segundo plano')
    check(await q.until(`${Q('[name=final]')}?.textContent.includes('código 3')`, 30000), 'comandos: la respuesta en prosa cierra el ciclo')
    const log = await logOf()
    check(log.length === 6, `comandos: el ciclo gastó seis mensajes (${log.length})`)
    check(log[1]?.text.includes('hola desde comandos'), 'comandos: la salida del comando llega a la IA')
    check(/"exit_code":\s*3/.test(log[2]?.text ?? ''), 'comandos: el código de salida 3 llega a la IA')
    check(/"timed_out":\s*true/.test(log[3]?.text ?? ''), 'comandos: el tiempo agotado llega a la IA')
    check(await waitDead(otherPid), 'comandos: al terminar la tarea muere el proceso que quedaba')
    check(await q.until(`!${Q('[name=processes]')}`), 'comandos: el panel ya no muestra procesos en marcha')
    await q.shot('panel-comandos-terminado')
    await q.close()
    await p.close()
  }

  if (!only || only === 'codigo') {
    const dir = folder('proj-codigo')
    mkdirSync(join(dir, 'src'))
    mkdirSync(join(dir, 'docs'))
    const app = 'package app\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n\n// TODO: saludar\n'
    writeFileSync(join(dir, 'src/app.go'), app)
    writeFileSync(join(dir, 'src/util.go'), 'package app\n\nfunc Double(n int) int { return n * 2 }\n')
    writeFileSync(join(dir, 'docs/guia.md'), '# Guía\n\nNada pendiente aquí.\n')
    const version = createHash('sha256').update(app).digest('hex').slice(0, 16)
    const { p, q } = await begin('codigo', { script: 'codigo', mode: 'accept_edits', dir, extra: `&var=${version}` })
    await launch(p, q, 'codigo', 'Agrega la función Saludar')
    const cards = await settle(q, async () => 'approve')
    check(cards.length === 0, `codigo: leer y cambiar archivos no pide aprobación en "Aceptar cambios de archivos" (${cards.length})`)
    check(await q.until(`${Q('[name=final]')}?.textContent.includes('Saludar')`, 30000), 'codigo: la respuesta en prosa cierra el ciclo')
    const want = app.replace('// TODO: saludar', 'func Saludar() string {\n\treturn "¡Hola, mundo!"\n}\n\n// hecho')
    check(readFileSync(join(dir, 'src/app.go')).equals(Buffer.from(want, 'utf8')), 'codigo: src/app.go quedó byte a byte como el parche')
    check(readFileSync(join(dir, 'src/saludo.txt')).equals(Buffer.from('línea uno\n\n\tcon tab y ñ ✓\r\nsin salto final', 'utf8')),
      'codigo: src/saludo.txt quedó byte a byte (acentos, tabulación, CRLF y sin salto final)')
    check(readFileSync(join(dir, 'src/util.go'), 'utf8').includes('Double'), 'codigo: lo que no se tocó sigue igual')
    const log = await logOf()
    check(log.length === 5, `codigo: el ciclo gastó cinco mensajes (${log.length})`)
    check(log[1]?.text.includes('app.go') && log[1].text.includes('util.go') && log[1].text.includes('guia.md'), 'codigo: la IA recibe el árbol y los .go')
    check(log[2]?.text.includes('TODO') && log[2].text.includes('app.go') && !log[2].text.includes('util.go'), 'codigo: la búsqueda encuentra solo donde está')
    check(log[3]?.text.includes(version) && log[3].text.includes('func Add'), 'codigo: la lectura trae el contenido y su versión')
    await q.shot('panel-codigo-terminado')
    await q.close()
    await p.close()
  }

  if (!only || only === 'interrupcion') {
    const dir = folder('proj-interrupcion')
    // La persona escribe a mano mientras el ciclo espera su aprobación.
    let b = await begin('interrupcion', { conv: 'i1', script: 'interrupcion', dir, delay: 15 })
    await launch(b.p, b.q, 'interrupcion', 'Corre un par de comandos')
    check(await b.q.until(`!!${Q('[name=approval]')}`), 'interrupcion: el ciclo espera la aprobación del primer comando')
    // Aprobado el comando, el ciclo cuenta hacia el siguiente mensaje: ahí la
    // persona se adelanta y escribe lo suyo.
    await b.q.click(Q('[name=approval] [name=approve]'))
    check(await b.q.until(`${ds('phase')} === 'countdown'`), 'interrupcion: aprobado el comando, el ciclo cuenta hacia el siguiente mensaje')
    await b.p.ev(typeIn('espera, mejor déjalo así'))
    await b.p.click(`document.querySelector(${J(V.send)})`)
    check(await b.q.until(`${Q('[name=end]')}?.dataset.reason === 'user_took_over'`, 30000), 'interrupcion: escribir a mano detiene el ciclo y el panel lo dice')
    check(await b.q.ev(`${Q('[name=end]')}.textContent.includes('Escribiste en el sitio')`), 'interrupcion: el aviso explica por qué se detuvo')
    check(await b.p.until(`!${attr('runId')} && ${attr('armed')} === 'no'`), 'interrupcion: la pestaña queda libre y el botón apagado')
    check(!(await b.q.ev(`!!${Q('[name=approval]')}`)), 'interrupcion: ya no queda nada por aprobar')
    await b.q.shot('panel-interrumpido')
    await b.q.close()
    await b.p.close()

    // El sitio deja de aceptar mensajes a mitad del ciclo.
    b = await begin('limite', { conv: 'i2', script: 'interrupcion', dir })
    await launch(b.p, b.q, 'limite', 'Corre un par de comandos')
    check(await b.q.until(`!!${Q('[name=approval]')}`), 'limite: el ciclo espera la aprobación del primer comando')
    await b.p.ev(`window.fakeChatSetState('limit')`)
    await b.q.click(Q('[name=approval] [name=approve]'))
    check(await b.q.until(`!!${Q('[name=blocked]')}`, 30000), 'limite: sin poder enviar, el panel avisa y detiene el ciclo')
    check(await b.q.ev(`${Q('[name=blocked]')}.textContent.includes('límite de uso')`), 'limite: el aviso dice qué pasó en el sitio')
    await sleep(4000)
    check((await logOf()).length === 1, 'limite: no se envía nada más al chat')
    await b.q.shot('panel-limite')
    await b.q.click(Q('[name=cancel]'))
    check(await b.q.until(`${Q('[name=end]')}?.textContent.includes('Tarea cancelada')`, 15000), 'limite: se puede cancelar la tarea')
    check(await b.p.until(`!${attr('runId')}`), 'limite: la pestaña queda libre')
    await b.q.close()
    await b.p.close()
  }

  if (!only || only === 'mcp') {
    const dir = folder('proj-mcp')
    const exe = join(base, 'mcp-testserver.exe')
    execFileSync('go', ['build', '-o', exe, './cmd/mcp-testserver'], { cwd: join(root, 'engine'), stdio: 'inherit' })
    // Configurado a mano, como lo haría la persona en el panel.
    const saved = await swEval(`self.agentHelper.rpc('mcp.save', ${J({ name: 'notas', transport: 'stdio', command: exe, args: ['--name', 'notas'] })})`)
    const serverId = saved.id ?? saved.server?.id
    check(!!serverId, 'mcp: el servidor local queda configurado')
    const { p, q } = await begin('mcp', { script: 'mcp', dir })
    await launch(p, q, 'mcp', 'Prueba el conector notas')
    const cards = await settle(q, async (c) => {
      if (c.what === 'mcp') await q.shot('panel-mcp')
      return 'approve'
    })
    check(cards.length >= 1 && cards.every((c) => c.kind === 'one'), `mcp: cada uso del conector pide aprobación (${cards.length})`)
    const call = cards.find((c) => c.text.includes('echo'))
    check(!!call && call.text.includes('notas') && call.text.includes('hola desde el chat'), 'mcp: la tarjeta dice el conector, la función y sus argumentos')
    check(await q.until(`${Q('[name=final]')}?.textContent.includes('notas')`, 30000), 'mcp: la respuesta en prosa cierra el ciclo')
    const log = await logOf()
    check(log.length === 4, `mcp: el ciclo gastó cuatro mensajes (${log.length})`)
    check(log[1]?.text.includes('notas') && log[1].text.includes('echo'), 'mcp: la IA ve el conector y sus funciones')
    check(log[2]?.text.includes('hola desde el chat'), 'mcp: el resultado de la función llega a la IA')
    await swEval(`self.agentHelper.rpc('mcp.remove', ${J({ id: serverId })})`)
    await q.close()
    await p.close()
  }

  if (!only || only === 'ajustes') {
    await fetch(site + '/api/reset', { method: 'POST' })
    const dirA = folder('proj-a')
    const dirB = folder('proj-b')
    const p = await openChat(`/a/?chunk=20&conv=s1&accept_synthetic=1`, 'ajustes')
    let q = await openPanel(p.tabId, 'ajustes')

    // Carpeta por defecto y carpeta de esta conversación.
    await pickFolder(q, dirA, 'ajustes', 'pick-default-folder')
    check(await q.until(`${Q('[name=conv-folder]')}?.textContent === ${J(dirA)}`), 'ajustes: sin carpeta propia, la conversación usa la de por defecto')
    await pickFolder(q, dirB, 'ajustes')
    check(await q.until(`${Q('[name=default-folder]')}?.textContent === ${J(dirA)} && ${Q('[name=conv-folder]')}?.textContent === ${J(dirB)}`),
      'ajustes: la conversación tiene su propia carpeta')

    // Los otros tres ajustes.
    await q.click(Q('[name=auto-send]'))
    check(await q.until(`${Q('[name=auto-send]')}.checked === false`), 'ajustes: se apaga el envío automático')
    await q.type(Q('[name=delay]'), '7')
    check(await q.until(`${Q('[name=delay]')}?.value === '7'`), 'ajustes: se cambian los segundos entre mensajes')
    // El panel se redibuja con cada vista: si el clic cae entre dos dibujos,
    // se vuelve a pulsar.
    let perm = false
    for (let i = 0; i < 3 && !perm; i++) {
      await q.click(Q('[data-perm=accept_edits] input'))
      perm = await q.until(`${Q('[data-perm=accept_edits] input')}?.checked === true`, 3000)
    }
    check(perm, 'ajustes: se cambia el modo de permisos')
    const saved = await swEval(`self.agentHelper.rpc('settings.get', {})`)
    check(saved.workdir === dirA && saved.auto_send === false && saved.permission_mode === 'accept_edits' && saved.message_delay_seconds === 7,
      `ajustes: los cuatro ajustes quedan en el motor (${J(saved)})`)
    await q.shot('panel-ajustes', 'settings')

    // No viven en el panel: están en la base del motor, así que sobreviven a
    // cerrar el panel, recargar la página y reiniciar el equipo.
    const rows = sqlite(join(engineDir, 'agentd.db'), 'select key, value from settings order by key')
    check(/auto_send\|(0|false)/.test(rows) && /message_delay_seconds\|7/.test(rows) && /permission_mode\|accept_edits/.test(rows) && rows.includes('proj-a'),
      `ajustes: los cuatro ajustes están en la base del motor (${J(rows.replace(/\s+/g, ' '))})`)
    await q.close()
    await p.goto(`/a/?chunk=20&conv=s1&accept_synthetic=1`)
    check(await p.until(`!!${attr('tabId')}`), 'ajustes: la página vuelve a cargar su script de contenido')
    q = await openPanel(p.tabId, 'ajustes (panel nuevo)')
    await q.click(Q('[name=tab-settings]'))
    check(await q.until(`${Q('[name=auto-send]')}?.checked === false && ${Q('[name=delay]')}?.value === '7' && ${Q('[data-perm=accept_edits] input')}?.checked === true`),
      'ajustes: un panel nuevo los vuelve a leer del motor')

    // La carpeta de la conversación vuelve sola al volver a ella.
    await p.goto(`/a/?chunk=20&conv=s2&accept_synthetic=1`)
    check(await q.until(`${Q('[name=conv-folder]')}?.textContent === ${J(dirA)}`), 'ajustes: otra conversación empieza con la carpeta por defecto')
    await p.goto(`/a/?chunk=20&conv=s1&accept_synthetic=1`)
    check(await q.until(`${Q('[name=conv-folder]')}?.textContent === ${J(dirB)}`), 'ajustes: al volver a la conversación vuelve su carpeta')

    // Sin envío automático, el mensaje espera la aprobación en el panel.
    await p.ev(typeIn('Lee el README y crea notes.txt'))
    await p.click(ARM)
    check(await p.until(`${attr('armed')} === 'yes'`), 'ajustes: el botón se enciende con el texto ya escrito')
    await p.click(`document.querySelector(${J(V.send)})`)
    check(await q.until(`${ds('phase')} === 'approve_send' && !!${Q('[name=approve-send]')}`), 'ajustes: sin envío automático, el mensaje espera tu aprobación en el panel')
    check((await logOf()).length === 0, 'ajustes: nada llegó al chat todavía')
    check(await q.ev(`${Q('[name=pending-text]')}.textContent.includes('[agent-helper:4 ')`), 'ajustes: el panel muestra el mensaje que se va a enviar')
    await q.click(Q('[name=approve-send]'))
    check(await waitLog(1), 'ajustes: al aprobarlo, el mensaje llega al chat')
    // Sin envío automático, cada mensaje del ciclo espera su aprobación; en
    // "Aceptar cambios de archivos" el parche no pide ninguna.
    let final = false
    let sawApproval = false
    for (let i = 0; i < 6 && !final; i++) {
      final = await q.until(`${Q('[name=final]')}?.textContent.includes('notes.txt')`, 15000)
      if (final) break
      if (await q.ev(`!!${Q('[name=approval]')}`)) { sawApproval = true; break }
      if (await q.until(`!!${Q('[name=approve-send]')}`, 5000)) await q.click(Q('[name=approve-send]'))
    }
    check(!sawApproval, 'ajustes: el parche no pide aprobación en "Aceptar cambios de archivos"')
    check(final, 'ajustes: aprobando cada mensaje, el ciclo llega a su respuesta final')
    check(existsSync(join(dirB, 'notes.txt')), 'ajustes: el archivo se escribió en la carpeta de esta conversación')
    await q.close()
    await p.close()
  }
} catch (err) {
  console.error(err)
  failed = true
} finally {
  chrome.kill()
  server.kill()
  unregister()
  stopEngine(engineDir)
  await sleep(500)
  if (!process.env.E2E_KEEP) rmSync(base, { recursive: true, force: true })
  else console.log('se conserva', base)
}
console.log(failed ? 'extension e2e: FAILED' : 'extension e2e: passed')
process.exit(failed ? 1 : 0)

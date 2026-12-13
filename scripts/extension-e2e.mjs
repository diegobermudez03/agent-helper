// Prueba de punta a punta de la extensión Agent Helper (ADR-0053, TASK-092)
// en Chrome real headless, contra el sitio que imita un chat, sin tocar el
// perfil, el motor ni la base del usuario:
//
//   node scripts/extension-e2e.mjs
//   E2E_ONLY=basico node scripts/extension-e2e.mjs    # solo el ciclo completo
//   E2E_ONLY=ajustes node scripts/extension-e2e.mjs   # solo los cuatro ajustes y la carpeta
//   E2E_SHOTS=<carpeta> node scripts/extension-e2e.mjs  # además guarda capturas del panel
//   E2E_CONSOLE=1 node scripts/extension-e2e.mjs      # imprime la consola de las pestañas
//
// Los escenarios que faltan del reenfoque (permisos, comandos, código,
// interrupción y MCP) son de TASK-093.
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
// 5. ajustes: los cuatro ajustes del motor (carpeta, envío automático,
//    permisos y segundos entre mensajes) cambian el comportamiento y viven en
//    la base del motor, así que un panel nuevo los vuelve a leer; la carpeta
//    elegida en una conversación vuelve sola al volver a ella.
import { spawn } from 'node:child_process'
import { mkdirSync, rmSync, writeFileSync, existsSync, readFileSync } from 'node:fs'
import { join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  chromeBin, killStaleTestEngines, registerHost, scriptsOverlay, stopEngine, testBase, unloadJob, untilMs,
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

const overlay = scriptsOverlay()
const server = spawn('node', [join(root, 'testsite/server.mjs'), '--port', String(port), ...(overlay ? ['--scripts', overlay] : [])], { stdio: 'ignore' })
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
  const swEval = async (expression) => {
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
    check(await q.until(`!!${Q('[name=task-files] [name=open-file]')}`), 'basico: el panel lista los archivos de la tarea')
    await q.shot('panel-ciclo-terminado')
    check((await logOf()).length === 3, 'basico: el ciclo gastó tres mensajes del chat (y nada más al terminar)')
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
  await unloadJob(engineDir)
  await sleep(500)
  if (!process.env.E2E_KEEP) rmSync(base, { recursive: true, force: true })
  else console.log('se conserva', base)
}
console.log(failed ? 'extension e2e: FAILED' : 'extension e2e: passed')
process.exit(failed ? 1 : 0)

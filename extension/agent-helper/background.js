// Service worker de Agent Helper (TASK-015, ADR-0011).
//
// - Habla con el motor por el host de Native Messaging (ADR-0013): un puerto,
//   `hello` primero y luego los métodos de engine/api tal cual, uno por
//   mensaje. El host responde en orden.
// - Guarda el estado de cada pestaña (ejecución en curso, paso insertado,
//   paso entregado) en chrome.storage.session, que sobrevive a recargas de la
//   página y a que Chrome duerma el service worker.
//
// Los scripts de contenido piden:
//   {type: 'rpc', method, params}     → {result} | {error: {code, message}}
//   {type: 'tab:get'}                 → estado de su pestaña
//   {type: 'tab:set', value}          → reemplaza ese estado (null lo borra)

const HOST = 'io.github.diegobermudez03.agent_helper'
const PROTOCOL = 2
const TIMEOUT_MS = 70_000
// host.pick_folder espera a que el usuario elija en el diálogo del sistema
// (el host lo cierra a los 10 min).
const PICK_TIMEOUT_MS = 11 * 60_000

// Métodos que un script de contenido puede pedir.
const ALLOWED = new Set([
  'host.pick_folder',
  'providers.list', 'projects.list', 'projects.add', 'projects.summary', 'projects.history',
  'chats.list', 'chats.create',
  'runs.list', 'runs.start', 'runs.get', 'runs.decide', 'runs.resolve',
  'runs.cancel', 'runs.resume', 'runs.reply', 'runs.message_too_long',
])
// Se pueden repetir sin efecto si el motor se cayó a mitad (ADR-0013: el host
// no reintenta; la extensión sí, solo con estas).
const IDEMPOTENT = new Set(['providers.list', 'projects.list', 'projects.summary', 'projects.history', 'chats.list', 'runs.list', 'runs.get'])

let port = null
let ready = null // Promise del hello del puerto actual
let nextId = 0
const pending = new Map()

function rpcError(code, message) {
  const e = new Error(message)
  e.code = code
  return e
}

function post(method, params) {
  return new Promise((resolve, reject) => {
    const id = ++nextId
    const timer = setTimeout(() => {
      pending.delete(id)
      reject(rpcError('timeout', `${method}: no answer from the engine`))
    }, method === 'host.pick_folder' ? PICK_TIMEOUT_MS : TIMEOUT_MS)
    pending.set(id, { resolve, reject, timer })
    try {
      port.postMessage({ id, method, params })
    } catch (err) {
      clearTimeout(timer)
      pending.delete(id)
      reject(rpcError('engine_unavailable', String(err?.message ?? err)))
    }
  })
}

function connect() {
  port = chrome.runtime.connectNative(HOST)
  const p = port
  p.onMessage.addListener((msg) => {
    const waiter = pending.get(msg.id)
    if (!waiter) return
    pending.delete(msg.id)
    clearTimeout(waiter.timer)
    if (msg.error) waiter.reject(rpcError(msg.error.code, msg.error.message))
    else waiter.resolve(msg.result ?? {})
  })
  p.onDisconnect.addListener(() => {
    const why = chrome.runtime.lastError?.message ?? 'port closed'
    if (port === p) {
      port = null
      ready = null
    }
    for (const [id, w] of pending) {
      clearTimeout(w.timer)
      w.reject(rpcError('engine_unavailable', why))
      pending.delete(id)
    }
  })
  ready = post('hello', { protocol: PROTOCOL, client: 'agent-helper/' + chrome.runtime.getManifest().version })
  ready.catch(() => {
    if (port === p) {
      p.disconnect()
      port = null
      ready = null
    }
  })
  return ready
}

async function call(method, params) {
  if (!ready) connect()
  await ready
  return post(method, params)
}

async function rpc(method, params) {
  try {
    return await call(method, params)
  } catch (err) {
    if (err.code === 'engine_unavailable' && IDEMPOTENT.has(method)) return call(method, params)
    throw err
  }
}

const tabKey = (tabId) => `tab:${tabId}`

chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  // Solo scripts de esta extensión en una pestaña.
  if (sender.id !== chrome.runtime.id || !sender.tab) return false
  const tabId = sender.tab.id
  ;(async () => {
    switch (msg?.type) {
      case 'rpc':
        if (!ALLOWED.has(msg.method)) throw rpcError('not_allowed', `method ${msg.method} is not available to pages`)
        return { result: await rpc(msg.method, msg.params ?? {}) }
      case 'tab:get':
        return { value: (await chrome.storage.session.get(tabKey(tabId)))[tabKey(tabId)] ?? null }
      case 'tab:set':
        if (msg.value == null) await chrome.storage.session.remove(tabKey(tabId))
        else await chrome.storage.session.set({ [tabKey(tabId)]: msg.value })
        return {}
      default:
        throw rpcError('invalid', 'unknown message')
    }
  })().then(reply, (err) => reply({ error: { code: err.code ?? 'internal', message: String(err.message ?? err) } }))
  return true
})

chrome.tabs.onRemoved.addListener((tabId) => {
  chrome.storage.session.remove(tabKey(tabId))
})

// Para pruebas (scripts/extension-e2e.mjs) y depuración desde la consola.
self.agentHelper = { rpc }

// Service worker de Agent Helper (TASK-015, ADR-0011).
//
// - Habla con el motor por el host de Native Messaging (ADR-0013): un puerto,
//   `hello` primero y luego los métodos de engine/api tal cual, uno por
//   mensaje. El host responde en orden.
// - Guarda el estado de cada pestaña (ejecución en curso, paso insertado,
//   paso entregado) en chrome.storage.session, que sobrevive a recargas de la
//   página y a que Chrome duerma el service worker.
//
// - Panel lateral (TASK-020, ADR-0016): cada pestaña de un chat reconocido
//   tiene su propio panel (sidepanel/panel.html?tab=<id>), que se abre con el
//   ícono de la extensión. El resto de pestañas muestran el panel genérico.
//
// Los scripts de contenido piden:
//   {type: 'hello'}                   → {tabId}; activa el panel de su pestaña
//   {type: 'rpc', method, params}     → {result} | {error: {code, message, reason?, params?}}
//   {type: 'i18n'}                    → catálogos del idioma elegido (ADR-0048);
//                                       los scripts de contenido no los leen
//                                       de la extensión por su cuenta
//   {type: 'tab:get'}                 → estado de su pestaña
//   {type: 'tab:set', value}          → reemplaza ese estado (null lo borra)
//   {type: 'tab:open', url, value}    → abre una pestaña junto a la suya con
//                                       ese estado (seguir la tarea en otro
//                                       sitio, TASK-040) → {tabId}
// El panel lateral solo pide {type: 'rpc'}; el resto lo habla con el script
// de contenido de su pestaña por un puerto (chrome.tabs.connect).

const HOST = 'io.github.diegobermudez03.agent_helper'
const PROTOCOL = 4
const TIMEOUT_MS = 70_000
// host.pick_folder espera a que el usuario elija en el diálogo del sistema
// (el host lo cierra a los 10 min).
const PICK_TIMEOUT_MS = 11 * 60_000

// Métodos que un script de contenido puede pedir.
const ALLOWED = new Set([
  'host.pick_folder', 'host.pick_files', 'chats.check_files', 'chats.attachments', 'chats.detach',
  'providers.list', 'chats.list', 'chats.get', 'chats.create', 'chats.update', 'chats.rename',
  'chats.set_memory', 'chats.summary', 'chats.history',
  'chats.export', 'chats.export_chunk', 'chats.upload', 'chats.import',
  'chats.practice', 'chats.folder_kind',
  'settings.get', 'settings.update', 'license.status',
  'runs.list', 'runs.start', 'runs.get', 'runs.decide', 'runs.decide_all', 'runs.approve_connector', 'runs.resolve',
  'runs.cancel', 'runs.resume', 'runs.reply', 'runs.message_too_long', 'runs.new_conversation',
  'runs.undo_preview', 'runs.undo', 'runs.stop_process', 'runs.files', 'host.open_path',
  'mcp.list', 'mcp.save', 'mcp.remove', 'mcp.test', 'mcp.connect', 'mcp.disconnect', 'mcp.catalog',
  'host.info', 'support.report', 'metrics.get',
  'env.status', 'env.repair', 'permissions.rules', 'permissions.remove_rule',
])
// Configurar un servidor MCP es decidir qué programa ejecuta el motor: solo
// el panel (página de la extensión) puede hacerlo, nunca un script de
// contenido, que corre dentro de la página del proveedor (ADR-0022).
// Deshacer los cambios de una tarea (ADR-0028) también es una decisión del
// usuario en el panel: la página del proveedor no la puede pedir.
// Las versiones, el informe para soporte (TASK-041) y las métricas
// (TASK-048) también son del panel,
// y el estado y la reparación del Python incluido (TASK-031).
// Adjuntar archivos (ADR-0033) también: elegirlos, comprobarlos y quitarlos.
// Y el inicio y cierre de sesión de los conectores remotos (ADR-0036).
// Exportar e importar chats (ADR-0038): el archivo lleva todo el
// historial, así que la página del proveedor no lo puede pedir.
// Detener un proceso en segundo plano (TASK-054) es del usuario en el panel.
// Aprobar un conector que propone la IA (TASK-055, ADR-0041) es decidir qué
// programa ejecuta el motor y lleva las claves que escribe el usuario: solo
// el panel. El catálogo, también (lo muestra el panel).
// El modo de permisos por defecto (ADR-0043) es un ajuste global del usuario
// en el panel: la página del proveedor no lo puede cambiar.
// Abrir un archivo de una tarea (TASK-064) lanza un programa del usuario:
// solo el panel, tras un clic real; nunca por orden de la IA ni de la página.
// Qué hay en la carpeta de un chat (TASK-061) también: la página no lo
// necesita.
const PANEL_ONLY = new Set(['license.status', 'chats.folder_kind', 'host.open_path', 'runs.files', 'runs.approve_connector', 'mcp.catalog', 'runs.stop_process', 'chats.export', 'chats.export_chunk', 'chats.upload', 'chats.import', 'host.pick_files', 'chats.check_files', 'chats.attachments', 'chats.detach', 'settings.update', 'mcp.save', 'mcp.remove', 'mcp.test', 'mcp.connect', 'mcp.disconnect', 'runs.undo_preview', 'runs.undo', 'host.info', 'support.report', 'metrics.get', 'env.status', 'env.repair', 'permissions.rules', 'permissions.remove_rule'])
// Se pueden repetir sin efecto si el motor se cayó a mitad (ADR-0013: el host
// no reintenta; la extensión sí, solo con estas).
const IDEMPOTENT = new Set(['chats.folder_kind', 'providers.list', 'chats.list', 'chats.get', 'chats.summary', 'chats.history', 'settings.get', 'runs.list', 'runs.get', 'runs.undo_preview', 'runs.files', 'mcp.list', 'host.info', 'support.report', 'metrics.get', 'env.status'])

let port = null
importScripts('i18n.js', 'install.js')

let ready = null // Promise del hello del puerto actual
let nextId = 0
const pending = new Map()

// reason y params llegan del motor cuando el error tiene texto para la
// persona (ADR-0048): el panel lo traduce con ellos.
function rpcError(code, message, reason, params) {
  const e = new Error(message)
  e.code = code
  if (reason) e.reason = reason
  if (params) e.params = params
  return e
}

function post(method, params) {
  return new Promise((resolve, reject) => {
    const id = ++nextId
    const timer = setTimeout(() => {
      pending.delete(id)
      reject(rpcError('timeout', `${method}: no answer from the engine`))
    }, method === 'host.pick_folder' || method === 'host.pick_files' ? PICK_TIMEOUT_MS : TIMEOUT_MS)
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
  let helloAnswered = false
  p.onMessage.addListener((msg) => {
    const waiter = pending.get(msg.id)
    if (!waiter) return
    pending.delete(msg.id)
    clearTimeout(waiter.timer)
    if (msg.error) waiter.reject(rpcError(msg.error.code, msg.error.message, msg.error.reason, msg.error.params))
    else waiter.resolve(msg.result ?? {})
  })
  p.onDisconnect.addListener(() => {
    const why = chrome.runtime.lastError?.message ?? 'port closed'
    if (port === p) {
      port = null
      ready = null
    }
    // Un puerto que se cierra antes del saludo es un host que no está, no es
    // para esta extensión o no arranca (asistente de instalación, TASK-081).
    const reason = helloAnswered ? undefined : self.AHInstall.reasonFromChrome(why)
    for (const [id, w] of pending) {
      clearTimeout(w.timer)
      w.reject(rpcError('engine_unavailable', why, reason))
      pending.delete(id)
    }
  })
  ready = post('hello', { protocol: PROTOCOL, client: 'agent-helper/' + chrome.runtime.getManifest().version }).then(
    (r) => {
      helloAnswered = true
      return r
    },
    (err) => {
      // El host respondió pero no pudo lanzar el motor.
      if (err.code === 'engine_unavailable' && !err.reason) err.reason = 'engine_down'
      throw err
    })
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

// Archivos adjuntos (ADR-0033): runs.start llega desde el script de contenido,
// que corre dentro de la página del proveedor. Para que una página no pueda
// autorizar archivos por su cuenta, solo pasan rutas que el usuario eligió en
// el diálogo del sistema desde el panel (host.pick_files) en esta sesión del
// navegador. chrome.storage.session no es visible para los scripts de
// contenido.
const PICKED_KEY = 'picked-files'
const MAX_PICKED = 500

async function rememberPicked(paths) {
  const prev = (await chrome.storage.session.get(PICKED_KEY))[PICKED_KEY] ?? []
  const next = [...prev.filter((p) => !paths.includes(p)), ...paths].slice(-MAX_PICKED)
  await chrome.storage.session.set({ [PICKED_KEY]: next })
}

async function checkAttachments(params) {
  const list = params?.attachments
  if (list == null) return
  if (!Array.isArray(list)) throw rpcError('invalid', 'attachments must be a list of paths')
  const picked = new Set((await chrome.storage.session.get(PICKED_KEY))[PICKED_KEY] ?? [])
  if (!list.every((p) => typeof p === 'string' && picked.has(p))) throw rpcError('not_allowed', 'attached files must be chosen in the side panel')
}

// Sitios donde se puede abrir una pestaña para seguir una tarea (TASK-040).
const OPEN_ORIGINS = new Set(['https://chatgpt.com', 'https://gemini.google.com', 'https://chat.deepseek.com'])

const PANEL_PAGE = 'sidepanel/panel.html'
const isPanel = (sender) => !sender.tab && sender.url?.startsWith(chrome.runtime.getURL(PANEL_PAGE))

chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  // Solo scripts de esta extensión en una pestaña, o su panel lateral.
  if (sender.id !== chrome.runtime.id) return false
  const fromPanel = isPanel(sender)
  if (!sender.tab && !fromPanel) return false
  const tabId = sender.tab?.id
  ;(async () => {
    if (fromPanel && msg?.type !== 'rpc') throw rpcError('invalid', 'unknown message')
    switch (msg?.type) {
      case 'hello':
        await chrome.sidePanel.setOptions({ tabId, path: `${PANEL_PAGE}?tab=${tabId}`, enabled: true })
        return { tabId }
      case 'rpc':
        if (!ALLOWED.has(msg.method)) throw rpcError('not_allowed', `method ${msg.method} is not available to pages`)
        // La URL del remitente distingue al panel (también abierto como
        // pestaña) de un script de contenido, cuya URL es la de la página.
        if (PANEL_ONLY.has(msg.method) && !sender.url?.startsWith(chrome.runtime.getURL(PANEL_PAGE))) throw rpcError('not_allowed', `method ${msg.method} is only available to the side panel`)
        if (msg.method === 'runs.start') await checkAttachments(msg.params)
        const result = await rpc(msg.method, msg.params ?? {})
        if (msg.method === 'host.pick_files' && Array.isArray(result?.paths)) await rememberPicked(result.paths)
        return { result }
      case 'i18n':
        return await self.AHI18n.catalogs()
      case 'tab:get':
        return { value: (await chrome.storage.session.get(tabKey(tabId)))[tabKey(tabId)] ?? null }
      case 'tab:open': {
        // Solo a un chat conocido: el sitio de destino lo decide la extensión.
        const url = new URL(String(msg.url ?? ''))
        if (!OPEN_ORIGINS.has(url.origin) && !(url.protocol === 'http:' && url.hostname === '127.0.0.1')) throw rpcError('not_allowed', 'unknown chat site')
        const t = await chrome.tabs.create({ url: url.href, windowId: sender.tab.windowId, index: sender.tab.index + 1, openerTabId: tabId, active: true })
        // El estado se guarda antes de que cargue su script de contenido.
        await chrome.storage.session.set({ [tabKey(t.id)]: msg.value ?? null })
        // Su panel lateral: abrirlo pide un gesto del usuario, que aquí ya se
        // consumió; si Chrome no lo abre, el indicador de la página pide
        // abrirlo con el ícono.
        await chrome.sidePanel.setOptions({ tabId: t.id, path: `${PANEL_PAGE}?tab=${t.id}`, enabled: true }).catch(() => {})
        chrome.sidePanel.open({ tabId: t.id }).catch(() => {})
        return { tabId: t.id }
      }
      case 'tab:set':
        if (msg.value == null) await chrome.storage.session.remove(tabKey(tabId))
        else await chrome.storage.session.set({ [tabKey(tabId)]: msg.value })
        return {}
      default:
        throw rpcError('invalid', 'unknown message')
    }
  })().then(reply, (err) => reply({ error: { code: err.code ?? 'internal', message: String(err.message ?? err), reason: err.reason, params: err.params } }))
  return true
})

// El ícono de la extensión abre el panel lateral de la pestaña.
chrome.sidePanel.setPanelBehavior({ openPanelOnActionClick: true }).catch(() => {})

chrome.tabs.onRemoved.addListener((tabId) => {
  chrome.storage.session.remove(tabKey(tabId))
})

// Para pruebas (scripts/extension-e2e.mjs) y depuración desde la consola.
self.agentHelper = { rpc }

// Las extensiones hasta la 0.31.0 contaban mensajes por sitio en "usage"
// para estimar un cupo (ADR-0042 lo retira): se borra lo que quedó.
chrome.runtime.onInstalled.addListener(() => chrome.storage.local.remove('usage').catch(() => {}))

// Primer uso guiado (TASK-061): una vez por instalación. Quien actualiza una
// extensión que ya usó (aceptó el aviso de datos de un sitio) no lo vuelve a
// ver; está en Ajustes → Ayuda.
chrome.runtime.onInstalled.addListener(async ({ reason }) => {
  if (reason !== 'update') return
  const { firstRun, sendPrefs } = await chrome.storage.local.get(['firstRun', 'sendPrefs'])
  if (firstRun || !Object.values(sendPrefs ?? {}).some((p) => p?.noticeAckAt)) return
  await chrome.storage.local.set({ firstRun: { doneAt: Date.now(), how: 'update' } })
})

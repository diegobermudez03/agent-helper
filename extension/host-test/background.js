// Extensión mínima de desarrollo (TASK-012): abre el puerto nativo con el
// host de Agent Helper, saluda al motor y hace ping.
//
// - scripts/host-e2e.mjs llama a selfTest() por CDP en Chrome headless.
// - A mano: carga la carpeta como extensión desempaquetada (id fijo
//   pjblliehkdopjgodmphmpkmchkofknmd por el campo "key"), registra el host con
//   scripts/register-host.ps1 y pulsa el icono: la insignia dice OK o ERR y el
//   detalle queda en la consola del service worker.

const HOST = 'io.github.diegobermudez03.agent_helper'
const PROTOCOL = 4

function selfTest() {
  return new Promise((resolve) => {
    const port = chrome.runtime.connectNative(HOST)
    const replies = []
    let id = 0
    let done = false
    const finish = (result) => {
      if (done) return
      done = true
      port.disconnect()
      resolve(result)
    }
    const send = (method, params) => port.postMessage({ id: ++id, method, params })
    port.onMessage.addListener((msg) => {
      replies.push(msg)
      if (msg.error) return finish({ ok: false, replies })
      if (msg.id === 1) return send('ping')
      finish({ ok: true, replies })
    })
    port.onDisconnect.addListener(() => {
      finish({ ok: false, replies, disconnected: chrome.runtime.lastError?.message ?? 'port closed' })
    })
    send('hello', { protocol: PROTOCOL, client: 'host-test/' + chrome.runtime.getManifest().version })
  })
}

self.selfTest = selfTest

chrome.action.onClicked.addListener(async () => {
  const result = await selfTest()
  console.log('agent-helper host test', JSON.stringify(result))
  await chrome.action.setBadgeText({ text: result.ok ? 'OK' : 'ERR' })
})

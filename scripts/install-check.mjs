#!/usr/bin/env node
// Prueba de la lógica del asistente de instalación (TASK-081): qué caso
// corresponde a cada señal y qué enlace da cada plataforma. Sin Chrome.
// Uso: node scripts/install-check.mjs
import { readFileSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import assert from 'node:assert/strict'

globalThis.self = globalThis
new Function(readFileSync(join(dirname(fileURLToPath(import.meta.url)), '../extension/agent-helper/install.js'), 'utf8'))()
const A = self.AHInstall
const win = { os: 'win', arch: 'x86-64' }
const macArm = { os: 'mac', arch: 'arm64' }
const err = (reason, code = 'engine_unavailable') => ({ error: { code, reason }, platform: win })

// Mensajes reales de Chrome → motivo.
assert.equal(A.reasonFromChrome('Specified native messaging host not found.'), 'host_not_found')
assert.equal(A.reasonFromChrome('Access to the specified native messaging host is forbidden.'), 'host_forbidden')
assert.equal(A.reasonFromChrome('Native host has exited.'), 'host_exited')
assert.equal(A.reasonFromChrome('Error when communicating with the native messaging host.'), 'host_exited')

// Cada señal → su caso.
assert.equal(A.classify(err('host_not_found')), 'not_installed')
assert.equal(A.classify(err('host_forbidden')), 'forbidden')
assert.equal(A.classify(err('host_exited')), 'host_exited')
assert.equal(A.classify(err('engine_down')), 'engine_down')
assert.equal(A.classify(err(undefined, 'protocol_mismatch')), 'incompatible')
assert.equal(A.classify(err(undefined, 'timeout')), '', 'un fallo sin motivo conocido no abre el asistente')
assert.equal(A.classify({ error: null, info: { engine: '0.0.9-dev+abc' }, platform: win }), 'update_required')
assert.equal(A.classify({ error: null, info: { engine: '0.1.0-dev+abc.20261209' }, platform: win }), '')
assert.equal(A.classify({ error: null, info: { engine: '0.1.0' }, platform: win }), '')
assert.equal(A.classify({ error: null, info: null, platform: win }), '')

// Sistema o arquitectura sin artefacto: solo cuando hay fallo.
assert.equal(A.classify({ error: { reason: 'host_not_found' }, platform: { os: 'linux', arch: 'x86-64' } }), 'unsupported_os')
assert.equal(A.classify({ error: { reason: 'host_not_found' }, platform: { os: 'cros', arch: 'arm64' } }), 'unsupported_os')
assert.equal(A.classify({ error: { reason: 'host_not_found' }, platform: { os: 'win', arch: 'arm64' } }), 'unsupported_arch')
assert.equal(A.classify({ error: { reason: 'host_not_found' }, platform: { os: 'win', arch: 'x86-32' } }), 'unsupported_arch')
assert.equal(A.classify({ error: null, info: { engine: '0.1.0' }, platform: { os: 'linux', arch: 'x86-64' } }), '', 'con motor que responde, el sistema da igual')

// Enlaces por plataforma: la versión recomendada y el nombre del artefacto.
for (const [p, file, system] of [[win, 'agent-helper-windows-amd64-setup.exe', 'windows'], [macArm, 'agent-helper-darwin-arm64.pkg', 'mac'], [{ os: 'mac', arch: 'x86-64' }, 'agent-helper-darwin-amd64.pkg', 'mac']]) {
  const a = A.artifactFor(p)
  assert.equal(a.system, system)
  assert.equal(a.url, `${A.RELEASES}/download/v${A.RECOMMENDED_ENGINE}/${file}`)
  assert.ok(a.url.startsWith('https://github.com/'), 'solo GitHub Releases')
}
assert.equal(A.artifactFor({ os: 'linux', arch: 'x86-64' }), null)
assert.equal(A.artifactFor(null), null)

// La mínima nunca supera la recomendada.
assert.ok(A.cmpVersion(A.MIN_ENGINE, A.RECOMMENDED_ENGINE) <= 0)
assert.equal(A.cmpVersion('0.10.0', '0.9.9'), 1)
console.log('install-check: ok')

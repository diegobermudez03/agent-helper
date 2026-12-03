#!/usr/bin/env node
// Genera engine/internal/pyenv/requirements.txt desde requirements.in (TASK-031,
// ADR-0031): cada paquete fijado con los hashes sha256 de sus wheels para
// Python 3.13 en macOS (arm64, x86_64) y Windows (x64, arm64), sacados de
// PyPI. Comprueba que cada dependencia esté en la lista con una versión que
// cumpla, y que cada paquete tenga wheel para las cuatro plataformas (el
// motor instala con --only-binary: en el equipo del usuario no hay
// compiladores). Imprime el tamaño aproximado de la descarga por plataforma.
//
//   node scripts/pyenv-lock.mjs [--check]
//
// Con --check no escribe: falla si requirements.txt no está al día.
import { readFileSync, writeFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const DIR = join(dirname(fileURLToPath(import.meta.url)), '..', 'engine', 'internal', 'pyenv')
const PY = [3, 13]
const PLATFORMS = {
  'macOS arm64': (p) => /^macosx_\d+_\d+_(arm64|universal2)$/.test(p),
  'macOS x86_64': (p) => /^macosx_\d+_\d+_(x86_64|universal2|intel)$/.test(p),
  'Windows x64': (p) => p === 'win_amd64',
  'Windows arm64': (p) => p === 'win_arm64',
}
const ENVS = [
  { sys_platform: 'darwin', platform_system: 'Darwin', os_name: 'posix' },
  { sys_platform: 'win32', platform_system: 'Windows', os_name: 'nt' },
]

const check = process.argv.includes('--check')
const pins = new Map()
for (const raw of readFileSync(join(DIR, 'requirements.in'), 'utf8').split('\n')) {
  const line = raw.replace(/#.*/, '').trim()
  if (!line) continue
  const m = line.match(/^([A-Za-z0-9._-]+)==([A-Za-z0-9.]+)$/)
  if (!m) throw new Error(`requirements.in: expected name==version: ${line}`)
  pins.set(norm(m[1]), { name: m[1], version: m[2] })
}

function norm(n) {
  return n.toLowerCase().replace(/[-_.]+/g, '-')
}

function vparts(v) {
  return v.split('.').map((x) => parseInt(x, 10) || 0)
}

function vcmp(a, b) {
  const [x, y] = [vparts(a), vparts(b)]
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const d = (x[i] ?? 0) - (y[i] ?? 0)
    if (d) return Math.sign(d)
  }
  return 0
}

function satisfies(version, spec) {
  for (const part of spec.split(',').map((s) => s.trim()).filter(Boolean)) {
    const m = part.match(/^(~=|==|!=|>=|<=|>|<)\s*([0-9A-Za-z.*]+)$/)
    if (!m) throw new Error(`unsupported version specifier: ${part}`)
    const [, op, v] = m
    if (v.includes('*')) {
      const prefix = v.replace(/\.\*$/, '')
      const match = version === prefix || version.startsWith(prefix + '.')
      if ((op === '==') !== match) return false
      continue
    }
    const c = vcmp(version, v)
    const ok = { '==': c === 0, '!=': c !== 0, '>=': c >= 0, '<=': c <= 0, '>': c > 0, '<': c < 0 }[op]
    if (op === '~=') {
      const p = vparts(v)
      const upper = [...p.slice(0, -2), p[p.length - 2] + 1].join('.')
      if (!(c >= 0 && vcmp(version, upper) < 0)) return false
    } else if (!ok) return false
  }
  return true
}

// Marcadores simples (and/or sin paréntesis), que bastan para esta lista.
function marker(expr, env) {
  if (/[()]/.test(expr)) throw new Error(`marker with parentheses not supported: ${expr}`)
  return expr.split(/\s+or\s+/).some((alt) =>
    alt.split(/\s+and\s+/).every((term) => {
      const m = term.trim().match(/^([a-z_]+)\s*(==|!=|>=|<=|>|<|in|not in)\s*["']([^"']*)["']$/)
      if (!m) throw new Error(`unsupported marker: ${term}`)
      const [, key, op, value] = m
      if (key === 'extra') return false
      if (key === 'python_version' || key === 'python_full_version') {
        const c = vcmp(PY.join('.'), value)
        return { '==': c === 0, '!=': c !== 0, '>=': c >= 0, '<=': c <= 0, '>': c > 0, '<': c < 0 }[op]
      }
      const actual = key === 'implementation_name' ? 'cpython' : key === 'platform_python_implementation' ? 'CPython' : env[key]
      if (actual === undefined) throw new Error(`unknown marker variable: ${key}`)
      return { '==': actual === value, '!=': actual !== value, in: value.includes(actual), 'not in': !value.includes(actual) }[op]
    }),
  )
}

// Etiquetas de un wheel que sirven para CPython 3.13 (sin hilos libres).
function wheelTags(filename) {
  const m = filename.match(/-([^-]+)-([^-]+)-([^-]+)\.whl$/)
  if (!m) return null
  const [, py, abi, plat] = m
  const pyOK = py.split('.').some((t) => t === 'py3' || t === `cp${PY.join('')}` || (abi === 'abi3' && /^cp3\d+$/.test(t) && +t.slice(3) <= PY[1]))
  const abiOK = abi === 'none' || abi === 'abi3' || abi === `cp${PY.join('')}`
  if (!pyOK || !abiOK) return null
  return { plats: plat.split('.'), specific: abi !== 'none' }
}

let failed = false
const fail = (msg) => {
  failed = true
  console.error('error: ' + msg)
}
const sizes = Object.fromEntries(Object.keys(PLATFORMS).map((k) => [k, 0]))
const out = []
for (const [key, pin] of [...pins].sort()) {
  const res = await fetch(`https://pypi.org/pypi/${pin.name}/${pin.version}/json`)
  if (!res.ok) {
    fail(`${pin.name}==${pin.version}: PyPI ${res.status}`)
    continue
  }
  const j = await res.json()
  for (const req of j.info.requires_dist ?? []) {
    const [spec, mk] = req.split(';').map((s) => s.trim())
    // Las dependencias de extras ("extra == ...") no se instalan.
    if (mk && (/\bextra\s*==/.test(mk) || !ENVS.some((env) => marker(mk, env)))) continue
    const m = spec.match(/^([A-Za-z0-9._-]+)\s*(\[[^\]]*\])?\s*\(?([^)]*)\)?$/)
    const dep = pins.get(norm(m[1]))
    if (!dep) fail(`${pin.name} needs ${req}, which is not in requirements.in`)
    else if (m[3].trim() && !satisfies(dep.version, m[3].trim())) fail(`${pin.name} needs ${req}; requirements.in has ${dep.version}`)
  }
  const wheels = j.urls.filter((f) => f.packagetype === 'bdist_wheel' && !f.yanked).map((f) => ({ f, tags: wheelTags(f.filename) })).filter((w) => w.tags)
  const used = new Set()
  for (const [plat, ok] of Object.entries(PLATFORMS)) {
    const fits = wheels.filter((w) => w.tags.plats.some((p) => p === 'any' || ok(p)))
    if (!fits.length) {
      fail(`${pin.name}==${pin.version} has no wheel for Python ${PY.join('.')} on ${plat}`)
      continue
    }
    // Lo que instalaría: el más específico; entre iguales, el más pequeño.
    fits.sort((a, b) => b.tags.specific - a.tags.specific || a.f.size - b.f.size)
    sizes[plat] += fits[0].f.size
    for (const w of fits) used.add(w.f.digests.sha256)
  }
  out.push(`${norm(pin.name)}==${pin.version}`, ...[...used].sort().map((h) => `    --hash=sha256:${h}`))
  for (let i = out.length - used.size - 1; i < out.length - 1; i++) out[i] += ' \\'
}
if (failed) process.exit(1)

const text = [
  '# Generado por scripts/pyenv-lock.mjs desde requirements.in. No editar a mano.',
  `# Wheels para Python ${PY.join('.')} en macOS (arm64, x86_64) y Windows (x64, arm64).`,
  ...out,
  '',
].join('\n')
const file = join(DIR, 'requirements.txt')
if (check) {
  let cur = ''
  try {
    cur = readFileSync(file, 'utf8')
  } catch {}
  if (cur !== text) {
    console.error('requirements.txt is out of date: run node scripts/pyenv-lock.mjs')
    process.exit(1)
  }
  console.log('requirements.txt is up to date')
} else {
  writeFileSync(file, text)
  console.log(`wrote ${file} (${pins.size} packages)`)
}
for (const [plat, n] of Object.entries(sizes)) console.log(`download of the libraries on ${plat}: ${(n / 1e6).toFixed(1)} MB`)

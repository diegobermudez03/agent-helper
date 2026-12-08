#!/usr/bin/env node
// Comprueba panel.css contra docs/DESIGN.md (TASK-062): fuera de los bloques
// de variables (entre /* tokens */ y /* /tokens */) no hay colores, tamaños
// de letra, pesos ni radios escritos a mano, y ninguna variable de tamaño de
// letra baja de 12 px. También mira los estilos en línea de panel.js.
//
// Uso: node scripts/css-check.mjs [archivo.css]

import { readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const file = process.argv[2] ?? join(root, 'extension/agent-helper/sidepanel/panel.css')
const css = readFileSync(file, 'utf8')
const problems = []

const start = css.indexOf('/* tokens */')
const end = css.indexOf('/* /tokens */')
if (start < 0 || end < start) problems.push('faltan los marcadores /* tokens */ … /* /tokens */')
const tokens = start >= 0 && end > start ? css.slice(start, end) : ''
const rest = (start >= 0 && end > start ? css.slice(0, start) + css.slice(end) : css).replace(/\/\*[\s\S]*?\*\//g, '')

// Variables de tamaño de letra: mínimo 12 px.
for (const m of tokens.matchAll(/--text-[a-z]+\s*:\s*(\d+(?:\.\d+)?)px/g))
  if (Number(m[1]) < 12) problems.push(`variable de tamaño por debajo de 12 px: ${m[0]}`)
if (!/--text-s\s*:/.test(tokens)) problems.push('falta --text-s')

const COLOR_NAMES = /\b(black|white|red|green|blue|orange|yellow|gray|grey|purple|pink|brown|navy|teal|silver)\b/
const lines = rest.split('\n')
lines.forEach((line, i) => {
  for (const decl of line.split(/[;{}]/)) {
    const m = decl.match(/^\s*([a-z-]+)\s*:\s*(.+?)\s*$/)
    if (!m) continue
    const [, prop, value] = m
    if (prop.startsWith('--')) {
      problems.push(`línea ${i + 1}: variable definida fuera del bloque de tokens (${prop})`)
      continue
    }
    const where = `línea ${i + 1}: ${prop}: ${value}`
    const noVars = value.replace(/var\([^)]*\)/g, '')
    if (/#[0-9a-fA-F]{3,8}\b|\brgba?\(|\bhsla?\(|\bcolor-mix\(/.test(noVars) || COLOR_NAMES.test(noVars)) problems.push(`${where} (color fuera de las variables)`)
    if (prop === 'font-size' && !/^var\(--text-[a-z]+\)$/.test(value)) problems.push(`${where} (tamaño de letra fuera de las variables)`)
    if (prop === 'font-weight' && !/^var\(--weight-[a-z]+\)$/.test(value)) problems.push(`${where} (peso fuera de las variables)`)
    if (prop === 'border-radius' && !/^(var\(--radius-[a-z]+\)|0)$/.test(value)) problems.push(`${where} (radio fuera de las variables)`)
    if (prop === 'font' && value !== 'inherit') problems.push(`${where} (usa font-family, font-size y line-height con variables)`)
    if (prop === 'line-height' && !/^var\(--lh-[a-z]+\)$/.test(value)) problems.push(`${where} (interlineado fuera de las variables)`)
  }
})

// Estilos en línea del panel: solo disposición, nunca color ni tipografía.
const js = readFileSync(join(root, 'extension/agent-helper/sidepanel/panel.js'), 'utf8')
for (const m of js.matchAll(/style:\s*'([^']*)'/g))
  if (/color|font|radius|background|#[0-9a-f]{3}/i.test(m[1])) problems.push(`panel.js: estilo en línea con color o tipografía: ${m[1]}`)

for (const p of problems) console.log(p)
console.log(problems.length ? `\n${problems.length} problemas` : 'css: panel.css usa solo las variables de DESIGN.md')
process.exit(problems.length ? 1 : 0)

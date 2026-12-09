#!/usr/bin/env node
// Comprueba los catálogos de la interfaz (TASK-072, ADR-0048). Sin dependencias.
//
// 1. Cada clave de la extensión está en en, es, pt_BR y fr con los mismos
//    parámetros ({nombre}). Las formas plurales (clave_one, clave_other,
//    clave_many…) pueden variar por idioma, pero todas tienen _other.
// 2. Ninguna clave sobra y ninguna que use el código falta: se buscan t('…'),
//    tn('…'), data-i18n="…", data-i18n-placeholder="…", data-i18n-label="…" y __MSG_…__.
// 3. No queda texto visible en español escrito en el código (búsqueda
//    heurística en los literales y en el HTML). Una línea con el comentario
//    `i18n-ok` queda fuera (p. ej. los nombres de los idiomas).
// 4. El catálogo del motor (engine/internal/i18n/catalog.json) tiene las
//    mismas claves y parámetros en los cuatro idiomas.
// 5. Ningún texto pasa de 30 palabras (TASK-063, DESIGN.md 5), salvo los que
//    solo se ven detrás de "Ver detalle" (DETAIL_ONLY).
// 6. Ningún texto usa una palabra descartada del vocabulario de DESIGN.md
//    (sección 10), salvo las claves de VOCAB_OK.
//
// Uso: node scripts/i18n-check.mjs   (sale con 1 si encuentra algo)
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative, dirname, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const ROOT = join(dirname(fileURLToPath(import.meta.url)), '..')
const EXT = join(ROOT, 'extension/agent-helper')
const LANGS = ['en', 'es', 'pt_BR', 'fr']
const PLURAL = /^(.+)_(zero|one|two|few|many|other)$/
// adapters.js reconoce los sitios por su propio texto (no es interfaz).
const SKIP = new Set(['content/adapters.js', 'i18n.js'])

const problems = []
const fail = (msg) => problems.push(msg)
const params = (s) => new Set([...s.matchAll(/\{(\w+)\}/g)].map((m) => m[1]))
const same = (a, b) => a.size === b.size && [...a].every((x) => b.has(x))
const show = (s) => [...s].sort().join(', ') || '(ninguno)'

// ---- 1. Catálogos de la extensión ------------------------------------------
const cats = {}
for (const l of LANGS) {
  const raw = JSON.parse(readFileSync(join(EXT, '_locales', l, 'messages.json'), 'utf8'))
  cats[l] = {}
  for (const [k, v] of Object.entries(raw)) {
    if (!/^[A-Za-z0-9_]+$/.test(k)) fail(`${l}: clave inválida ${k}`)
    if (typeof v?.message !== 'string') fail(`${l}: ${k} sin "message"`)
    else if (v.message.includes('$')) fail(`${l}: ${k} lleva "$" (Chrome lo toma por un marcador)`)
    else cats[l][k] = v.message
  }
}

// Agrupa por clave base: las formas plurales cuentan como una.
const groups = (cat) => {
  const g = new Map()
  for (const [k, v] of Object.entries(cat)) {
    const m = k.match(PLURAL)
    const base = m && (cat[`${m[1]}_other`] != null || cat[`${m[1]}_one`] != null) ? m[1] : k
    if (!g.has(base)) g.set(base, { plural: base !== k, forms: {} })
    g.get(base).forms[base === k ? '' : m[2]] = v
  }
  return g
}
const ref = groups(cats.es)
for (const l of LANGS) {
  const g = groups(cats[l])
  for (const [base, want] of ref) {
    const got = g.get(base)
    if (!got) { fail(`${l}: falta ${base}`); continue }
    if (got.plural !== want.plural) { fail(`${l}: ${base} ${want.plural ? 'debe' : 'no debe'} tener formas plurales`); continue }
    if (!want.plural) {
      if (!same(params(got.forms['']), params(want.forms['']))) fail(`${l}: ${base} con parámetros ${show(params(got.forms['']))}, en es ${show(params(want.forms['']))}`)
      continue
    }
    if (got.forms.other == null) fail(`${l}: ${base} sin _other`)
    const wantP = params(want.forms.other)
    wantP.delete('count')
    for (const [form, text] of Object.entries(got.forms)) {
      const p = params(text)
      p.delete('count') // "un archivo" puede no llevar {count}
      if (!same(p, wantP)) fail(`${l}: ${base}_${form} con parámetros ${show(p)}, en es ${show(wantP)}`)
    }
  }
  for (const base of g.keys()) if (!ref.has(base)) fail(`${l}: ${base} no está en es`)
}

// ---- 2. Claves usadas ------------------------------------------------------
const files = []
const walk = (dir) => {
  for (const name of readdirSync(dir)) {
    const p = join(dir, name)
    if (statSync(p).isDirectory()) { if (name !== '_locales') walk(p) }
    else if (/\.(js|html|json)$/.test(name)) files.push(p)
  }
}
walk(EXT)
const used = new Set()
const KEY_RES = [/\btn?\(\s*'([A-Za-z0-9_]+)'/g, /data-i18n(?:-placeholder|-label)?="([A-Za-z0-9_]+)"/g, /__MSG_([A-Za-z0-9_]+)__/g]
for (const f of files) {
  const src = readFileSync(f, 'utf8')
  for (const re of KEY_RES) for (const m of src.matchAll(re)) used.add(m[1])
}
for (const base of ref.keys()) if (!used.has(base)) fail(`es: ${base} no se usa en el código`)
for (const k of used) if (!ref.has(k)) fail(`el código usa ${k}, que no está en los catálogos`)

// ---- 3. Texto en español que quedó en el código ------------------------------
// Señales: letras propias del español o palabras muy frecuentes entre otras.
const SPANISH = /[áéíóúñ¿¡ÁÉÍÓÚÑ]|\b(el|la|los|las|de|del|que|en|un|una|no|para|con|por|tu|tus|se|al|es|está|esta|este|pulsa|escribe|elige|abre|revisa)\b/i
const looksVisible = (s) => /[A-Za-zÁÉÍÓÚáéíóúñ]{2,}\s+[A-Za-zÁÉÍÓÚáéíóúñ]{2,}/.test(s) && SPANISH.test(s) && (s.match(/[áéíóúñ¿¡]/i) || (s.match(SPANISH_WORDS) ?? []).length >= 2)
const SPANISH_WORDS = /\b(el|la|los|las|de|del|que|en|un|una|para|con|por|tu|tus|se|al|está|esta|este|pulsa|escribe|elige|abre|revisa)\b/gi

// Literales de un archivo JS (sin comentarios), con su línea.
function literals(src) {
  const out = []
  let i = 0
  let line = 1
  let prev = '' // último carácter de código que no es espacio
  const n = src.length
  while (i < n) {
    const c = src[i]
    if (c === '\n') { line++; i++; continue }
    if (c === '/' && src[i + 1] === '/') { while (i < n && src[i] !== '\n') i++; continue }
    if (c === '/' && src[i + 1] === '*') {
      i += 2
      while (i < n && !(src[i] === '*' && src[i + 1] === '/')) { if (src[i] === '\n') line++; i++ }
      i += 2
      continue
    }
    if (c === '/' && (prev === '' || '(,=:[!&|?{};+-*%<>~^'.includes(prev))) {
      // Expresión regular.
      i++
      let cls = false
      while (i < n && src[i] !== '\n') {
        if (src[i] === '\\') { i += 2; continue }
        if (src[i] === '[') cls = true
        else if (src[i] === ']') cls = false
        else if (src[i] === '/' && !cls) break
        i++
      }
      i++
      prev = ')'
      continue
    }
    if (c === '\'' || c === '"' || c === '`') {
      const start = line
      let s = ''
      i++
      while (i < n && src[i] !== c) {
        if (src[i] === '\\') { s += src[i + 1]; i += 2; continue }
        if (c === '`' && src[i] === '$' && src[i + 1] === '{') {
          // Salta la expresión (sin anidar plantillas dentro).
          let depth = 1
          i += 2
          while (i < n && depth) { if (src[i] === '{') depth++; else if (src[i] === '}') depth--; if (src[i] === '\n') line++; i++ }
          s += ' '
          continue
        }
        if (src[i] === '\n') line++
        s += src[i]
        i++
      }
      i++
      out.push({ line: start, text: s })
      prev = ')'
      continue
    }
    if (!/\s/.test(c)) prev = c
    i++
  }
  return out
}

for (const f of files) {
  // Con barras normales: en Windows, relative() las da invertidas y no
  // coincidirían con SKIP (TASK-043).
  const rel = relative(EXT, f).split(sep).join('/')
  if (SKIP.has(rel) || f.endsWith('.json')) continue
  const src = readFileSync(f, 'utf8')
  const lines = src.split('\n')
  if (f.endsWith('.js')) {
    for (const { line, text } of literals(src)) {
      if (lines[line - 1]?.includes('i18n-ok')) continue
      if (looksVisible(text)) fail(`${rel}:${line}: texto sin catálogo: ${JSON.stringify(text.slice(0, 80))}`)
    }
  } else {
    // HTML: texto o placeholder/title sin data-i18n en la misma etiqueta.
    lines.forEach((l, idx) => {
      if (l.includes('data-i18n') || l.includes('i18n-ok') || /^\s*<(script|title|h1|meta|link)\b/.test(l)) return
      const text = l.replace(/<[^>]*>/g, ' ')
      const attrs = [...l.matchAll(/(?:placeholder|title|aria-label)="([^"]*)"/g)].map((m) => m[1])
      for (const s of [text, ...attrs]) if (looksVisible(s)) fail(`${rel}:${idx + 1}: texto sin catálogo: ${JSON.stringify(s.trim().slice(0, 80))}`)
    })
  }
}

// ---- 5. Textos cortos ---------------------------------------------------------
// Las claves que solo se leen al desplegar "Ver detalle" pueden ser largas.
const DETAIL_ONLY = /_detail$|^data_(chatgpt|gemini|deepseek)_(use|off)$/
const MAX_WORDS = 30
for (const l of LANGS) {
  for (const [k, v] of Object.entries(cats[l])) {
    if (DETAIL_ONLY.test(k)) continue
    const words = v.split(/\s+/).filter((w) => /[\p{L}\p{N}{]/u.test(w)).length
    if (words > MAX_WORDS) fail(`${l}: ${k} tiene ${words} palabras (máximo ${MAX_WORDS}; lo demás va en ${k}_detail)`)
  }
}

// ---- 6. Vocabulario (DESIGN.md, sección 10) ------------------------------------
// Quien propone y decide es "la IA"; quien actúa en el equipo, "Agent Helper"
// (nunca en primera persona); la página de ChatGPT o Gemini, "el sitio".
// "Extensión" y "motor" solo donde la persona los ve en Chrome o en Versiones.
const DISCARDED = {
  es: [/\bagentes?\b/i, /\bmotor\b/i, /extensión/i, /\bprotocolo\b/i, /procesamiento/i, /\b(pude|puedo|reconozco|guardé|preparo|abrí)\b/i, /herramienta/i, /\b(cuadro|respuesta|página|pestaña) del chat\b/i, /\bel chat (está|mostró|rechaz|dice|avisó|no deja|no acepta|no está)/i, /otro chat:/i],
  en: [/\bagents?\b/i, /\bengine\b/i, /extension/i, /\bprotocol\b/i, /processing/i, /\bI(\b|')/, /\btools?\b/i, /\bchat(\u2019s|'s) (text box|reply|page|tab)/i, /\bthe chat (is|showed|rejected|says|said|does not|is not)/i],
  pt_BR: [/\bagentes?\b/i, /\bmotor\b/i, /extensão/i, /\bprotocolo\b/i, /processamento/i, /\b(consegui|reconheço|salvei)\b/i, /ferramenta/i, /\b(caixa|resposta|página|aba) do chat\b/i, /\bo chat (está|mostrou|rejeit|diz|avisou|não deixa|não aceita)/i],
  fr: [/\bagents?\b/i, /\bmoteur\b/i, /extension/i, /\bprotocole\b/i, /traitement/i, /\bj(e\b|’|')/i, /\boutils?\b/i, /\b(zone de texte|réponse|page|onglet) du chat\b/i, /\ble chat (est|a affiché|a refusé|indique|n’accepte)/i],
}
// Versiones e instrucciones de Chrome nombran las piezas por su nombre.
// paid_label es la persona quien habla ("Uso un plan de pago").
const VOCAB_OK = /^(ver_|indicator_title$|mcp_args_ph$|mcp_paste_placeholder$|ext_name$|paid_label$)/
for (const l of LANGS) {
  for (const [k, v] of Object.entries(cats[l])) {
    if (VOCAB_OK.test(k)) continue
    const text = v.replace(/Agent Helper/g, '').replace(/\{\w+\}/g, '')
    for (const re of DISCARDED[l]) if (re.test(text)) fail(`${l}: ${k} usa una palabra descartada (${re.source}): ${JSON.stringify(v.slice(0, 80))}`)
  }
}

// ---- 4. Catálogo del motor ---------------------------------------------------
const engine = JSON.parse(readFileSync(join(ROOT, 'engine/internal/i18n/catalog.json'), 'utf8'))
for (const l of LANGS) {
  if (!engine[l]) { fail(`motor: falta el idioma ${l}`); continue }
  for (const [k, v] of Object.entries(engine.en)) {
    if (engine[l][k] == null) fail(`motor ${l}: falta ${k}`)
    else if (!same(params(engine[l][k]), params(v))) fail(`motor ${l}: ${k} con parámetros ${show(params(engine[l][k]))}, en en ${show(params(v))}`)
  }
  for (const k of Object.keys(engine[l])) if (engine.en[k] == null) fail(`motor ${l}: ${k} no está en en`)
}

if (problems.length) {
  for (const p of problems) console.log(p)
  console.log(`\n${problems.length} problemas`)
  process.exit(1)
}
console.log(`i18n: ${ref.size} claves en ${LANGS.length} idiomas, ${Object.keys(engine.en).length} del motor; sin problemas`)

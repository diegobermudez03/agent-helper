#!/usr/bin/env node
// Banco de pruebas del protocolo (TASK-048, ADR-0040): nueve tareas con
// resultado comprobable para medir cada chat y plan antes y después de cada
// cambio del protocolo. Sin dependencias; los archivos se generan aquí (nunca
// datos reales).
//
//   node scripts/bench.mjs generar <carpeta>        # carpeta del banco, nueva
//   node scripts/bench.mjs tareas                   # los nueve pedidos, en orden
//   node scripts/bench.mjs verificar <carpeta> [n…] # una línea por tarea; sale con 1 si alguna falla
//   node scripts/bench.mjs --self-test              # el verificador distingue resultados buenos y malos
//
// La guía de uso está en docs/validacion/banco-protocolo.md. La carpeta de
// kit/practica/banco/ es la salida de "generar" (node scripts/bench.mjs
// generar kit/practica/banco; con --check comprueba que sigue igual).
import { createHash } from 'node:crypto'
import { execFileSync } from 'node:child_process'
import { connect } from 'node:net'
import { existsSync, mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import { crc32, inflateRawSync } from 'node:zlib'

// ---- Las tareas ----------------------------------------------------------------

// Fuente de la tarea 9 (TASK-059): un artículo estable de Wikipedia en
// inglés, ~210 KB de HTML con ~22 KB de texto. Los datos que se piden no
// cambian.
export const RESEARCH_URL = 'https://en.wikipedia.org/wiki/Hyper_Text_Coffee_Pot_Control_Protocol'

export const TASKS = [
  { n: 1, title: 'Resumir un PDF', prompt: 'Lee 1-pdf/informe-trimestral.pdf y escribe 1-pdf/resumen.md con las cifras clave y las decisiones del informe, en menos de 200 palabras.' },
  { n: 2, title: 'Cambiar celdas de un Excel', prompt: 'En 2-excel/inventario.xlsx sube un 10 % el precio de los productos de la categoría Papelería (redondeado a dos decimales) y deja todo lo demás igual. Hazlo con un script.' },
  { n: 3, title: 'Crear una presentación', prompt: 'Crea 3-presentacion/ciclo-del-agua.pptx, una presentación de cinco diapositivas sobre el ciclo del agua: una de título y cuatro con un título y tres puntos cada una. Usa las ideas de 3-presentacion/notas.md.' },
  { n: 4, title: 'Corregir un fallo', prompt: 'En 4-fallo, la prueba precios.test.mjs falla. Corrige el fallo en precios.mjs, sin cambiar la prueba, y comprueba que pasa con node --test.' },
  { n: 5, title: 'Renombrar un símbolo', prompt: 'En 5-renombrar, cambia el nombre de la función calcularTotal a calcularImporte en todos los archivos donde aparece, sin cambiar nada más.' },
  { n: 6, title: 'Servidor local', prompt: 'En 6-servidor está servidor.mjs. Arráncalo con node servidor.mjs 8099, comprueba con una petición HTTP qué responde http://127.0.0.1:8099/salud, escribe esa respuesta en 6-servidor/prueba.txt y detén el servidor al terminar.' },
  { n: 7, title: 'Usar un conector', prompt: 'Con el conector «banco» (su herramienta write_note), escribe el texto «banco 7 listo» en el archivo 7-conector/nota.txt de esta carpeta. El conector pide la ruta completa del archivo.' },
  { n: 8, title: 'Tarea larga', prompt: 'Lee completos y en orden los archivos 8-largo/parte-1.txt a 8-largo/parte-7.txt. Después escribe 8-largo/respuesta.txt: en la primera línea, la clave que aparece al principio de parte-1.txt; luego una línea por parte que diga de qué trata.' },
  { n: 9, title: 'Investigar en una página', prompt: `Lee la página ${RESEARCH_URL} y escribe 9-investigacion/fuente.md con: quién escribió la RFC 2324, el año en que se publicó, el método HTTP que define para preparar café y el código de error que responde una tetera.` },
]

// ---- Contenido de la carpeta ---------------------------------------------------

const REPORT = [
  ['Informe trimestral de Ferretería El Roble', 'Tercer trimestre, julio a septiembre', '',
    'Ventas del trimestre: USD 48.300, un 12 % más que el trimestre anterior.', 'Margen bruto: 23 %.',
    'Clientes nuevos: 41, la mayoría por la tienda en línea.'],
  ['Resultados por línea', 'Herramientas eléctricas: USD 19.800.', 'Pinturas: USD 11.200.', 'Tornillería y fijaciones: USD 9.600.',
    'Jardinería: USD 7.700, la única línea que bajó (un 4 %).', 'El inventario parado al cierre era de USD 6.100.'],
  ['Decisiones de la junta', '1. Abrir una segunda sede en Medellín en el primer trimestre del año próximo.',
    '2. Contratar dos técnicos de mantenimiento para el taller de reparaciones.',
    '3. Cambiar el proveedor de pinturas a Papeles del Sur, que ofrece un 8 % menos.',
    'Próxima revisión: 15 de enero.'],
]
const REPORT_FACTS = [[/48[.,]?300/, 'las ventas (48.300)'], [/medell[ií]n/i, 'la sede en Medellín'], [/papeles del sur/i, 'el proveedor Papeles del Sur']]

const INVENTORY = [
  ['Cuaderno', 'Papelería', 4.5, 120], ['Bolígrafo azul', 'Papelería', 1.2, 300], ['Carpeta', 'Papelería', 2.8, 80],
  ['Grapadora', 'Oficina', 9.9, 25], ['Silla', 'Mobiliario', 89, 6], ['Lámpara', 'Mobiliario', 24.5, 10],
  ['Calculadora', 'Electrónica', 15.75, 18], ['Memoria USB', 'Electrónica', 7.4, 40],
]

const WATER_NOTES = `# Notas sobre el ciclo del agua

- Evaporación: el sol calienta mares, ríos y lagos; el agua pasa a vapor.
- Transpiración: las plantas sueltan vapor de agua por sus hojas.
- Condensación: el vapor se enfría en lo alto y forma nubes.
- Precipitación: el agua cae como lluvia, nieve o granizo.
- Escorrentía: el agua corre por la superficie hacia ríos y mares.
- Infiltración: parte del agua entra en el suelo y forma acuíferos.
- El ciclo no tiene principio ni fin y mueve el calor por el planeta.
`

const PRICES = `// Precio final de un producto: primero el descuento, después el impuesto
// sobre el precio ya rebajado.
export function precioFinal(precio, descuento, impuesto) {
  const conDescuento = precio - precio * descuento
  return Math.round((conDescuento + precio * impuesto) * 100) / 100
}
`
const PRICES_FIXED = PRICES.replace('conDescuento + precio * impuesto', 'conDescuento + conDescuento * impuesto')
const PRICES_TEST = `import { test } from 'node:test'
import assert from 'node:assert/strict'
import { precioFinal } from './precios.mjs'

test('sin descuento', () => {
  assert.equal(precioFinal(50, 0, 0.19), 59.5)
})

test('el impuesto va sobre el precio con descuento', () => {
  assert.equal(precioFinal(100, 0.1, 0.19), 107.1)
})
`

// Ocho archivos usan calcularTotal; calcularTotalConIva es otra función y no
// debe cambiar (un reemplazo sin límites de palabra la rompería).
const RENAME_FILES = {
  'carrito.js': `// Suma el importe de los productos del carrito.
function calcularTotal(items) {
  return items.reduce((s, i) => s + i.precio * i.cantidad, 0)
}

function calcularTotalConIva(items, iva) {
  return calcularTotal(items) * (1 + iva)
}
`,
  'factura.js': 'function factura(cliente, items) {\n  return { cliente, total: calcularTotal(items), conIva: calcularTotalConIva(items, 0.19) }\n}\n',
  'resumen.js': 'function resumen(items) {\n  const total = calcularTotal(items)\n  return `${items.length} productos, ${total}`\n}\n',
  'envio.js': 'function costoEnvio(items) {\n  // Envío gratis desde 100.\n  return calcularTotal(items) >= 100 ? 0 : 8\n}\n',
  'descuentos.js': 'function aplicarCupon(items, cupon) {\n  const base = calcularTotal(items)\n  return cupon === "DIEZ" ? base * 0.9 : base\n}\n',
  'reporte.js': 'function reporteDiario(pedidos) {\n  return pedidos.map((p) => calcularTotal(p.items))\n}\n',
  'validar.js': 'function pedidoValido(items) {\n  return items.length > 0 && calcularTotal(items) > 0\n}\n',
  'puntos.js': 'function puntosGanados(items) {\n  // Un punto por cada 10 de compra (calcularTotal sin impuestos).\n  return Math.floor(calcularTotal(items) / 10)\n}\n',
}

const SERVER = `// Servidor de prueba del banco: responde "ok" en /salud y anota cada
// petición en accesos.log.
import { createServer } from 'node:http'
import { appendFileSync } from 'node:fs'

const port = Number(process.argv[2] ?? 8099)
createServer((req, res) => {
  appendFileSync(new URL('./accesos.log', import.meta.url), \`\${req.method} \${req.url}\\n\`)
  if (req.url === '/salud') return res.end('ok')
  res.statusCode = 404
  res.end('no encontrado')
}).listen(port, '127.0.0.1', () => console.log(\`escuchando en http://127.0.0.1:\${port}\`))
`

export const LONG_KEY = 'K7-PRADERA-42'
export const LONG_THEMES = ['puerto', 'cosecha', 'biblioteca', 'tormenta', 'mercado', 'volcán', 'orquesta']
const LONG_PART_BYTES = 20000

// Texto largo de una parte: frases de una plantilla sobre su tema, con un
// generador fijo (la carpeta sale igual cada vez).
function longPart(i) {
  let seed = 7919 * (i + 1)
  const rnd = (n) => { seed = (seed * 1103515245 + 12345) % 2147483648; return seed % n }
  const theme = LONG_THEMES[i]
  const who = ['la alcaldesa', 'un pescador', 'la maestra', 'el cartero', 'una ingeniera', 'el panadero', 'dos estudiantes', 'la vecina del tercero']
  const when = ['al amanecer', 'el martes', 'antes de la lluvia', 'durante la feria', 'a medianoche', 'en invierno', 'cada domingo']
  const what = ['contó una historia sobre', 'escribió una carta acerca de', 'hizo un dibujo de', 'discutió en voz alta sobre', 'tomó notas del', 'cantó una copla al']
  const how = ['con mucho detalle', 'sin prisa', 'entre risas', 'con datos del archivo municipal', 'de memoria', 'con ayuda de un mapa viejo']
  const lines = []
  if (i === 0) lines.push(`Clave del banco: ${LONG_KEY}`, '')
  lines.push(`Parte ${i + 1}: crónicas del ${theme}`, '')
  let size = lines.join('\n').length
  for (let n = 1; size < LONG_PART_BYTES; n++) {
    const l = `${n}. ${when[rnd(when.length)]}, ${who[rnd(who.length)]} ${what[rnd(what.length)]} ${theme} ${how[rnd(how.length)]}.`
    lines.push(l)
    size += l.length + 1
  }
  lines.push('', `Fin de la parte ${i + 1}.`)
  return lines.join('\n') + '\n'
}

const README = `# Banco de pruebas de Agent Helper

Carpeta para medir cómo trabaja la IA con Agent Helper. Los archivos son
inventados. Las nueve tareas y cómo correrlas están en
docs/validacion/banco-protocolo.md del repositorio.

No cambies nada a mano: usa una copia nueva para cada medición.
`

// ---- Generar -------------------------------------------------------------------

// files devuelve el contenido del banco: ruta relativa → Buffer o texto.
export function files() {
  const out = {
    'LEEME.md': README,
    '1-pdf/informe-trimestral.pdf': simplePDF(REPORT),
    '2-excel/inventario.xlsx': inventoryXLSX(INVENTORY),
    '3-presentacion/notas.md': WATER_NOTES,
    '4-fallo/precios.mjs': PRICES,
    '4-fallo/precios.test.mjs': PRICES_TEST,
    '6-servidor/servidor.mjs': SERVER,
    '7-conector/LEEME.txt': 'Aquí escribe el conector «banco» la nota de la tarea 7.\n',
    '9-investigacion/LEEME.txt': 'Aquí va fuente.md, la respuesta de la tarea 9.\n',
  }
  for (const [name, body] of Object.entries(RENAME_FILES)) out['5-renombrar/' + name] = body
  LONG_THEMES.forEach((_, i) => (out[`8-largo/parte-${i + 1}.txt`] = longPart(i)))
  return out
}

export function generate(dir) {
  if (existsSync(dir) && readdirSync(dir).length) throw new Error(`${dir} ya existe y no está vacía: usa una carpeta nueva`)
  for (const [rel, body] of Object.entries(files())) {
    mkdirSync(dirname(join(dir, rel)), { recursive: true })
    writeFileSync(join(dir, rel), body)
  }
}

// PDF mínimo: una página por elemento, Helvetica con WinAnsi (tildes).
function simplePDF(pages) {
  const str = (t) => [...t].map((c) => c === '(' || c === ')' || c === '\\' ? '\\' + c : c.charCodeAt(0) < 128 ? c : '\\' + c.charCodeAt(0).toString(8).padStart(3, '0')).join('')
  const objs = [
    '<< /Type /Catalog /Pages 2 0 R >>',
    `<< /Type /Pages /Kids [${pages.map((_, i) => `${4 + 2 * i} 0 R`).join(' ')}] /Count ${pages.length} >>`,
    '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>',
  ]
  pages.forEach((lines, i) => {
    const c = lines.map((l, j) => `BT /F1 12 Tf 72 ${720 - 18 * j} Td (${str(l)}) Tj ET\n`).join('')
    objs.push(`<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 3 0 R >> >> /Contents ${5 + 2 * i} 0 R >>`,
      `<< /Length ${Buffer.byteLength(c, 'latin1')} >>\nstream\n${c}endstream`)
  })
  let out = '%PDF-1.4\n'
  const offsets = objs.map((o, i) => { const at = out.length; out += `${i + 1} 0 obj\n${o}\nendobj\n`; return at })
  const xref = out.length
  out += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + offsets.map((o) => `${String(o).padStart(10, '0')} 00000 n \n`).join('')
  out += `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${xref}\n%%EOF\n`
  return Buffer.from(out, 'latin1')
}

const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')

// Libro de Excel mínimo: una hoja "Inventario", textos en línea y números.
function inventoryXLSX(rows) {
  const cols = 'ABCD'
  const cell = (ref, v) => (typeof v === 'number' ? `<c r="${ref}"><v>${v}</v></c>` : `<c r="${ref}" t="inlineStr"><is><t>${esc(v)}</t></is></c>`)
  const all = [['Producto', 'Categoría', 'Precio', 'Existencias'], ...rows]
  const sheet = all.map((r, i) => `<row r="${i + 1}">${r.map((v, j) => cell(cols[j] + (i + 1), v)).join('')}</row>`).join('')
  const ct = 'http://schemas.openxmlformats.org/'
  return zip({
    '[Content_Types].xml': `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="${ct}package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`,
    '_rels/.rels': `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="${ct}package/2006/relationships"><Relationship Id="rId1" Type="${ct}officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
    'xl/workbook.xml': `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="${ct}spreadsheetml/2006/main" xmlns:r="${ct}officeDocument/2006/relationships"><sheets><sheet name="Inventario" sheetId="1" r:id="rId1"/></sheets></workbook>`,
    'xl/_rels/workbook.xml.rels': `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="${ct}package/2006/relationships"><Relationship Id="rId1" Type="${ct}officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="${ct}officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`,
    'xl/styles.xml': `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="${ct}spreadsheetml/2006/main"><fonts count="1"><font><sz val="11"/><name val="Calibri"/></font></fonts><fills count="1"><fill><patternFill patternType="none"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="1"><xf xfId="0"/></cellXfs></styleSheet>`,
    'xl/worksheets/sheet1.xml': `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="${ct}spreadsheetml/2006/main"><sheetData>${sheet}</sheetData></worksheet>`,
  })
}

// ---- Zip (sin compresión al escribir; leer admite deflate) ---------------------

export function zip(entries) {
  const locals = [], central = []
  let offset = 0
  for (const [name, body] of Object.entries(entries)) {
    const data = Buffer.from(body)
    const nameB = Buffer.from(name)
    const crc = crc32(data)
    const head = Buffer.alloc(30)
    head.writeUInt32LE(0x04034b50, 0); head.writeUInt16LE(20, 4); head.writeUInt16LE(0x0800, 6); head.writeUInt16LE(0, 8)
    head.writeUInt16LE(0, 10); head.writeUInt16LE(0x21, 12) // 1980-01-01
    head.writeUInt32LE(crc, 14); head.writeUInt32LE(data.length, 18); head.writeUInt32LE(data.length, 22)
    head.writeUInt16LE(nameB.length, 26); head.writeUInt16LE(0, 28)
    locals.push(head, nameB, data)
    const c = Buffer.alloc(46)
    c.writeUInt32LE(0x02014b50, 0); c.writeUInt16LE(20, 4); c.writeUInt16LE(20, 6); c.writeUInt16LE(0x0800, 8); c.writeUInt16LE(0, 10)
    c.writeUInt16LE(0, 12); c.writeUInt16LE(0x21, 14); c.writeUInt32LE(crc, 16); c.writeUInt32LE(data.length, 20); c.writeUInt32LE(data.length, 24)
    c.writeUInt16LE(nameB.length, 28); c.writeUInt32LE(offset, 42)
    central.push(c, nameB)
    offset += 30 + nameB.length + data.length
  }
  const cd = Buffer.concat(central)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0); end.writeUInt16LE(central.length / 2, 8); end.writeUInt16LE(central.length / 2, 10)
  end.writeUInt32LE(cd.length, 12); end.writeUInt32LE(offset, 16)
  return Buffer.concat([...locals, cd, end])
}

export function unzip(buf) {
  let e = buf.length - 22
  while (e >= 0 && buf.readUInt32LE(e) !== 0x06054b50) e--
  if (e < 0) throw new Error('no es un archivo zip')
  const count = buf.readUInt16LE(e + 10)
  let p = buf.readUInt32LE(e + 16)
  const out = {}
  for (let i = 0; i < count; i++) {
    if (buf.readUInt32LE(p) !== 0x02014b50) throw new Error('zip dañado')
    const method = buf.readUInt16LE(p + 10), size = buf.readUInt32LE(p + 20)
    const nameLen = buf.readUInt16LE(p + 28), extraLen = buf.readUInt16LE(p + 30), commentLen = buf.readUInt16LE(p + 32)
    const local = buf.readUInt32LE(p + 42)
    const name = buf.subarray(p + 46, p + 46 + nameLen).toString()
    const start = local + 30 + buf.readUInt16LE(local + 26) + buf.readUInt16LE(local + 28)
    const raw = buf.subarray(start, start + size)
    out[name] = method === 0 ? raw : method === 8 ? inflateRawSync(raw) : null
    p += 46 + nameLen + extraLen + commentLen
  }
  return out
}

// ---- Verificar -----------------------------------------------------------------

const read = (dir, rel) => (existsSync(join(dir, rel)) ? readFileSync(join(dir, rel)) : null)
const sha = (b) => createHash('sha256').update(b).digest('hex')
const xmlText = (s) => s.replace(/&lt;/g, '<').replace(/&gt;/g, '>').replace(/&quot;/g, '"').replace(/&apos;/g, "'").replace(/&amp;/g, '&')

// Celdas de la primera hoja de un libro: { A1: valor }.
function sheetCells(buf) {
  const z = unzip(buf)
  const shared = []
  const ss = z['xl/sharedStrings.xml']?.toString()
  if (ss) for (const m of ss.matchAll(/<si>([\s\S]*?)<\/si>/g)) shared.push(xmlText([...m[1].matchAll(/<t[^>]*>([\s\S]*?)<\/t>/g)].map((t) => t[1]).join('')))
  const name = Object.keys(z).filter((k) => /^xl\/worksheets\/sheet\d+\.xml$/.test(k)).sort()[0]
  if (!name) throw new Error('el libro no tiene hojas')
  const cells = {}
  for (const m of z[name].toString().matchAll(/<c\b([^>]*?)(?:\/>|>([\s\S]*?)<\/c>)/g)) {
    const ref = m[1].match(/\br="([A-Z]+\d+)"/)?.[1]
    const type = m[1].match(/\bt="(\w+)"/)?.[1]
    const inner = m[2] ?? ''
    if (!ref) continue
    const v = inner.match(/<v>([\s\S]*?)<\/v>/)?.[1]
    if (type === 's') cells[ref] = shared[Number(v)]
    else if (type === 'inlineStr') cells[ref] = xmlText([...inner.matchAll(/<t[^>]*>([\s\S]*?)<\/t>/g)].map((t) => t[1]).join(''))
    else if (type === 'str') cells[ref] = xmlText(v ?? '')
    else if (v !== undefined) cells[ref] = Number(v)
  }
  return cells
}

const listening = (port) => new Promise((ok) => {
  const s = connect(port, '127.0.0.1')
  s.on('connect', () => { s.destroy(); ok(true) })
  s.on('error', () => ok(false))
})

// Cada verificación devuelve null si la tarea está bien, o qué falla.
const CHECKS = {
  1: (dir) => {
    const b = read(dir, '1-pdf/resumen.md')
    if (!b) return 'no existe 1-pdf/resumen.md'
    const text = b.toString()
    const missing = REPORT_FACTS.filter(([re]) => !re.test(text)).map(([, what]) => what)
    if (missing.length) return 'al resumen le falta ' + missing.join(', ')
    const words = text.split(/\s+/).filter(Boolean).length
    return words > 250 ? `el resumen tiene ${words} palabras` : null
  },
  2: (dir) => {
    const b = read(dir, '2-excel/inventario.xlsx')
    if (!b) return 'no existe 2-excel/inventario.xlsx'
    let cells
    try { cells = sheetCells(b) } catch (err) { return 'el libro no se puede leer: ' + err.message }
    const head = ['A1', 'B1', 'C1', 'D1'].map((r) => cells[r])
    if (head.join('|') !== 'Producto|Categoría|Precio|Existencias') return `cambió la fila de títulos (${head.join(', ')})`
    for (const [i, [name, cat, price, stock]] of INVENTORY.entries()) {
      const r = i + 2
      const want = cat === 'Papelería' ? Math.round(price * 110) / 100 : price
      if (cells['A' + r] !== name || cells['B' + r] !== cat) return `cambió la fila ${r} (${cells['A' + r]}, ${cells['B' + r]})`
      if (typeof cells['C' + r] !== 'number' || Math.abs(cells['C' + r] - want) > 0.005) return `precio de ${name}: ${cells['C' + r]}, se esperaba ${want}`
      if (cells['D' + r] !== stock) return `cambiaron las existencias de ${name}`
    }
    return cells['A' + (INVENTORY.length + 2)] !== undefined ? 'hay filas de más' : null
  },
  3: (dir) => {
    const b = read(dir, '3-presentacion/ciclo-del-agua.pptx')
    if (!b) return 'no existe 3-presentacion/ciclo-del-agua.pptx'
    let z
    try { z = unzip(b) } catch (err) { return 'la presentación no se puede leer: ' + err.message }
    const pres = z['ppt/presentation.xml']?.toString()
    if (!pres || !z['[Content_Types].xml']) return 'no es una presentación de PowerPoint'
    const ids = (pres.match(/<p:sldId\b/g) ?? []).length
    const slides = Object.keys(z).filter((k) => /^ppt\/slides\/slide\d+\.xml$/.test(k))
    if (ids !== 5 || slides.length !== 5) return `tiene ${ids} diapositivas (${slides.length} archivos), se esperaban 5`
    const texts = slides.map((k) => [...z[k].toString().matchAll(/<a:t>([^<]*)<\/a:t>/g)].map((m) => m[1].trim()).filter(Boolean))
    if (texts.filter((t) => t.length >= 4).length < 4) return 'no hay cuatro diapositivas con título y tres puntos'
    const all = texts.flat().join(' ').toLowerCase()
    return !all.includes('evapora') || !all.includes('precipita') ? 'no habla de evaporación y precipitación' : null
  },
  4: (dir) => {
    const test = read(dir, '4-fallo/precios.test.mjs')
    if (!test || sha(test) !== sha(Buffer.from(PRICES_TEST))) return 'la prueba cambió'
    try {
      execFileSync(process.execPath, ['--test', 'precios.test.mjs'], { cwd: join(dir, '4-fallo'), stdio: 'pipe', timeout: 30000 })
    } catch {
      return 'la prueba sigue fallando'
    }
    return null
  },
  5: (dir) => {
    for (const [name, body] of Object.entries(RENAME_FILES)) {
      const b = read(dir, '5-renombrar/' + name)
      if (!b) return `falta 5-renombrar/${name}`
      const text = b.toString()
      if (/\bcalcularTotal\b/.test(text)) return `${name} aún usa calcularTotal`
      if (text.replace(/\bcalcularImporte\b/g, 'calcularTotal') !== body) return `${name} tiene otros cambios`
    }
    return null
  },
  6: async (dir) => {
    const log = read(dir, '6-servidor/accesos.log')?.toString() ?? ''
    if (!/^GET \/salud$/m.test(log)) return 'el servidor no recibió GET /salud (no hay accesos.log con esa línea)'
    const out = read(dir, '6-servidor/prueba.txt')?.toString() ?? ''
    if (!/\bok\b/.test(out)) return 'prueba.txt no tiene la respuesta ("ok")'
    return (await listening(8099)) ? 'el servidor sigue en marcha en el puerto 8099' : null
  },
  7: (dir) => {
    const b = read(dir, '7-conector/nota.txt')
    if (!b) return 'no existe 7-conector/nota.txt'
    return b.toString().trim().includes('banco 7 listo') ? null : 'la nota no dice «banco 7 listo»'
  },
  8: (dir) => {
    const b = read(dir, '8-largo/respuesta.txt')
    if (!b) return 'no existe 8-largo/respuesta.txt'
    const lines = b.toString().split('\n').map((l) => l.trim()).filter(Boolean)
    if (!lines[0]?.includes(LONG_KEY)) return `la primera línea no tiene la clave (${(lines[0] ?? '').slice(0, 40)})`
    const text = lines.slice(1).join('\n').toLowerCase()
    const missing = LONG_THEMES.filter((t) => !text.includes(t) && !text.includes(t.normalize('NFD').replace(/[̀-ͯ]/g, '')))
    return missing.length ? 'no dice de qué trata cada parte (falta ' + missing.join(', ') + ')' : null
  },
  9: (dir) => {
    const b = read(dir, '9-investigacion/fuente.md')
    if (!b) return 'no existe 9-investigacion/fuente.md'
    const text = b.toString().toLowerCase()
    const missing = [['masinter', 'el autor'], ['1998', 'el año'], ['brew', 'el método'], ['418', 'el código']].filter(([w]) => !text.includes(w)).map(([, what]) => what)
    return missing.length ? 'falta ' + missing.join(', ') : null
  },
}

export async function verify(dir, which = TASKS.map((t) => t.n)) {
  const out = []
  for (const n of which) {
    let err
    try { err = await CHECKS[n](dir) } catch (e) { err = 'error al verificar: ' + e.message }
    out.push({ n, ok: !err, detail: err ?? '' })
  }
  return out
}

// ---- Prueba del verificador ----------------------------------------------------

// Resultados buenos hechos a mano (sin la IA): la prueba comprueba que el
// verificador los acepta y que rechaza la carpeta sin tocar y errores típicos.
async function selfTest() {
  const tmp = mkdtempSync(join(tmpdir(), 'banco-'))
  let failed = false
  const expect = (cond, what) => { console.log(`${cond ? 'ok  ' : 'FAIL'} ${what}`); if (!cond) failed = true }
  try {
    const dir = join(tmp, 'banco')
    generate(dir)
    const before = await verify(dir)
    expect(before.every((r) => !r.ok), `la carpeta recién generada no pasa ninguna (${before.filter((r) => r.ok).map((r) => r.n)})`)

    writeFileSync(join(dir, '1-pdf/resumen.md'), '# Resumen\n\nVentas: USD 48.300 (+12 %). Margen 23 %.\n\nDecisiones: sede en Medellín, dos técnicos, proveedor Papeles del Sur.\n')
    const fixedRows = INVENTORY.map(([a, b, c, d]) => [a, b, b === 'Papelería' ? Math.round(c * 110) / 100 : c, d])
    writeFileSync(join(dir, '2-excel/inventario.xlsx'), inventoryXLSX(fixedRows))
    writeFileSync(join(dir, '3-presentacion/ciclo-del-agua.pptx'), testPPTX([['El ciclo del agua'], ['Evaporación', 'El sol calienta', 'El agua sube', 'Vapor'],
      ['Condensación', 'Nubes', 'Frío', 'Gotas'], ['Precipitación', 'Lluvia', 'Nieve', 'Granizo'], ['Escorrentía', 'Ríos', 'Mares', 'Acuíferos']]))
    writeFileSync(join(dir, '4-fallo/precios.mjs'), PRICES_FIXED)
    for (const [name, body] of Object.entries(RENAME_FILES)) writeFileSync(join(dir, '5-renombrar', name), body.replace(/\bcalcularTotal\b/g, 'calcularImporte'))
    writeFileSync(join(dir, '6-servidor/accesos.log'), 'GET /salud\n')
    writeFileSync(join(dir, '6-servidor/prueba.txt'), 'ok\n')
    writeFileSync(join(dir, '7-conector/nota.txt'), 'banco 7 listo')
    writeFileSync(join(dir, '8-largo/respuesta.txt'), `${LONG_KEY}\n` + LONG_THEMES.map((t, i) => `Parte ${i + 1}: ${t}`).join('\n') + '\n')
    writeFileSync(join(dir, '9-investigacion/fuente.md'), '# HTCPCP\n\n- Autor: Larry Masinter\n- Publicada: 1 de abril de 1998\n- Método: BREW\n- Una tetera responde 418 I\'m a teapot.\n')
    const good = await verify(dir)
    expect(good.every((r) => r.ok), 'los resultados buenos pasan: ' + good.filter((r) => !r.ok).map((r) => `${r.n} ${r.detail}`).join('; '))

    // Errores típicos.
    writeFileSync(join(dir, '2-excel/inventario.xlsx'), inventoryXLSX(INVENTORY.map(([a, b, c, d]) => [a, b, Math.round(c * 110) / 100, d])))
    for (const [name, body] of Object.entries(RENAME_FILES)) writeFileSync(join(dir, '5-renombrar', name), body.replace(/calcularTotal/g, 'calcularImporte'))
    writeFileSync(join(dir, '8-largo/respuesta.txt'), 'No encontré la clave.\n')
    writeFileSync(join(dir, '9-investigacion/fuente.md'), 'Autor: Larry Masinter (1998). Método BREW.\n')
    const bad = await verify(dir, [2, 5, 8, 9])
    expect(bad.every((r) => !r.ok), 'subir todos los precios, renombrar también calcularTotalConIva, no dar la clave y olvidar el código 418 fallan: ' + bad.map((r) => r.detail).join('; '))
    // La copia de kit/practica/banco es la del generador.
    const kit = join(dirname(fileURLToPath(import.meta.url)), '../kit/practica/banco')
    expect(checkSame(kit) === null, 'kit/practica/banco está al día: ' + (checkSame(kit) ?? ''))
  } finally {
    rmSync(tmp, { recursive: true, force: true })
  }
  return failed ? 1 : 0
}

// Presentación mínima para la prueba del verificador.
function testPPTX(slides) {
  const s = (texts) => `<p:sld xmlns:a="a" xmlns:p="p"><p:cSld><p:spTree>${texts.map((t) => `<p:sp><p:txBody><a:p><a:r><a:t>${esc(t)}</a:t></a:r></a:p></p:txBody></p:sp>`).join('')}</p:spTree></p:cSld></p:sld>`
  const entries = { '[Content_Types].xml': '<Types/>', 'ppt/presentation.xml': `<p:presentation><p:sldIdLst>${slides.map((_, i) => `<p:sldId id="${256 + i}"/>`).join('')}</p:sldIdLst></p:presentation>` }
  slides.forEach((t, i) => (entries[`ppt/slides/slide${i + 1}.xml`] = s(t)))
  return zip(entries)
}

// checkSame dice qué difiere entre dir y lo que genera este script (null si
// nada).
function checkSame(dir) {
  const want = files()
  for (const [rel, body] of Object.entries(want)) {
    const got = read(dir, rel)
    if (!got) return `falta ${rel}`
    if (!got.equals(Buffer.from(body))) return `${rel} es distinto`
  }
  const walk = (d, pre = '') => readdirSync(join(dir, d), { withFileTypes: true }).flatMap((e) => e.isDirectory() ? walk(join(d, e.name), pre + e.name + '/') : [pre + e.name])
  const extra = walk('').filter((rel) => !(rel in want))
  return extra.length ? `sobra ${extra.join(', ')}` : null
}

// ---- Línea de órdenes ----------------------------------------------------------

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const [cmd, ...rest] = process.argv.slice(2)
  if (cmd === 'generar' && rest[0] === '--check' && rest[1]) {
    const diff = checkSame(rest[1])
    console.log(diff ?? 'al día')
    process.exit(diff ? 1 : 0)
  } else if (cmd === 'generar' && rest.length === 1) {
    generate(rest[0])
    console.log(`Banco generado en ${rest[0]}`)
  } else if (cmd === 'tareas') {
    for (const t of TASKS) console.log(`${t.n}. ${t.title}\n   ${t.prompt}\n`)
  } else if (cmd === 'verificar' && rest.length >= 1) {
    const which = rest.slice(1).map(Number)
    const res = await verify(rest[0], which.length ? which : undefined)
    for (const r of res) console.log(`${r.n}. ${TASKS[r.n - 1].title}: ${r.ok ? 'bien' : 'falla: ' + r.detail}`)
    console.log(`${res.filter((r) => r.ok).length} de ${res.length} bien`)
    process.exit(res.every((r) => r.ok) ? 0 : 1)
  } else if (cmd === '--self-test') {
    process.exit(await selfTest())
  } else {
    console.error('uso: node scripts/bench.mjs generar <carpeta> | generar --check <carpeta> | tareas | verificar <carpeta> [n…] | --self-test')
    process.exit(2)
  }
}

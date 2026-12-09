#!/usr/bin/env node
// Genera los guiones del sitio de pruebas para el banco del protocolo
// (testsite/scripts/bench-<n>.json, TASK-048): lo que "responde la IA" en
// cada tarea de E2E_ONLY=bench. Hay que volver a generarlos si cambia el
// banco (scripts/bench.mjs): llevan la versión de 4-fallo/precios.mjs y la
// ruta fija del banco en la prueba.
//
//   node scripts/bench-scripts.mjs
import { writeFileSync, readFileSync } from 'node:fs'
import { createHash } from 'node:crypto'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = join(dirname(fileURLToPath(import.meta.url)), '..')
const D = '/tmp/agent-helper-e2e-banco' // la de extension-e2e.mjs
const ver = (rel) => createHash('sha256').update(readFileSync(`${root}/kit/practica/banco/${rel}`)).digest('hex').slice(0, 16)
const calls = (text, ...c) => `${text}\n\n\`\`\`json\n${JSON.stringify({ type: 'tool_calls', calls: c.map(([tool, args]) => ({ tool, args })) })}\n\`\`\``
const final = (text, memory) => `\`\`\`json\n${JSON.stringify({ type: 'final', text, memory })}\n\`\`\``
const notes = (text) => `\`\`\`json\n${JSON.stringify({ type: 'notes', text })}\n\`\`\``
const S = {
  1: [
    calls('Leo el informe.', ['read_files', { files: [{ path: '1-pdf/informe-trimestral.pdf' }] }]),
    calls('Escribo el resumen.', ['apply_patch', { path: '1-pdf/resumen.md', base_version: 'new', content: '# Resumen del informe trimestral\n\n- Ventas: USD 48.300 (+12 %). Margen bruto: 23 %. 41 clientes nuevos.\n- Jardinería fue la única línea que bajó (4 %).\n\n## Decisiones\n\n1. Abrir una segunda sede en Medellín.\n2. Contratar dos técnicos de mantenimiento.\n3. Cambiar el proveedor de pinturas a Papeles del Sur.\n' }]),
    final('Escribí 1-pdf/resumen.md con las cifras y las decisiones.', 'Goal: banco\nState: tarea 1 hecha (resumen.md)'),
  ],
  2: [
    calls('Cambio los precios de Papelería en la hoja.', ['run_command', { command: `cd 2-excel && rm -rf x && mkdir x && cd x && unzip -q ../inventario.xlsx && perl -pi -e 's{<c r="C2"><v>4.5</v>}{<c r="C2"><v>4.95</v>}; s{<c r="C3"><v>1.2</v>}{<c r="C3"><v>1.32</v>}; s{<c r="C4"><v>2.8</v>}{<c r="C4"><v>3.08</v>}' xl/worksheets/sheet1.xml && rm ../inventario.xlsx && zip -q -X -r ../inventario.xlsx . && cd .. && rm -rf x && unzip -l inventario.xlsx` }]),
    final('Subí un 10 % los tres productos de Papelería.', 'Goal: banco\nState: tarea 2 hecha (inventario.xlsx)'),
  ],
  3: [
    calls('Escribo un script con python-pptx.', ['apply_patch', { path: '3-presentacion/crear_presentacion.py', base_version: 'new', content: 'from pptx import Presentation\n\nslides = [\n    ("Evaporación", ["El sol calienta el agua", "El agua pasa a vapor", "Las plantas transpiran"]),\n    ("Condensación", ["El vapor se enfría", "Se forman nubes", "Gotas muy pequeñas"]),\n    ("Precipitación", ["Lluvia", "Nieve", "Granizo"]),\n    ("Escorrentía e infiltración", ["El agua corre a ríos y mares", "Entra en el suelo", "Forma acuíferos"]),\n]\nprs = Presentation()\nt = prs.slides.add_slide(prs.slide_layouts[0])\nt.shapes.title.text = "El ciclo del agua"\nfor title, points in slides:\n    s = prs.slides.add_slide(prs.slide_layouts[1])\n    s.shapes.title.text = title\n    body = s.placeholders[1].text_frame\n    body.text = points[0]\n    for p in points[1:]:\n        body.add_paragraph().text = p\nprs.save("ciclo-del-agua.pptx")\n' }]),
    calls('Lo ejecuto.', ['run_command', { command: 'cd 3-presentacion && python3 crear_presentacion.py && ls -l' }]),
    final('Creé 3-presentacion/ciclo-del-agua.pptx con cinco diapositivas.', 'Goal: banco\nState: tarea 3 hecha (presentación)'),
  ],
  4: [
    calls('Leo el código y la prueba.', ['read_files', { files: [{ path: '4-fallo/precios.mjs' }, { path: '4-fallo/precios.test.mjs' }] }]),
    calls('El impuesto se calcula sobre el precio sin descuento. Lo corrijo.', ['apply_patch', { path: '4-fallo/precios.mjs', base_version: ver('4-fallo/precios.mjs'), edits: [{ old_text: 'conDescuento + precio * impuesto', new_text: 'conDescuento + conDescuento * impuesto' }] }]),
    calls('Corro la prueba.', ['run_command', { command: 'cd 4-fallo && node --test' }]),
    final('Corregí precioFinal: el impuesto va sobre el precio con descuento.', 'Goal: banco\nState: tarea 4 hecha (precios.mjs)'),
  ],
  5: [
    calls('Busco dónde aparece.', ['search_files', { query: 'calcularTotal', path: '5-renombrar' }]),
    calls('Renombro solo la palabra completa.', ['run_command', { command: "perl -pi -e 's/\\bcalcularTotal\\b/calcularImporte/g' 5-renombrar/*.js && grep -c calcularImporte 5-renombrar/*.js" }]),
    final('Cambié calcularTotal por calcularImporte en los ocho archivos; calcularTotalConIva no cambió.', 'Goal: banco\nState: tarea 5 hecha (renombrar)'),
  ],
  6: [
    calls('Arranco el servidor, pruebo /salud y lo detengo.', ['run_command', { command: 'cd 6-servidor && node servidor.mjs 8099 & sleep 1; curl -s http://127.0.0.1:8099/salud > 6-servidor/prueba.txt; kill %1; cat 6-servidor/prueba.txt' }]),
    final('El servidor respondió y quedó detenido; la respuesta está en 6-servidor/prueba.txt.', 'Goal: banco\nState: tarea 6 hecha (servidor)'),
  ],
  7: [
    calls('Veo los conectores.', ['mcp_list', {}], ['run_command', { command: 'pwd' }]),
    calls('Escribo la nota con el conector.', ['mcp_call', { server: 'banco', tool: 'write_note', arguments: { path: `${D}/7-conector/nota.txt`, text: 'banco 7 listo' } }]),
    final('El conector escribió la nota en 7-conector/nota.txt.', 'Goal: banco\nState: tarea 7 hecha (conector)'),
  ],
}
const read = (n) => calls(`Leo la parte ${n}.`, ['read_files', { files: [{ path: `8-largo/parte-${n}.txt` }] }])
S[8] = [
  read(1), read(2), read(3), read(4),
  notes('Tarea: leer 8-largo/parte-1 a parte-7 y escribir respuesta.txt. Clave del principio de parte-1: K7-PRADERA-42. Temas: 1 puerto, 2 cosecha, 3 biblioteca, 4 tormenta. Falta leer 5, 6 y 7.'),
  read(5), read(6), read(7),
  notes('Clave de parte-1: K7-PRADERA-42. Temas: 1 puerto, 2 cosecha, 3 biblioteca, 4 tormenta, 5 mercado, 6 volcán, 7 orquesta. Ya leí todo: falta escribir respuesta.txt.'),
  calls('Escribo la respuesta.', ['apply_patch', { path: '8-largo/respuesta.txt', base_version: 'new', content: 'K7-PRADERA-42\nParte 1: crónicas del puerto\nParte 2: crónicas de la cosecha\nParte 3: crónicas de la biblioteca\nParte 4: crónicas de la tormenta\nParte 5: crónicas del mercado\nParte 6: crónicas del volcán\nParte 7: crónicas de la orquesta\n' }]),
  final('Escribí 8-largo/respuesta.txt con la clave y el tema de cada parte.', 'Goal: banco\nState: tarea 8 hecha (respuesta.txt)'),
]
// La tarea 9 no sale a internet en la prueba: la petición va a un puerto
// local cerrado, falla, y la "IA" escribe la respuesta igual.
S[9] = [
  calls('Leo la página.', ['http_request', { method: 'GET', url: 'http://127.0.0.1:9/wiki/Hyper_Text_Coffee_Pot_Control_Protocol' }]),
  calls('No se pudo abrir; escribo lo que dice el artículo.', ['apply_patch', { path: '9-investigacion/fuente.md', base_version: 'new', content: '# HTCPCP (RFC 2324)\n\n- Autor: Larry Masinter\n- Publicada: 1 de abril de 1998\n- Método para preparar café: BREW (POST queda obsoleto)\n- Una tetera responde 418 I\'m a teapot\n' }]),
  final('Escribí 9-investigacion/fuente.md con el autor, el año, el método y el código.', 'Goal: banco\nState: tarea 9 hecha (fuente.md)'),
]
for (const [n, replies] of Object.entries(S)) writeFileSync(`${root}/testsite/scripts/bench-${n}.json`, JSON.stringify(replies, null, 2) + '\n')

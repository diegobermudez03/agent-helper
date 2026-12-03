// Markdown de las respuestas de la IA en el panel (títulos, listas, tablas,
// código, citas, negrita, cursiva, enlaces). El texto viene del chat del
// proveedor, así que nunca se interpreta como HTML: todo se arma con nodos
// del DOM y texto, y los enlaces solo pueden ser http, https o mailto.
// Expone self.renderMarkdown(text) → DocumentFragment.
;(() => {
  const el = (tag, attrs, kids) => {
    const e = document.createElement(tag)
    for (const [k, v] of Object.entries(attrs ?? {})) e.setAttribute(k, v)
    if (kids) e.append(...kids)
    return e
  }

  // ---- En línea ---------------------------------------------------------

  // Cada patrón: expresión (con la bandera y para buscar desde una posición)
  // y cómo convertir lo encontrado en nodos.
  const INLINE = [
    { re: /`([^`\n]+)`/y, make: (m) => [el('code', {}, [m[1]])] },
    { re: /\*\*(?=\S)([\s\S]*?\S)\*\*/y, make: (m) => [el('strong', {}, inline(m[1]))] },
    { re: /__(?=\S)([\s\S]*?\S)__(?!\w)/y, make: (m) => [el('strong', {}, inline(m[1]))] },
    { re: /~~(?=\S)([\s\S]*?\S)~~/y, make: (m) => [el('del', {}, inline(m[1]))] },
    { re: /\*(?=[^\s*])([^*\n]*?[^\s*])\*/y, make: (m) => [el('em', {}, inline(m[1]))] },
    { re: /_(?=[^\s_])([^_\n]*?[^\s_])_(?!\w)/y, make: (m) => [el('em', {}, inline(m[1]))], wordStart: true },
    {
      re: /\[([^\]\n]+)\]\(([^)\s]+)\)/y,
      make: (m) => {
        const url = safeURL(m[2])
        return url ? [el('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, inline(m[1]))] : null
      },
    },
    {
      re: /https?:\/\/[^\s<>()]+[^\s<>().,;:!?'"]/y,
      make: (m) => {
        const url = safeURL(m[0])
        return url ? [el('a', { href: url, target: '_blank', rel: 'noopener noreferrer' }, [m[0]])] : null
      },
      wordStart: true,
    },
  ]
  const STARTS = new Set(['`', '*', '_', '~', '[', 'h'])

  function safeURL(raw) {
    try {
      const u = new URL(raw)
      return ['http:', 'https:', 'mailto:'].includes(u.protocol) ? u.href : null
    } catch {
      return null
    }
  }

  // inline convierte una línea (o varias, unidas con \n) en nodos.
  function inline(text) {
    const out = []
    let plain = ''
    const flush = () => {
      if (plain) out.push(document.createTextNode(plain))
      plain = ''
    }
    for (let i = 0; i < text.length; ) {
      const ch = text[i]
      if (ch === '\\' && i + 1 < text.length && /[\\`*_~[\]()#|>-]/.test(text[i + 1])) {
        plain += text[i + 1]
        i += 2
        continue
      }
      if (ch === '\n') {
        flush()
        out.push(el('br'))
        i++
        continue
      }
      let done = false
      if (STARTS.has(ch)) {
        for (const p of INLINE) {
          if (p.wordStart && i > 0 && /\w/.test(text[i - 1])) continue
          p.re.lastIndex = i
          const m = p.re.exec(text)
          if (!m) continue
          const nodes = p.make(m)
          if (!nodes) continue
          flush()
          out.push(...nodes)
          i += m[0].length
          done = true
          break
        }
      }
      if (!done) {
        plain += ch
        i++
      }
    }
    flush()
    return out
  }

  // ---- Bloques ----------------------------------------------------------

  const FENCE = /^ {0,3}(```|~~~)\s*([\w+-]*)\s*$/
  const HEADING = /^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$/
  const RULE = /^ {0,3}([-*_])(\s*\1){2,}\s*$/
  const QUOTE = /^ {0,3}>\s?(.*)$/
  const ITEM = /^(\s*)([-*+]|\d{1,9}[.)])\s+(.*)$/
  const TABLE_SEP = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/

  const cells = (line) => {
    let s = line.trim()
    if (s.startsWith('|')) s = s.slice(1)
    if (s.endsWith('|') && !s.endsWith('\\|')) s = s.slice(0, -1)
    return s.split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, '|'))
  }

  function blocks(lines) {
    const out = []
    let i = 0
    let para = []
    const endPara = () => {
      if (para.length) out.push(el('p', {}, inline(para.join('\n'))))
      para = []
    }
    while (i < lines.length) {
      const line = lines[i]
      let m
      if (!line.trim()) {
        endPara()
        i++
      } else if ((m = FENCE.exec(line))) {
        endPara()
        const code = []
        for (i++; i < lines.length && !new RegExp('^ {0,3}' + m[1] + '\\s*$').test(lines[i]); i++) code.push(lines[i])
        i++
        out.push(el('pre', {}, [el('code', {}, [code.join('\n')])]))
      } else if ((m = HEADING.exec(line))) {
        endPara()
        // En el panel, los títulos van pequeños: # → h3 … ###### → h6.
        const level = Math.min(6, m[1].length + 2)
        out.push(el('h' + level, {}, inline(m[2])))
        i++
      } else if (RULE.test(line) && !para.length) {
        out.push(el('hr'))
        i++
      } else if (QUOTE.test(line)) {
        endPara()
        const quoted = []
        for (; i < lines.length && (m = QUOTE.exec(lines[i])); i++) quoted.push(m[1])
        out.push(el('blockquote', {}, blocks(quoted)))
      } else if (line.includes('|') && i + 1 < lines.length && TABLE_SEP.test(lines[i + 1]) && lines[i + 1].includes('-')) {
        endPara()
        const head = cells(line)
        const rows = []
        for (i += 2; i < lines.length && lines[i].includes('|') && lines[i].trim(); i++) rows.push(cells(lines[i]))
        const table = el('table', {}, [
          el('thead', {}, [el('tr', {}, head.map((c) => el('th', {}, inline(c))))]),
          el('tbody', {}, rows.map((r) => el('tr', {}, head.map((_, j) => el('td', {}, inline(r[j] ?? ''))))),),
        ])
        out.push(el('div', { class: 'table' }, [table]))
      } else if ((m = ITEM.exec(line)) && (!para.length || m[1] === '')) {
        endPara()
        const [list, next] = listAt(lines, i)
        out.push(list)
        i = next
      } else {
        para.push(line.trim())
        i++
      }
    }
    endPara()
    return out
  }

  // listAt lee una lista desde lines[i]; los elementos más sangrados forman
  // listas anidadas. Devuelve la lista y la línea siguiente.
  function listAt(lines, i) {
    const first = ITEM.exec(lines[i])
    const indent = first[1].length
    const ordered = /\d/.test(first[2])
    const list = el(ordered ? 'ol' : 'ul')
    if (ordered && parseInt(first[2], 10) !== 1) list.setAttribute('start', String(parseInt(first[2], 10)))
    while (i < lines.length) {
      const m = ITEM.exec(lines[i])
      if (!m || m[1].length < indent || /\d/.test(m[2]) !== ordered) break
      if (m[1].length > indent) {
        const [sub, next] = listAt(lines, i)
        ;(list.lastElementChild ?? list).append(sub)
        i = next
        continue
      }
      const text = [m[3]]
      for (i++; i < lines.length && lines[i].trim() && !ITEM.exec(lines[i]) && /^\s{2,}/.test(lines[i]); i++) text.push(lines[i].trim())
      list.append(el('li', {}, inline(text.join('\n'))))
    }
    return [list, i]
  }

  self.renderMarkdown = (text) => {
    const frag = document.createDocumentFragment()
    frag.append(...blocks(String(text ?? '').replace(/\r\n?/g, '\n').split('\n')))
    return frag
  }
})()

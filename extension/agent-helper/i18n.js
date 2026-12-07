// Idiomas de la interfaz (ADR-0048, TASK-072). Lo comparten el service
// worker, el panel lateral y los scripts de contenido; expone self.AHI18n.
//
// Los catálogos son los de Chrome (_locales/<código>/messages.json, que
// también usa el manifiesto), pero el idioma lo elige la persona en Ayuda
// (chrome.storage.local.uiLanguage: 'auto' o uno de LANGS), así que no se usa
// chrome.i18n.getMessage. Respaldo: inglés.
//
// - t(clave, parámetros): parámetros con nombre ({file}); si hay `count`
//   numérico, busca clave_one / clave_other según Intl.PluralRules.
// - tn(clave, parámetros): igual, pero los parámetros pueden ser nodos del
//   DOM; devuelve una lista de textos y nodos para append().
// - date(ms), time(ms), num(n): con Intl en el idioma elegido.
//
// Los scripts de contenido no pueden leer archivos de la extensión sin
// declararlos accesibles a la página (lo que dejaría a la página detectar la
// extensión): piden los catálogos al service worker ({type: 'i18n'}).
;(() => {
  const LANGS = ['en', 'es', 'pt_BR', 'fr']
  const BCP47 = { en: 'en', es: 'es', pt_BR: 'pt-BR', fr: 'fr' }

  // Idioma del catálogo para una preferencia: uno de LANGS, o el de Chrome.
  function resolve(pref, chromeLang) {
    if (LANGS.includes(pref)) return pref
    const l = String(chromeLang || '').toLowerCase()
    if (l.startsWith('es')) return 'es'
    if (l.startsWith('pt')) return 'pt_BR'
    if (l.startsWith('fr')) return 'fr'
    return 'en'
  }

  let lang = 'en'
  let pref = 'auto'
  let messages = {}
  let fallback = {}
  const listeners = new Set()
  const inContent = typeof window !== 'undefined' && location.protocol !== 'chrome-extension:'

  async function readCatalog(code) {
    const r = await fetch(chrome.runtime.getURL(`_locales/${code}/messages.json`))
    const json = await r.json()
    const out = {}
    for (const [k, v] of Object.entries(json)) out[k] = v.message
    return out
  }

  // Lo que necesita un contexto para traducir (el service worker lo da a
  // los scripts de contenido).
  async function catalogs() {
    const p = (await chrome.storage.local.get('uiLanguage')).uiLanguage || 'auto'
    const code = resolve(p, chrome.i18n.getUILanguage())
    const en = await readCatalog('en')
    return { pref: p, lang: code, messages: code === 'en' ? en : await readCatalog(code), fallback: en }
  }

  async function load() {
    const data = inContent ? await chrome.runtime.sendMessage({ type: 'i18n' }) : await catalogs()
    if (!data?.messages) throw new Error('no language catalog')
    ;({ pref, lang, messages, fallback } = data)
    return lang
  }

  // Al cambiar el idioma en Ayuda, cada contexto recarga su catálogo y avisa.
  if (!(typeof window === 'undefined')) {
    chrome.storage.onChanged.addListener((changes, area) => {
      if (area !== 'local' || !changes.uiLanguage) return
      load().then(() => { for (const fn of listeners) fn(lang) }, () => {})
    })
  }

  const numFmt = () => new Intl.NumberFormat(BCP47[lang])

  function lookup(key, params) {
    const count = params?.count
    if (typeof count === 'number') {
      const cat = new Intl.PluralRules(BCP47[lang]).select(count)
      for (const cat2 of [cat, 'other']) {
        const k = `${key}_${cat2}`
        if (messages[k] != null) return messages[k]
      }
      for (const cat2 of [new Intl.PluralRules('en').select(count), 'other']) {
        const k = `${key}_${cat2}`
        if (fallback[k] != null) return fallback[k]
      }
    }
    return messages[key] ?? fallback[key] ?? key
  }

  const show = (v) => (typeof v === 'number' ? numFmt().format(v) : v == null ? '' : String(v))

  function t(key, params) {
    return lookup(key, params).replace(/\{(\w+)\}/g, (m, name) => (params && name in params ? show(params[name]) : m))
  }

  function tn(key, params) {
    const out = []
    const text = lookup(key, params)
    let last = 0
    for (const m of text.matchAll(/\{(\w+)\}/g)) {
      if (m.index > last) out.push(text.slice(last, m.index))
      const v = params?.[m[1]]
      out.push(v != null && typeof v === 'object' ? v : show(v ?? m[0]))
      last = m.index + m[0].length
    }
    if (last < text.length) out.push(text.slice(last))
    return out
  }

  self.AHI18n = {
    LANGS,
    resolve,
    catalogs,
    load,
    t,
    tn,
    get lang() { return lang },
    get pref() { return pref },
    get locale() { return BCP47[lang] },
    onChange(fn) { listeners.add(fn) },
    date: (ms) => (ms ? new Date(ms).toLocaleString(BCP47[lang], { dateStyle: 'short', timeStyle: 'short' }) : ''),
    time: (ms) => new Date(ms).toLocaleTimeString(BCP47[lang], { hour: '2-digit', minute: '2-digit' }),
    num: (n) => numFmt().format(n),
  }
})()

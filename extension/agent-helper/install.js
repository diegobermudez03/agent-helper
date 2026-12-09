// Asistente de instalación: qué falta para hablar con el motor (TASK-081,
// ADR-0047 puntos 2 a 4). Lógica pura, sin DOM ni chrome.*: el panel la usa y
// scripts/install-check.mjs la prueba con Node.
//
// La extensión nunca descarga ni ejecuta nada por su cuenta: solo muestra el
// enlace al artefacto de la plataforma. Sin consultar GitHub ni otro servidor:
// las versiones mínima y recomendada viajan con la extensión.
(() => {
  // Versión mínima compatible del motor (por debajo, hay que actualizar) y la
  // recomendada (por debajo, una línea con el enlace). Se comparan sin el
  // sufijo `-dev+…`.
  const MIN_ENGINE = '0.1.0'
  const RECOMMENDED_ENGINE = '0.1.0'

  const RELEASES = 'https://github.com/diegobermudez03/agent-helper/releases'
  const ISSUES = 'https://github.com/diegobermudez03/agent-helper/issues/new/choose'

  // Plataformas con artefacto (nombres de ADR-0047 punto 8; los definitivos los
  // fija TASK-080, que solo publica los de plataformas validadas). Clave:
  // `chrome.runtime.getPlatformInfo()` → `${os}-${arch}`.
  const ARTIFACTS = {
    'win-x86-64': { system: 'windows', file: 'agent-helper-windows-amd64-setup.exe' },
    'mac-arm64': { system: 'mac', file: 'agent-helper-darwin-arm64.pkg' },
    'mac-x86-64': { system: 'mac', file: 'agent-helper-darwin-amd64.pkg' },
  }

  // Compara versiones x.y.z (lo que siga a un guion o un + no cuenta).
  function cmpVersion(a, b) {
    const parts = (v) => String(v).split(/[-+]/)[0].split('.').map((n) => Number(n) || 0)
    const [x, y] = [parts(a), parts(b)]
    for (let i = 0; i < Math.max(x.length, y.length); i++) {
      const d = (x[i] ?? 0) - (y[i] ?? 0)
      if (d) return Math.sign(d)
    }
    return 0
  }

  // El artefacto de una plataforma (`{os, arch}` de getPlatformInfo) o null.
  function artifactFor(platform) {
    const a = platform && ARTIFACTS[`${platform.os}-${platform.arch}`]
    if (!a) return null
    return { ...a, url: `${RELEASES}/download/v${RECOMMENDED_ENGINE}/${a.file}` }
  }

  // Motivo de un fallo al conectar (lo pone el service worker a partir del
  // mensaje de Chrome, ver background.js) → caso del asistente.
  const BY_REASON = {
    host_not_found: 'not_installed',
    host_forbidden: 'forbidden',
    host_exited: 'host_exited',
    engine_down: 'engine_down',
  }

  // Casos que tapan el panel hasta resolverse. `update_recommended` no: es una
  // línea en el estado.
  const BLOCKING = new Set(['not_installed', 'forbidden', 'host_exited', 'engine_down', 'incompatible', 'update_required', 'unsupported_os', 'unsupported_arch'])

  // Dado el último intento de hablar con el motor, el caso en que estamos.
  //   error: {code, reason} del fallo, o null si el host respondió.
  //   info: la respuesta de host.info, o null.
  //   platform: getPlatformInfo(), o null si no se pudo leer.
  // Devuelve '' si todo está bien.
  function classify({ error, info, platform }) {
    if (error) {
      // Sin artefacto para este sistema, no hay nada que descargar: se dice.
      if (platform && !artifactFor(platform)) {
        const known = platform.os === 'win' || platform.os === 'mac'
        return known ? 'unsupported_arch' : 'unsupported_os'
      }
      if (error.code === 'protocol_mismatch') return 'incompatible'
      return BY_REASON[error.reason] ?? ''
    }
    if (!info?.engine) return ''
    if (cmpVersion(info.engine, MIN_ENGINE) < 0) return 'update_required'
    if (cmpVersion(info.engine, RECOMMENDED_ENGINE) < 0) return 'update_recommended'
    return ''
  }

  // Clasifica el mensaje de Chrome cuando el puerto se cierra antes del saludo
  // (los textos son los de Chrome en inglés; se confirman en Windows en
  // TASK-045).
  function reasonFromChrome(message) {
    const m = String(message ?? '')
    if (/not found/i.test(m)) return 'host_not_found'
    if (/forbidden/i.test(m)) return 'host_forbidden'
    // "Native host has exited." y "Error when communicating with the native
    // messaging host." significan que el host no arrancó o murió al instante.
    return 'host_exited'
  }

  self.AHInstall = { MIN_ENGINE, RECOMMENDED_ENGINE, RELEASES, ISSUES, ARTIFACTS, BLOCKING, cmpVersion, artifactFor, classify, reasonFromChrome }
})()

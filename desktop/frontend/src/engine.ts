// Acceso al motor desde la UI: re-exporta los bindings generados y añade
// textos y utilidades de presentación.
import { EngineService } from '../bindings/github.com/diegobermudez03/agent-helper/desktop'
import type {
  Action,
  Chat,
  Project,
  Provider,
  ProvidersResult,
  Run,
  RunDetail,
} from '../bindings/github.com/diegobermudez03/agent-helper/engine/api'
import type { Status } from '../bindings/github.com/diegobermudez03/agent-helper/engine/enginelink'

export { EngineService }
export type { Action, Chat, Project, Provider, ProvidersResult, Run, RunDetail, Status }

export const TERMINAL = new Set(['completed', 'cancelled', 'failed'])

export function isTerminal(state: string | undefined): boolean {
  return state !== undefined && TERMINAL.has(state)
}

export const STATE_LABEL: Record<string, string> = {
  created: 'En cola',
  running: 'Trabajando…',
  awaiting_approval: 'Espera tu aprobación',
  awaiting_reply: 'Espera la respuesta del chat',
  paused: 'En pausa',
  indeterminate: 'Necesita tu revisión',
  completed: 'Terminada',
  cancelled: 'Cancelada',
  failed: 'Falló',
}

export const TOOL_LABEL: Record<string, string> = {
  list_dir: 'Listar carpeta',
  read_file: 'Leer archivo',
  read_files: 'Leer archivos',
  search_files: 'Buscar en archivos',
  find_files: 'Buscar archivos por nombre',
  apply_patch: 'Editar archivo',
  run_command: 'Ejecutar comando',
  read_command_output: 'Leer salida de un comando',
  read_more: 'Leer el resto de un resultado',
}

// argsSummary muestra el dato más útil de los argumentos de una herramienta.
export function argsSummary(args: string): string {
  try {
    const v = JSON.parse(args) as Record<string, unknown>
    const parts: string[] = []
    for (const key of ['path', 'query', 'pattern', 'command', 'cwd', 'output_id', 'id']) {
      const x = v[key]
      if (x === undefined || x === null || x === '') continue
      parts.push(Array.isArray(x) ? x.join(' ') : String(x))
    }
    if (typeof v.start_line === 'number') {
      parts.push(`líneas ${v.start_line}${typeof v.end_line === 'number' ? `–${v.end_line}` : '+'}`)
    }
    return parts.join(' · ') || args
  } catch {
    return args
  }
}

export function errorText(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  if (err && typeof err === 'object' && 'message' in err) return String((err as { message: unknown }).message)
  return JSON.stringify(err)
}

export function duration(ms: number): string {
  if (ms < 1000) return `${ms} ms`
  const s = Math.round(ms / 1000)
  if (s < 60) return `${s} s`
  return `${Math.floor(s / 60)} min ${s % 60} s`
}

// providerLabel traduce "ollama:qwen" o "script:demo" a un texto corto.
export function providerLabel(id: string): string {
  const [kind, ...rest] = id.split(':')
  const name = rest.join(':')
  if (kind === 'ollama') return `Ollama · ${name}`
  if (kind === 'script') return `Simulado · ${name}`
  return id
}

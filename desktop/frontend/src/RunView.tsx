import { useState } from 'react'
import {
  type Action,
  type Run,
  type RunDetail,
  EngineService,
  STATE_LABEL,
  TOOL_LABEL,
  argsSummary,
  duration,
  errorText,
  isTerminal,
} from './engine'
import { usePoll } from './usePoll'

// RunView muestra una ejecución: el mensaje del usuario, el progreso, los
// diffs con su aprobación y la respuesta final. Consulta al motor mientras la
// ejecución no termina.
export function RunView({ run, onChanged }: { run: Run; onChanged: () => void }) {
  const live = !isTerminal(run.state) || run.driving
  const detail = usePoll<RunDetail>(run.id, () => EngineService.GetRun(run.id), 500, live)
  const d = detail.data
  const r = d?.run ?? run
  const actions = d?.actions ?? []
  const [busy, setBusy] = useState(false)
  const [actionError, setActionError] = useState<string>()

  const act = (fn: () => Promise<unknown>) => {
    setBusy(true)
    setActionError(undefined)
    fn()
      .catch((err: unknown) => setActionError(errorText(err)))
      .finally(() => {
        setBusy(false)
        detail.refresh()
        onChanged()
      })
  }

  const terminal = isTerminal(r.state)
  return (
    <article className="run" data-testid="run" data-state={r.state}>
      <div className="bubble user">{r.goal}</div>

      <div className="run-status">
        <span className={`badge state-${r.state}`}>{STATE_LABEL[r.state] ?? r.state}</span>
        <span className="muted">
          {r.step_count} {r.step_count === 1 ? 'paso' : 'pasos'} · {duration(r.active_ms)}
          {d && d.contract_errors > 0 && ` · ${d.contract_errors} ${d.contract_errors === 1 ? 'respuesta corregida' : 'respuestas corregidas'}`}
        </span>
        {!terminal && (
          <button className="danger small" disabled={busy} onClick={() => act(() => EngineService.Cancel(r.id))}>
            Cancelar
          </button>
        )}
      </div>

      {actions.length > 0 && (
        <ol className="actions">
          {actions.map((a) => (
            <ActionRow key={a.id} action={a} runId={r.id} busy={busy || r.state === 'cancelled'} act={act} />
          ))}
        </ol>
      )}

      {(r.state === 'paused' || r.state === 'failed') && r.reason && (
        <p className="notice warn">
          {r.state === 'paused' ? 'En pausa: ' : 'Se detuvo: '}
          {r.reason}
        </p>
      )}
      {r.driver_error && !terminal && <p className="notice warn">El motor no pudo continuar: {r.driver_error}</p>}
      {!terminal && !r.driving && (r.state === 'paused' || r.driver_error) && (
        <button className="small" disabled={busy} onClick={() => act(() => EngineService.Resume(r.id))}>
          Reintentar
        </button>
      )}
      {r.state === 'completed' && <div className="bubble agent" data-testid="final">{r.final_text}</div>}
      {actionError && <p className="notice error">{actionError}</p>}
      {detail.error && <p className="notice error">No se pudo leer la ejecución: {detail.error}</p>}
    </article>
  )
}

function ActionRow({
  action: a,
  runId,
  busy,
  act,
}: {
  action: Action
  runId: string
  busy: boolean
  act: (fn: () => Promise<unknown>) => void
}) {
  const label = TOOL_LABEL[a.tool] ?? a.tool
  const result = a.status === 'ok' ? a.output : a.error
  return (
    <li className={`action action-${a.state} status-${a.status ?? 'none'}`}>
      <div className="action-head">
        <span className="action-icon" aria-hidden>
          {icon(a)}
        </span>
        <span className="action-tool">{label}</span>
        <span className="action-args mono">{argsSummary(a.args)}</span>
      </div>

      {a.proposal && (
        <div className="proposal">
          <div className="proposal-head">
            <span className="mono">{a.proposal.path}</span>
            {a.proposal.create && <span className="badge">archivo nuevo</span>}
            <span className="add">+{a.proposal.added}</span>
            <span className="del">−{a.proposal.removed}</span>
          </div>
          <DiffView diff={a.proposal.diff} />
          {a.state === 'awaiting_approval' && (
            <div className="decide">
              <button className="primary" disabled={busy} data-testid="approve" onClick={() => act(() => EngineService.Decide(runId, a.id, true))}>
                Aprobar y aplicar
              </button>
              <button disabled={busy} data-testid="reject" onClick={() => act(() => EngineService.Decide(runId, a.id, false))}>
                Rechazar
              </button>
            </div>
          )}
          {a.state === 'approved' && <p className="muted small-text">Aprobado; aplicando…</p>}
        </div>
      )}

      {a.command && a.state !== 'done' && (
        <div className="proposal">
          <div className="proposal-head">
            <span className="mono">{a.command.dir}</span>
          </div>
          <pre className="mono">{a.command.command}</pre>
          {a.state === 'awaiting_approval' && (
            <div className="decide">
              <button className="primary" disabled={busy} data-testid="approve" onClick={() => act(() => EngineService.Decide(runId, a.id, true))}>
                Ejecutar
              </button>
              <button disabled={busy} data-testid="reject" onClick={() => act(() => EngineService.Decide(runId, a.id, false))}>
                Rechazar
              </button>
            </div>
          )}
        </div>
      )}

      {a.state === 'indeterminate' && (
        <div className="indeterminate">
          <p>
            El motor perdió el rastro de esta acción y no sabe si tuvo efecto. Revisa el resultado y dile qué pasó; no se
            repetirá sola.
          </p>
          <div className="decide">
            <button disabled={busy} onClick={() => act(() => EngineService.Resolve(runId, a.id, true))}>
              Sí se aplicó
            </button>
            <button disabled={busy} onClick={() => act(() => EngineService.Resolve(runId, a.id, false))}>
              No se aplicó
            </button>
          </div>
        </div>
      )}

      {result && a.tool !== 'apply_patch' && (
        <details className="action-output">
          <summary>{a.status === 'ok' ? 'Resultado' : a.status === 'denied' ? 'Denegado' : 'Error'}{a.truncated && ' (recortado)'}</summary>
          <pre>{result}</pre>
        </details>
      )}
      {result && a.tool === 'apply_patch' && a.status !== 'ok' && <p className="muted small-text">{result}</p>}
    </li>
  )
}

function icon(a: Action): string {
  switch (a.state) {
    case 'done':
      return a.status === 'ok' ? '✓' : a.status === 'denied' ? '⊘' : '✕'
    case 'awaiting_approval':
      return '?'
    case 'indeterminate':
      return '!'
    case 'started':
    case 'approved':
      return '…'
    default:
      return '·'
  }
}

// DiffView pinta un diff unificado con colores por línea.
export function DiffView({ diff }: { diff: string }) {
  const lines = diff.replace(/\n$/, '').split('\n')
  return (
    <pre className="diff" data-testid="diff">
      {lines.map((line, i) => {
        let cls = ''
        if (line.startsWith('+++') || line.startsWith('---')) cls = 'file'
        else if (line.startsWith('@@')) cls = 'hunk'
        else if (line.startsWith('+')) cls = 'add'
        else if (line.startsWith('-')) cls = 'del'
        return (
          <span key={i} className={cls}>
            {line}
            {'\n'}
          </span>
        )
      })}
    </pre>
  )
}

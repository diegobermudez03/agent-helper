import { useCallback, useEffect, useState } from 'react'
import { EngineService } from '../bindings/github.com/diegobermudez03/agent-helper/desktop'
import type { Status } from '../bindings/github.com/diegobermudez03/agent-helper/desktop/internal/enginelink'

type View =
  | { kind: 'loading' }
  | { kind: 'ok'; status: Status }
  | { kind: 'error'; message: string }

function App() {
  const [view, setView] = useState<View>({ kind: 'loading' })

  const check = useCallback(() => {
    setView({ kind: 'loading' })
    EngineService.Status()
      .then((status) => setView({ kind: 'ok', status }))
      .catch((err: unknown) => setView({ kind: 'error', message: errorText(err) }))
  }, [])

  useEffect(check, [check])

  return (
    <main className="shell">
      <h1>Agent Helper</h1>
      <section className="card" aria-live="polite">
        <h2>Motor local</h2>
        {view.kind === 'loading' && <p className="muted">Conectando con el motor…</p>}
        {view.kind === 'error' && (
          <p className="error" data-testid="engine-error">No se pudo conectar: {view.message}</p>
        )}
        {view.kind === 'ok' && (
          <dl>
            <dt>Versión</dt>
            <dd data-testid="engine-version">{view.status.engine}</dd>
            <dt>Protocolo</dt>
            <dd>{view.status.protocol}</dd>
            <dt>Proceso</dt>
            <dd>
              pid {view.status.pid} · {view.status.launched ? 'lanzado por la app' : 'ya estaba corriendo'}
            </dd>
            <dt>Socket</dt>
            <dd className="mono">{view.status.socket}</dd>
          </dl>
        )}
        <button onClick={check} disabled={view.kind === 'loading'}>
          Comprobar de nuevo
        </button>
      </section>
    </main>
  )
}

function errorText(err: unknown): string {
  if (err instanceof Error) return err.message
  if (typeof err === 'string') return err
  return JSON.stringify(err)
}

export default App

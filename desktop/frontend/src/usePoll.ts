import { useCallback, useEffect, useRef, useState } from 'react'
import { errorText } from './engine'

export type Poll<T> = {
  data: T | undefined
  error: string | undefined
  refresh: () => void
}

// usePoll llama a fetch al montar, cada intervalMs mientras active sea true y
// cuando se pide refresh(). Las respuestas que llegan después de desmontar o
// de cambiar key se descartan: así una consulta del chat anterior nunca pinta
// en el chat actual.
export function usePoll<T>(key: string, fetch: () => Promise<T>, intervalMs: number, active = true): Poll<T> {
  const [state, setState] = useState<{ key: string; data?: T; error?: string }>({ key })
  const fetchRef = useRef(fetch)
  fetchRef.current = fetch
  const [tick, setTick] = useState(0)
  const refresh = useCallback(() => setTick((t) => t + 1), [])

  useEffect(() => {
    let alive = true
    let timer: ReturnType<typeof setTimeout> | undefined
    const run = () => {
      fetchRef
        .current()
        .then((data) => alive && setState({ key, data }))
        .catch((err: unknown) => alive && setState((s) => ({ key, data: s.key === key ? s.data : undefined, error: errorText(err) })))
        .finally(() => {
          if (alive && active) timer = setTimeout(run, intervalMs)
        })
    }
    run()
    return () => {
      alive = false
      if (timer) clearTimeout(timer)
    }
  }, [key, intervalMs, active, tick])

  const current = state.key === key
  return { data: current ? state.data : undefined, error: current ? state.error : undefined, refresh }
}

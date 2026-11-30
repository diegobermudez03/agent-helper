import { useCallback, useEffect, useRef, useState } from 'react'
import {
  type Chat,
  type Project,
  type ProvidersResult,
  type Run,
  type Status,
  EngineService,
  STATE_LABEL,
  errorText,
  isTerminal,
  providerLabel,
} from './engine'
import { RunView } from './RunView'
import { usePoll } from './usePoll'

type Engine = { kind: 'loading' } | { kind: 'ok'; status: Status } | { kind: 'error'; message: string }

// Preferencias de vista por equipo (no datos: esos viven en el motor).
function remembered(key: string): string | undefined {
  try {
    return localStorage.getItem(key) ?? undefined
  } catch {
    return undefined
  }
}

function remember(key: string, value: string | undefined) {
  try {
    if (value) localStorage.setItem(key, value)
    else localStorage.removeItem(key)
  } catch {
    // sin almacenamiento: solo se pierde la preferencia
  }
}

export default function App() {
  const [engine, setEngine] = useState<Engine>({ kind: 'loading' })
  const check = useCallback(() => {
    setEngine({ kind: 'loading' })
    EngineService.Status()
      .then((status) => setEngine({ kind: 'ok', status }))
      .catch((err: unknown) => setEngine({ kind: 'error', message: errorText(err) }))
  }, [])
  useEffect(check, [check])

  if (engine.kind !== 'ok') {
    return (
      <main className="center">
        <section className="card" aria-live="polite">
          <h1>Agent Helper</h1>
          {engine.kind === 'loading' && <p className="muted">Conectando con el motor local…</p>}
          {engine.kind === 'error' && (
            <>
              <p className="error" data-testid="engine-error">
                No se pudo conectar con el motor: {engine.message}
              </p>
              <button onClick={check}>Reintentar</button>
            </>
          )}
        </section>
      </main>
    )
  }
  return <Workspace status={engine.status} />
}

function Workspace({ status }: { status: Status }) {
  const projects = usePoll<Project[]>('projects', async () => (await EngineService.Projects()) ?? [], 5000)
  const [projectId, setProjectId] = useState<string | undefined>(() => remembered('project'))
  const [addError, setAddError] = useState<string>()

  const list = projects.data ?? []
  const project = list.find((p) => p.id === projectId) ?? list[0]

  const selectProject = (id: string) => {
    setProjectId(id)
    remember('project', id)
  }

  const addProject = async () => {
    setAddError(undefined)
    try {
      const root = await EngineService.PickFolder()
      if (!root) return
      const p = await EngineService.AddProject(root)
      projects.refresh()
      selectProject(p.id)
    } catch (err) {
      setAddError(errorText(err))
    }
  }

  return (
    <div className="layout">
      <aside className="sidebar">
        <div className="drag" />
        <h2>Proyectos</h2>
        <ul className="projects">
          {list.map((p) => (
            <li key={p.id}>
              <button className={`project ${p.id === project?.id ? 'selected' : ''}`} title={p.root} onClick={() => selectProject(p.id)}>
                <span className="project-name">{p.name}</span>
                <span className="project-root mono">{p.root}</span>
              </button>
            </li>
          ))}
        </ul>
        <button className="add" onClick={addProject}>
          + Agregar carpeta
        </button>
        {addError && <p className="notice error">{addError}</p>}
        {projects.error && <p className="notice error">{projects.error}</p>}
        <footer className="engine muted" title={status.socket}>
          Motor {status.engine} · pid {status.pid}
        </footer>
      </aside>
      {project ? (
        <ProjectView key={project.id} project={project} />
      ) : (
        <section className="main empty">
          <div className="drag" />
          <div className="empty-state">
            <h1>Agent Helper</h1>
            <p className="muted">Agrega una carpeta para empezar. El agente solo lee y propone cambios dentro de ella.</p>
            <button className="primary" onClick={addProject}>
              Agregar carpeta
            </button>
          </div>
        </section>
      )}
    </div>
  )
}

function ProjectView({ project }: { project: Project }) {
  const chats = usePoll<Chat[]>(`chats:${project.id}`, async () => (await EngineService.Chats(project.id)) ?? [], 1500)
  const providers = usePoll<ProvidersResult>('providers', () => EngineService.Providers(), 15000)
  const memoryKey = `chat:${project.id}`
  const [chatId, setChatId] = useState<string | undefined>(() => remembered(memoryKey))
  const [creating, setCreating] = useState(false)

  const list = chats.data ?? []
  const chat = list.find((c) => c.id === chatId) ?? list[list.length - 1]

  const selectChat = (id: string) => {
    setChatId(id)
    remember(memoryKey, id)
  }

  return (
    <section className="main">
      <header className="header">
        <div className="drag" />
        <div className="header-row">
          <span className="crumb">{project.name}</span>
          <span className="sep">/</span>
          {list.length > 0 ? (
            <select
              className="chat-select"
              aria-label="Chat"
              data-testid="chat-select"
              value={chat?.id ?? ''}
              onChange={(e) => selectChat(e.target.value)}
            >
              {list.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.active_run_id ? '● ' : ''}
                  {c.title}
                  {c.active_run_state ? ` — ${STATE_LABEL[c.active_run_state] ?? c.active_run_state}` : ''}
                </option>
              ))}
            </select>
          ) : (
            <span className="muted">sin chats</span>
          )}
          {chat && <span className="badge provider">{providerLabel(chat.provider)}</span>}
          <span className="grow" />
          <button onClick={() => setCreating((v) => !v)} data-testid="new-chat">
            {creating ? 'Cerrar' : '+ Nuevo chat'}
          </button>
        </div>
        {creating && (
          <NewChat
            project={project}
            providers={providers.data}
            providersError={providers.error}
            onCreated={(c) => {
              setCreating(false)
              chats.refresh()
              selectChat(c.id)
            }}
          />
        )}
        <ActiveElsewhere chats={list} current={chat?.id} onSelect={selectChat} />
      </header>
      {chat ? (
        <ChatView key={chat.id} chat={chat} onChanged={chats.refresh} />
      ) : (
        <div className="empty-state">
          <p className="muted">Crea un chat y elige el modelo con el que vas a trabajar en {project.name}.</p>
          {!creating && (
            <button className="primary" onClick={() => setCreating(true)}>
              Nuevo chat
            </button>
          )}
        </div>
      )}
      {chats.error && <p className="notice error">{chats.error}</p>}
    </section>
  )
}

// ActiveElsewhere avisa de ejecuciones activas en otros chats del proyecto:
// siguen corriendo en el motor aunque no se estén mirando.
function ActiveElsewhere({ chats, current, onSelect }: { chats: Chat[]; current?: string; onSelect: (id: string) => void }) {
  const others = chats.filter((c) => c.id !== current && c.active_run_id)
  if (others.length === 0) return null
  return (
    <div className="elsewhere" data-testid="elsewhere">
      {others.map((c) => (
        <button key={c.id} className="link" onClick={() => onSelect(c.id)}>
          ● {c.title}: {STATE_LABEL[c.active_run_state ?? ''] ?? c.active_run_state}
        </button>
      ))}
    </div>
  )
}

function NewChat({
  project,
  providers,
  providersError,
  onCreated,
}: {
  project: Project
  providers?: ProvidersResult
  providersError?: string
  onCreated: (c: Chat) => void
}) {
  const options = providers?.providers ?? []
  const [provider, setProvider] = useState<string>(() => remembered('provider') ?? '')
  const [title, setTitle] = useState('')
  const [error, setError] = useState<string>()
  const [busy, setBusy] = useState(false)
  const chosen = options.find((p) => p.id === provider)?.id ?? options[0]?.id ?? ''

  const create = async () => {
    setBusy(true)
    setError(undefined)
    try {
      const c = await EngineService.CreateChat(project.id, title.trim() || 'Chat nuevo', chosen)
      remember('provider', chosen)
      onCreated(c)
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form
      className="new-chat"
      onSubmit={(e) => {
        e.preventDefault()
        void create()
      }}
    >
      <input autoFocus placeholder="Título del chat" value={title} maxLength={200} onChange={(e) => setTitle(e.target.value)} />
      <select aria-label="Modelo" value={chosen} onChange={(e) => setProvider(e.target.value)} disabled={options.length === 0}>
        {options.map((p) => (
          <option key={p.id} value={p.id}>
            {p.label}
          </option>
        ))}
      </select>
      <button className="primary" type="submit" disabled={busy || !chosen}>
        Crear
      </button>
      {providers?.notice && <p className="notice warn full">{providers.notice}</p>}
      {providersError && <p className="notice error full">{providersError}</p>}
      {error && <p className="notice error full">{error}</p>}
    </form>
  )
}

function ChatView({ chat, onChanged }: { chat: Chat; onChanged: () => void }) {
  const runs = usePoll<Run[]>(`runs:${chat.id}`, async () => (await EngineService.Runs(chat.id)) ?? [], 1000)
  const list = runs.data ?? []
  const active = list.find((r) => !isTerminal(r.state))
  const scroller = useRef<HTMLDivElement>(null)
  const content = useRef<HTMLDivElement>(null)

  // Se queda pegada abajo mientras crece (progreso, diffs, respuesta final),
  // salvo que el usuario haya subido a leer.
  useEffect(() => {
    const el = scroller.current
    const inner = content.current
    if (!el || !inner) return
    let stick = true
    const onScroll = () => {
      stick = el.scrollHeight - el.scrollTop - el.clientHeight < 80
    }
    const ro = new ResizeObserver(() => {
      if (stick) el.scrollTop = el.scrollHeight
    })
    el.addEventListener('scroll', onScroll)
    ro.observe(inner)
    return () => {
      el.removeEventListener('scroll', onScroll)
      ro.disconnect()
    }
  }, [])

  const changed = () => {
    runs.refresh()
    onChanged()
  }

  return (
    <>
      <div className="conversation" ref={scroller} data-testid="conversation" data-chat={chat.id}>
        <div className="conversation-inner" ref={content}>
          {runs.data && list.length === 0 && (
            <p className="muted hint">
              Escribe una tarea. El agente puede listar, buscar y leer archivos de la carpeta, proponer cambios (que apruebas
              aquí) y correr pruebas de Go.
            </p>
          )}
          {list.map((r) => (
            <RunView key={r.id} run={r} onChanged={changed} />
          ))}
          {runs.error && <p className="notice error">{runs.error}</p>}
        </div>
      </div>
      <Composer chatId={chat.id} disabled={!!active} onSent={changed} />
    </>
  )
}

function Composer({ chatId, disabled, onSent }: { chatId: string; disabled: boolean; onSent: () => void }) {
  const [text, setText] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string>()

  const send = async () => {
    const goal = text.trim()
    if (!goal || disabled || busy) return
    setBusy(true)
    setError(undefined)
    try {
      await EngineService.StartRun(chatId, goal)
      setText('')
      onSent()
    } catch (err) {
      setError(errorText(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <form
      className="composer"
      onSubmit={(e) => {
        e.preventDefault()
        void send()
      }}
    >
      {error && <p className="notice error">{error}</p>}
      <div className="composer-row">
        <textarea
          aria-label="Mensaje"
          data-testid="composer"
          placeholder={disabled ? 'Este chat tiene una ejecución en curso. Puedes cambiar de chat mientras tanto.' : 'Describe la tarea…'}
          value={text}
          rows={3}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
              e.preventDefault()
              void send()
            }
          }}
        />
        <button className="primary" type="submit" disabled={disabled || busy || !text.trim()} data-testid="send">
          Enviar
        </button>
      </div>
    </form>
  )
}

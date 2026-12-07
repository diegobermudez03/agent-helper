// Motor simulado para revisar la UI sin la app ni el motor (vista previa en
// Chrome headless; ver preview/shoot.mjs). Mismos tipos que los bindings: si
// cambia la API, tsc avisa aquí.
import type { EngineService as Real } from '../bindings/github.com/diegobermudez03/agent-helper/desktop'
import type { Action, Chat, Run } from '../bindings/github.com/diegobermudez03/agent-helper/engine/api'

const now = Date.now()
const diff = `--- a/internal/balance.go
+++ b/internal/balance.go
@@ -35,7 +35,7 @@ func Balance(items []Item) int {
 	total := 0
 	for _, it := range items {
-		total -= it.Amount
+		total += it.Amount
 	}
 	return total
 }
`
const runDone: Run = { id: 'run_1', chat_id: 'chat_1', goal: '¿Qué hace el paquete balance?', state: 'completed', final_text: 'El paquete balance suma los montos de los ítems. Hay un error de signo en la línea 38.', step_count: 3, active_ms: 8200, created_at: now, updated_at: now, finished_at: now, driving: false }
const runWait: Run = { id: 'run_2', chat_id: 'chat_1', goal: 'Corrige el cálculo de Balance y corre las pruebas.', state: 'awaiting_approval', reason: 'approval: action act_3', step_count: 3, active_ms: 12400, created_at: now, updated_at: now, finished_at: 0, driving: false }
const actions: Action[] = [
  { id: 'act_1', step: 1, idx: 0, tool: 'search_files', args: '{"query":"func Balance"}', state: 'done', status: 'ok', output: 'internal/balance.go:35: func Balance(items []Item) int {' },
  { id: 'act_2', step: 2, idx: 0, tool: 'read_file', args: '{"path":"internal/balance.go","start_line":30,"end_line":45}', state: 'done', status: 'ok', output: '30 package balance\n31 ...' },
  { id: 'act_3', step: 3, idx: 0, tool: 'apply_patch', args: '{"path":"internal/balance.go"}', state: 'awaiting_approval', proposal: { path: 'internal/balance.go', create: false, diff, added: 1, removed: 1 } },
]
// chat arma un chat simulado; workdir vacío = la carpeta propia, aún sin
// crear.
function chat(id: string, title: string, workdir: string): Chat {
  return {
    id, title, title_source: 'user', provider: 'ollama:qwen3.8:27b', origin: 'panel', workdir,
    workdir_planned: workdir ? '' : `/Users/x/Agent Helper/${title}`, effective_permission_mode: 'ask',
    memory_rev: 0, created_at: now, last_activity: now, runs: 2, conversation: 1, conversation_bytes: 0,
  }
}

type Service = { [K in keyof typeof Real]: (...args: Parameters<(typeof Real)[K]>) => Promise<Awaited<ReturnType<(typeof Real)[K]>>> }

export const EngineService: Service = {
  Status: async () => ({ engine: '0.1.0-dev', protocol: 1, pid: 4242, socket: '/Users/x/Library/Application Support/agent-helper/agentd.sock', launched: false }),
  Providers: async () => ({ providers: [{ id: 'ollama:qwen3.8:27b', label: 'Ollama · qwen3.8:27b', kind: 'ollama', available: true }] }),
  Chats: async () => [
    { ...chat('chat_1', 'Arreglar balance', '/Users/x/code/billing-service'), active_run_id: 'run_2', active_run_state: 'awaiting_approval' },
    { ...chat('chat_2', 'Documentar API', ''), active_run_id: 'run_9', active_run_state: 'running' },
  ],
  Runs: async () => [runDone, runWait],
  GetRun: async (id: string) => id === 'run_1'
    ? { run: runDone, actions: actions.slice(0, 2).map(a => ({ ...a })), contract_errors: 0 }
    : { run: runWait, actions, contract_errors: 1 },
  PickFolder: async () => '',
  CreateChat: async (workdir: string, title: string) => chat('chat_3', title, workdir),
  StartRun: async (chatID: string, goal: string) => ({ ...runWait, id: 'run_3', chat_id: chatID, goal, state: 'created' }),
  Decide: async () => runWait,
  Resolve: async () => runWait,
  Cancel: async () => ({ ...runWait, state: 'cancelled' }),
  Resume: async () => runWait,
}

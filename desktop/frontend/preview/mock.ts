// Motor simulado para revisar la UI sin la app ni el motor (vista previa en
// Chrome headless; ver preview/shoot.mjs). Mismos tipos que los bindings: si
// cambia la API, tsc avisa aquí.
import type { EngineService as Real } from '../bindings/github.com/diegobermudez03/agent-helper/desktop'
import type { Action, Run } from '../bindings/github.com/diegobermudez03/agent-helper/engine/api'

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
const runDone: Run = { id: 'run_1', project_id: 'prj_1', chat_id: 'chat_1', goal: '¿Qué hace el paquete balance?', state: 'completed', final_text: 'El paquete balance suma los montos de los ítems. Hay un error de signo en la línea 38.', step_count: 3, active_ms: 8200, created_at: now, updated_at: now, finished_at: now, driving: false }
const runWait: Run = { id: 'run_2', project_id: 'prj_1', chat_id: 'chat_1', goal: 'Corrige el cálculo de Balance y corre las pruebas.', state: 'awaiting_approval', reason: 'approval: action act_3', step_count: 3, active_ms: 12400, created_at: now, updated_at: now, finished_at: 0, driving: false }
const actions: Action[] = [
  { id: 'act_1', step: 1, idx: 0, tool: 'search_files', args: '{"query":"func Balance"}', state: 'done', status: 'ok', output: 'internal/balance.go:35: func Balance(items []Item) int {' },
  { id: 'act_2', step: 2, idx: 0, tool: 'read_file', args: '{"path":"internal/balance.go","start_line":30,"end_line":45}', state: 'done', status: 'ok', output: '30 package balance\n31 ...' },
  { id: 'act_3', step: 3, idx: 0, tool: 'apply_patch', args: '{"path":"internal/balance.go"}', state: 'awaiting_approval', proposal: { path: 'internal/balance.go', create: false, diff, added: 1, removed: 1 } },
]
type Service = { [K in keyof typeof Real]: (...args: Parameters<(typeof Real)[K]>) => Promise<Awaited<ReturnType<(typeof Real)[K]>>> }

export const EngineService: Service = {
  Status: async () => ({ engine: '0.1.0-dev', protocol: 1, pid: 4242, socket: '/Users/x/Library/Application Support/agent-helper/agentd.sock', launched: false }),
  Projects: async () => [
    { id: 'prj_1', name: 'billing-service', workdir: '/Users/x/code/billing-service', workdir_is_home: false, root: '/Users/x/code/billing-service', memory_rev: 0, permission_mode: 'ask', created_at: now },
    { id: 'prj_2', name: 'notas-clase', workdir: '/Users/x', workdir_is_home: true, root: '/Users/x', memory_rev: 2, permission_mode: 'ask', created_at: now },
  ],
  Providers: async () => ({ providers: [{ id: 'ollama:qwen3.8:27b', label: 'Ollama · qwen3.8:27b', kind: 'ollama', available: true }] }),
  Chats: async () => [
    { id: 'chat_1', project_id: 'prj_1', title: 'Arreglar balance', provider: 'ollama:qwen3.8:27b', created_at: now, active_run_id: 'run_2', active_run_state: 'awaiting_approval', conversation: 1, conversation_bytes: 0 },
    { id: 'chat_2', project_id: 'prj_1', title: 'Documentar API', provider: 'ollama:qwen3.8:27b', created_at: now, active_run_id: 'run_9', active_run_state: 'running', conversation: 1, conversation_bytes: 0 },
  ],
  Runs: async () => [runDone, runWait],
  GetRun: async (id: string) => id === 'run_1'
    ? { run: runDone, actions: actions.slice(0, 2).map(a => ({ ...a })), contract_errors: 0 }
    : { run: runWait, actions, contract_errors: 1 },
  PickFolder: async () => '',
  AddProject: async (root: string) => ({ id: 'prj_3', name: root.split('/').pop() ?? root, workdir: root, workdir_is_home: false, root, memory_rev: 0, permission_mode: 'ask', created_at: now }),
  CreateChat: async (projectID: string, title: string, provider: string) => ({ id: 'chat_3', project_id: projectID, title, provider, created_at: now, conversation: 1, conversation_bytes: 0 }),
  StartRun: async (chatID: string, goal: string) => ({ ...runWait, id: 'run_3', chat_id: chatID, goal, state: 'created' }),
  Decide: async () => runWait,
  Resolve: async () => runWait,
  Cancel: async () => ({ ...runWait, state: 'cancelled' }),
  Resume: async () => runWait,
}

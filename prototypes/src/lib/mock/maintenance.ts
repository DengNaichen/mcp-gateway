// Tool-maintenance overview (GET /api/maintenance): scheduled sources, recent
// runs and the maintenance runtime. Referenced by the service detail page's
// "health & maintenance" tab. Demo and CLI services have no maintenance.
import type { ScenarioId } from './scenario.svelte'
import { minutesAgo, server } from './services'
import type { Schemas } from './types'

export type MaintenanceRun = Schemas['MaintenanceRun']
export type MaintenanceSource = Schemas['MaintenanceSource']
export type MaintenanceStatus = Schemas['MaintenanceStatus']

const source = (server_id: string, p: Partial<MaintenanceSource> = {}): MaintenanceSource => ({
  server_id, format: 'native', enabled: true, auto_publish: true, instructions: '',
  interval_minutes: 60, timeout_seconds: 900, files: [], urls: [], operation_ids: [],
  next_run_at: minutesAgo(-42),
  ...p,
})

function run(s: ScenarioId, server_id: string, id: string, status: string, stage: string, minutes: number, p: Partial<MaintenanceRun> = {}): MaintenanceRun {
  const src = source(server_id)
  return {
    id, server_id, status, stage, force: false, baseline: 'rev-0', events: [],
    created_at: minutesAgo(minutes),
    acceptance: { configured: true, passed: status === 'ready' || status === 'published', missing_coverage: [], results: [] },
    before: [], tools: [],
    provenance: { documents: {} },
    review: { reasons: [], required: false },
    server: server(s, server_id)!,
    source: src,
    trigger: { kind: 'schedule' },
    ...p,
  }
}

export function maintenance(s: ScenarioId): MaintenanceStatus {
  const attention = s === 'attention'
  const runtime = {
    available: !attention,
    command: 'pi',
    execution: { mode: 'local' },
  } as unknown as MaintenanceStatus['runtime']
  if (s === 'empty' || s === 'first-run') return { runtime, sources: [], runs: [] }

  const sources: MaintenanceSource[] = [
    source('github'),
    source('billing-api', {
      format: 'openapi', auto_publish: false, interval_minutes: 240,
      files: ['./specs/billing-v2.openapi.yaml'], urls: ['https://billing.internal.example.com/v2/openapi.json'],
      operation_ids: ['list_invoices', 'get_customer'],
    }),
    source('supabase', {
      format: 'pi', enabled: false, interval_minutes: 1440, timeout_seconds: 1800,
      urls: ['https://supabase.com/docs/guides/getting-started/mcp'],
      instructions: '只同步只读工具；新增写入类工具保持关闭。',
    }),
  ]
  const runs: MaintenanceRun[] = [
    run(s, 'github', 'run-gh-3', 'ready', 'acceptance', 14, { summary: '发现 2 个新增工具、1 个描述变更，验收通过，待确认发布' }),
    run(s, 'github', 'run-gh-2', 'published', 'publish', 190, { summary: '已发布：同步 10 个工具（+1 / ~0 / -0）' }),
    run(s, 'github', 'run-gh-1', 'no_change', 'diff', 780, { summary: '上游工具无变化' }),
    run(s, 'billing-api', 'run-bill-2', 'running', 'sync', 3, { summary: '正在读取 OpenAPI 规格…' }),
    run(s, 'billing-api', 'run-bill-1', 'failed', 'fetch', 260, { error: 'fetch https://billing.internal.example.com/v2/openapi.json: 503 Service Unavailable' }),
    run(s, 'supabase', 'run-supa-1', 'interrupted', 'sync', 1500, { summary: '网关重启，运行已中断' }),
  ]
  if (attention) runs.push(run(s, 'linear', 'run-lin-1', 'queued', 'queued', 1))
  if (s === 'dirty') {
    const id = 'acme-internal-platform-observability-gateway'
    sources.push(source(id, { interval_minutes: 30 }))
    runs.push(run(s, id, 'run-acme-1', 'ready', 'acceptance', 9, {
      summary: '发现 3 个工具变更：search_logs_across_all_regions_and_environments_with_full_text_and_structured_filters 描述与 schema 均已更新，验收通过，等待确认发布',
    }))
  }
  return { runtime, sources, runs }
}

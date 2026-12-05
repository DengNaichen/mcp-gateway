// Catalog-only mock data: recent hit counts per tool (telemetry.ToolHitCounts).
import type { ScenarioId } from './scenario.svelte'
import { tools } from './services'

const HITS: Record<string, number> = {
  'github.search_issues': 42,
  'github.get_pull_request': 31,
  'github.get_file_contents': 18,
  'github.create_pull_request': 6,
  'github.list_commits': 5,
  'linear.list_issues': 24,
  'linear.get_issue': 9,
  'linear.create_issue': 2,
  'playwright.browser_navigate': 14,
  'playwright.browser_snapshot': 12,
  'playwright.browser_click': 7,
  'supabase.execute_sql': 11,
  'vercel.list_deployments': 8,
  'gh.pr_view': 15,
  'gh.run_list': 4,
  'billing-api.list_invoices': 3,
}

/** Tool id -> calls in the recent telemetry window. Absent id means zero. */
export function toolHitCounts(s: ScenarioId): Record<string, number> {
  if (s === 'empty' || s === 'first-run') return {}
  const out: Record<string, number> = {}
  for (const t of tools(s)) {
    if (HITS[t.id]) out[t.id] = HITS[t.id]
    else if (t.server_id.startsWith('acme-')) out[t.id] = t.name === 'query_metrics' ? 3 : 1
  }
  if (s === 'attention') for (const k of Object.keys(out)) out[k] = Math.max(1, Math.round(out[k] / 3))
  return out
}

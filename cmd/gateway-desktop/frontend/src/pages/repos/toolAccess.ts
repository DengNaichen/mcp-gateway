import { t } from '@mcp-gateway/ui/core/i18n'
import type { ServiceGrant } from '$data/scopes'
import type { Tool } from '$data/types'

export function toolAccess(grant: ServiceGrant, enabled: boolean, tools: Tool[]) {
  const pool = enabled ? tools : []
  const selected = new Set(grant.tool_ids)
  const allowed = selected.size ? pool.filter((tool) => selected.has(tool.id)) : pool
  const totalReads = pool.filter((tool) => tool.read_only).length
  const totalWrites = pool.length - totalReads
  const reads = allowed.filter((tool) => tool.read_only).length
  const selectedWrites = allowed.length - reads
  const writes = grant.access.toLowerCase() === 'rw' ? selectedWrites : 0
  const mode = writes > 0
    ? t(reads > 0 ? 'ops.read-write' : 'ops.repo-access-write-only')
    : t(reads > 0 ? 'ops.read-only' : 'ops.repo-access-no-tools')
  const reason =
    !enabled ? t('ops.repo-access-disabled')
    : !pool.length ? t('ops.service-has-no-tools')
    : !totalWrites ? t('ops.repo-access-no-write-tools')
    : !selectedWrites ? t('ops.repo-access-write-not-selected')
    : !writes ? t('ops.repo-access-read-only-rule')
    : ''

  const count = (available: number, total: number) => available < total ? `${available}/${total}` : String(available)
  const detail = [
    reads > 0 ? t('ops.repo-access-read-count', count(reads, totalReads)) : '',
    writes > 0 ? t('ops.repo-access-write-count', count(writes, totalWrites)) : reason,
  ].filter(Boolean).join(' · ')
  return { mode, writes, detail }
}

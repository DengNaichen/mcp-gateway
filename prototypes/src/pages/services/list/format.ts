// services.go ServiceProtocolTag, format.go ServerTargetText, services_cli.go cliDigestShort.
import type { Server } from '$lib/mock/types'

export function serviceProtocolTag(s: Server): string {
  if (s.kind === 'http') return 'HTTP REST'
  if (s.kind === 'cli') return 'CLI'
  switch ((s.transport ?? '').trim().toLowerCase()) {
    case 'stdio': return 'MCP Stdio'
    case 'sse': return 'MCP SSE'
    default: return 'MCP Streamable HTTP'
  }
}

export function serverTargetText(s: Server): string {
  if (s.kind === 'cli') return (s.command ?? '').trim() || '—'
  if (s.kind === 'mcp' && s.transport === 'stdio') {
    const joined = [s.command ?? '', ...(s.args ?? [])].filter((x, i) => i > 0 || x).join(' ').trim()
    return joined || '—'
  }
  return s.endpoint || '—'
}

export function cliDigestShort(sum: string): string {
  const v = sum.trim().toLowerCase()
  return v.length > 12 ? v.slice(0, 12) : v
}

export const isCli = (s: Server) => s.kind === 'cli'

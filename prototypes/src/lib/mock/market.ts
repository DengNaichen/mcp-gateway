// MCP market: curated catalog (internal/market/market.go curatedMarketServers)
// plus a few official-registry results returned for a search query.
// `installed` is derived from the scenario's registry, like the gateway does.
import { t } from '@mcp-gateway/ui/core/i18n'
import type { ScenarioId } from './scenario.svelte'
import { servers } from './services'
import type { Schemas } from './types'

export type MarketServer = Schemas['MarketServer']
export type MarketInput = Schemas['MarketInput']
export type MarketSearchResult = Schemas['MarketSearchResult']

type Spec = {
  id: string; title: string; publisher: string; homepage: string; desc: string
  endpoint?: string; signIn?: boolean; command?: string; args?: string[]; inputs?: MarketInput[]
}

function curated(s: Spec): MarketServer {
  const remote = s.endpoint !== undefined
  return {
    id: s.id, server_id: s.id, title: s.title, publisher: s.publisher, homepage: s.homepage, description: s.desc,
    featured: true, installed: false, inputs: s.inputs ?? [],
    transport: remote ? 'http' : 'stdio',
    runs: remote ? '远程' : (s.command ?? ''),
    ...(remote ? { endpoint: s.endpoint, sign_in: s.signIn || undefined } : { command: s.command, args: s.args }),
  }
}

const apiKeyOptional = (key: string, where: string, descKey: string, placeholder: string, format: string): MarketInput => ({
  key, where, label: t('market.catalog.common.api_key_optional'), description: t(descKey), placeholder, secret: true, format,
})

function catalog(): MarketServer[] {
  const d = (id: string) => t(`market.catalog.${id}.description`)
  return [
    curated({ id: 'notion', title: 'Notion', publisher: 'Notion', homepage: 'https://developers.notion.com/docs/mcp', endpoint: 'https://mcp.notion.com/mcp', desc: d('notion'), signIn: true }),
    curated({ id: 'linear', title: 'Linear', publisher: 'Linear', homepage: 'https://linear.app/docs/mcp', endpoint: 'https://mcp.linear.app/mcp', desc: d('linear'), signIn: true }),
    curated({ id: 'figma', title: 'Figma', publisher: 'Figma', homepage: 'https://help.figma.com/hc/en-us/articles/32132100833559', endpoint: 'https://mcp.figma.com/mcp', desc: d('figma'), signIn: true }),
    curated({ id: 'github', title: 'GitHub', publisher: 'GitHub', homepage: 'https://github.com/github/github-mcp-server', endpoint: 'https://api.githubcopilot.com/mcp/', desc: d('github'), signIn: true }),
    curated({ id: 'sentry', title: 'Sentry', publisher: 'Sentry', homepage: 'https://docs.sentry.io/product/sentry-mcp/', endpoint: 'https://mcp.sentry.dev/mcp', desc: d('sentry'), signIn: true }),
    curated({ id: 'atlassian', title: 'Atlassian', publisher: 'Atlassian', homepage: 'https://www.atlassian.com/platform/remote-mcp-server', endpoint: 'https://mcp.atlassian.com/v1/mcp', desc: d('atlassian'), signIn: true }),
    curated({ id: 'supabase', title: 'Supabase', publisher: 'Supabase', homepage: 'https://supabase.com/docs/guides/getting-started/mcp', endpoint: 'https://mcp.supabase.com/mcp', desc: d('supabase'), signIn: true }),
    curated({ id: 'stripe', title: 'Stripe', publisher: 'Stripe', homepage: 'https://docs.stripe.com/mcp', endpoint: 'https://mcp.stripe.com', desc: d('stripe'), signIn: true }),
    curated({ id: 'vercel', title: 'Vercel', publisher: 'Vercel', homepage: 'https://vercel.com/docs/mcp/vercel-mcp', endpoint: 'https://mcp.vercel.com', desc: d('vercel'), signIn: true }),
    curated({ id: 'neon', title: 'Neon', publisher: 'Neon', homepage: 'https://neon.com/docs/ai/neon-mcp-server', endpoint: 'https://mcp.neon.tech/mcp', desc: d('neon'), signIn: true }),
    curated({ id: 'context7', title: 'Context7', publisher: 'Upstash', homepage: 'https://context7.com', endpoint: 'https://mcp.context7.com/mcp', desc: d('context7'), inputs: [apiKeyOptional('CONTEXT7_API_KEY', 'header', 'market.catalog.context7.api_key_description', 'ctx7_...', '{}')] }),
    curated({ id: 'deepwiki', title: 'DeepWiki', publisher: 'Cognition', homepage: 'https://deepwiki.com', endpoint: 'https://mcp.deepwiki.com/mcp', desc: d('deepwiki') }),
    curated({ id: 'exa', title: 'Exa', publisher: 'Exa', homepage: 'https://docs.exa.ai/reference/exa-mcp', endpoint: 'https://mcp.exa.ai/mcp', desc: d('exa') }),
    curated({ id: 'anysearch', title: 'AnySearch', publisher: 'AnySearch', homepage: 'https://github.com/anysearch-ai/anysearch-mcp-server', endpoint: 'https://api.anysearch.com/mcp', desc: d('brave'), inputs: [apiKeyOptional('Authorization', 'header', 'market.catalog.brave.api_key_description', 'as_sk_...', 'Bearer {}')] }),
    curated({ id: 'cloudflare-docs', title: 'Cloudflare Docs', publisher: 'Cloudflare', homepage: 'https://github.com/cloudflare/mcp-server-cloudflare', endpoint: 'https://docs.mcp.cloudflare.com/mcp', desc: d('cloudflare') }),
    curated({ id: 'microsoft-learn', title: 'Microsoft Learn', publisher: 'Microsoft', homepage: 'https://github.com/MicrosoftDocs/mcp', endpoint: 'https://learn.microsoft.com/api/mcp', desc: d('microsoft') }),
    curated({ id: 'huggingface', title: 'Hugging Face', publisher: 'Hugging Face', homepage: 'https://huggingface.co/settings/mcp', endpoint: 'https://huggingface.co/mcp', desc: d('huggingface') }),
    curated({ id: 'playwright', title: 'Playwright', publisher: 'Microsoft', homepage: 'https://github.com/microsoft/playwright-mcp', command: 'npx', args: ['-y', '@playwright/mcp@latest'], desc: d('playwright') }),
    curated({ id: 'chrome-devtools', title: 'Chrome DevTools', publisher: 'Google', homepage: 'https://github.com/ChromeDevTools/chrome-devtools-mcp', command: 'npx', args: ['-y', 'chrome-devtools-mcp@latest'], desc: d('chrome_devtools') }),
    curated({
      id: 'filesystem', title: 'Filesystem', publisher: 'Model Context Protocol', homepage: 'https://github.com/modelcontextprotocol/servers/tree/main/src/filesystem',
      command: 'npx', args: ['-y', '@modelcontextprotocol/server-filesystem'], desc: d('filesystem'),
      inputs: [{ key: 'dir', where: 'arg', label: t('market.catalog.filesystem.dir_label'), description: t('market.catalog.filesystem.dir_description'), placeholder: '/Users/username/Developer', required: true }],
    }),
  ]
}

/** Non-featured items the official MCP Registry returns for a query. */
function registryPool(): MarketServer[] {
  const reg = (id: string, title: string, publisher: string, desc: string, o: Partial<MarketServer>): MarketServer => ({
    id: `registry:${id}`, server_id: id, title, publisher, description: desc, featured: false, installed: false, inputs: [],
    transport: 'stdio', runs: 'npx', ...o,
  })
  return [
    reg('postgres', 'Postgres', 'modelcontextprotocol', 'Read-only SQL access to a PostgreSQL database with schema inspection.', {
      command: 'npx', args: ['-y', '@modelcontextprotocol/server-postgres'],
      inputs: [{ key: 'connection', where: 'arg', label: 'Connection string', placeholder: 'postgresql://localhost/mydb', required: true, secret: true }],
    }),
    reg('mcp-server-sqlite', 'SQLite', 'modelcontextprotocol', 'Query and analyze local SQLite databases.', {
      command: 'uvx', args: ['mcp-server-sqlite'], runs: 'uvx',
      inputs: [{ key: 'db', where: 'arg', label: 'Database path', placeholder: '/path/to/app.db', required: true }],
    }),
    reg('slack', 'Slack', 'Slack', 'Search channels, read threads and post messages in a Slack workspace.', {
      transport: 'http', runs: '远程', endpoint: 'https://mcp.slack.com/mcp', sign_in: true,
    }),
    reg('mcp-github-actions', 'GitHub Actions', 'community', 'Inspect workflow runs and re-run failed jobs.', {
      command: 'npx', args: ['-y', 'mcp-github-actions'],
      inputs: [{ key: 'GITHUB_TOKEN', where: 'env', label: 'GitHub Token', placeholder: 'ghp_...', required: true, secret: true }],
    }),
    reg('time', 'Time', 'modelcontextprotocol', 'Time and timezone conversion tools.', { command: 'uvx', args: ['mcp-server-time'], runs: 'uvx' }),
  ]
}

const haystack = (m: MarketServer) =>
  [m.id, m.server_id, m.title, m.publisher, m.description, m.endpoint ?? '', m.command ?? '', (m.args ?? []).join(' ')].join(' ').toLowerCase()

/** GET /api/market?q=... — curated entries (filtered by the query) then registry hits. */
export function marketItems(s: ScenarioId, query = ''): MarketSearchResult {
  const installedIds = new Set(servers(s).filter((x) => !x.demo).map((x) => x.id))
  const raw = query.trim()
  const q = raw.toLowerCase()
  const items: MarketServer[] = []
  for (const m of catalog()) {
    const item = { ...m, installed: installedIds.has(m.server_id) }
    if (!q || haystack(item).includes(q)) items.push(item)
  }
  let registry_error: string | undefined
  if (raw) {
    if (q === 'offline') registry_error = t('market.err.registry_connect')
    else {
      const seen = new Set(items.map((i) => i.server_id))
      for (const m of registryPool()) {
        if (seen.has(m.server_id) || !haystack(m).includes(q)) continue
        items.push({ ...m, installed: installedIds.has(m.server_id) })
      }
    }
  }
  return { items, registry_error }
}

export async function marketIcon(_id: string, _iconUrl = ''): Promise<string> {
  return ''
}

export async function installMarket(s: ScenarioId,item:MarketServer,_inputs:Record<string,string>) {
  const {addService}=await import('./service-detail.svelte')
  const server={id:item.server_id,name:item.title,description:item.description,kind:'mcp',enabled:true,transport:item.transport,endpoint:item.endpoint??'',command:item.command,args:item.args??undefined,oauth:item.sign_in} as Schemas['Server']
  addService(s,server,6)
  return {server,tool_count:6,sync_error:''}
}

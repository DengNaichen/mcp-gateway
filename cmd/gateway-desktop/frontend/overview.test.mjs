import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { createServer } from 'vite'

const server = await createServer({ server: { middlewareMode: true, hmr: false } })
after(() => server.close())
const load = path => server.ssrLoadModule('/src/' + path)
const { render } = await server.ssrLoadModule('svelte/server')
const { breakdown } = await load('pages/overview/aggregation.ts')
const { computeTelemetry, toolDrawerKind } = await load('pages/overview/telemetry.ts')
const { hostLabel } = await load('pages/logs/parse.ts')
const { logsState } = await load('pages/logs/state.svelte.ts')
const { default: Page } = await load('pages/overview/Page.svelte')
const { ov } = await load('pages/overview/state.svelte.ts')
const session = await load('data/session.svelte.ts')
const { setLocale } = await server.ssrLoadModule('@mcp-gateway/ui/core/i18n')
await load('lib/catalogs.svelte.ts')
setLocale('en')

const bucket = {
  start: '2026-12-09T10:00:00Z', end: '2026-12-09T10:15:00Z',
  total: 4, success: 1, pending: 1, no_match: 1, needs_context: 0, error: 1,
  eligible: 6, returned: 6, paired: 1, kinds: { discover: 2, invoke: 2 },
  hosts: { 'agent:codex': { calls: 4, errors: 1, writes: 1 } },
  services: { 'acct.prod': { calls: 2, errors: 1, writes: 1 }, '': { calls: 2, errors: 0, writes: 0 } },
  tools: {
    'acct.prod.send': { access: 'write', server_id: 'acct.prod', name: 'Send', event_id: 'hit', time: '2026-12-09T10:01:00Z', hits: 100 },
    rare: { hits: 1, event_id: 'rare-hit', time: '2026-12-09T10:02:00Z' },
  },
}

test('request outcomes, paired savings and historical selections survive catalog removal', () => {
  const tel = computeTelemetry([bucket], [])
  assert.equal(tel.sampleSize, 4)
  assert.equal(tel.successRatePct, 25)
  assert.equal(tel.pendingCount, 1)
  assert.equal(tel.noMatchCount, 1)
  assert.equal(tel.compressionPct, 0)
  assert.deepEqual(tel.topTools[0], { ...bucket.tools['acct.prod.send'], id: 'acct.prod.send', serverName: 'acct.prod' })
  const hit = tel.topTools[0]
  const services = new Set(['acct.prod'])
  assert.equal(toolDrawerKind(hit, undefined, services), 'history')
  assert.equal(toolDrawerKind(hit, { server_id: 'demo' }, services), 'history')
  assert.equal(toolDrawerKind(hit, { server_id: 'acct.prod' }, services), 'tool')
  for (const group of ['hosts', 'services']) {
    const { rows, stacked } = breakdown([bucket], group, id => id)
    assert.equal(rows.reduce((sum, r) => sum + r.calls, 0), 4)
    assert.equal(stacked[0].segments.reduce((sum, r) => sum + r.count, 0), 4)
  }
})

test('host handoff replaces stale filters and cursor, including handshake visibility', () => {
  Object.assign(logsState, { query: 'unrelated', configOnly: true, protocolIdx: 1, decisionIdx: 1, serviceLabel: 'old', cursor: 'old', remote: [], paginated: true })
  logsState.showHost('agent:codex', bucket.start, bucket.end)
  assert.deepEqual(logsState.hostWindow, { RequestHost: 'agent:codex', Since: bucket.start, Until: bucket.end })
  assert.equal(logsState.query, '')
  assert.equal(logsState.configOnly, false)
  assert.equal(logsState.showHandshakes, true)
  assert.equal(logsState.remote, undefined)
  assert.equal(logsState.cursor, '')
  assert.equal(hostLabel('agent:codex'), 'Codex CLI')
  assert.equal(hostLabel('client:codex'), 'codex')
})

test('Overview renders server buckets, historical details and live bootstrap milestones', async (t) => {
  const boot = {
    registry: {
      servers: [{ id: 'gh', name: 'GitHub CLI', kind: 'cli', enabled: true }],
      tools: [{ id: 'gh.list', server_id: 'gh', name: 'list', enabled: true, read_only: true }],
    },
    settings: { max_tools: 6 }, setup: { agent_last_request: { id: 'old-handshake' } },
    approvals: [], pending_approvals: 0, events: Array(100).fill({ kind: 'config' }),
    pulse: [bucket, {
      start: bucket.end, end: '2026-12-09T10:30:00Z', total: 100, success: 100, error: 0,
      pending: 0, no_match: 0, needs_context: 0, eligible: 0, returned: 0, paired: 0,
      kinds: { invoke: 100 }, hosts: { unknown: { calls: 100, errors: 0, writes: 0 } },
      services: { gh: { calls: 100, errors: 0, writes: 0 } },
    }],
  }
  const initial = globalThis.mygo
  t.after(() => { globalThis.mygo = initial })
  globalThis.mygo = { call: async method => method === 'Gateway.Snapshot' ? { boot } : { boot: { ...boot, settings: { max_tools: 3 }, pulse: [] } } }
  await session.load()
  const overview = () => render(Page, { props: { path: [] } }).body
  let body = overview()
  assert.doesNotMatch(body, /Waiting for the first client request/)
  assert.match(body, /104</)
  assert.match(body, /height: 5\.12px/) // Four requests against a peak of 100 at 128px.
  assert.match(body, /height: 25%/) // One failure in that bucket.
  assert.match(body, /width: 1%/) // One hit against the leading tool's 100.
  ov.openDrawer('history', 'acct.prod.send')
  body = overview()
  assert.match(body, /Historical tool details/)
  assert.match(body, />acct\.prod</)
  assert.match(body, />Write</)
  ov.openDrawer('service', 'gh')
  assert.match(overview(), />CLI</)
  ov.drawerOpen = false
  await session.refresh()
  assert.match(overview(), /Up to 3 tools per request/)
})

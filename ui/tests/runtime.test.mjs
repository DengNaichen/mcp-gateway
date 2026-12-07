import assert from 'node:assert/strict'
import { after, test } from 'node:test'
import { svelte } from '@sveltejs/vite-plugin-svelte'
import { createServer } from 'vite'

const server = await createServer({
  configFile: false,
  plugins: [svelte()],
  server: { middlewareMode: true, hmr: false },
})
after(() => server.close())

test('host messages override the active base catalog and preserve locale fallback and printf verbs', async () => {
  const { t, hasKey, registerMessages, setLocale } = await server.ssrLoadModule('/src/core/i18n.ts')
  setLocale('en')
  assert.equal(t('common.copy'), 'Copy')
  registerMessages('zh-CN', { fallback: '默认' })
  registerMessages('en', { 'common.copy': 'Copy text', format: '%q: %.2f%%' })
  registerMessages('en', { more: 'More' })
  assert.equal(t('common.copy'), 'Copy text')
  assert.equal(t('format', 'hit', 2), '"hit": 2.00%')
  assert.equal(t('fallback'), '默认')
  assert.ok(hasKey('fallback'))
  assert.equal(hasKey('toString'), false)
  assert.equal(t('missing'), 'missing')
  setLocale('zh-CN')
  assert.equal(t('common.copy'), '复制')
})

test('hash navigation retains all, selected or zero query parameters', async (t) => {
  const location = { hash: '#/home?a=1&lang=en&a=2&theme=dark' }
  const history = {
    state: null,
    replaceState(state, _, hash) { this.state = state; location.hash = hash },
    pushState(state, _, hash) { this.replaceState(state, _, hash) },
  }
  for (const [name, value] of Object.entries({ location, history, window: {}, addEventListener() {} })) {
    const previous = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => previous ? Object.defineProperty(globalThis, name, previous) : delete globalThis[name])
  }
  const { route } = await server.ssrLoadModule('/src/core/router.svelte.ts')
  route.go('/one')
  assert.equal(location.hash, '#/one?a=1&lang=en&a=2&theme=dark')
  route.persistParams = ['a', 'theme']
  route.go('/two')
  assert.equal(location.hash, '#/two?a=1&a=2&theme=dark')
  route.persistParams = []
  route.go('/three')
  assert.equal(location.hash, '#/three')
  assert.deepEqual(route.segments, ['three'])
  assert.equal(route.historyIndex, 3)
})

test('waterfall compresses pauses, groups batches and splits gateway and upstream time', async () => {
  const { traceRows, makeScale, splitBar, gatewayOwn } = await server.ssrLoadModule('/src/views/traces/waterfall.ts')
  const invoke = { start: 600, end: 1100, kind: 'invoke', upstream: { start: 650, end: 850 } }
  const rows = traceRows([{ start: 100, end: 150 }, { start: 140, end: 200 }, invoke])
  assert.deepEqual(rows.map(r => [r.after, r.batch]), [[0, 'first'], [0, 'last'], [400, 'none']])
  const scale = makeScale(100, 1100, rows)
  assert.equal(scale.shown, 600)
  assert.equal(scale.x(400), scale.x(600))
  assert.equal(scale.x(1100), 100)
  assert.equal(gatewayOwn(invoke), 300)
  assert.deepEqual(splitBar(invoke), { base: 'var(--sail-warning-ink)', solid: 'var(--sail-success-ink)', offset: 10, span: 40 })
  assert.equal(splitBar({ ...invoke, end: invoke.start }), null)
  assert.equal(splitBar({ ...invoke, failed: true }).solid, 'var(--sail-danger-ink)')
})

test('audit decisions take precedence over execution status in log rows', async () => {
  const { rowDotColor, statusDotColor, formatTime } = await server.ssrLoadModule('/src/views/logs/status.ts')
  assert.equal(rowDotColor({ status: 'success', decision: 'deny' }), 'var(--sail-danger-ink)')
  assert.equal(rowDotColor({ status: 'failed', decision: 'approve' }), 'var(--sail-warning-ink)')
  assert.equal(statusDotColor('no_match'), 'var(--sail-warning-ink)')
  assert.equal(formatTime('invalid'), '—')
})

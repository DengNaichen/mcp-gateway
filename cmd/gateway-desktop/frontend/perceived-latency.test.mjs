import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { compileModule } from 'svelte/compiler'
import ts from 'typescript'

function deferred() {
  let resolve
  let reject
  const promise = new Promise((res, rej) => {
    resolve = res
    reject = rej
  })
  return { promise, resolve, reject }
}

test('market search uses incrementing version so newer queries are never dropped and stale responses are ignored', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.latency-market-', import.meta.url)))
  try {
    const raw = await readFile(new URL('./src/pages/services/add/market/state.svelte.ts', import.meta.url), 'utf8')
    const rewritten = raw
      .replace("import { t } from '@mcp-gateway/ui/core/i18n'", "const t = (k: string) => k")
      .replace("import type { ScenarioId } from '$data/scenario.svelte'", 'type ScenarioId = string')
      .replace(
        "import { installMarket, marketItems, type MarketServer } from '$data/market'",
        "type MarketServer = { id: string; server_id: string; title: string }\nconst marketItems = (...a: unknown[]) => (globalThis as any).__marketItems(...a)\nconst installMarket = async () => ({ tool_count: 0, sync_error: '' })",
      )
      .replace("import { buildView } from '../../detail/store.svelte'", 'const buildView = () => null')
      .replace("import { toast } from '@mcp-gateway/ui/core/toast.svelte'", 'const toast = () => {}')

    const { outputText } = ts.transpileModule(rewritten, {
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    const url = pathToFileURL(dir + '/market-state.mjs')
    await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)

    const requests = []
    globalThis.__marketItems = (s, query) => {
      const d = deferred()
      requests.push({ s, query, d })
      return d.promise
    }

    const { mk, fetchMarket } = await import(url.href)
    const first = fetchMarket('desktop', 'git')
    const second = fetchMarket('desktop', 'github')

    assert.equal(requests.length, 2, 'second query while loading must not be dropped')
    assert.equal(requests[1].query, 'github')

    // Second (newer) resolves first, then first (stale) resolves later.
    requests[1].d.resolve({ items: [{ id: 'github', server_id: 'github', title: 'GitHub' }], registry_error: '' })
    await second
    assert.deepEqual(mk.items.map((x) => x.id), ['github'])
    assert.equal(mk.loading, false)

    requests[0].d.resolve({ items: [{ id: 'stale', server_id: 'stale', title: 'Stale' }], registry_error: '' })
    await first
    assert.deepEqual(mk.items.map((x) => x.id), ['github'], 'stale response must not overwrite newer results')
  } finally {
    delete globalThis.__marketItems
    await rm(dir, { recursive: true, force: true })
  }
})

test('global wildcard *:hover scrollbar selector is removed to avoid WKWebView hover invalidation', async () => {
  const css = await readFile(new URL('../../../ui/src/styles/base.css', import.meta.url), 'utf8')
  assert.doesNotMatch(css, /\*:hover::-webkit-scrollbar/, 'must not use wildcard *:hover scrollbar rule')
  assert.doesNotMatch(css, /\*::-webkit-scrollbar-thumb:hover/, 'must not use wildcard *::-webkit-scrollbar-thumb:hover rule')
  assert.match(css, /\.sail-scroll::-webkit-scrollbar-thumb/, 'must scope scrollbar styles to .sail-scroll')
})

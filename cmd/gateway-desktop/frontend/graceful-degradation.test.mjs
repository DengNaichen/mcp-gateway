import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { test } from 'node:test'
import { compileModule } from 'svelte/compiler'
import { flushSync } from 'svelte'
import ts from 'typescript'

test('market fetch failure does not trigger an $effect retry loop and preserves last successful items', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.graceful-test-', import.meta.url)))
  try {
    const raw = await readFile(new URL('./src/pages/services/add/market/state.svelte.ts', import.meta.url), 'utf8')
    const rewritten = raw
      .replace("import { t } from '@mcp-gateway/ui/core/i18n'", "const t = (k, ...a) => [k, ...a].join(':')")
      .replace("import type { ScenarioId } from '$data/scenario.svelte'", 'type ScenarioId = string')
      .replace(
        "import { installMarket, marketItems, type MarketServer } from '$data/market'",
        "type MarketServer = { id: string; server_id: string; title: string; featured?: boolean }\nconst marketItems = (...args: unknown[]) => (globalThis as any).__marketItems(...args)\nconst installMarket = async () => ({ tool_count: 0, sync_error: '' })",
      )
      .replace("import { buildView } from '../../detail/store.svelte'", 'const buildView = () => null')
      .replace("import { toast } from '@mcp-gateway/ui/core/toast.svelte'", 'const toast = () => {}')

    const harness = rewritten + `
export function watchMarket(getScenario) {
  return $effect.root(() => {
    $effect(() => {
      const s = getScenario()
      if (!mk.loading && (!mk.loaded || mk.loadedFor !== s)) void fetchMarket(s, mk.registryQuery)
    })
  })
}
`
    const { outputText } = ts.transpileModule(harness, {
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    const url = pathToFileURL(dir + '/market-state.mjs')
    await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)

    let calls = 0
    let fail = true
    const cachedItems = [{ id: 'github', server_id: 'github', title: 'GitHub', featured: true }]
    globalThis.__marketItems = async () => {
      calls += 1
      if (fail) throw new Error('registry offline')
      return { items: cachedItems, registry_error: '' }
    }

    const { mk, fetchMarket, watchMarket } = await import(url.href)
    const stop = watchMarket(() => 'desktop')
    try {
      flushSync()
      await new Promise((r) => setTimeout(r, 20))
      flushSync()
      await new Promise((r) => setTimeout(r, 20))
      flushSync()
      assert.equal(calls, 1, 'failed market load must not re-enter fetchMarket via $effect')
      assert.equal(mk.loaded, true)
      assert.equal(mk.loadedFor, 'desktop')
      assert.match(mk.fetchErr, /registry offline/)

      // Explicit retry succeeds and populates items.
      fail = false
      await fetchMarket('desktop', '')
      flushSync()
      assert.equal(calls, 2)
      assert.equal(mk.fetchErr, '')
      assert.deepEqual(mk.items, cachedItems)

      // Subsequent failed search preserves the previous successful list.
      fail = true
      await fetchMarket('desktop', 'figma')
      flushSync()
      assert.equal(calls, 3)
      assert.match(mk.fetchErr, /registry offline/)
      assert.deepEqual(mk.items, cachedItems)
    } finally {
      stop()
      delete globalThis.__marketItems
    }
  } finally {
    await rm(dir, { recursive: true, force: true })
  }
})

test('clipboard helper falls back to execCommand and returns false when unavailable', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.clipboard-test-', import.meta.url)))
  const origNav = Object.getOwnPropertyDescriptor(globalThis, 'navigator')
  const origDoc = Object.getOwnPropertyDescriptor(globalThis, 'document')
  try {
    const raw = await readFile(new URL('../../../ui/src/core/clipboard.ts', import.meta.url), 'utf8')
    const rewritten = raw
      .replace("import { t } from './i18n.js'", "const t = (k: string) => k")
      .replace("import { toast } from './toast.svelte.js'", "const toast = (msg: string, tone?: string) => (globalThis as any).__toasts.push({ msg, tone })")
    const { outputText } = ts.transpileModule(rewritten, {
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    const url = pathToFileURL(dir + '/clipboard.mjs')
    await writeFile(url, outputText)
    const { copyText, copyWithToast } = await import(url.href)

    globalThis.__toasts = []
    let copiedViaExec = ''
    let execResult = true
    const fakeTextarea = {
      value: '',
      style: {},
      setAttribute() {},
      focus() {},
      select() { copiedViaExec = this.value },
      remove() {},
    }
    Object.defineProperty(globalThis, 'document', {
      configurable: true,
      value: {
        createElement: () => fakeTextarea,
        body: { appendChild() {} },
        execCommand: (cmd) => (cmd === 'copy' ? execResult : false),
      },
    })
    Object.defineProperty(globalThis, 'navigator', {
      configurable: true,
      value: {
        clipboard: {
          async writeText() {
            throw new Error('NotAllowedError')
          },
        },
      },
    })

    // Falls back to execCommand when navigator.clipboard rejects.
    assert.equal(await copyWithToast('hello-fallback', 'Copied!'), true)
    assert.equal(copiedViaExec, 'hello-fallback')
    assert.deepEqual(globalThis.__toasts.at(-1), { msg: 'Copied!', tone: undefined })

    // Returns false and shows danger toast when both mechanisms fail.
    execResult = false
    assert.equal(await copyWithToast('fail-case', 'Copied!'), false)
    assert.deepEqual(globalThis.__toasts.at(-1), { msg: 'common.copy_failed', tone: 'danger' })

    // Uses navigator.clipboard directly when it succeeds.
    let copiedViaApi = ''
    Object.defineProperty(globalThis, 'navigator', {
      configurable: true,
      value: {
        clipboard: {
          async writeText(val) {
            copiedViaApi = val
          },
        },
      },
    })
    assert.equal(await copyText('hello-api'), true)
    assert.equal(copiedViaApi, 'hello-api')
  } finally {
    delete globalThis.__toasts
    if (origNav) Object.defineProperty(globalThis, 'navigator', origNav)
    else delete globalThis.navigator
    if (origDoc) Object.defineProperty(globalThis, 'document', origDoc)
    else delete globalThis.document
    await rm(dir, { recursive: true, force: true })
  }
})

test('service-detail buildView falls back gracefully when source_readiness[id] is missing', async () => {
  const dir = await mkdtemp(fileURLToPath(new URL('./.detail-test-', import.meta.url)))
  try {
    const raw = await readFile(new URL('./src/data/service-detail.svelte.ts', import.meta.url), 'utf8')
    const rewritten = raw
      .replace("import type { View } from '$pages/services/detail/view'", 'type View = any')
      .replace(
        "import { presentReadiness } from '$pages/services/detail/model'",
        'const presentReadiness = (row: any, source: any, check: any) => ({ kind: source.status, row, check })',
      )
      .replace("import { route } from '@mcp-gateway/ui/core/router.svelte'", "const route = { param: () => '' }")
      .replace("import type { Bootstrap, Server, ServiceReadiness, Tool, Schemas, ConnectionCheck } from './types'", 'type Bootstrap = any; type Server = any; type ServiceReadiness = any; type Tool = any; type Schemas = any; type ConnectionCheck = any')
      .replace(
        "import { servers, server, tools, readiness, checks } from './services'",
        `const servers = () => session.boot.registry.servers
const server = (_: string, id: string) => session.boot.registry.servers.find((s: any) => s.id === id)
const tools = (_: string, id: string) => session.boot.registry.tools.filter((t: any) => t.server_id === id)
const readiness = () => session.boot.setup.source_readiness ?? {}
const checks = () => session.boot.setup.source_checks ?? {}`,
      )
      .replace(
        "import { call, refresh, session } from './session.svelte'",
        'const call = async () => ({}); const refresh = async () => {}; const session = (globalThis as any).__session',
      )

    const { outputText } = ts.transpileModule(rewritten, {
      compilerOptions: { target: ts.ScriptTarget.ESNext, module: ts.ModuleKind.ESNext },
    })
    const url = pathToFileURL(dir + '/service-detail.mjs')
    await writeFile(url, compileModule(outputText, { generate: 'client' }).js.code)

    globalThis.__session = {
      boot: {
        credentials_persistent: true,
        registry: {
          servers: [
            { id: 'svc-enabled', name: 'Enabled', enabled: true, demo: false, oauth: false },
            { id: 'svc-disabled', name: 'Disabled', enabled: false, demo: false, oauth: false },
          ],
          tools: [
            { id: 'svc-enabled.a', server_id: 'svc-enabled', enabled: true },
            { id: 'svc-enabled.b', server_id: 'svc-enabled', enabled: false },
          ],
        },
        setup: { source_readiness: {}, source_checks: {} },
      },
    }

    const { buildView } = await import(url.href)
    const enabledView = buildView('desktop', 'svc-enabled')
    assert.ok(enabledView, 'enabled service without source_readiness must not be dropped')
    assert.equal(enabledView.source.status, 'unverified')
    assert.equal(enabledView.source.action, 'test_connection')
    assert.equal(enabledView.source.tool_count, 2)
    assert.equal(enabledView.source.enabled_tools, 1)

    const disabledView = buildView('desktop', 'svc-disabled')
    assert.ok(disabledView, 'disabled service without source_readiness must not be dropped')
    assert.equal(disabledView.source.status, 'disabled')
    assert.equal(disabledView.source.action, 'none')
  } finally {
    delete globalThis.__session
    await rm(dir, { recursive: true, force: true })
  }
})
